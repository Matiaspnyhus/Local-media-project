#!/usr/bin/env python3
"""Makes a library with a published version of the program and watches parts of
it, so that later versions can be started on what a real update would find.
Invented names only. Usage: make.py v0.3.1 [port]"""
import json, os, random, signal, sqlite3, subprocess, sys, time, urllib.request, http.cookiejar, shutil
H=os.path.dirname(os.path.abspath(__file__)); F=os.path.join(H,'films')
ver=sys.argv[1]; port=int(sys.argv[2]) if len(sys.argv)>2 else 18731
data=os.path.join(H,'fixtures',ver)
assert not os.path.exists(data), data+' is there already'
def ff(path,secs,v='h264',a='aac',size='160x90',n=1,extra=()):
    p=os.path.join(F,path)
    if os.path.exists(p): return
    os.makedirs(os.path.dirname(p),exist_ok=True)
    vc={'h264':['-c:v','libx264','-preset','ultrafast','-crf','36','-pix_fmt','yuv420p','-g','48'],'mpeg4':['-c:v','mpeg4','-q:v','12','-g','100'],
        'hevc10':['-c:v','libx265','-preset','ultrafast','-crf','36','-pix_fmt','yuv420p10le','-x265-params','log-level=none']}[v]
    ac={'aac':['-c:a','aac','-b:a','48k'],'ac3':['-c:a','ac3','-b:a','96k'],'mp3':['-c:a','libmp3lame','-b:a','64k']}[a]
    maps=['-map','0:v']+['-map','1:a']*n
    seed=abs(hash(path))%700+200
    r=subprocess.run(['ffmpeg','-hide_banner','-loglevel','error','-nostdin','-y','-f','lavfi','-i',f'testsrc2=size={size}:rate=24:duration={secs}',
      '-f','lavfi','-i',f'sine=frequency={random.randint(200,900)}:duration={secs}',*maps,*vc,*ac,*extra,p])
    assert r.returncode==0,path
films=[('Filmer/Blue Harbour (2011)/Blue Harbour (2011).mkv',120,'h264','aac'),('Filmer/Blue Harbour (2011)/Blue Harbour (2011)-trailer.mkv',20,'h264','aac'),
 ('Filmer/The Long Winter (1998).mp4',100,'h264','aac'),('Filmer/Paper Moon Rising (2019)/Paper Moon Rising (2019) CD1.avi',60,'mpeg4','mp3'),
 ('Filmer/Paper Moon Rising (2019)/Paper Moon Rising (2019) CD2.avi',70,'mpeg4','mp3'),('DVD/Copper Lane.mkv',80,'h264','ac3'),
 ('4K/Night Train (2020).mkv',60,'hevc10','ac3'),('Egne/Sommerferie 2019/IMG_0001.MOV',12,'h264','aac'),('Egne/Sommerferie 2019/IMG_0002.MOV',14,'h264','aac'),
 ('Egne/Sommerferie 2019/IMG_0003.MOV',16,'h264','aac'),('Egne/Kreta 2017 - dag 1.mp4',20,'h264','aac'),('Egne/Kreta 2017 - dag 2.mp4',22,'h264','aac'),
 ('Egne/Kreta 2017 - dag 3.mp4',24,'h264','aac')]
for i in range(1,5): films.append((f'Serier/Kystvakten/Sesong 1/Episode {i}.mkv',60+i,'h264','aac'))
for i in range(1,7): films.append((f'TV/Good Show/Season 01/Good Show - S01E0{i}.mkv',60+i,'h264','ac3'))
for i in range(1,3): films.append((f'TV/Good Show/Season 02/Good Show - S02E0{i}.mkv',70+i,'h264','ac3'))
for y in (2001,2005):
    for i in range(1,3): films.append((f'TV/The Desk ({y})/Season 1/The Desk ({y}) - S01E0{i}.mkv',50+i+(y-2001),'h264','aac'))
from concurrent.futures import ThreadPoolExecutor
with ThreadPoolExecutor(3) as ex: list(ex.map(lambda f: ff(*f),films))
ff('Filmer/Three Voices (2014).mkv',90,'h264','ac3',n=3,extra=('-metadata:s:a:0','language=eng','-metadata:s:a:1','language=ger','-metadata:s:a:2','language=eng','-metadata:s:a:2','title=Commentary'))
p=os.path.join(F,'Filmer/The Long Winter (1998).en.srt')
if not os.path.exists(p): open(p,'w').write('1\n00:00:01,000 --> 00:00:50,000\nSnow again\n\n2\n00:00:50,000 --> 00:01:39,000\nStill snow\n')
p=os.path.join(F,'Filmer/Broken Thing (2000).mkv')
if not os.path.exists(p): open(p,'wb').write(random.Random(5).randbytes(200000))

