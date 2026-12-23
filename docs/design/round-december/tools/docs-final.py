#!/usr/bin/env python3
"""Brings CLAUDE.md and PLAN.md up to date for the stop, from the texts in
keep/handover (CLAUDE-status.md, PLAN-section.md, table.md, pieces.txt).
Run in the root of the repository."""
import re
S='/tmp/claude-0/s/468649698126/scratchpad/keep/handover/'
rd=lambda n: open(S+n).read().strip()
def one(s,a,b):
    assert s.count(a)==1,(s.count(a),a[:80]); return s.replace(a,b)
c=open('CLAUDE.md').read()
i=c.index('Status: M0 passed'); j=c.index('Build environment: this project')
c=c[:i]+rd('CLAUDE-status.md').replace('@@PIECES@@',rd('pieces.txt'))+'\n\n'+c[j:]
m=re.search(r'^- The owner wants the work to stop at a good point \(2026-12-23\).*\n',c,re.M); assert m
c=c[:m.start()]+"- The owner asked for the work to stop at a good point (2026-12-23), and it did. Begin nothing new until they say to go on. What comes next, and in which order, is in PLAN.md under \"Where the work stands\".\n"+c[m.end():]
assert '@@' not in c
p=open('PLAN.md').read()
m=re.search(r'^Status: M0 to M3 are built and published.*\n',p,re.M); assert m
p=p[:m.start()]+"Status: M0 to M3 are built and published (v0.3.1). Most of M4 is built, and part of what was planned for M6, but not yet in a version you can install. The work is paused at your wish. Written 2026-11-11, last updated 2026-12-23. What is finished and what comes next is under \"Where the work stands\" below.\n"+p[m.end():]
m=re.search(r'^\*\*What to do now\.\*\*.*\n',p,re.M); assert m
p=p[:m.start()]+"**What to do now.** Nothing is waiting for you. When you want the work to go on, write \"continue\" in the chat. Before the next version is published I will ask you, and send a short checklist with it.\n"+p[m.end():]
i=p.index('## Where the work stands ('); j=p.index('## What I need from you')
p=p[:i]+rd('PLAN-section.md').replace('@@TABLE@@',rd('table.md'))+'\n\n'+p[j:]
assert '@@' not in p
open('CLAUDE.md','w').write(c); open('PLAN.md','w').write(p); print('CLAUDE.md and PLAN.md written')
