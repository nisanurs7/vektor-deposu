package koordinator

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"sync"
	"time"
	"vektordeposu/kumepb"
	"vektordeposu/vektor"
)

// Yerlesim, kayıtların hangi düğümlerde saklanacağına karar veren ve kayıtları
// o düğümlerden geri toplayan katmandır. İstemci sunucusu (sunucu.go) yalnızca
// bu arayüzü kullanmaktadır; kume.conf'taki YERLESIM değeriyle seçilmektedir:
//
//	YERLESIM=basit   BasitYerlesim (basit_yerlesim.go): hazır, geçici
//	YERLESIM=shard   ShardYerlesim (aşağıda): ★ sizin yazacağınız
type Yerlesim interface {
	// Ekle, kaydı R düğüme yazmaktadır. nil döndüyse kayıt R düğümde fsync ile
	// yazılmış ve katalog da diske fsync ile yazılmıştır ("OK bir sözdür").
	// Hatalar: ErrVar, ErrYetersizKopya.
	Ekle(ctx context.Context, id uint64, metin string, v []byte) error

	// Getir, kaydın metnini kopyaların bulunduğu düğümlerden okumaktadır.
	// Hatalar: ErrBulunamadi (katalogda yok), ErrErisilemez (bütün kopyalar ölü).
	Getir(ctx context.Context, id uint64) (string, error)

	// Sor, soru vektörüne en yakın k kaydı bulmaktadır. cevapVeren/sorgulanan,
	// istemciye "RESULTS n 4/5" biçiminde bildirilmektedir.
	Sor(ctx context.Context, v []byte, k int) (sonuclar []vektor.Sonuc, cevapVeren, sorgulanan int, err error)

	// Toplam, katalogdaki kayıt sayısıdır (STATS çıktısının TOPLAM satırı).
	Toplam() int
}

var (
	ErrVar           = errors.New("VAR")
	ErrYetersizKopya = errors.New("YETERSIZ_KOPYA")
	ErrBulunamadi    = errors.New("NOT_FOUND")
	ErrErisilemez    = errors.New("ERISILEMEZ")
	ErrYapilmadi     = errors.New("henüz yazılmadı")
)

// ★★★ BURADAN SONRASI SİZİN YAZACAĞINIZ KISIMDIR (Görev B: shard koordinasyonu) ★★★
//
// ShardYerlesim, kayıtları shard'lara bölmekte ve her shard'ı R düğümde
// saklamaktadır. Ayrıntılar ödev dokümanının "Görev B" bölümündedir. Özet:
//
//   - Shard haritası: hangi shard hangi düğümlerde? Shard sayısını, id → shard
//     eşlemesini ve yeni katılan düğümlerin nasıl kullanılacağını kurgulayınız.
//     Yük dengesi ölçütü: 10.000 ADD sonrasında her düğümdeki kayıt sayısı
//     ortalamanın ±%20'si içinde olmalıdır.
//   - Ekle: id katalogda varsa ErrVar. Aynı id için eşzamanlı iki Ekle'den yalnızca
//     biri başarılı olmalıdır. R düğüme Kaydet isteklerini PARALEL gönderiniz
//     (zaman aşımı 3 sn); başarısız olanların yerine başka canlı düğüm deneyiniz.
//     R onay toplanamazsa ErrYetersizKopya. R onay geldiyse katalog.log'a ekleyiniz
//     → fsync → nil.
//   - Katalog: katalog.log yalnızca sona ekleme ile yazılmaktadır, biçimi sizin
//     tasarımınızdır. Koordinatör kill -9 ile öldürülüp yeniden başlatıldığında
//     katalog diskten yüklenmelidir. Katalogda olmayan bir id, bir düğümde bulunsa
//     bile hiçbir cevapta görünmemelidir.
//   - Getir: kopyaları sırayla deneyiniz (canlılar önce, her biri 1 sn zaman aşımı).
//     Hiçbiri cevap vermezse ErrErisilemez.
//   - Sor: bütün canlı düğümlere PARALEL sorunuz (zaman aşımı 2 sn), sonuçları
//     birleştiriniz, aynı id'yi bir kez sayınız, katalogda olmayanları atınız,
//     en iyi k taneyi döndürünüz (vektor.EnIyiK hazırdır).
//
// Düğümlerin listesi ve onlara gRPC istemcisi kume.go'dadır:
// kume.CanliUyeler(), kume.Uye(id), kume.Istemci(id).

const shardSayisi = 64

type ShardYerlesim struct {
	kume         *Kume
	kopya        int    // R
	veri         string // katalog.log'un klasörü
	mu           sync.RWMutex
	katalog      map[uint64][]uint32
	islemde      map[uint64]bool
	katalogDosya *os.File
	// TODO: katalog, shard haritası, kilitler...
}