os.makedirs(data)
log=open(os.path.join(H,'fixtures',ver+'.out'),'w')
srv=subprocess.Popen([os.path.join(H,'localmedia-'+ver),'--data',data,'--port',str(port),'--no-browser','--no-tray','--no-update'],stdout=log,stderr=log)
base=f'http://localhost:{port}'
def client(ua):
    jar=http.cookiejar.CookieJar(); op=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar)); 
    def call(m,path,body=None):
        rq=urllib.request.Request(base+path,method=m,data=None if body is None else json.dumps(body).encode(),headers={'X-Requested-With':'localmedia','Content-Type':'application/json','User-Agent':ua,'Origin':base})
        with op.open(rq,timeout=60) as r: b=r.read(); return json.loads(b) if b[:1] in b'{[' else b
    call.jar=jar; return call
try:
    for i in range(100):
        try: urllib.request.urlopen(base+'/health',timeout=2); break
        except Exception: time.sleep(.1)
    pc=client('Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36')
    print('setup',pc('POST','/api/setup',{'name':'owner','password':'a good password','folder':F}))
    phone=client('Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1')
    relay=client('Relay/1.0'); 
    for c in (phone,relay): c('POST','/api/login',{'name':'owner','password':'a good password'})
    caps=lambda hevc,mkv: {'hls':True,'containers':{'mp4':True,'mov':True,'matroska':mkv,'webm':True},'video':{'h264':True,'hevc':hevc,'hevc10':hevc},'audio':{'aac':True,'mp3':True,'ac3':hevc,'eac3':hevc}}
    pc('POST','/api/capabilities',caps(False,True)); phone('POST','/api/capabilities',caps(True,False))
    dbp=[os.path.join(r,f) for r,_,fs in os.walk(data) for f in fs if f=='localmedia.db'][0]
    def q(sql,*a):
        c=sqlite3.connect(f'file:{dbp}?mode=ro',uri=True); 
        try: return c.execute(sql,a).fetchall()
        finally: c.close()
    for i in range(300):
        if q('select count(*) from files where probed=0')[0][0]==0: break
        time.sleep(.2)
    print('inspected',q('select probed,count(*) from files group by 1'))
    item=lambda path: q('select v.item_id,f.duration_ms from files f join versions v on v.id=f.version_id where f.rel_path=?',path)[0]
    def watch(c,path,share=None,ms=None):
        i,d=item(path); 
        try: c('POST',f'/api/items/{i}/play',{})
        except Exception as e: print('play',path,e)
        c('PUT',f'/api/items/{i}/progress',{'positionMs':ms if ms is not None else int(d*share),'durationMs':d}); time.sleep(1.05)
    G='TV/Good Show/Season 01/Good Show - S01E0%d.mkv'
    for i in range(1,5): watch(phone,G%i,1.0)
    watch(phone,G%5,.5); watch(pc,'Filmer/The Long Winter (1998).mp4',.3); watch(phone,'Filmer/Blue Harbour (2011)/Blue Harbour (2011).mkv',.97)
    watch(phone,'Serier/Kystvakten/Sesong 1/Episode 1.mkv',1.0); watch(phone,'Serier/Kystvakten/Sesong 1/Episode 2.mkv',.4)
    watch(pc,'TV/The Desk (2005)/Season 1/The Desk (2005) - S01E01.mkv',1.0); watch(phone,'4K/Night Train (2020).mkv',.6)
    i,_=item('Filmer/Three Voices (2014).mkv'); phone('PUT',f'/api/items/{i}/choice',{'audioLang':'ger','subLang':'','subsOn':False,'audioIndex':1,'subKey':''})
    pc('PUT','/api/prefs',{'audioLang':'eng','subLang':'nor','subs':'auto'})
    facts={'version':ver,'films':F,'watched':{},'sessions':[[x.name,x.value] for c in (pc,phone,relay) for x in c.jar],
      'home':phone('GET','/api/home')}
    for path,pos,dur,pl in q('''select f.rel_path,p.position_ms,p.duration_ms,p.played from progress p join versions v on v.item_id=p.item_id join files f on f.version_id=v.id'''): facts['watched'][path]=[pos,dur,pl]
    facts['items']=q('select i.kind,i.title,i.year,count(f.id) from items i left join versions v on v.item_id=i.id left join files f on f.version_id=v.id group by i.id order by 1,2')
    json.dump(facts,open(os.path.join(H,'fixtures',ver+'.json'),'w'),indent=1,ensure_ascii=False)
    print(len(facts['watched']),'files of watched entries;',len(facts['items']),'entries'); [print(' ',*x) for x in facts['items']]
finally:
    srv.send_signal(signal.SIGTERM); srv.wait(20); print('stopped',srv.returncode)
