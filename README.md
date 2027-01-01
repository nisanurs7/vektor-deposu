# Dağıtık Vektör Deposu — Şablon

Sistem Programlama 2026–2027 dönem ödevinin şablon reposudur. Ödevin bütün
ayrıntıları (mimari, görevler, testler, puanlama, takvim) ödev metninde
anlatılmaktadır. Bu dosyada yalnızca şablonun nasıl çalıştırıldığı yer almaktadır.

### 📄 [Ödev metni için tıklayınız](odev/ODEV-METNI.md)

- [Ödevin akışı: bir cümle sisteme nasıl girer, bir soru nasıl cevaplanır?](odev/ODEV-AKISI.md)
- [Uygulama: ödevdeki sistem çağrılarının C ve Go örnekleri](uygulama/README.md)

Şablon ilk günden uçtan uca çalışmaktadır: küme kurulmakta, masallar yüklenmekte,
sorular anlamca aranmakta ve dil modeli cevap üretmektedir. Ancak kayıtlar yalnızca
bellekte ve tek kopya tutulmaktadır; bir düğüm `kill -9` ile öldürüldüğünde kayıtlar
kaybolmaktadır. Bu eksikleri gidermek sizin görevinizdir.

## Repo nasıl kullanılmalıdır?

- Bu repo, grubun **yalnızca bir üyesi** tarafından fork'lanmalıdır (sağ üstteki
  **Fork** düğmesi). Diğer üyeler bu fork'a collaborator olarak eklenmeli
  (Settings → Collaborators) ve bütün grup aynı fork üzerinde çalışmalıdır.
- Biten ödev, fork'un `main` dalına **push** edilmeli ya da dallardan pull request
  açılarak fork'un içinde **merge** edilmelidir. Şablon repoya
  (`Omu-Ceng-Research/vektor-deposu`) pull request açılmamalıdır.
