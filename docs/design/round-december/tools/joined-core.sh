cd /tmp/claude-0/s/468649698126/scratchpad/stack; export TMPDIR=/tmp/claude-0/s/468649698126/scratchpad/landing-tmp LM_REQUIRE_FFMPEG=1 LOCALMEDIA_FFMPEG=/tmp/claude-0/s/468649698126/scratchpad/pinned-ffmpeg/ffmpeg LOCALMEDIA_FFPROBE=/tmp/claude-0/s/468649698126/scratchpad/pinned-ffmpeg/ffprobe
echo "on $(git rev-parse --short HEAD)"
nice -n 5 go test -p 2 -timeout 40m ./internal/library ./internal/server ./internal/db ./internal/metadata ./internal/naming ./internal/update ./internal/hwprobe ./cmd/localmedia > /tmp/claude-0/s/468649698126/scratchpad/landing-logs/joined/core.txt 2>&1; echo "ended $?"
grep -E "^\s*--- FAIL|^panic|^ok|^FAIL" /tmp/claude-0/s/468649698126/scratchpad/landing-logs/joined/core.txt
