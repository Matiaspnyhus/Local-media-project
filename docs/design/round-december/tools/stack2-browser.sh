#!/bin/bash
# stack2-browser.sh [pinned|path] PORT   the browser test on the second copy (its page is built already)
S=/tmp/claude-0/s/468649698126/scratchpad; cd $S/stack2 && export TMPDIR=$S/landing-tmp; mkdir -p $S/landing-logs/joined2
[ "$1" = pinned ] && export LOCALMEDIA_FFMPEG=$S/pinned-ffmpeg/ffmpeg LOCALMEDIA_FFPROBE=$S/pinned-ffmpeg/ffprobe
CGO_ENABLED=0 nice -n -14 go build -trimpath -ldflags "-s -w -X main.version=dev" -o localmedia ./cmd/localmedia && E2E_PORT=$2 nice -n -14 node e2e/run.mjs > $S/landing-logs/joined2/browser-$1.txt 2>&1; echo "$(date -u +%H:%M:%S) browser test ($1) ended $?"; tail -14 $S/landing-logs/joined2/browser-$1.txt | cut -c1-300
