#!/usr/bin/env python3
"""Writes the documents for the pieces that were put in on 23 December 2026.
Run in the root of the repository after the pieces are in:
  python3 -I docs-join.py play library household picture subs hw converter look
(only the pieces that really are in). Reads keep/decisions and keep/handover."""
import sys,glob,re,subprocess
S='/tmp/claude-0/s/468649698126/scratchpad/'
got=set(sys.argv[1:]); names={'play':'10','library':'20','household':'30','picture':'40','subs':'50','hw':'60','converter':'70','look':'80'}
def read(p): return open(p).read()
def write(p,s): open(p,'w').write(s)
# 1. Decisions: one entry per piece, at the end.
p='docs/decisions.md'; s=read(p).rstrip('\n')+'\n'
for k,n in sorted(names.items(),key=lambda x:x[1]):
    if k not in got: continue
    for f in sorted(glob.glob(S+'keep/decisions/'+n+'-*.md')):
        t=read(f).strip('\n'); head=t.split('\n')[0]
        if head in s: print('there already:',head); continue
        s+='\n'+t+'\n'; print('decisions:',head)
write(p,s)
# 2. The design of M4.
if {'picture','subs','hw','converter'}<=got: subprocess.run(['python3','-I',S+'docs-m4.py'],check=True)
else: print('M4.md left as it is: not all of its pieces are in')
# 3. What became of November's open findings.
p='docs/design/M4-open-findings.md'; s=read(p)
mark='**What became of them'
if mark not in s:
    rows=[]
    if 'play' in got and 'picture' in got: rows.append('- *Section 1 (Play joined with the converter)*: repaired, all 16.')
    rows.append('- *Section 2 (devices, lessons, stepping down)*: **still open.** The branch was not taken up again; its code is in the history only.')
    if 'converter' in got: rows.append('- *Section 3 (the converter)*: repaired, except what `docs/decisions.md` names as left in its entry of 23 December.')
    rows.append('- *Section 4 ("Open in another player")*: in the program since November. The findings of its second check were not gone through again one by one; the browser test passes in Safari\'s engine, and Windows and Mac run its tests at every push.')
    if 'subs' in got: rows.append('- *Section 5 (subtitles)*: repaired, all 11, in `internal/subs`. Nothing calls the package yet.')
    rows.append('- *Section 6 (the decision rules)*: in the program since November.')
    a=s.index('\n## 1. '); s=s[:a]+'\n'+mark+' (23 December 2026)**\n\n'+'\n'.join(rows)+'\n'+s[a:]
    write(p,s); print('open findings: marked')
# 4. Why this branch must not be published.
write('packaging/NOT-FOR-RELEASE.txt',"""This commit must not be published as a version.

It holds parts that people could reach only half of: the entry "Set a new
password" in the menu of the icon beside the clock opens a page that does not
exist yet, and much of what the program has learned has no page either. What
has to be there first is listed in PLAN.md under "Where the work stands".

The owner was promised that no version is published without being asked first.
Remove this file only in the commit that publishes.
""")
print('done; CLAUDE.md and PLAN.md are written by hand from keep/handover')
