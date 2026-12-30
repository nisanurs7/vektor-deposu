#!/usr/bin/env bash
# ★ BU SCRIPT SİZİN YAZACAĞINIZ KISIMDIR.
#
# Ödev dokümanındaki T2 ve T3 senaryolarını otomatik çalıştırmalı ve her biri
# için sonucu GECTI ya da KALDI olarak basmalıdır. Örnek çıktı:
#
#   T2 (1 düğüm kill -9, 10.000 GET + 20 ASK):  GECTI
#   T3 (yük altında kill -9 ve yeniden başlatma): KALDI  (OK almış 3 id okunamadı: 4411 4412 4415)
#
# İpuçları:
#   - Kümeyi sahte-embedder ile başlatınız (EMBEDDER=sahte-embedder).
#   - Düğüm öldürmek:   docker kill -s KILL vektor-deposu-dugum-3
#     başlatmak:        docker start vektor-deposu-dugum-3
#   - Komut göndermek:  scripts/yukle.sh, scripts/sor.sh ya da doğrudan nc
#   - OK almış id'lerin listesini bir dosyada tutunuz; sonra hepsini GET ile doğrulayınız.
# T2 ve T3 çökme testleri. Önce küme çalışıyor olmalı:
#   .env: DEPO=disk, EMBEDDER=sahte-embedder   kume.conf: YERLESIM=shard
set -uo pipefail

KOORD_HOST="${KOORD_HOST:-127.0.0.1}"
KOORD_PORT="${KOORD_PORT:-7000}"
HEDEF_DUGUM="${HEDEF_DUGUM:-vektor-deposu-dugum-3}"
KAYIT_SAYISI="${KAYIT_SAYISI:-10000}"   # T2
T3_KAYIT="${T3_KAYIT:-5000}"            # T3

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# Tek bağlantıdan çok komut: stdin'deki satırları gönderir, sona QUIT ekler.
ham()   { { cat; echo QUIT; } | nc -N -w 60 "$KOORD_HOST" "$KOORD_PORT"; }
toplu() { ham | tr -d '\r' | grep -v '^BYE$'; }

ids_uret() {  # $1 = sayı, $2 = çıktı dosyası, $3 = etiket (her koşuda farklı id)
  seq 1 "$1" | awk -v t="$(date +%s)" -v e="$3" '{printf "%s%s%05d\n", t, e, $1}' > "$2"
}

ask20() {  # $1 = id dosyası
  awk -v s=$(( $(wc -l < "$1") / 20 )) 'NR%s==0' "$1" | head -20 \
    | sed 's/.*/ASK 10 Kayit &/' | toplu | grep -v '^RESULTS'
}

t2_calistir() {
  local ok=1 n="$KAYIT_SAYISI" ids="$TMP/t2_ids"
  ids_uret "$n" "$ids" 2
  docker start "$HEDEF_DUGUM" >/dev/null 2>&1 || true
  echo "[T2] $n kayıt ekleniyor..."
  sed 's/.*/ADD & Kayit &/' "$ids" | toplu > "$TMP/t2_add"
  local oks; oks="$(grep -c '^OK$' "$TMP/t2_add")"
  [[ "$oks" -eq "$n" ]] || { echo "[T2] ADD: $oks/$n OK"; ok=0; }

  ask20 "$ids" > "$TMP/t2_once"
  [[ "$(wc -l < "$TMP/t2_once")" -eq 200 ]] || { echo "[T2] ASK öncesi 200 satır değil"; ok=0; }

  echo "[T2] $HEDEF_DUGUM SIGKILL ile durduruluyor..."
  docker kill -s KILL "$HEDEF_DUGUM" >/dev/null 2>&1 || { echo "[T2] düğüm öldürülemedi"; ok=0; }
  sleep 10

  ask20 "$ids" > "$TMP/t2_sonra"
  diff -q "$TMP/t2_once" "$TMP/t2_sonra" >/dev/null || { echo "[T2] ASK sonuçları değişti"; ok=0; }

  sed 's/^/GET /' "$ids" | toplu > "$TMP/t2_get"
  sed 's/^/TEXT Kayit /' "$ids" | diff -q - "$TMP/t2_get" >/dev/null \
    || { echo "[T2] GET cevapları beklenenden farklı"; ok=0; }

  if [[ "$ok" -eq 1 ]]; then
    echo "T2 (1 düğüm kill -9, $n GET + 20 ASK):  GECTI"
  else
    echo "T2 (1 düğüm kill -9, $n GET + 20 ASK):  KALDI"; return 1
  fi
}

