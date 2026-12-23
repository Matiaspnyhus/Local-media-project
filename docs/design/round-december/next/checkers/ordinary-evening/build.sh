#!/bin/bash
O=/tmp/claude-0/s/468649698126/scratchpad/ordinary-evening
export CGO_ENABLED=0
cd $O/new && go test -c -o $O/bin/hls-new.test ./internal/hls && echo "new hls test built $(date -u +%T)"
cd $O/new && go build -trimpath -o $O/bin/lm-new ./cmd/localmedia && echo "new built $(date -u +%T)"
cd $O/old && go build -trimpath -o $O/bin/lm-old ./cmd/localmedia && echo "old built $(date -u +%T)"
