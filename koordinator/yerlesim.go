package koordinator

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"sync"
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
	kume  *Kume
	kopya int    // R
	veri  string // katalog.log'un klasörü
	mu    sync.RWMutex
	katalog map[uint64][]uint32
	islemde map[uint64]bool
	katalogDosya *os.File
	// TODO: katalog, shard haritası, kilitler...
}

// YeniShardYerlesim, katalogu diskten yükleyip yerleşimi hazırlamaktadır.
func YeniShardYerlesim(kume *Kume, kopya int, veri string) (*ShardYerlesim, error) {
	if kopya < 1{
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
		kume: kume,
		kopya: kopya,
		veri: veri,
		katalog: make(map[uint64][]uint32),
		islemde: make(map[uint64]bool),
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
		if ofset + 12 > boyut {
			break
		}
		if _, err := y.katalogDosya.ReadAt(baslik, ofset); err != nil {
			break
		}
		id := binary.LittleEndian.Uint64(baslik[0:8])
		n := binary.LittleEndian.Uint32(baslik[8:12])
		govdeBoyut := int64(n*4 + 4)

		if ofset+12+govdeBoyut > boyut {
			break
		}
		govde := make([]byte, govdeBoyut)
		if _, err := y.katalogDosya.ReadAt(govde, ofset+12); err != nil {
			break
		}

		hesap := crc32.NewIEEE()
		hesap.Write(baslik)
		hesap.Write(govde[:n*4])
		beklenenCRC := binary.LittleEndian.Uint32(govde[n*4:])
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
	// TODO
	return ErrYapilmadi
}

func (y *ShardYerlesim) Getir(ctx context.Context, id uint64) (string, error) {
	// TODO
	return "", ErrYapilmadi
}

func (y *ShardYerlesim) Sor(ctx context.Context, v []byte, k int) ([]vektor.Sonuc, int, int, error) {
	// TODO
	return nil, 0, 0, ErrYapilmadi
}

func (y *ShardYerlesim) Toplam() int {
	// TODO
	return 0
}
