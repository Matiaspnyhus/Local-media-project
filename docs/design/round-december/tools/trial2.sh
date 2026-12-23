#!/bin/bash
# trial2.sh TREE NAME pinned|path BIN PACKAGE...   runs compiled tests of a copy side by side, with right of way
S=/tmp/claude-0/s/468649698126/scratchpad; tree=$1; name=$2; conv=$3; bin=$4; shift 4
if [ "$conv" = pinned ]; then export LOCALMEDIA_FFMPEG=$S/pinned-ffmpeg/ffmpeg LOCALMEDIA_FFPROBE=$S/pinned-ffmpeg/ffprobe; fi
export LM_REQUIRE_FFMPEG=1 TMPDIR=$S/landing-tmp
for p in "$@"; do d=$tree/internal/$p; [ "$p" = localmedia ] && d=$tree/cmd/localmedia
 ( cd $d && b=$(date +%s); nice -n ${PRIO:--12} $bin/$p.test -test.timeout 40m > $S/landing-logs/$name-$p.txt 2>&1; e=$?; echo "$(date -u +%H:%M:%S) $name $p: ended $e after $(( $(date +%s)-b )) s; failed: $(grep -E '^\s*--- FAIL' $S/landing-logs/$name-$p.txt | sed -E 's/.*FAIL: ([^ ]+).*/\1/' | head -12 | tr '\n' ' ')" ) & done; wait
