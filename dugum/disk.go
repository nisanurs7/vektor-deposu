package dugum

// ★★★ BU DOSYA SİZİN YAZACAĞINIZ KISIMDIR (Görev A: sistem çağrılarıyla diske yazma) ★★★
//
// DiskDepo, Depo arayüzünü (depo.go) diske yazarak gerçekleştirmektedir. Düğüm
// "-depo disk" parametresiyle (docker-compose.yml'de DEPO=disk) bu depoyu kullanmaktadır.
// Bütün ayrıntılar ödev dokümanının "Görev A" bölümündedir. Özet:
//
// DOSYALAR (veri klasöründe, ikisi de yalnızca sona ekleme ile yazılmaktadır):
//
//	metin.dat   [id: uint64][uzunluk: uint32][crc32: uint32][metin: uzunluk bayt]
//	vektor.dat  [id: uint64][384 × float32]            (sabit 1544 bayt)
//
//	Bütün sayılar little-endian'dır. crc32, metin baytlarının IEEE CRC32 değeridir.
//
// KAYDET (yazma sırası değiştirilmemelidir):
//
//  1. metin.dat sonuna ekleyiniz → fsync
//  2. vektor.dat sonuna ekleyiniz → fsync
//  3. Ancak bundan sonra nil döndürünüz.
//
//	Aynı id ikinci kez gelirse diske yazmadan nil döndürünüz.
//
// AÇILIŞ (kill -9 sonrası kurtarma):
//
//  1. metin.dat'ı baştan okuyunuz, her kaydın CRC'sini doğrulayınız ve bellekte
//     id → dosya ofseti haritasını kurunuz. Sondaki yarım ya da bozuk kaydı
//     ftruncate ile kesiniz.
//  2. vektor.dat boyutu 1544'ün katı değilse sondaki yarım kaydı kesiniz.
//     (metin.dat'ta olmayan id'lerin vektörleri ne olacak? Kurgulayınız.)
//  3. vektor.dat'ı mmap ile belleğe eşleyiniz.
//
// ARA:
//
//	mmap edilmiş vektor.dat üzerinde brute-force iç çarpım yapınız (vektor.IcCarpim,
//	vektor.EnIyiK hazırdır). Dosya büyüdükçe eşlemenin nasıl genişletileceğini
//	kurgulayınız ve README'de açıklayınız. Ara sürerken Kaydet gelebilmektedir.
//
// Kullanılabilecek paketler: os, syscall, golang.org/x/sys/unix, encoding/binary,
// hash/crc32, sync. Hazır veritabanı kütüphanesi kullanılamaz.

import (
	"encoding/binary" // Sayıları (uint64, uint32) bayt dizisine little-endian çevirmek için
	"hash/crc32"      // Metnin bozulup bozulmadığını anlamak için CRC32 kontrol kodu üretmek için
	"io"              // Dosya sonunu (io.EOF) ve tam okuma yapmayı (io.ReadFull) sağlayan araç
	"os"              // Dosya açma, klasör oluşturma, boyut değiştirme (Truncate) ve Sync (fsync) için
	"path/filepath"   // Klasör adı ile dosya adını ("metin.dat") düzgünce birleştirmek için
	"sync"            // Aynı anda hem Arama hem Kaydetme gelirse çakışmayı önleyen kilit (RWMutex)
	"syscall"         // mmap ve munmap sistem çağrılarını doğrudan Linux çekirdeğine yapmak için
	"unsafe"          // mmap'ten gelen []byte verisini kopyalamadan []float32 gibi okumak için
	"vektordeposu/vektor" // Sonuc
)
const (
	metinBaslikBoy = 16   // metin.dat başlığı: 8 bayt (id) + 4 bayt (uzunluk) + 4 bayt (crc32)
	vektorKayitBoy = 1544 // vektor.dat sabit kayıt boyu: 8 bayt (id) + 1536 bayt (384 float32)
	vektorBoyut    = 384  // Her vektördeki float32 sayı adedi
)
type DiskDepo struct {
	klasor  string           // Verilerin durduğu klasörün yolu (metin.dat ve vektor.dat burada)
	mu      sync.RWMutex     // Aynı anda okuma/yazma çakışmasın diye kilit
	metinF  *os.File         // Açık olan metin.dat dosyası
	vektorF *os.File         // Açık olan vektor.dat dosyası
	ofset   map[uint64]int64 // Hangi id'nin metin.dat'ta kaçıncı bayttan başladığını tutar
	esleme  []byte           // mmap ile belleğe (RAM'e) eşlenen vektor.dat içeriği
	vBoyut  int64            // vektor.dat dosyasının o anki geçerli boyutu (bayt cinsinden)

	// TODO: açık dosyalar, id → ofset haritası, mmap edilmiş bölge, kilitler...
}

