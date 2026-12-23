"""What happens today to a film a TV is playing when the phone that started it does other things.
Talks only to my own copy of the server on this machine."""
import http.client, json, sys, time, http.cookiejar
W='/tmp/claude-0/s/468649698126/scratchpad/casting-own-side'
PORT=int(sys.argv[1]) if len(sys.argv)>1 else 18391
cookies={}
def ask(m, path, body=None, headers=None, cookie=True, read=True):
    c=http.client.HTTPConnection('127.0.0.1',PORT,timeout=40)
    h={'X-Requested-With':'localmedia'} if m not in('GET','HEAD') else {}
    if body is not None: h['Content-Type']='application/json'
    if cookie and cookies: h['Cookie']='; '.join(f'{k}={v}' for k,v in cookies.items())
    h.update(headers or {})
    c.request(m,path,json.dumps(body) if body is not None else None,h); r=c.getresponse()
    for k,v in r.getheaders():
        if k.lower()=='set-cookie':
            n,val=v.split(';')[0].split('=',1); cookies[n]=val
    t=r.read() if read else r
    return r.status,t
def login():
    cookies.clear()
    return ask('POST','/api/login',{'name':'tester','password':'a long test password'})[0]
print('sign in', login())
caps={"hls":True,"containers":{"mp4":True,"mov":True},"video":{"h264":True},"audio":{"aac":True,"mp3":True},"pageFullscreen":False}
ask('POST','/api/capabilities',caps)
items={i['title']:i['id'] for i in json.loads(ask('GET','/api/movies')[1])['items']}
def play(t): return json.loads(ask('POST',f'/api/items/{items[t]}/play',{})[1])
tv=play('Repackaged Film'); base=tv['url'].rsplit('/',1)[0]
print('the TV fetches its list and first chunk', ask('GET',tv['url'],cookie=False)[0], ask('GET',base+'/seg-0.m4s',cookie=False)[0])
for i in range(1,8):
    play('Old Film' if i%2 else 'Repackaged Film')
    st=ask('GET',tv['url'],cookie=False)[0]
    print(f'the phone has opened {i} film(s) since: the TV\'s list answers', st)
    if st!=200: break
direct=play('Direct Film')['url']; tv=play('Repackaged Film'); base=tv['url'].rsplit('/',1)[0]
json.dump({'direct':direct,'hls':tv['url']},open(W+'/links.json','w'))
print('before sign-out: file', ask('GET',direct,headers={'Range':'bytes=0-9'},cookie=False)[0], 'list', ask('GET',tv['url'],cookie=False)[0])
if '--signout' in sys.argv:
    print('sign out', ask('POST','/api/logout')[0])
    print('after sign-out: file', ask('GET',direct,headers={'Range':'bytes=0-9'},cookie=False)[0], 'list', ask('GET',tv['url'],cookie=False)[0], 'chunk', ask('GET',base+'/seg-1.m4s',cookie=False)[0])
