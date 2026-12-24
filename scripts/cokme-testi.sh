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
set -euo pipefail

KOORD_HOST="${KOORD_HOST:-127.0.0.1}"
KOORD_PORT="${KOORD_PORT:-7000}"
HEDEF_DUGUM="${HEDEF_DUGUM:-vektor-deposu-dugum-3}"
KAYIT_SAYISI="${KAYIT_SAYISI:-100}"

gonder() {
  local komut="$1"
  printf '%s\n' "$komut" | nc -w 5 "$KOORD_HOST" "$KOORD_PORT" | tr -d '\r'
}
t2_calistir() {
  local ok=1
  echo "[T2] $HEDEF_DUGUM SIGKILL ile durduruluyor..."
  docker kill -s KILL "$HEDEF_DUGUM" >/dev/null 2>&1 || ok=0

  local i yanit
  for i in $(seq 1 10000); do
    yanit="$(gonder "GET $i" || true)"
    if [[ -z "$yanit" || "$yanit" == ERR* ]]; then
      ok=0
      break
    fi
  done

  if [[ "$ok" -eq 1 ]]; then
    for i in $(seq 1 20); do
      yanit="$(gonder "ASK 3 ornek soru $i" || true)"
      if [[ -z "$yanit" || "$yanit" == ERR* ]]; then
        ok=0
        break
      fi
    done
  fi

  if [[ "$ok" -eq 1 ]]; then
    echo "T2 (1 düğüm kill -9, 10.000 GET + 20 ASK):  GECTI"
  else
    echo "T2 (1 düğüm kill -9, 10.000 GET + 20 ASK):  KALDI"
    return 1
  fi
}

t3_calistir() {
  local tmp_dir ok_dosya eksik_dosya
  tmp_dir="$(mktemp -d)"
  ok_dosya="$tmp_dir/ok_ids.txt"
  eksik_dosya="$tmp_dir/eksik_ids.txt"
  : > "$ok_dosya"
  : > "$eksik_dosya"

  docker start "$HEDEF_DUGUM" >/dev/null 2>&1 || true
  sleep 2

  local yarim=$((KAYIT_SAYISI / 2))
  local i id yanit

  for i in $(seq 1 "$KAYIT_SAYISI"); do
    id=$((4400 + i))
    yanit="$(gonder "ADD $id test-kayit-$id" || true)"
    if [[ "$yanit" == OK* ]]; then
      printf '%s\n' "$id" >> "$ok_dosya"
    fi

    if [[ "$i" -eq "$yarim" ]]; then
      echo "[T3] Yük ortasında $HEDEF_DUGUM öldürülüyor..."
      docker kill -s KILL "$HEDEF_DUGUM" >/dev/null 2>&1 || true
      sleep 2
      echo "[T3] $HEDEF_DUGUM yeniden başlatılıyor..."
      docker start "$HEDEF_DUGUM" >/dev/null 2>&1 || true
      sleep 3
    fi
  done

  while IFS= read -r id; do
    yanit="$(gonder "GET $id" || true)"
    if [[ -z "$yanit" || "$yanit" == ERR* || "$yanit" == NOT_FOUND* ]]; then
      printf '%s\n' "$id" >> "$eksik_dosya"
    fi
  done < "$ok_dosya"

  if [[ -s "$eksik_dosya" ]]; then
    local eksik_sayisi eksik_liste
    eksik_sayisi="$(wc -l < "$eksik_dosya" | tr -d ' ')"
    eksik_liste="$(tr '\n' ' ' < "$eksik_dosya" | sed 's/ $//')"
    echo "T3 (yük altında kill -9 ve yeniden başlatma): KALDI  (OK almış ${eksik_sayisi} id okunamadı: ${eksik_liste})"
    rm -rf "$tmp_dir"
    return 1
  fi

  echo "T3 (yük altında kill -9 ve yeniden başlatma): GECTI"
  rm -rf "$tmp_dir"
}

main() {
  local durum=0
  t2_calistir || durum=1
  t3_calistir || durum=1
  return "$durum"
}

main "$@"