- Teslim, fork'un `main` dalına konan `v1.0` etiketiyle, en geç **3 Ocak 2027 Pazar 23.59**
  yapılmaktadır (ayrıntılar: [ödev metni, 11.1](odev/ODEV-METNI.md#111-teslim)).
- 3 ve 4 kişilik gruplar için önerilen iş bölümü ve haftalık plan
  [ödev metninin 10. bölümünde](odev/ODEV-METNI.md#10-çalışma-takvimi-ve-iş-bölümü) verilmektedir.

```bash
git clone https://github.com/<fork-sahibi>/vektor-deposu
cd vektor-deposu
# ... çalışma ...
git push origin main
git tag v1.0 && git push origin v1.0      # teslim
```

## İçindekiler

| Bileşen | Dosya | Durum |
|---|---|---|
| Küme üyeliği: katılım, kalp atışı, CANLI/OLU | `koordinator/kume.go`, `dugum/uyelik.go` | hazır |
| gRPC arayüzü ve üretilmiş kodu | `proto/kume.proto`, `kumepb/` | hazır |
| Düğümler arası mesaj (Selam) | `dugum/sunucu.go`, `dugum/uyelik.go` | hazır |
| İstemci protokolü (ADD, GET, ASK, ANSWER, STATS, QUIT) | `koordinator/protokol.go`, `koordinator/sunucu.go` | hazır |
| Embedding modeli (çocuk process, pipe) | `koordinator/embedder.go`, `cmd/sahte-embedder` | hazır |
| Dil modeli ile cevap üretme | `koordinator/uretici.go` | hazır |
| Tek komutla çalıştırma | `docker-compose.yml`, `Dockerfile`, `.env` | hazır |
| **Görev A:** sistem çağrılarıyla diske yazma | `dugum/disk.go` | **★ sizin** |
| **Görev B:** shard koordinasyonu, katalog | `koordinator/yerlesim.go` | **★ sizin** |
| Çökme testi scripti | `scripts/cokme-testi.sh` | **★ sizin** |
| Geçici yerine-koyucular | `dugum/bellek.go`, `koordinator/basit_yerlesim.go` | hazır, sonra kullanılmayacak |

## 1. Gereksinimler

- Docker Desktop (Windows, macOS) ya da Docker Engine (Linux)
- `go-baslangic` reposundaki ortam. İmajlar ilk çalıştırmada kendiliğinden
  indirilmektedir (toplam ~2,5 GB, bir kez).
- Docker Desktop'ta en az 4 GB bellek ayrılmış olmalıdır (Settings → Resources).

## 2. Tek komutla çalıştırma

Repo klasöründe:

```bash
docker compose up --build
```

1 koordinatör (gerçek embedding modeliyle), 5 depolama düğümü ve dil modeli
başlamaktadır. Düğümler kendiliğinden kümeye katılmakta ve birbirlerine selam
göndermektedir. Durdurmak için Ctrl+C'ye basınız.

Arka planda çalıştırmak ve günlükleri izlemek için:

```bash
docker compose up --build -d
docker compose logs -f koordinator
docker compose logs -f dugum
```

## 3. Masalınızı yükleme ve soru sorma

Grubunuza verilen `grup-NN.txt` dosyasını `veri/` klasörüne kopyalayınız. Sonra:

```bash
docker compose exec koordinator bash /kod/scripts/yukle.sh /kod/veri/grup-NN.txt
docker compose exec koordinator bash /kod/scripts/sor.sh "ASK 3 Kahramanın atının adı neydi?"
docker compose exec koordinator bash /kod/scripts/sor.sh "ANSWER 5 Kahramanın atının adı neydi?"
docker compose exec koordinator bash /kod/scripts/sor.sh STATS
```

Masalınız gelene kadar `veri/ornek-masal.txt` dosyası kullanılabilir; örnek
sorular ve beklenen cevaplar `veri/ornek-sorular.txt` dosyasındadır.

Komutları elle yazmak için koordinatöre bağlanınız:

```bash
docker compose exec koordinator nc localhost 7000
```

Embedding modelinin metinleri nasıl sayılara çevirdiğini kümeden bağımsız görmek için:

```bash
docker compose exec koordinator vektorle /kod/veri/ornek-masal.txt
docker compose exec koordinator vektorle -sor "Değerli eşyayı kim çaldı?" /kod/veri/ornek-masal.txt
```

## 4. Kümeyle oynama

| Amaç | Komut |
|---|---|
| Düğüm sayısını 8 yapmak | `docker compose up -d --scale dugum=8` |
| 3. düğümü `kill -9` ile öldürmek | `docker kill -s KILL vektor-deposu-dugum-3` |
| 3. düğümü yeniden başlatmak | `docker start vektor-deposu-dugum-3` |
| Koordinatörü öldürmek | `docker kill -s KILL vektor-deposu-koordinator-1` |
| Embedder'ı öldürmek | `docker compose exec koordinator pkill -9 -f model-embedder` |
| 3. düğümün sistem çağrılarını izlemek | `docker compose exec --index 3 dugum sh -c 'strace -f -p $(pidof dugum)'` |
| 3. düğümün veri klasörüne bakmak | `docker compose exec --index 3 dugum ls -l /veri/dugum-3` |
| Kümeyi durdurmak (veriler kalır) | `docker compose down` |
| Kümeyi verileriyle birlikte silmek | `docker compose down -v` |

## 5. Ayarlar

`.env` (docker compose kendiliğinden okumaktadır):

| Değişken | Değerler |
|---|---|
| `DUGUM_SAYISI` | düğüm sayısı (varsayılan 5) |
| `DEPO` | `bellek` (hazır) · `disk` (Görev A) |
| `EMBEDDER` | `model-embedder` (gerçek model) · `sahte-embedder` (testler, hızlı ve deterministik) |

`kume.conf` (koordinatör):

| Değişken | Değerler |
|---|---|
| `KOPYA` | her kaydın kaç düğümde saklanacağı, R (varsayılan 2) |
| `YERLESIM` | `basit` (hazır) · `shard` (Görev B) |

Ayar değiştirildikten sonra `docker compose up --build -d` komutunu tekrar çalıştırınız.

## 6. Geliştirme döngüsü

Kodu değiştirdikten sonra yalnızca şu komut yeterlidir; değişen imajlar yeniden
derlenmekte ve değişen konteynerler yeniden başlatılmaktadır:

```bash
docker compose up --build -d
```

Docker Compose olmadan, process'ler hâlinde (strace ve `kill -9` denemeleri için
en kolay yol) `go-baslangic` ortamının içinde:

```bash
bash scripts/yerel-kume.sh 3 disk        # 1 koordinatör + 3 düğüm, sahte-embedder ile
kill -9 $(cat veri/log/dugum-2.pid)
strace -f -e trace=write,fsync -p $(cat veri/log/dugum-1.pid)
bash scripts/yerel-kume.sh durdur
```

## 7. Grupta çok makineli çalıştırma

Gruplar 3–4 kişiden oluşmaktadır; sistem en az iki makinede çalıştırılmaktadır.
Makineler iki türe ayrılmaktadır:

| Makine | Sayı | Çalışan | Script |
|---|---|---|---|
| Dil modeli makinesi | 1 | llama.cpp sunucusu (port 8081) | `scripts/dil-modeli.sh` |
| Küme makineleri | en az 1 | koordinatör (yalnızca birinde, port 7000/7001) ve düğümler (port 7101–7109) | `scripts/kume-makinesi.sh` |

**Her grup dil modelini kendi bilgisayarlarından birinde çalıştırmaktadır;** bölüm
tarafından ortak bir dil modeli sunucusu verilmemektedir. Ekran kartı
gerekmemektedir: Qwen3.5-4B (`orta`) yalnızca işlemciyle de çalışmaktadır (dizüstü
bir işlemcide bir cevap yaklaşık 10–30 saniye). **Dil modeli makinesi olarak belleği
en fazla olan (en az 8 GB) bilgisayarı seçiniz.** Grupta NVIDIA ekran kartlı bir
bilgisayar varsa o seçilip 9B modeli (`buyuk --gpu`) kullanılabilmektedir. Grup
sayısına göre dağılım şöyledir:

| Grup | Dil modeli makinesi | Küme makineleri |
|---|---|---|
| 3 kişi | A | B: koordinatör ve düğümler; C: düğümler |
| 4 kişi | A | B: koordinatör ve düğümler; C ve D: düğümler |

Dil modeli makinesi de isterse düğüm çalıştırabilmektedir (düğümler az bellek
kullanmaktadır). Bütün makineler aynı ağda olmalı ve güvenlik duvarı ilgili
portlara izin vermelidir.

### 7.1 Dil modeli makinesi

```bash
bash scripts/dil-modeli.sh kucuk         # Qwen3.5-0.8B, indirme yok, ~1,5 GB RAM
bash scripts/dil-modeli.sh orta          # Qwen3.5-4B, ~3 GB bir kez indirilir, ~4 GB RAM (önerilen)
bash scripts/dil-modeli.sh buyuk --gpu   # Qwen3.5-9B, ~5,7 GB, NVIDIA ekran kartıyla
```

Script modeli indirmekte (SHA-256 ile doğrulamaktadır), sunucuyu başlatmakta,
bir deneme sorusu göndermekte ve koordinatör makinesinde çalıştırılacak komutu
basmaktadır. Sunucu arka planda çalışmaya devam etmektedir:

```bash
bash scripts/dil-modeli.sh dene          # bir soru gönderip süresini ölçer
docker logs -f vektor-dil-modeli         # günlükler
bash scripts/dil-modeli.sh durdur
```

### 7.2 Küme makineleri

Koordinatör makinesinde (dil modeli 10.0.0.7'de çalışıyorsa):

```bash
bash scripts/kume-makinesi.sh koordinator 10.0.0.7
```

Her düğüm **ayrı bir terminalde** başlatılmaktadır; koordinatör makinesi de
düğüm çalıştırabilmektedir. Koordinatörün IP'si 10.0.0.5 ise:

```bash
bash scripts/kume-makinesi.sh dugum 10.0.0.5 1     # 1. terminal
bash scripts/kume-makinesi.sh dugum 10.0.0.5 2     # 2. terminal
```

Düğümün adı makinenin IP'sinin son sayısından ve düğüm numarasından
oluşmaktadır: 10.0.0.12 makinesindeki 2. düğüm `dugum-122` adını almakta ve
7102 portunu dinlemektedir. Aynı komut tekrar çalıştırıldığında düğüm aynı
kimlikle ve aynı veri klasörüyle kümeye geri dönmektedir.

| Amaç | Komut |
|---|---|
| Düğümü `kill -9` ile öldürmek | `docker kill -s KILL dugum-122` |
| Düğümü düzgünce durdurmak | düğümün terminalinde Ctrl+C |
| Düğümün sistem çağrılarını izlemek | `docker exec dugum-122 sh -c 'strace -f -p $(pidof dugum)'` |
| Bu makinedeki kümeyi durdurmak | `bash scripts/kume-makinesi.sh durdur` |

Depo türü `.env` dosyasındaki `DEPO` değişkeninden alınmaktadır. IP
kendiliğinden bulunamazsa (Windows/WSL'de) `ipconfig` ile bakılan adres
verilmelidir:

```bash
IP=10.0.0.12 bash scripts/kume-makinesi.sh dugum 10.0.0.5 1
```

Tek başına geliştirme yaparken (dil modeli makinesine erişim yokken) koordinatör
`yok` ile başlatılabilmektedir; o durumda ANSWER dışındaki bütün komutlar
çalışmaktadır:

```bash
bash scripts/kume-makinesi.sh koordinator yok
```

## 8. gRPC kodunun yeniden üretilmesi

`proto/kume.proto` değiştirilirse `kumepb/` yeniden üretilmelidir. `protoc`,
`protoc-gen-go` ve `protoc-gen-go-grpc` kurulu bir ortamda:

```bash
protoc --go_out=. --go_opt=module=vektordeposu --go-grpc_out=. --go-grpc_opt=module=vektordeposu proto/kume.proto
```

Değişikliğin gerekçesi README'nize yazılmalıdır.

Grup Üyeleri
1-Sıla Tekeoğlu 24060823
2-Nisa Nur Sinkaya 24060416
3-Meryem Kazan 24060397

**Vektör Deposu**

1. Mimari ve Tasarım Kararları

### Shard Koordinasyonu ve Katalog (`koordinator/yerlesim.go`)

**Shard haritası ve yerleşim stratejisi (`ShardYerlesim`):**
- Veri alanı sabit `shardSayisi = 64` parçaya bölünür. Gelen her kayıt `shard = id % 64` ve `baslangic = shard % len(canlilar)` formülüyle kümedeki canlı düğümlere dağıtılır; aday düğüm listesi `baslangic` indeksinden dairesel (round-robin) olarak oluşturulur.
- `Ekle` sırasında ilk `R` (`kopya`) aday düğüme `Kaydet` istekleri goroutine'lerle **paralel** gönderilir (zaman aşımı `3 sn`). Başarısız olan olursa kalan yedek canlı düğümler sırayla denenir. `R` onay toplanamazsa `ErrYetersizKopya` döndürülür.
- **Eşzamanlılık ve tutarlılık:** `katalog` ve `islemde` haritaları `sync.RWMutex` ile korunur. Aynı `id` için eşzamanlı iki `Ekle` isteğinden yalnızca biri `islemde` kontrolü sayesinde ilerler; diğeri `ErrVar` alır.
- **Okuma (`Getir`):** İlgili `id`'nin kopya listesinde önce **canlı** düğümler, ardından diğerleri `1 sn` zaman aşımıyla sırayla denenir. Kayıt katalogda yoksa `ErrBulunamadi`, hiçbir kopya yanıt vermezse `ErrErisilemez` döner.
- **Arama (`Sor`):** Tüm canlı düğümlere `Ara` istekleri **paralel** gönderilir (zaman aşımı `2 sn`). Dönen sonuçlar birleştirilir, `id` bazlı tekilleştirilir, **katalogda olmayan kayıtlar elenir** ve `vektor.EnIyiK` ile en iyi `k` sonuç döndürülür.

**Katalog biçimi (`katalog.log`):**
- Yalnızca sona ekleme (append-only) yöntemiyle `VERI/katalog.log` dosyasına yazılır. Sayılar **little-endian** biçimindedir.
- Kayıt yapısı: `[id: 8][n: 4][dugumID_1..n: n × 4][crc32: 4]`
- **Yazma (`katalogYaz`):** Kayıt `R` düğüm onaylandıktan sonra `WriteAt` ile dosya sonuna eklenir ve `Sync()` (`fsync`) ile diske sabitlenir; ancak bundan sonra bellekteki `katalog` haritasına eklenir ve istemciye başarı döndürülür.
- **Çökme kurtarma (`katalogYukle`):** Koordinatör yeniden başlatıldığında `katalog.log` baştan taranır ve IEEE CRC32 doğrulanır. İlk yarım veya bozuk kayıtta okuma durur, dosya `Truncate` ile son geçerli ofsete kesilip `Sync()` edilir.

### Kalıcı Disk Deposu (`dugum/disk.go`)
**Depolama biçimi**
metin.dat: [id: 8][uzunluk: 4][crc32: 4][metin]
vektor.dat: [id: 8][384 × float32], sabit 1544 bayt
Sayılar little-endian. Önce metin.dat yazılıp fsync edilir, sonra vektor.dat. 
**Yazma (`Kaydet`):**
- Kayıt önce `metin.dat` sonuna eklenip `fsync` edilir, ardından `vektor.dat` sonuna eklenip `fsync` edilir.
- İşlem *idempotent*'tir: kayıtlı bir `id` yeniden gelirse diske hiçbir şey yazılmaz.
- Yazmadan sonra `vektor.dat` yeni boyutuyla yeniden `mmap` edilir.
**Çökme kurtarma (`AcDiskDepo`):**
- `metin.dat` baştan taranır ve CRC32 doğrulanır; ilk yarım veya bozuk kayıttan itibaren dosya `ftruncate` ile kesilip `fsync` edilir.
- `vektor.dat` boyutu 1544'ün katı değilse sondaki yarım kayıt kesilir.
- Vektörü olmayan metin kayıtları bellekteki haritadan çıkarılır.
- Bilinen sınırlılık: metni olmayan vektör kayıtları dosyada kalır ve `Ara` sonuçlarında görünebilir.
**Okuma ve arama:**
- `Getir`, konumu `id -> ofset` haritasından bulur ve `ReadAt` (`pread`) ile okur; dosya imleci değişmez.
- `Ara`, `mmap` (`PROT_READ`, `MAP_SHARED`) ile eşlenen `vektor.dat` üzerinde `unsafe.Slice` kullanarak veriyi kopyalamadan iç çarpım hesaplar.
**Sayım ve kapanış:** `Sayi` kayıt sayısını döner. `Kapat`, `Munmap` ile eşlemeyi kaldırır ve dosyaları kapatır.

**2. Kurulum ve Çalıştırma**
Gereksinimler: Linux veya WSL2, Go.


**3. Ölçümler**
Ortam: WSL2 (Ubuntu), 7,6 GiB RAM, proje Linux dosya sisteminde.

### M1: 1.000.000 Vektörde ASK 10 Süresi (read ve mmap)
Ölçüm, düğümün Ara fonksiyonuyla değil, aynı dosya formatını kullanan ayrı bir programla (test/m1/main.go) yapıldı. Süreye dosyayı okuma veya eşleme ile tek bir ASK 10 taraması dahildir.

Sonuçlar
Önbellek | Yöntem | Denemeler (sn) | Ortalama(sn) | minpflt | majpflt
Sıcak  |read |4,70/ 2,00/ 1,18/ 1,17/ 1,01 |1,18 |377.618–377.667 | 0
Sıcak  |mmap |0,26/ 0,32/ 0,27/ 0,28/ 0,26 |0,27 |1.152–1.590  | 0
Soğuk  |read |4,18/ 1,33/ 1,06   | 1,33  |377.622–377.631 | 0
Soğuk  |mmap |1,36 / 0,65 / 0,88 |0,88   |1.153–1.159   | 0–1

*Yorum*
Sıcak önbellekte mmap, read'den yaklaşık 4 kat hızlıdır.
read yönteminde dosya boyutunda yeni bir tampon ayrılır ve veri oraya kopyalanır. Yaklaşık 377 bin minor page fault bu tampondaki 4 KiB'lık sayfa sayısıyla uyumludur.
mmap yönteminde kopyalama yoktur. Çekirdek bir page fault sırasında birden çok sayfayı eşleyebildiği için minor fault sayısı çok daha düşüktür.
mmap soğuk önbellekte yaklaşık 3 kat yavaşlamıştır. read için sıcak ve soğuk arasındaki fark, denemeler arasındaki dalgalanmaya göre küçüktür.
fincore ile yapılan bir kontrolde dosya, drop_caches sonrasında 0B, mmap ölçümünden sonra 1,4G olarak görünmüştür. Buna rağmen majpflt 0–1 kalmıştır. Çekirdeğin önden okuması (readahead) olası bir açıklamadır, ancak doğrulanmamıştır.


### M2: fsync Açık ve Kapalı Kaydet Hızı (1.000 kayıt)*
Gerçek DiskDepo.Kaydet ölçüldü (dugum/m2_test.go).
Durum        |   Deneme 1   |   Deneme 2   |   Deneme 3   | Medyan
fsync kapalı |4,1 ms (242.232/sn)|7,6 ms (131.862/sn)|7,9 ms (125.804/sn)|7,6 ms (131.862/sn)
fsync açık   |12,24 sn (82/sn)   |15,08 sn (66/sn)   |40,95 sn (24/sn)   |15,08 sn (66/sn)

*Yorum*
fsync kapalıyken write veriyi page cache'e yazıp döner. fsync açıkken her kayıtta iki dosyanın diske yazılması beklenir; medyana göre yaklaşık 2.000 kat yavaştır. 
fsync'siz sürüm kabul edilemez: istemciye OK döndükten sonra elektrik kesilirse veya işletim sistemi çökerse kayıtlar kaybolabilir. Teslim edilen kodda fsync varsayılan olarak açıktır.

### M3: strace (1.000 Kaydet, 100 Ara)*
İstekleri test/m3/main.go gönderdi.

Sistem çağrısı | Sayı  | Neden
fsync          |2.000  |Kayıt başına metin.dat ve vektor.dat
write          |4.294  |Dosya yazmaları (yaklaşık 2.000), kalanı ağırlıkla ağ yanıtları ve loglar
read           |4.582 (2.262 hata) |Ağdan okuma; hatalar büyük olasılıkla EAGAIN
lseek          |1.002  |Kaydet içindeki Seek ve açılış
mmap / munmap  |1.072 / 1.010 |Her kayıttan sonra vektor.dat yeniden eşlenir; mmap sayısına Go çalışma zamanı da dahildir
pread64        |49     |Ara metin okumaz; vektörlere eşlenen bellekten erişir
futex          |8.766  |Go çalışma zamanının iş parçacığı eşgüdümü
nanosleep      |18.376 |Go çalışma zamanının beklemeleri
epoll_pwait    |5.620  |Ağ olaylarını bekleme
tgkill, getpid, rt_sigreturn |yaklaşık 362 |Büyük olasılıkla goroutine kesme sinyalleri

futex sürenin %77'sini gösterir, ancak bu süre tüm iş parçacıklarının toplamıdır ve büyük kısmı bekleme olabilir.

**4. Test Sonuçları**

Test ortamı ve ayarlar: `gorev-b-shard` dalı (`1cbc263`), `KOPYA=2`, `YERLESIM=shard`, `DUGUM_SAYISI=5`, `DEPO=bellek`, `EMBEDDER=sahte-embedder` (Tarih: 27 Aralık 2026).

| Test | Senaryo / Kurulum | Ölçüm / Detay | Sonuç |
| --- | --- | --- | --- |
| **T1** | 10.000 `ADD` ve yük dengesi (5 düğüm, `KOPYA=2`) | 10.000 OK / 0 ERROR (21,58 sn). Düğüm dağılımı: `3906 / 4063 / 4063 / 4062 / 3906` (ortalama 4000, hedef aralık 3200–4800, aralık dışı: 0). | **GEÇTİ** |
| **T2** | `vektor-deposu-dugum-3` üzerine `kill -9` | Öncesi ve sonrası 20 `ASK` (200 satır) sonucu **aynı**. Düğüm ölüyken 10.000 `GET` (10.000 cevap, 0 hatalı). | **GEÇTİ** |
| **T3** | 5.000 `ADD` sırasında `vektor-deposu-dugum-3` `kill -9` ve yeniden başlatma | Yazma sırasında düğüm kapatılıp tekrar açıldı, sistem tutarlı şekilde çalıştı. | **GEÇTİ** |
| **T4** | Koordinatör `kill -9` ve yeniden başlatma | 5.000 `ADD` (9,88 sn) sonrası kapatıp açma: 5.000 kayıt katalogdan eksiksiz geri yüklendi (`1952 / 2031 / 2032 / 2032 / 1953`), 5.000/5.000 `GET` başarılı. Eski `id` denemesi `ERROR VAR` döndürdü, yeni kayıt başarıyla eklendi. | **GEÇTİ** |
| **T5** | Tek düğüm (`dugum-1`), sıcak önbellek | 1.000.000 vektör (~1,5 GB), süre: **0,386 sn**, page fault: minor 754 / major 0. | **GEÇTİ (< 2 sn)** |



**5. İş Bölümü**
| Üye | Rol | Sorumlu Olduğu Dosyalar |
| --- | --- | --- |
| Sıla Tekeoğlu | Görev A — Kalıcı Disk Deposu & mmap,Ölçüm| `dugum/disk.go`, `README.md` |
| --- | --- | --- |
| Nisa Nur Sinkaya | Görev B — Shard Koordinasyonu & Katalog | `koordinator/yerlesim.go`, `README.md` |
| --- | --- | --- |
| Meryem Kazan | Test & Çok Makineli Kurulum | `scripts/cokme-testi.sh`, `README.md` |

