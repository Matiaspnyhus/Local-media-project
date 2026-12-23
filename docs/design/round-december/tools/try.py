#!/usr/bin/env python3
"""Starts a build on a copy of the data a published version left behind, the
way an update does, and says what survived. Usage: try.py BIN [v0.3.1] [port]"""
import json, os, re, shutil, signal, sqlite3, subprocess, sys, tempfile, time, urllib.request
H=os.path.dirname(os.path.abspath(__file__)); BIN=os.path.abspath(sys.argv[1]); ver=sys.argv[2] if len(sys.argv)>2 else 'v0.3.1'; port=int(sys.argv[3]) if len(sys.argv)>3 else 18741
facts=json.load(open(os.path.join(H,'fixtures',ver+'.json'))); os.makedirs(os.path.join(H,'runs'),exist_ok=True)
run=tempfile.mkdtemp(prefix=ver+'-',dir=os.path.join(H,'runs')); data=os.path.join(run,'data'); shutil.copytree(os.path.join(H,'fixtures',ver),data)
base=f'http://localhost:{port}'; bad=[]
def say(ok,what):
    print(('  ok   ' if ok else '  BAD  ')+what); 
    if not ok: bad.append(what)
def start(n):
    out=open(os.path.join(run,f'out{n}.txt'),'w'); t=time.time()
    p=subprocess.Popen([BIN,'--data',data,'--port',str(port),'--no-browser','--no-tray','--no-update'],stdout=out,stderr=out)
    while time.time()-t<60:
        try: h=json.load(urllib.request.urlopen(base+'/health',timeout=2)); print(f'  start {n}: answers after {time.time()-t:.1f} s, version {h.get("version")}'); return p
        except Exception:
            if p.poll() is not None: break
            time.sleep(.1)
    print(open(out.name).read()[-3000:]); sys.exit('did not start')
def call(cookie,m,path,body=None,ua='Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1'):
    rq=urllib.request.Request(base+path,method=m,data=None if body is None else json.dumps(body).encode(),headers={'X-Requested-With':'localmedia','Content-Type':'application/json','User-Agent':ua,'Origin':base,'Cookie':cookie})
    try:
        with urllib.request.urlopen(rq,timeout=60) as r: b=r.read(); return r.status,(json.loads(b) if b[:1] in b'{[' else b)
    except urllib.error.HTTPError as e: return e.code,e.read().decode(errors='replace')
dbp=[os.path.join(r,f) for r,_,fs in os.walk(data) for f in fs if f=='localmedia.db'][0]
def q(sql,*a):
    c=sqlite3.connect(f'file:{dbp}?mode=ro',uri=True)
    try: return c.execute(sql,a).fetchall()
    finally: c.close()
def settle(cookie):
    s,b=call(cookie,'POST','/api/libraries/scan'); 
    for _ in range(300):
        if q('select count(*) from files where probed=0 and missing=0')[0][0]==0: break
        time.sleep(.2)
    time.sleep(.5); return s,b
def compare(when):
    now={p:[pos,dur,pl] for p,pos,dur,pl in q('select f.rel_path,p.position_ms,p.duration_ms,p.played from progress p join versions v on v.item_id=p.item_id join files f on f.version_id=v.id')}
    lost=[p for p,(pos,dur,pl) in facts['watched'].items() if p not in now or (pl and not now[p][2]) or (not pl and abs(now[p][0]-pos)>1500)]
    new=[p for p in now if p not in facts['watched']]
    say(not lost,f'{when}: every place and mark is there ({len(facts["watched"])} files)'+(' LOST: '+'; '.join(lost) if lost else ''))
    if new: print('       now also with a place or mark:','; '.join(new))
try:
    p=start(1); cookies=[f'{n}={v}' for n,v in facts['sessions']]
    say(all(call(c,'GET','/api/home')[0]==200 for c in cookies),'all three sign-ins still hold')
    compare('before the first look'); r=settle(cookies[0]); print('       look:',r[0],json.dumps(r[1])[:200]); compare('after a look')
    # What Relay reads and does.
    try:
        rows=q('select l.id,l.name,l.path,f.id,f.rel_path,f.missing,f.duration_ms,i.title from files f join libraries l on l.id=f.library_id join versions v on f.version_id=v.id join items i on v.item_id=i.id')
        say(len(rows)>=29 and all(os.path.exists(os.path.join(r[2],r[4])) for r in rows if not r[5]),f'Relay reads the list ({len(rows)} files)')
    except Exception as e: say(False,'Relay reads the list: '+str(e))
    s,b=call(cookies[2],'GET','/api/libraries',ua='Relay/1.0'); say(s==200 and isinstance(b,(dict,list)),'Relay asks for the folders with its old sign-in')
    s,b=call('','POST','/api/login',{'name':'owner','password':'a good password'},ua='Relay/1.0'); say(s==200,'Relay signs in anew: '+str(s)+' '+json.dumps(b)[:120])
    s,b=call(cookies[0],'GET','/api/home'); print('       home:',{k:(len(v) if isinstance(v,list) else v) for k,v in b.items()} if isinstance(b,dict) else b)
    for i in q('select i.kind,i.title,i.year,count(f.id) from items i left join versions v on v.item_id=i.id left join files f on f.version_id=v.id and f.missing=0 group by i.id order by 1,2'): print('        ',*i)
    print('       steps of the database:',q('pragma user_version'))
    p.send_signal(signal.SIGTERM); p.wait(30); say(p.returncode==0,'ends by itself when told to')
    p=start(2); say(call(cookies[1],'GET','/api/home')[0]==200,'after a restart the sign-in holds'); compare('after a restart')
finally:
    p.send_signal(signal.SIGTERM)
    try: p.wait(30)
    except Exception: pass
logs=''.join(open(os.path.join(r,f),errors='replace').read() for r,_,fs in os.walk(run) for f in fs if f.endswith(('.log','.txt','.jsonl')))
lines=[l for l in logs.splitlines() if re.search(r'"?level"?[=:]"?(ERROR|WARN)|panic',l)]
print('       warnings and errors in the log:',len(lines)); [print('        ',l[:220]) for l in dict.fromkeys(lines) if True][:0]
for l in list(dict.fromkeys(re.sub(r'time=\S+ |"time":"[^"]*",','',l) for l in lines))[:12]: print('        ',l[:240])
print('kept in',run); sys.exit(1 if bad else 0)
