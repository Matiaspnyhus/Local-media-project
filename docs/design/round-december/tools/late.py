#!/usr/bin/env python3
"""After an early landing: puts in only what each piece has gained since.

  python3 -I late.py REPO [PIECE...]     REPO: a clean checkout of the working branch
What is in already stands in landed.json ({piece: commit}); it is brought up to
date as each piece goes in. Stops, and says where, at anything that needs a
person; settle it, "git cherry-pick --continue", and run it again."""
import subprocess,sys,os,json,re
S='/tmp/claude-0/s/468649698126/scratchpad/'
repo=sys.argv[1]; os.chdir(repo)
order=['play','library','household','household2','picture','subs','hw','converter','look']
branch={k:'prog/'+k for k in order}; branch['look']='look/shelf-2'; branch['household2']='prog/household-2'
state=S+'landed.json'; landed=json.load(open(state))
def git(*a,ok=False):
    r=subprocess.run(['git',*a],capture_output=True,text=True,env={**os.environ,'GIT_EDITOR':'true'})
    if r.returncode and not ok: sys.exit('git %s: %s%s'%(' '.join(a),r.stdout[-800:],r.stderr[-800:]))
    return r
if git('status','--porcelain','--untracked-files=no').stdout.strip(): sys.exit('not clean')
for piece in (sys.argv[2:] or order):
    b=branch[piece]; new=git('rev-list','--reverse','%s..%s'%(landed[piece],b)).stdout.split()
    if not new: print(piece,': nothing new'); continue
    for c in new:
        subject=git('log','-1','--format=%s',c).stdout.strip()
        r=git('cherry-pick',c,ok=True)
        if r.returncode:
            u=[l for l in git('diff','--name-only','--diff-filter=U').stdout.split('\n') if l]
            if not u and ('nothing to commit' in r.stdout+r.stderr or 'is now empty' in r.stdout+r.stderr):
                git('cherry-pick','--skip'); print(piece,c[:7],'is in already:',subject)
                landed[piece]=c; json.dump(landed,open(state,'w'),indent=1); continue
            marks=[p for p in u if re.search(r'^<<<<<<< ',open(p,errors='replace').read(),re.M)]
            if u and not marks:   # git remembered how it was settled last time
                for p in u: git('add','--',p)
                git('cherry-pick','--continue'); print(piece,c[:7],'in, settled as last time',u,':',subject)
            else: sys.exit('STOP at %s %s (%s): settle %s'%(piece,c[:7],subject,marks or r.stdout[-400:]+r.stderr[-400:]))
        else: print(piece,c[:7],'in:',subject)
        landed[piece]=c; json.dump(landed,open(state,'w'),indent=1)
