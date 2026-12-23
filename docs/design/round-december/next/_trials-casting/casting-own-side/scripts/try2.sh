#!/bin/bash
# Asks our streams the way a TV's player would: HEAD, OPTIONS, ranges, a
# foreign origin, DLNA request headers, no cookie.
B=http://127.0.0.1:18391
W=/tmp/claude-0/s/468649698126/scratchpad/casting-own-side
J=$W/cookies.txt
H=(-H 'X-Requested-With: localmedia' -H 'Content-Type: application/json')
IPHONE='{"hls":true,"containers":{"mp4":true,"mov":true},"video":{"h264":true,"hevc":true},"audio":{"aac":true,"mp3":true},"pageFullscreen":false}'
curl -s -b $J "${H[@]}" -X POST "$B/api/capabilities" -d "$IPHONE"; echo
id() { curl -s -b $J "$B/api/movies" | python3 -c "import json,sys;print([i['id'] for i in json.load(sys.stdin)['items'] if i['title'].startswith('$1')][0])"; }
D=$(id Direct); R=$(id Repack); O=$(id Old)
curl -s -b $J "${H[@]}" -X POST "$B/api/items/$D/play" -d '{}' > $W/play-direct.json
curl -s -b $J "${H[@]}" -X POST "$B/api/items/$R/play" -d '{}' > $W/play-repack.json
curl -s -b $J "${H[@]}" -X POST "$B/api/items/$O/play" -d '{}' > $W/play-old.json
for f in direct repack old; do python3 - $W/play-$f.json <<'PY'
import json,sys
j=json.load(open(sys.argv[1]))
print({k:j.get(k) for k in ('url','mimeType','hls','positionMs','durationMs','clockAheadMs')}, j['plan']['method'], [s['url'] for s in j['subtitles']])
PY
done
U=$(python3 -c "import json;print(json.load(open('$W/play-direct.json'))['url'])")
L=$(python3 -c "import json;print(json.load(open('$W/play-repack.json'))['url'])")
S=$(python3 -c "import json;print(json.load(open('$W/play-direct.json'))['subtitles'][0]['url'])")
sleep 3
echo "=== HEAD direct file"; curl -s -I "$B$U"
echo "=== GET range direct file, foreign origin, DLNA question"; curl -s -D - -o /dev/null -H 'Range: bytes=0-99' -H 'Origin: https://www.gstatic.com' -H 'getcontentFeatures.dlna.org: 1' -H 'transferMode.dlna.org: Streaming' "$B$U"
echo "=== OPTIONS direct file (what a browser asks before a range from elsewhere)"; curl -s -i -X OPTIONS -H 'Origin: https://www.gstatic.com' -H 'Access-Control-Request-Method: GET' -H 'Access-Control-Request-Headers: range' "$B$U"
echo; echo "=== HEAD list"; curl -s -I "$B$L"
echo "=== GET list"; curl -s -i -H 'Origin: https://www.gstatic.com' "$B$L" | head -30
echo "=== HEAD init"; curl -s -I "$B${L%index.m3u8}init.mp4"
echo "=== GET chunk 0 headers"; curl -s -D - -o $W/seg0.m4s -H 'Origin: https://www.gstatic.com' "$B${L%index.m3u8}seg-0.m4s"
echo "=== GET part of chunk 0 (range)"; curl -s -D - -o /dev/null -H 'Range: bytes=0-99' "$B${L%index.m3u8}seg-0.m4s"
echo "=== subtitles without the cookie"; curl -s -i "$B$S"
echo; echo "=== subtitles with the cookie"; curl -s -i -b $J "$B$S"
echo; echo "=== NOTIFY from a TV"; curl -s -i -X NOTIFY "$B/tv/events"
echo; echo "=== SUBSCRIBE-like GET with a Host by name"; curl -s -i -H 'Host: tv.example' "$B/health"
