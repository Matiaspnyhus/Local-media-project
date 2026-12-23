#!/usr/bin/env python3
"""Puts finished pieces on top of a branch, one after the other, and settles
the places where two of them changed the same lines (all of these were settled
by hand once, on 23 December, and are done the same way again here).

  python3 -I stack.py REPO PIECE...      REPO: a clean checkout to build in
PIECE is one of: play library household picture subs hw hdr converter look fit time icon
Nothing is pushed. It stops, and says where, at anything it does not know."""
import subprocess,sys,re,os,glob
S='/tmp/claude-0/s/468649698126/scratchpad/'
repo=sys.argv[1]; os.chdir(repo)
branches={'play':('463906a','prog/play'),'library':('463906a','prog/library'),'household':('b7e11f6','prog/household'),
 'picture':('03309ec','prog/picture'),'subs':('463906a','prog/subs'),'hw':('463906a','prog/hw'),
 'converter':('a80962d','prog/converter'),'look':('9392c47','look/shelf-2')}
if os.environ.get('STACK_PIN'):   # exactly these commits, not the branches as they are now
    import json
    for k,c in json.load(open(os.environ['STACK_PIN'])).items(): branches[k]=(branches[k][0],c)
patches={'hdr':'0001-*.patch','fit':'0002-*.patch','time':'0003-*.patch','icon':'0004-*.patch'}
def git(*a,ok=False):
    r=subprocess.run(['git',*a],capture_output=True,text=True,env={**os.environ,'GIT_EDITOR':'true'})
    if r.returncode and not ok: sys.exit('git %s: %s%s'%(' '.join(a),r.stdout[-800:],r.stderr[-800:]))
    return r
def unsettled(): return [l for l in git('diff','--name-only','--diff-filter=U').stdout.split('\n') if l]
def keep_both(s,between=''):
    n=0
    while re.search(r'^<<<<<<< ',s,re.M):
        a=re.search(r'^<<<<<<< .*\n',s,re.M); m=re.search(r'^=======\n',s[a.end():],re.M); e=re.search(r'^>>>>>>> .*\n',s[a.end():],re.M)
        ours=s[a.end():a.end()+m.start()]; theirs=s[a.end()+m.end():a.end()+e.start()]
        base=ours.find('||||||| ')
        if base>=0: ours=ours[:base]
        s=s[:a.start()]+ours+between+theirs+s[a.end()+e.end():]; n+=1
    return s,n
def database(s):
    s,n=keep_both(s,'\x00')
    if n!=1: sys.exit('internal/db/db.go: %d places, one expected'%n)
    a,b=s.split('\x00')
    # Each side ends inside its own Go string: the library's is number 7, the
    # household's number 8.
    b=re.sub(r'// 7: the people','// 8: the people',b,count=1)
    return a.rstrip('\n')+'\n`, `\n'+b.lstrip('\n') if not a.rstrip().endswith('`,') else a+b
def settle(p):
    if p=='docs/decisions.md':
        subprocess.run(['python3','-I',S+'join-documents.py'],check=True,capture_output=True)
    elif p in ('internal/hls/convert.go','internal/hls/convert_test.go'):
        r=subprocess.run(['python3','-I',S+'join-converter.py'],check=True,capture_output=True,text=True); return
    elif p=='internal/db/db.go':
        s=database(open(p).read()); open(p,'w').write(s)
    elif p=='e2e/look.mjs':
        s,n=keep_both(open(p).read()); open(p,'w').write(s)
    else: sys.exit('STOP: do not know how to settle '+p)
def carry_on(what):
    while True:
        u=unsettled()
        if not u:
            # remembered from last time and settled by git itself (rerere)
            pass
        for p in u:
            s=open(p).read()
            if re.search(r'^<<<<<<< ',s,re.M): settle(p); print('   settled',p)
            else:
                print('   settled as last time',p)
                # (This one also changes tests that git joined by itself.)
                if p.startswith('internal/hls/convert'): settle(p)
        for p in u: git('add','--',p)
        git('add','-u')
        r=git('cherry-pick' if what=='pick' else 'am','--continue',ok=True)
        if r.returncode==0: return
        if not unsettled():
            if 'nothing to commit' in r.stdout+r.stderr or 'The previous cherry-pick is now empty' in r.stdout+r.stderr:
                git('cherry-pick','--skip'); return
            sys.exit('STOP: '+r.stdout[-600:]+r.stderr[-600:])
if git('status','--porcelain','--untracked-files=no').stdout.strip(): sys.exit('not clean')
for piece in sys.argv[2:]:
    before=git('rev-parse','HEAD').stdout.strip()
    if piece in branches:
        base,b=branches[piece]
        r=git('cherry-pick',base+'..'+b,ok=True)
        if r.returncode:
            if not unsettled(): sys.exit(piece+': '+r.stdout[-600:]+r.stderr[-600:])
            carry_on('pick')
    else:
        f=glob.glob(S+'keep/patches/'+patches[piece]); assert len(f)==1
        r=git('am','-3',f[0],ok=True)
        if r.returncode:
            if not unsettled(): sys.exit(piece+': '+r.stdout[-600:]+r.stderr[-600:])
            sys.exit('STOP: %s does not fit any more: %s'%(piece,unsettled()))
        if piece=='fit': # and what is done to files whose branches still change
            r=subprocess.run(['python3','-I',S+'fit-late.py'],capture_output=True,text=True); print(r.stdout.rstrip())
            if r.returncode: sys.exit('STOP: fit-late.py: '+r.stderr[-600:])
            if git('status','--porcelain','--untracked-files=no').stdout.strip(): git('commit','-q','--amend','-a','--no-edit')
    print(piece,'in:',git('rev-list','--count',before+'..HEAD').stdout.strip(),'commits')