// YeniShardYerlesim, katalogu diskten yükleyip yerleşimi hazırlamaktadır.
func YeniShardYerlesim(kume *Kume, kopya int, veri string) (*ShardYerlesim, error) {
	if kopya < 1 {
		kopya = 1
	}
	if err := os.MkdirAll(veri, 0755); err != nil {
		return nil, err
	}
	yol := filepath.Join(veri, "katalog.log")
	dosya, err := os.OpenFile(yol, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return nil, err
	}
	y := &ShardYerlesim{
		kume:         kume,
		kopya:        kopya,
		veri:         veri,
		katalog:      make(map[uint64][]uint32),
		islemde:      make(map[uint64]bool),
		katalogDosya: dosya,
	}
	if err := y.katalogYukle(); err != nil {
		dosya.Close()
		return nil, err
	}
	return y, nil
	// TODO
}

func (y *ShardYerlesim) katalogYukle() error {
	info, err := y.katalogDosya.Stat()
	if err != nil {
		return err
	}
	boyut := info.Size()
	var ofset int64
	baslik := make([]byte, 12)

	for ofset < boyut {
		if ofset+12 > boyut {
			break
		}
		if _, err := y.katalogDosya.ReadAt(baslik, ofset); err != nil {
			break
		}
		id := binary.LittleEndian.Uint64(baslik[0:8])
		n := binary.LittleEndian.Uint32(baslik[8:12])
		govdeBoyut := int64(n)*4 + 4

		if ofset+12+govdeBoyut > boyut {
			break
		}
		govde := make([]byte, govdeBoyut)
		if _, err := y.katalogDosya.ReadAt(govde, ofset+12); err != nil {
			break
		}
		
		veriBoyut := int(n) * 4
		hesap := crc32.NewIEEE()
		hesap.Write(baslik)
		hesap.Write(govde[:veriBoyut])
		beklenenCRC := binary.LittleEndian.Uint32(govde[veriBoyut:])
		if hesap.Sum32() != beklenenCRC {
			break
		}

		dugumler := make([]uint32, n)
		for i := uint32(0); i < n; i++ {
			dugumler[i] = binary.LittleEndian.Uint32(govde[i*4 : (i+1)*4])
		}
		y.katalog[id] = dugumler
		ofset += 12 + govdeBoyut
	}

	if ofset < boyut {
		if err := y.katalogDosya.Truncate(ofset); err != nil {
			return err
		}
		_ = y.katalogDosya.Sync()
	}
	return nil
}

func (y *ShardYerlesim) katalogYaz(id uint64, dugumler []uint32) error {
	n := uint32(len(dugumler))
	kayit := make([]byte, 12+int(n)*4+4)
	binary.LittleEndian.PutUint64(kayit[0:8], id)
	binary.LittleEndian.PutUint32(kayit[8:12], n)
	for i, dID := range dugumler {
		binary.LittleEndian.PutUint32(kayit[12+i*4:12+(i+1)*4], dID)
	}
	crc := crc32.ChecksumIEEE(kayit[:12+int(n)*4])
	binary.LittleEndian.PutUint32(kayit[12+int(n)*4:], crc)

	info, err := y.katalogDosya.Stat()
	if err != nil {
		return err
	}
	if _, err := y.katalogDosya.WriteAt(kayit, info.Size()); err != nil {
		return err
	}
	return y.katalogDosya.Sync()
}

