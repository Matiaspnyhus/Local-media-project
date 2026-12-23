# Settles the places where the converter's repairs (prog/converter) and the
# colours (prog/picture) have changed the same lines: the colours' lines are
# kept, without ffmpeg's own pace, which the converter's repairs replaced.
import re,sys,glob
def settle(p):
    s=open(p).read(); n=0
    while '<<<<<<< ' in s:
        a=s.index('<<<<<<< '); a1=s.index('\n',a)+1; m=s.index('=======\n',a1); e=s.index('>>>>>>> ',m); e1=s.index('\n',e)+1
        ours=s[a1:m]; s=s[:a]+ours+s[e1:]; n+=1
    return s,n
p='internal/hls/convert.go'; s,n=settle(p)
s=s.replace('a = append(a, "-readrate", strconv.Itoa(readRate), "-readrate_initial_burst", strconv.Itoa(burst), "-i", spec.Path)','a = append(a, "-i", spec.Path)')
open(p,'w').write(s); print(p,n)
p='internal/hls/convert_test.go'; s,n=settle(p)
s=s.replace(' -readrate 8 -readrate_initial_burst 60 -i film.mkv',' -i film.mkv')
open(p,'w').write(s); print(p,n)
for p in glob.glob('internal/hls/*_test.go'):
    s=open(p).read(); t=re.sub(r'(args\(spec, [^()]*?), 8, 60\)',r'\1)',s)
    if t!=s: open(p,'w').write(t); print('pace taken out of',p,len(re.findall(r'args\(spec, [^()]*?, 8, 60\)',s)))
