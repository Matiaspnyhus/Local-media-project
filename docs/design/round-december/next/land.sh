#!/bin/bash
# land.sh NAME BASE BRANCH [more BASE BRANCH pairs]
#
# Tries a finished piece on top of the working branch, in a folder of its
# own, before it goes into the real one: applies its commits one by one,
# then runs everything that has to be right. Prints one line for each step
# and keeps the whole output of each. Nothing is pushed.
S=/tmp/claude-0/s/468649698126/scratchpad; R=/home/user/Local-media-project; W=$S/landing; NAME=$1; shift
L=$S/landing-logs/$NAME; mkdir -p "$L"; P=$S/pinned-ffmpeg
export GOFLAGS=-p=2
say() { printf '%-34s %s\n' "$1" "$2" | tee -a "$L/result.txt"; }
: > "$L/result.txt"
[ -e "$W/.git" ] || git -C $R worktree add -q --detach "$W" claude/nice-ramanujan-2oa59h || exit 1
[ -z "$(git -C $W status --porcelain --untracked-files=no)" ] || { say "folder" "NOT CLEAN"; exit 1; }
git -C $W checkout -q --detach claude/nice-ramanujan-2oa59h || exit 1
say "on top of" "$(git -C $W log --oneline -1)"
while [ -n "$1" ]; do
  if git -C $W cherry-pick -x "$1..$2" > "$L/apply-${2//\//-}.txt" 2>&1; then say "applied $2" "$(git -C $R rev-list --count $1..$2) commits"
  else say "applied $2" "STOPPED: $(git -C $W status --porcelain | grep '^[UAD][UAD]' | tr '\n' ' ')"; exit 1; fi
  shift 2
done
[ -e $W/web/node_modules ] || cp -al $R/web/node_modules $W/web/node_modules
cd $W || exit 1
F=$(gofmt -l cmd internal web/*.go 2>&1); say "gofmt" "${F:-ok}"
for os in linux windows darwin; do GOOS=$os go vet ./... > "$L/vet-$os.txt" 2>&1 && say "vet $os" ok || say "vet $os" "BAD (vet-$os.txt)"; done
(cd web && npm run build) > "$L/web.txt" 2>&1 && say "page builds" ok || say "page builds" "BAD (web.txt)"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=landing-$NAME" -o localmedia ./cmd/localmedia > "$L/build.txt" 2>&1 && say "program builds" ok || { say "program builds" "BAD (build.txt)"; exit 1; }
[ -n "$QUICK" ] && { say "quick" "stopped before the tests"; exit 0; }
tests() { # NAME ENV...
  local n=$1; shift
  env LM_REQUIRE_FFMPEG=1 "$@" go test -timeout 40m ./... > "$L/test-$n.txt" 2>&1
  local bad; bad=$(grep -E '^(--- FAIL|FAIL|panic)' "$L/test-$n.txt" | grep -v '^FAIL$' | head -20)
  if [ -z "$bad" ]; then say "all tests, $n" ok; return; fi
  # A test may have failed on time only because the machine is busy: each
  # one that failed is run again alone, and both results are reported.
  local names pk again=""
  for pk in $(grep -E '^FAIL\s+github' "$L/test-$n.txt" | awk '{print $2}' | sort -u); do
    names=$(awk -v p="$pk" '/^--- FAIL/{l=l" "$3} /^(ok|FAIL|\?)[ \t]+github/{if($2==p)print l; l=""}' "$L/test-$n.txt" | tr ' ' '\n' | grep . | sort -u | paste -sd'|')
    env LM_REQUIRE_FFMPEG=1 "$@" go test -timeout 20m -count=1 "$pk" -run "^(${names:-.*})\$" >> "$L/again-$n.txt" 2>&1 && again="$again [$names: passes alone]" || again="$again [$names: FAILS AGAIN]"
  done
  say "all tests, $n" "FAILED:$again"
}
tests 6.1.1
tests shipped LOCALMEDIA_FFMPEG=$P/ffmpeg LOCALMEDIA_FFPROBE=$P/ffprobe
E2E_PORT=18911 node e2e/run.mjs > "$L/e2e.txt" 2>&1 && say "browser test" "ok ($(grep -c '^ok\|✓\|^  ok' $L/e2e.txt) lines)" || say "browser test" "BAD (e2e.txt): $(tail -2 $L/e2e.txt | tr '\n' ' ' | cut -c1-300)"
for v in v0.3.1 v0.3.0; do python3 $S/from-released/try.py $W/localmedia $v 18921 > "$L/try-$v.txt" 2>&1 && say "started on data of $v" ok || say "started on data of $v" "BAD: $(grep BAD $L/try-$v.txt | tr '\n' ' ' | cut -c1-300)"; done
say "done" "$(date -u +%H:%M), head $(git -C $W log --oneline -1)"