func (y *ShardYerlesim) Ekle(ctx context.Context, id uint64, metin string, v []byte) error {
	y.mu.Lock()
	if _, var_ := y.katalog[id]; var_ || y.islemde[id] {
		y.mu.Unlock()
		return ErrVar
	}
	y.islemde[id] = true
	y.mu.Unlock()

	defer func() {
		y.mu.Lock()
		delete(y.islemde, id)
		y.mu.Unlock()
	}()

	canlilar := y.kume.CanliUyeler()
	n := len(canlilar)
	if n < y.kopya {
		return ErrYetersizKopya
	}

	shard := int(id % shardSayisi)
	baslangic := shard % n
	adaylar := make([]uint32, 0, n)
	for i := 0; i < n; i++ {
		adaylar = append(adaylar, canlilar[(baslangic+i)%n].ID)
	}

	birincil := adaylar[:y.kopya]
	yedekler := adaylar[y.kopya:]

	type yazmaSonuc struct {
		dugumID uint32
		basari  bool
	}
	sonucCh := make(chan yazmaSonuc, len(birincil))
	for _, dID := range birincil {
		go func(dugumID uint32) {
			c, err := y.kume.Istemci(dugumID)
			if err != nil {
				sonucCh <- yazmaSonuc{dugumID: dugumID, basari: false}
				return
			}
			kCtx, iptal := context.WithTimeout(ctx, 3*time.Second)
			defer iptal()
			_, err = c.Kaydet(kCtx, &kumepb.KaydetIstek{Id: id, Metin: metin, Vektor: v})
			sonucCh <- yazmaSonuc{dugumID: dugumID, basari: err == nil}
		}(dID)
	}

	var yazilanlar []uint32
	for i := 0; i < len(birincil); i++ {
		s := <-sonucCh
		if s.basari {
			yazilanlar = append(yazilanlar, s.dugumID)
		}
	}

	for _, yedekID := range yedekler {
		if len(yazilanlar) >= y.kopya {
			break
		}
		c, err := y.kume.Istemci(yedekID)
		if err != nil {
			continue
		}
		kCtx, iptal := context.WithTimeout(ctx, 3*time.Second)
		_, err = c.Kaydet(kCtx, &kumepb.KaydetIstek{Id: id, Metin: metin, Vektor: v})
		iptal()
		if err == nil {
			yazilanlar = append(yazilanlar, yedekID)
		}
	}

	if len(yazilanlar) < y.kopya {
		return ErrYetersizKopya
	}

	y.mu.Lock()
	defer y.mu.Unlock()
	if _, var_ := y.katalog[id]; var_ {
		return ErrVar
	}
	if err := y.katalogYaz(id, yazilanlar); err != nil {
		return err
	}
	y.katalog[id] = yazilanlar
	return nil
}

func (y *ShardYerlesim) Getir(ctx context.Context, id uint64) (string, error) {
	y.mu.RLock()
	kopyalar, ok := y.katalog[id]
	if !ok {
		y.mu.RUnlock()
		return "", ErrBulunamadi
	}
	kopyaListesi := append([]uint32(nil), kopyalar...)
	y.mu.RUnlock()

	var canlilar, olular []uint32
	for _, dID := range kopyaListesi {
		if u, var_ := y.kume.Uye(dID); var_ && u.Canli {
			canlilar = append(canlilar, dID)
		} else {
			olular = append(olular, dID)
		}
	}
	sirali := append(canlilar, olular...)

	for _, dID := range sirali {
		c, err := y.kume.Istemci(dID)
		if err != nil {
			continue
		}
		gCtx, iptal := context.WithTimeout(ctx, time.Second)
		g, err := c.Getir(gCtx, &kumepb.GetirIstek{Id: id})
		iptal()
		if err == nil && g.Bulundu {
			return g.Metin, nil
		}
	}

	return "", ErrErisilemez
}

func (y *ShardYerlesim) Sor(ctx context.Context, v []byte, k int) ([]vektor.Sonuc, int, int, error) {
	canlilar := y.kume.CanliUyeler()
	sorgulanan := len(canlilar)
	if sorgulanan == 0 {
		return nil, 0, 0, nil
	}

	cevapCh := make(chan *kumepb.AraCevap, sorgulanan)

	for _, u := range canlilar {
		go func(dugumID uint32) {
			c, err := y.kume.Istemci(dugumID)
			if err != nil {
				cevapCh <- nil
				return
			}
			aCtx, iptal := context.WithTimeout(ctx, 2*time.Second)
			defer iptal()
			a, err := c.Ara(aCtx, &kumepb.AraIstek{Vektor: v, K: uint32(k)})
			if err != nil {
				cevapCh <- nil
				return
			}
			cevapCh <- a
		}(u.ID)
	}

	var cevaplar []*kumepb.AraCevap
	for i := 0; i < sorgulanan; i++ {
		if a := <-cevapCh; a != nil {
			cevaplar = append(cevaplar, a)
		}
	}
	cevapVeren := len(cevaplar)

	gorulmus := make(map[uint64]bool)
	var hepsi []vektor.Sonuc

	y.mu.RLock()
	for _, a := range cevaplar {
		for _, s := range a.Sonuclar {
			if gorulmus[s.Id] {
				continue
			}
			if _, katalogda := y.katalog[s.Id]; !katalogda {
				continue
			}
			gorulmus[s.Id] = true
			hepsi = append(hepsi, vektor.Sonuc{
				ID:    s.Id,
				Skor:  s.Skor,
				Metin: s.Metin,
			})
		}
	}
	y.mu.RUnlock()

	return vektor.EnIyiK(hepsi, k), cevapVeren, sorgulanan, nil
}

func (y *ShardYerlesim) Toplam() int {
	y.mu.RLock()
	defer y.mu.RUnlock()
	return len(y.katalog)
}