t3_calistir() {
  local n="$T3_KAYIT" ids="$TMP/t3_ids" cev="$TMP/t3_cevap" say=0 bekle=0 yuk
  ids_uret "$n" "$ids" 3
  docker start "$HEDEF_DUGUM" >/dev/null 2>&1 || true
  sleep 3
  : > "$cev"
  echo "[T3] $n ADD arka planda gönderiliyor..."
  ( sed 's/.*/ADD & Kayit &/' "$ids" | ham > "$cev" ) &
  yuk=$!

  while [[ "$say" -lt $((n / 5)) && "$bekle" -lt 300 ]]; do
    sleep 0.2; bekle=$((bekle + 1)); say="$(wc -l < "$cev" | tr -d ' ')"
  done
  if [[ "$say" -ge "$n" || "$say" -eq 0 ]]; then
    echo "T3 (yük altında kill -9 ve yeniden başlatma): KALDI  (test geçersiz: $say/$n ADD cevaplanmıştı, T3_KAYIT'ı artırın ya da kümeyi kontrol edin)"
    wait "$yuk"; return 1
  fi
  echo "[T3] $say/$n ADD cevaplanmıştı; $HEDEF_DUGUM SIGKILL ile durduruluyor..."
  docker kill -s KILL "$HEDEF_DUGUM" >/dev/null 2>&1 || true
  sleep 3
  echo "[T3] $HEDEF_DUGUM yeniden başlatılıyor..."
  docker start "$HEDEF_DUGUM" >/dev/null 2>&1 || true
  wait "$yuk"
  sleep 15
  printf 'STATS\n' | toplu

  tr -d '\r' < "$cev" | grep -v '^BYE$' > "$TMP/t3_temiz"
  paste -d' ' "$ids" "$TMP/t3_temiz" | awk '$2=="OK" {print $1}' > "$TMP/t3_ok"
  local okn; okn="$(wc -l < "$TMP/t3_ok" | tr -d ' ')"
  if [[ "$okn" -eq 0 ]]; then
    echo "T3 (yük altında kill -9 ve yeniden başlatma): KALDI  (hiçbir ADD OK almadı)"; return 1
  fi
  sed 's/^/GET /' "$TMP/t3_ok" | toplu > "$TMP/t3_get"
  paste -d'|' "$TMP/t3_ok" "$TMP/t3_get" \
    | awk -F'|' '$2 != ("TEXT Kayit " $1) {print $1}' > "$TMP/t3_eksik"

  if [[ -s "$TMP/t3_eksik" ]]; then
    local es; es="$(wc -l < "$TMP/t3_eksik" | tr -d ' ')"
    echo "T3 (yük altında kill -9 ve yeniden başlatma): KALDI  (OK almış $es id okunamadı: $(head -10 "$TMP/t3_eksik" | tr '\n' ' '))"
    return 1
  fi
  echo "T3 (yük altında kill -9 ve yeniden başlatma): GECTI  ($okn OK almış id'nin hepsi okundu)"
}

main() {
  local durum=0
  printf 'STATS\n' | toplu | grep -q '^TOPLAM' || { echo "HATA: koordinatöre ulaşılamıyor ($KOORD_HOST:$KOORD_PORT)"; return 1; }
  grep -q '^DEPO=disk' .env 2>/dev/null || echo "UYARI: .env içinde DEPO=disk değil; T3 DiskDepo kurtarmasını sınamaz"
  t2_calistir || durum=1
  t3_calistir || durum=1
  return "$durum"
}

main "$@"