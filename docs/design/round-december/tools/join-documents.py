# Both sides added sections at the end of docs/decisions.md: keep both.
import sys
p=sys.argv[1] if len(sys.argv)>1 else 'docs/decisions.md'
s=open(p).read(); n=0
while '\n<<<<<<< ' in s:
    a=s.index('\n<<<<<<< ')+1; a1=s.index('\n',a)+1; m=s.index('\n=======\n',a)+1; e=s.index('\n>>>>>>> ',m)+1; e1=s.index('\n',e)+1
    ours=s[a1:m].rstrip('\n'); theirs=s[m+8:e].rstrip('\n')
    s=s[:a]+ours+('\n\n' if ours and theirs else '')+theirs+'\n'+s[e1:]; n+=1
open(p,'w').write(s); print(p,n,'places')
