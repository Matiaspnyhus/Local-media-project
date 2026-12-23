#!/usr/bin/env bash
# How fast does this machine convert pictures?
#
# M4 converts a film's picture while it is watched, which only works if the
# PC converts faster than the film plays. This script makes four test films
# (ordinary full HD, an old film in the size of a DVD, television in
# half-pictures, and 4K HDR) and times the size and quality settings the app
# may choose, printing each as "film seconds per second": 1.00x is exactly
# real time, and the app wants 1.5x (1.2x for 4K HDR) to be safe.
#
# It is a measuring tool for the people building the app, not part of it.
# At GitHub it runs only when a commit message contains [speed-probe].
#
#   bash packaging/speed-probe.sh [ffmpeg] [work folder] [seconds of film]
set -euo pipefail

FFMPEG=${1:-ffmpeg}
WORK=${2:-$(mktemp -d)}
SECS=${3:-20}
mkdir -p "$WORK"

echo "processors: $(nproc 2>/dev/null || sysctl -n hw.ncpu)"
"$FFMPEG" -version | head -1
echo "--- what this converter has"
"$FFMPEG" -hide_banner -filters 2>/dev/null | grep -E ' (tonemapx|zscale|tonemap|bwdif|subtitles|overlay|libplacebo) ' || true
"$FFMPEG" -hide_banner -encoders 2>/dev/null | grep -E ' (libx264|libx265|h264_nvenc|h264_qsv|h264_amf|h264_vaapi|h264_mf) ' || true

echo "--- making the test films ($SECS seconds each)"
# Moving noise is added so that the films cost about as much to decode as
# real ones of the same size; a clean test pattern is far too easy.
#
# What a film says about its colours is written on its frames before they
# reach the encoder (setparams), and gets from there into the picture and onto
# the file. Told the same things as options of the encoder, ffmpeg 8 leaves
# them off the file.
make() { "$FFMPEG" -hide_banner -loglevel error -nostdin -y -f lavfi -i "$@"; }
noise=noise=alls=12:allf=t
bt709=setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv
make "testsrc2=size=1920x1080:rate=24000/1001:duration=$SECS,$noise,$bt709" \
  -c:v libx264 -preset veryfast -b:v 8M -maxrate 12M -bufsize 16M -pix_fmt yuv420p "$WORK/sdr1080.mkv"
make "testsrc2=size=720x576:rate=25:duration=$SECS,$noise" \
  -c:v mpeg4 -b:v 1800k -bf 1 -pix_fmt yuv420p "$WORK/old576.mkv"
make "testsrc2=size=1920x1080:rate=50:duration=$SECS,$noise,interlace=scan=tff:lowpass=0,$bt709" \
  -c:v libx264 -preset veryfast -flags +ildct+ilme -x264-params tff=1 -b:v 10M -maxrate 14M -bufsize 14M -pix_fmt yuv420p "$WORK/tv1080.mkv"
make "testsrc2=size=3840x2160:rate=24000/1001:duration=$SECS,$noise,format=yuv420p10le,setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv" \
  -c:v libx265 -preset ultrafast -b:v 25M -x265-params "hdr-opt=1:repeat-headers=1:log-level=error" "$WORK/hdr2160.mkv"
