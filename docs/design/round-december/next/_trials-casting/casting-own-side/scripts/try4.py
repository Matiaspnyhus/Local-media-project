import sys; sys.argv=['x','18391']
exec(open('/tmp/claude-0/s/468649698126/scratchpad/casting-own-side/scripts/try3.py').read().split("tv=play('Repackaged Film'); base")[0])
for n in (4,5,6,7):
    tv=play('Repackaged Film'); base=tv['url'].rsplit('/',1)[0]
    ask('GET',base+'/seg-0.m4s',cookie=False)
    for i in range(n): play('Old Film' if i%2 else 'Repackaged Film')
    print(f'a paused TV (asks for nothing) while the phone opens {n} films: the TV\'s next chunk answers', ask('GET',base+'/seg-1.m4s',cookie=False)[0])