// AcDiskDepo, klasördeki dosyaları açmakta (yoksa oluşturmakta), kurtarma
// adımlarını uygulamakta ve depoyu kullanıma hazırlamaktadır.
func AcDiskDepo(klasor string) (*DiskDepo, error) {
	// TODO
	// 1. Klasör yoksa oluştur (0o755: standart okuma/yazma izni)
	if err := os.MkdirAll(klasor, 0o755); err != nil {
		return nil, err
	}

	// 2. Dosyaların tam yolunu birleştir: ornegin "veri/metin.dat"
	metinYol := filepath.Join(klasor, "metin.dat")
	vektorYol := filepath.Join(klasor, "vektor.dat")

	// 3. Dosyaları hem okuma hem yazma (O_RDWR) modunda aç, yoksa oluştur (O_CREATE).
	// DİKKAT: O_TRUNC kullanmıyoruz ki eski verilerimiz silinmesin!
	metinF, err := os.OpenFile(metinYol, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	vektorF, err := os.OpenFile(vektorYol, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		metinF.Close()
		return nil, err
	}

	// 4. Boş bir DiskDepo kutusu hazırlayıp açık dosyaları içine koy
	d := &DiskDepo{
		klasor:  klasor,
		metinF:  metinF,
		vektorF: vektorF,
		ofset:   make(map[uint64]int64),
	}
	// 5. metin.dat dosyasını baştan sona oku ve ofset fihristini kur
	var mOfset int64            // Şu an dosyada kaçıncı baytta olduğumuzu takip eder
	var baslik [metinBaslikBoy]byte // 16 baytlık başlığı okumak için küçük bir kova

	for {
		// Önce 16 baytlık başlığı tam olarak oku (id + uzunluk + crc32)
		_, err := io.ReadFull(metinF, baslik[:])
		if err == io.EOF {
			break // Dosya normal şekilde bitti, döngüden çık
		}
		if err != nil {
			break // Başlık yarım kalmış (elektrik kesilmiş), döngüden çık
		}

		// Başlıktaki ham baytları gerçek sayılara çevir (little-endian)
		id := binary.LittleEndian.Uint64(baslik[0:8])          // İlk 8 bayt: id
		uzunluk := binary.LittleEndian.Uint32(baslik[8:12])    // Sonraki 4 bayt: metin uzunluğu
		beklenenCRC := binary.LittleEndian.Uint32(baslik[12:16]) // Son 4 bayt: kaydedilen CRC32

		// Metnin kendisini okumak için "uzunluk" kadar boş bir kova aç ve oku
		metinBayt := make([]byte, uzunluk)
		if _, err := io.ReadFull(metinF, metinBayt); err != nil {
			break // Metin yarım kalmış, döngüden çık
		}

		// Okunan metnin CRC32'sini hesapla; baştakiyle tutmuyorsa kayıt bozuktur!
		if crc32.ChecksumIEEE(metinBayt) != beklenenCRC {
			break // Bozuk kayıt, döngüden çık
		}
	

		// Her şey sağlamsa: bu id'nin dosya içindeki başlangıç adresini fihriste yaz
		d.ofset[id] = mOfset
		// Sonraki kayıt için yer imini (16 + metin uzunluğu) kadar ileri kaydır
		mOfset += int64(metinBaslikBoy) + int64(uzunluk)
	}
	fi, err := metinF.Stat() //Bu metinF dosyasının şu anki bilgilerini (boyutunu vs.) ver" der (arka planda fstat sistem çağrısını yapar).
	if err != nil {
		d.Kapat()
		return nil, err
	}
	if fi.Size() != mOfset { //Eğer dosya boyutu, bizim sağlam bulduğumuz mOfset değerine eşit değilse (yani sonda yarım ya da bozuk bir parça varsa)
		if err := metinF.Truncate(mOfset); err != nil { //ftruncate sistem çağrısıdır
			d.Kapat()
			return nil, err
		}
		if err := metinF.Sync(); err != nil { //fsync sistem çağrısıdır.Kestiğin bu yeni dosya boyutunu da fiziksel diske kazı.
			d.Kapat()
			return nil, err
		}
	}
	vFi, err := vektorF.Stat() //vektor.dat dosyasının bilgilerini (fstat) ister.
	if err != nil {
		d.Kapat()
		return nil, err
	}
	vBoy := vFi.Size() //Dosyanın şu anki toplam bayt boyutunu vBoy kutusuna koyar.
	if kalan := vBoy % vektorKayitBoy; kalan != 0 { //sonda yarım kalmış bir vektör parçası varsa
		vBoy -= kalan
		//Dosyayı tam o yeni vBoy noktasından keser ve bu yeni boyutu diske kazır (fsync).
		if err := vektorF.Truncate(vBoy); err != nil {
			d.Kapat()
			return nil, err
		}
		if err := vektorF.Sync(); err != nil {
			d.Kapat()
			return nil, err
		}
	}
	
	// 1. vektor.dat içindeki bütün ID'leri küçük bir listeye al
	vektorIDs := make(map[uint64]bool, vBoy/vektorKayitBoy)
	var idBuf [8]byte
	for off := int64(0); off < vBoy; off += vektorKayitBoy {
		if _, err := vektorF.ReadAt(idBuf[:], off); err != nil {
			d.Kapat()
			return nil, err
		}
		vektorIDs[binary.LittleEndian.Uint64(idBuf[:])] = true
	}
	// metin.dat'ta olup vektor.dat'ta olmayan fazlalık ID varsa fihristten sil
	for id := range d.ofset {
		if !vektorIDs[id] {
			delete(d.ofset, id)
		}
	}

	// 2. Yeni yazmalar hep en sona eklensin diye dosya imleçlerini sona al
	if _, err := metinF.Seek(0, io.SeekEnd); err != nil {
		d.Kapat()
		return nil, err
	}
	if _, err := vektorF.Seek(0, io.SeekEnd); err != nil {
		d.Kapat()
		return nil, err
	}

	d.vBoyut = vBoy

	// 3. vektor.dat boş değilse mmap ile belleğe (RAM'e) eşle
	if vBoy > 0 {
		if err := d.yenidenEsle(); err != nil {
			d.Kapat()
			return nil, err
		}
	}

	return d, nil
}

func (d *DiskDepo) Kaydet(id uint64, metin string, v []byte) error {
	// TODO
	// 1. Güvenlik kontrolü: Vektör 1536 bayt (384 tane float32 * 4 bayt) olmalı
	if len(v) != vektorBoyut*4 {
		return os.ErrInvalid
	}

	// 2. Yazma kilidini kapat: Ben yazarken kimse arama veya okuma yapıp karışıklık çıkarmasın
	d.mu.Lock()
	defer d.mu.Unlock()

	// 3. Idempotent kuralı: Aynı id zaten bizde varsa diske tekrar yazma, "tamam" (nil) dön
	if _, var_ := d.ofset[id]; var_ { //Bu id defterde kayıtlı mı?
		return nil
	}

	// 4. metin.dat paketini hazırla: [id: 8][uzunluk: 4][crc32: 4][metin]
	metinBayt := []byte(metin) //Gelen yazıyı diske yazılabilir ham bayt dizisine çevirir.
	crc := crc32.ChecksumIEEE(metinBayt) //metin.dat için boş bir bayt paketi oluşturur.

	mKayit := make([]byte, metinBaslikBoy+len(metinBayt))
	binary.LittleEndian.PutUint64(mKayit[0:8], id)
	binary.LittleEndian.PutUint32(mKayit[8:12], uint32(len(metinBayt)))
	binary.LittleEndian.PutUint32(mKayit[12:16], crc)
	copy(mKayit[16:], metinBayt) //Metnin ham baytlarını kutunun 16. gözünden başlayıp sonuna kadar yapıştırır.

	// 5. ÖNCE metin.dat sonuna yaz ve fsync ile diske kazı
	mOfset, err := d.metinF.Seek(0, io.SeekEnd) //metin.dat dosyasının en sonuna gider ve bu yeni kaydın başlayacağı bayt adresini alır.
	if err != nil {
		return err
	}
	if _, err := d.metinF.Write(mKayit); err != nil { //metin paketini metin.dat dosyasının sonuna yaz
		return err
	}
	if err := d.metinF.Sync(); err != nil {
		return err
	}

	// 6. vektor.dat paketini hazırla: [id: 8][1536 bayt vektör]
	vKayit := make([]byte, vektorKayitBoy) 
	binary.LittleEndian.PutUint64(vKayit[0:8], id)
	copy(vKayit[8:], v)

	// 7. SONRA vektor.dat sonuna yaz ve fsync ile diske kazı
	if _, err := d.vektorF.Write(vKayit); err != nil {
		return err
	}
	if err := d.vektorF.Sync(); err != nil {
		return err
	}

	// 8. Her iki dosya da diske kazındı; şimdi boyutu, fihristi ve mmap'i güncelle
	d.vBoyut += vektorKayitBoy ///Bellekte tuttuğumuz vektor.dat boyut sayacını 1544 bayt artır
	d.ofset[id] = mOfset
	return d.yenidenEsle()
}

func (d *DiskDepo) Getir(id uint64) (string, bool, error) {
	// TODO: id → ofset haritasından metin.dat'taki yeri bulunuz (pread kullanılabilir).
	d.mu.RLock()
	defer d.mu.RUnlock()

	// 1. Fihristten bu id'nin metin.dat içindeki başlangıç adresini bul
	ofset, var_ := d.ofset[id]
	if !var_ {
		return "", false, nil
	}

	// 2. Önce 16 baytlık başlığı oku: [id: 8][uzunluk: 4][crc32: 4]
	var baslik [metinBaslikBoy]byte
	if _, err := d.metinF.ReadAt(baslik[:], ofset); err != nil { //ReadAt, arka planda Linux'un pread sistem çağrısını çalıştırır. 
		return "", false, err									 //Normal Read() çağrısından farkı, dosya imlecini (Seek pozisyonunu) hiç yerinden oynatmamasıdır.
	}
	uzunluk := binary.LittleEndian.Uint32(baslik[8:12])

	// 3. Başlığın hemen arkasından (ofset + 16) metnin kendisini oku
	metinBayt := make([]byte, uzunluk) //Artık cümlenin tam olarak kaç bayt tuttuğunu bildiğimiz için tam o boyutta bir bayt dilimi ayırırız.
	if _, err := d.metinF.ReadAt(metinBayt, ofset+metinBaslikBoy); err != nil {
		return "", false, err
	}

	return string(metinBayt), true, nil

}

func (d *DiskDepo) Ara(sorgu []float32, k int) ([]vektor.Sonuc, error) {
	// TODO
	d.mu.RLock()         // Okuma kilidi al (aynı anda birden fazla arama çalışabilsin, yazma beklesin)
	defer d.mu.RUnlock() // Fonksiyon nasıl biterse bitsin çıkarken kilidi otomatik aç

	if len(d.esleme) == 0 || k <= 0 { // Depo boşsa veya geçersiz k geldiyse boş dön
		return nil, nil
	}

	adet := len(d.esleme) / vektorKayitBoy   // Toplam kayıt sayısı (dosya boyu / 1544 bayt)
	sonuclar := make([]vektor.Sonuc, 0, adet) // Skorları tutacağımız boş liste

	for i := 0; i < adet; i++ {
		off := i * vektorKayitBoy                                          // i. kaydın mmap içindeki başlangıç baytı
		id := binary.LittleEndian.Uint64(d.esleme[off : off+8])            // İlk 8 bayttan kayıt ID'sini oku
		v := unsafe.Slice((*float32)(unsafe.Pointer(&d.esleme[off+8])), vektorBoyut) // Kopyalamadan 384 float32 vektörü gör
		sonuclar = append(sonuclar, vektor.Sonuc{
			ID:   id,
			Skor: vektor.IcCarpim(sorgu, v), // Sorgu vektörüyle iç çarpım (benzerlik) hesapla
		})
	}

	return vektor.EnIyiK(sonuclar, k), nil // En yüksek skorlu ilk k sonucu seçip döndür
}

func (d *DiskDepo) Sayi() int {
	// TODO
	d.mu.RLock() //d.ofset haritasını okurken başka bir işlem Kaydet ile haritaya yeni eleman eklemeye çalışırsa Go çökme hatası (concurrent map read and map write) verir. Okuma kilidi bu çakışmayı önler.
	defer d.mu.RUnlock()
	return len(d.ofset)
}

func (d *DiskDepo) Kapat() error {
	// TODO: munmap, close
	d.mu.Lock() //Kapatma işlemi yaparken başka hiçbir işlemin (Getir, Kaydet, Ara) okuma veya yazma yapmaması için tam kilit (yazma kilidi) alır
	defer d.mu.Unlock()

	if d.esleme != nil { //mmap ile belleğe bağlanan alan Go'nun çöp toplayıcısı (GC) tarafından değil, doğrudan Linux çekirdeği tarafından yönetilir.
		_ = syscall.Munmap(d.esleme)
		d.esleme = nil
	}
	if d.metinF != nil { 
		_ = d.metinF.Close() //Açık olan iki dosya tanımlayıcısını (fd) kapatıp işletim sistemine geri verir
		d.metinF = nil
	}
	if d.vektorF != nil {
		_ = d.vektorF.Close()
		d.vektorF = nil
	}
	return nil
}

func (d *DiskDepo) yenidenEsle() error {
	if d.esleme != nil {
		_ = syscall.Munmap(d.esleme)
		d.esleme = nil
	}
	if d.vBoyut == 0 {
		return nil
	}
	b, err := syscall.Mmap(int(d.vektorF.Fd()), 0, int(d.vBoyut), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return err
	}
	d.esleme = b
	return nil
}