ls -l "$WORK"/*.mkv | awk '{printf "%s  %.1f MB\n", $NF, $5/1048576}'

# What is done to the picture of each, step by step, as the app does it. SIZE
# stands for the size it is brought to. These lines are the app's own (see
# internal/hls/colour.go), and a test there fails when the two come apart.
STEPS_HD="setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv,scale=1920:1080:flags=bicubic:interl=-1,bwdif=mode=send_frame:parity=auto:deint=interlaced,fps=24000/1001:start_time=0.000,scale=SIZE:flags=bicubic,sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL,setsar=1,format=yuv420p,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"
STEPS_OLD="setparams=color_primaries=smpte170m:color_trc=iec61966-2-1:colorspace=smpte170m:range=tv,scale=720:576:flags=bicubic:interl=-1,bwdif=mode=send_frame:parity=auto:deint=interlaced,fps=25/1:start_time=0.000,scale=SIZE:flags=bicubic,format=yuv420p,colorspace=primaries=bt709:trc=srgb:space=bt709:range=tv:format=yuv420p,sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL,setsar=1,format=yuv420p,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"
STEPS_TV="setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv,scale=1920:1080:flags=bicubic:interl=-1,bwdif=mode=send_frame:parity=auto:deint=interlaced,fps=25/1:start_time=0.000,scale=SIZE:flags=bicubic,sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL,setsar=1,format=yuv420p,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"
STEPS_TONEMAPX="setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv,scale=3840:2160:flags=bicubic:interl=-1,fps=24000/1001:start_time=0.000,scale=SIZE:flags=bicubic,format=yuv420p10le,tonemapx=tonemap=mobius:desat=0:peak=1000:t=bt709:m=bt709:p=bt709:r=tv:apply_dovi=0:format=yuv420p,sidedata=mode=delete,setsar=1,format=yuv420p,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"
STEPS_ZSCALE="setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv,scale=3840:2160:flags=bicubic:interl=-1,fps=24000/1001:start_time=0.000,scale=SIZE:flags=bicubic,format=yuv420p10le,zscale=t=linear:npl=203,format=gbrpf32le,tonemap=tonemap=mobius:desat=0:peak=49.26,zscale=p=bt709:t=bt709:m=bt709:r=tv,sidedata=mode=delete,setsar=1,format=yuv420p,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"

# measure NAME INPUT ARGS...: the best of two runs, in film seconds per second.
measure() {
  local name=$1 input=$2
  shift 2
  local best=0 try t0 t1
  for try in 1 2; do
    t0=$(date +%s.%N)
    if ! "$FFMPEG" -hide_banner -loglevel error -nostdin -i "$input" "$@" -an -f null - 2>"$WORK/err.txt"; then
      printf '%-52s failed: %s\n' "$name" "$(head -c 300 "$WORK/err.txt" | tr '\n' ' ')"
      return 0
    fi
    t1=$(date +%s.%N)
    best=$(awk -v s="$SECS" -v a="$t0" -v b="$t1" -v x="$best" 'BEGIN{y=s/(b-a); printf "%.2f", (y>x)?y:x}')
  done
  printf '%-52s %6sx\n' "$name" "$best"
}

# convert NAME INPUT STEPS SIZE PRESET CEILING: measures one "rung", which is a
# size, an effort of the encoder and the most the picture may take.
convert() {
  measure "$1" "$2" -filter_complex "[0:v:0]${3/SIZE/$4}[v]" -map "[v]" \
    -c:v libx264 -preset "$5" -crf 22 -maxrate "$6" -bufsize "$(( ${6%M} * 2 ))M" -profile:v high -bf 0 -sc_threshold 0 -g 146
}

echo "--- ordinary full HD film (H.264, 8 Mbit/s)"
measure "decoding only" "$WORK/sdr1080.mkv"
convert "1080p veryfast  (rung 1)" "$WORK/sdr1080.mkv" "$STEPS_HD" 1920:1080 veryfast 10M
convert "1080p superfast (rung 2)" "$WORK/sdr1080.mkv" "$STEPS_HD" 1920:1080 superfast 12M
convert "720p veryfast   (rung 3)" "$WORK/sdr1080.mkv" "$STEPS_HD" 1280:720 veryfast 5M
convert "720p superfast  (rung 4)" "$WORK/sdr1080.mkv" "$STEPS_HD" 1280:720 superfast 5M
convert "480p ultrafast  (rung 5)" "$WORK/sdr1080.mkv" "$STEPS_HD" 854:480 ultrafast 3M

echo "--- old film in the size of a DVD (MPEG-4), colours brought to those of HD"
measure "decoding only" "$WORK/old576.mkv"
convert "576p veryfast" "$WORK/old576.mkv" "$STEPS_OLD" 720:576 veryfast 10M

echo "--- television, full HD in half-pictures (H.264, 10 Mbit/s), made whole"
measure "decoding only" "$WORK/tv1080.mkv"
convert "1080p veryfast" "$WORK/tv1080.mkv" "$STEPS_TV" 1920:1080 veryfast 10M

echo "--- 4K HDR film (HEVC 10-bit, 25 Mbit/s), colours brought down to normal"
measure "decoding only" "$WORK/hdr2160.mkv"
for size in 1920:1080 1280:720 854:480; do
  for preset in veryfast superfast ultrafast; do
    convert "tonemapx   ${size/:/x} $preset" "$WORK/hdr2160.mkv" "$STEPS_TONEMAPX" "$size" "$preset" 10M
  done
done
for size in 1920:1080 1280:720; do
  convert "zscale+tonemap ${size/:/x} superfast" "$WORK/hdr2160.mkv" "$STEPS_ZSCALE" "$size" superfast 10M
done
echo "--- done"
