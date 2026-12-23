#!/usr/bin/env bash
# Prints every picture in look/*/ as a small JPEG in text form, between
# "PICTURE name" and "END". packaging/pictures-from-log.sh takes them out of
# a saved log again. Used by the "safari" job in .github/workflows/checks.yml.
#
#   bash packaging/pictures-into-log.sh path/to/ffmpeg
#
# The Mac's own bash is version 3.2, from 2007: keep to what it can read (it
# fails on a "case" inside "$( )", for one).
set -u
ffmpeg=$1
small=$(mktemp -d)/small.jpg
count=0
for f in look/*/*.png; do
  part=0.6
  case "$f" in (*phone*) part=0.5 ;; esac
  "$ffmpeg" -hide_banner -loglevel error -y -i "$f" -vf "scale=trunc(iw*$part/2)*2:-2" -q:v 6 "$small" < /dev/null || continue
  echo "PICTURE $f"
  # One long line where it cannot be told how to break them (GitHub cuts
  # lines at some length, so they are broken here by another program).
  base64 < "$small" | tr -d '\n' | fold -w 2000
  echo
  echo "END"
  count=$((count + 1))
done
echo "$count pictures printed"
[ "$count" -gt 0 ]
