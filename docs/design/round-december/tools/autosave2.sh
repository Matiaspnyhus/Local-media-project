#!/bin/bash
# Keeps the helpers' work safe on the working branch without applying it:
# their commits, and a picture of what they have not committed yet, become
# extra parents of one commit whose files are exactly those of the branch.
# "[skip ci]" keeps GitHub from testing it. Usage: autosave.sh once | loop
set -u
R=/home/user/Local-media-project; B=claude/nice-ramanujan-2oa59h
S=/tmp/claude-0/s/468649698126/scratchpad/autosave
END=$'\n\nCo-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>\nClaude-Session: https://claude.ai/code/session_01KC2RSMke3wKgaX8A1SWevg'
cd "$R" || exit 1

# A commit holding what stands in worktree $1 now. Its own index and branch
# are not touched: everything goes through a copy of the index.
snap() {
  local w=$1 head tree idx
  head=$(git -C "$w" rev-parse HEAD) || return 1
  idx=$S/index.$$; cp "$(git -C "$w" rev-parse --absolute-git-dir)/index" "$idx" || return 1
  GIT_INDEX_FILE=$idx git -C "$w" add -u >/dev/null 2>&1
  git -C "$w" ls-files --others --exclude-standard | while IFS= read -r f; do
    case "$f" in *.go|*.ts|*.tsx|*.css|*.md|*.mjs|*.js|*.json|*.sh|*.svg|*.txt|*.html|*.iss|*.yml|*.py|*.patch)
      [ "$(stat -c %s "$w/$f" 2>/dev/null || echo 9999999)" -lt 400000 ] && GIT_INDEX_FILE=$idx git -C "$w" add -- "$f" >/dev/null 2>&1;; esac
  done
  tree=$(GIT_INDEX_FILE=$idx git -C "$w" write-tree) || return 1
  rm -f "$idx"
  if [ "$tree" = "$(git rev-parse "$head^{tree}")" ]; then echo "$head"; return; fi
  # The same unfinished state twice gives the same picture: compare with the last.
  local key=$S/$(basename "$w").last
  if [ -f "$key" ] && [ "$(cut -d' ' -f1 "$key")" = "$tree" ] && [ "$(cut -d' ' -f2 "$key")" = "$head" ]; then cut -d' ' -f3 "$key"; return; fi
  local c; c=$(printf '%s' "Unfinished work in $(basename "$w"), kept safe, not checked [skip ci]$END" | git commit-tree "$tree" -p "$head") || return 1
  echo "$tree $head $c" > "$key"; echo "$c"
}

save() {
  /tmp/claude-0/s/468649698126/scratchpad/notes.sh
  local old; old=$(git rev-parse "refs/heads/$B")
  git fetch -q origin "$B" || { echo "$(date -u +%H:%M) could not reach GitHub"; return; }
  if [ "$old" != "$(git rev-parse FETCH_HEAD)" ]; then echo "$(date -u +%H:%M) the branch has commits not pushed yet: not now"; return; fi
  local args=() names="" c w
  for w in "$R"/.claude/worktrees/*/; do
    w=${w%/}; case "$(basename "$w")" in wf_*) continue;; esac
    c=$(snap "$w") || continue
    [ -n "$c" ] || continue
    git merge-base --is-ancestor "$c" "$old" && continue
    args+=(-p "$c"); names="$names $(basename "$w")"
  done
  [ ${#args[@]} -eq 0 ] && { echo "$(date -u +%H:%M) nothing new"; return; }
  local new; new=$(printf '%s' "Keep the helpers' unfinished work safe (in the history only, not applied):$names [skip ci]$END" | git commit-tree "$old^{tree}" -p "$old" "${args[@]}") || return
  git update-ref -m "autosave" "refs/heads/$B" "$new" "$old" || return
  if git push -q origin "$B"; then echo "$(date -u +%H:%M) saved:$names as ${new:0:8}"; else echo "$(date -u +%H:%M) push failed; taking the save back"; git update-ref "refs/heads/$B" "$old" "$new"; fi
}

case "${1:-}" in once) save;; loop) while sleep 2400; do save; done;; *) echo "once or loop"; exit 2;; esac
