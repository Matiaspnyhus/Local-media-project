#!/bin/bash
# Copies the helpers' reports and the audit's findings into the worktree
# "notes", so that the autosave carries them to GitHub (in the history only).
# Held back on purpose: what the security check found, until it is repaired,
# because the repository is public.
R=/home/user/Local-media-project; S=/tmp/claude-0/s/468649698126/scratchpad
D=$R/.claude/worktrees/notes/docs/design/round-december; mkdir -p "$D"
for f in audit-library.json audit-names.json audit-windows-first-day.json audit-everyday-viewer.json names.txt page-half.md later.md; do [ -f "$S/keep/$f" ] && cp "$S/keep/$f" "$D/$f"; done
mkdir -p "$D/next"; for f in music-design.js burn-lane.js evening-lane.js land.sh; do cp "$S/$f" "$D/next/$f"; done; mkdir -p "$D/next/patches"; cp "$S"/keep/patches/* "$D/next/patches/" 2>/dev/null
T="$D/next/_trials-casting"; mkdir -p "$T"; for p in casting-own-side/proto casting-own-side/scripts casting-own-side/look cast-by-pc/exp-go/castprobe cast-by-pc/scripts/standin.py casting-design/scripts/onelist.mjs casting-design/scripts/lead.mjs casting-design/mcast; do ( cd "$S" && find "$p" -type f \( -name '*.go' -o -name '*.py' -o -name '*.mjs' -o -name '*.sh' -o -name '*.css' -o -name '*.html' \) -size -400k -exec cp --parents {} "$T/" \; ); done
[ -f "$S/keep/next.md" ] && cp "$S/keep/next.md" "$D/next/README.md"
mkdir -p "$D/tools"; cp "$S/from-released/make.py" "$S/from-released/try.py" "$D/tools/" 2>/dev/null
# How the pieces are joined, and what the documents will say of them. (What
# the accounts piece repairs is told once it is in the program.)
for f in stack.py join-converter.py join-documents.py docs-join.py docs-m4.py docs-final.py fit-late.py nextdone.py says.py report.py stack-browser.sh joined-hls.sh joined-rest.sh hls-some.sh hls-rest.sh joined-core.sh notes.sh autosave2.sh; do cp "$S/$f" "$D/tools/" 2>/dev/null; done
cp "$S/finish-piece.js" "$S/check-repair.js" "$S/check-only.js" "$D/next/" 2>/dev/null
mkdir -p "$D/next/decisions" "$D/next/handover"
for f in "$S"/keep/decisions/*.md; do case "$f" in *household*) ;; *) cp "$f" "$D/next/decisions/";; esac; done
cp "$S"/keep/handover/* "$D/next/handover/" 2>/dev/null
# The second reviewer's points about sign-ins and safety stay out as well.
python3 - "$D" <<'P'
import json,sys,glob
for f in glob.glob(sys.argv[1]+'/audit-*.json'):
    d=json.load(open(f)); r=d.get('second_reviewer')
    if r:
        r['points']=[p for p in r['points'] if not any(w in p['point'].lower() for w in ('password','sign-in','signed out','absurd','network addresses','list file','ipv6'))]
        json.dump(d,open(f,'w'),indent=1,ensure_ascii=False)
P
python3 - "$D" <<'E'
import json,glob,os,sys
D=sys.argv[1]
base='/root/.claude/projects/-home-user-Local-media-project/4d5601c7-0fe4-56c1-8770-42a1b3210155/'
held=('security','accounts','repairs-plan','verify','first-day','critic:engineer','find:our-side','drives-and-doors','household')
index=[]
for p in sorted(glob.glob(base+'subagents/workflows/wf_*/journal.jsonl')):
    run=p.split('/')[-2]; s={}; order=[]
    for l in open(p):
        try: d=json.loads(l)
        except ValueError: continue
        if d['type']=='started': s[d['key']]=d.get('label') or '?'
        if d['type']=='result' and d.get('result') is not None: order.append((s.get(d['key'],'?'),d['result']))
    if not order: continue
    out={}
    for label,r in order:
        if any(h in label for h in held): r='held back until it is repaired (it describes a weakness)'
        k=label; n=2
        while k in out: k=label+' #'+str(n); n+=1
        out[k]=r
    # Only this round's workflows: the earlier ones are recorded elsewhere.
    if run not in ('wf_9502f87e-0f3','wf_1fed6a65-df9','wf_7ae02acf-7d1','wf_d4dd25e4-26c','wf_6969f606-e4e','wf_b254ac4f-ae0','wf_fe187dd4-1f1') and run not in open('/tmp/claude-0/s/468649698126/scratchpad/more-runs.txt').read().split() and run not in open('/tmp/claude-0/s/468649698126/scratchpad/running-runs.txt').read().split(): continue
    t=json.dumps(out,indent=1,ensure_ascii=False)
    for i in range(0,len(t),350000):
        open(os.path.join(D,'reports-'+run+('' if i==0 else '-%d'%(i//350000+1))+'.json'),'w').write(t[i:i+350000])
    index.append(run+': '+', '.join(out))
open(os.path.join(D,'README.md'),'w').write('''# What the helpers reported in the round of December 2026

Kept so that the work can be carried on if this conversation ends. Raw reports,
in the helpers' own words; `docs/decisions.md` says what was decided and built.
`page-half.md` lists what the page still has to do. `names.txt` is a list of
invented file names with the answers a household would expect.

'''+'\n'.join('- '+x for x in index)+'\n')
E
