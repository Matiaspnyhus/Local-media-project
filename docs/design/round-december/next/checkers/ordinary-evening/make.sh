#!/bin/bash
# generated films only
O=/tmp/claude-0/s/468649698126/scratchpad/ordinary-evening
F=/tmp/claude-0/s/468649698126/scratchpad/pinned-ffmpeg/ffmpeg
T=$O/tmp; M=$O/media
q="-hide_banner -loglevel error -y -threads 2"
# one minute of an h264 picture, 640x360, a key frame about every 2 s, with a running clock-like pattern
$F $q -f lavfi -i testsrc=size=640x360:rate=24:duration=60 -c:v libx264 -preset ultrafast -crf 30 -g 48 -pix_fmt yuv420p $T/v60.mkv && echo "v60 $(date -u +%T)"
# one minute of a DivX-like picture
$F $q -f lavfi -i testsrc=size=640x480:rate=25:duration=60 -c:v mpeg4 -q:v 8 -g 100 $T/x60.mkv && echo "x60 $(date -u +%T)"
# sounds: a beep that changes with the minute, 15 min
echo "sounds $(date -u +%T)"
L="-stream_loop 14 -i"
$F $q $L $T/v60.mkv -i $T/aac900.mka -map 0:v -map 1:a -c copy -t 900 "$M/Aunt Repack (2001).mkv"
$F $q $L $T/v60.mkv -i $T/ac3a900.mka -i $T/ac3b900.mka -map 0:v -map 1:a -map 2:a -c copy -metadata:s:a:0 language=eng -metadata:s:a:1 language=ger -disposition:a:0 default -disposition:a:1 0 -t 900 "$M/Bell Sound (2002).mkv"
$F $q $L $T/x60.mkv -i $T/mp3900.mka -map 0:v -map 1:a -c copy -t 900 "$M/Cold Picture (2003).mkv"
$F $q $L $T/v60.mkv -i $T/ac3end420.mka -map 0:v -map 1:a -c copy -t 900 "$M/Dusk Ends Sound (2004).mkv"
$F $q $L $T/x60.mkv -i $T/mp3end420.mka -map 0:v -map 1:a -c copy -t 900 "$M/Echo Ends Picture (2005).mkv"
$F $q $L $T/v60.mkv -i $T/ac3gap.mka -map 0:v -map 1:a -c copy -t 900 "$M/Fog Gap Sound (2006).mkv"
$F $q $L $T/x60.mkv -i $T/mp3gap.mka -map 0:v -map 1:a -c copy -t 900 "$M/Gale Gap Picture (2007).mkv"
$F $q $L $T/v60.mkv -i $T/aacgap.mka -map 0:v -map 1:a -c copy -t 900 "$M/Hill Gap Repack (2008).mkv"
$F $q $L $T/v60.mkv -i $T/aacend420.mka -map 0:v -map 1:a -c copy -t 900 "$M/Iris Ends Repack (2009).mkv"
echo "films done $(date -u +%T)"
ls -la $M; du -sh $M $T
