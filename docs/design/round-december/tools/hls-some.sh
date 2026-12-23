cd /tmp/claude-0/s/468649698126/scratchpad/stack; export TMPDIR=/tmp/claude-0/s/468649698126/scratchpad/landing-tmp LM_REQUIRE_FFMPEG=1 LOCALMEDIA_FFMPEG=/tmp/claude-0/s/468649698126/scratchpad/pinned-ffmpeg/ffmpeg LOCALMEDIA_FFPROBE=/tmp/claude-0/s/468649698126/scratchpad/pinned-ffmpeg/ffprobe
go test -timeout 20m -run "$1" ./internal/hls 2>&1 | tail -30
