# shared: starts my own program, talks to it, hangs a drive, closes it
import json, os, signal, subprocess, sys, time, urllib.request, http.cookiejar, threading, shutil, sqlite3
S="/tmp/claude-0/s/468649698126/scratchpad/chk-lib-drives2"
t0=time.time()
def say(*a): print(f"[{time.time()-t0:6.1f}s]",*a,flush=True)
class LM:
    def __init__(s,name,port,data=None,env=None,pre=()):
        s.run=f"{S}/run-{name}"; os.makedirs(s.run,exist_ok=True); s.port=port; s.data=data or f"{s.run}/data"; s.env=env; s.pre=list(pre); s.new()
    def new(s): s.op=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
    def start(s,wait=60):
        s.log=open(f"{s.run}/program.txt","a")
        s.p=subprocess.Popen(s.pre+[os.environ.get("BIN",f"{S}/bin/localmedia"),"-data",s.data,"-port",str(s.port),"-no-browser","-no-tray","-no-update"],stdout=s.log,stderr=s.log,env=dict(os.environ,**(s.env or {})))
        a=time.time()
        while time.time()-a<wait:
            if s.p.poll() is not None: say("ended by itself",s.p.returncode); return False
            if s.call("GET","/health",quiet=True)[0]==200: return True
            time.sleep(.1)
        say("no answer to /health"); return False
    def call(s,m,path,body=None,timeout=60,quiet=False,op=None,n=300):
        r=urllib.request.Request(f"http://127.0.0.1:{s.port}{path}",method=m,data=None if body is None else json.dumps(body).encode(),headers={"X-Requested-With":"localmedia","Content-Type":"application/json"})
        a=time.time()
        try:
            with (op or s.op).open(r,timeout=timeout) as x: code,b=x.status,x.read()
        except urllib.error.HTTPError as e: code,b=e.code,e.read()
        except Exception as e: code,b=None,repr(e).encode()
        if not quiet: say(f"{m} {path} -> {code} in {time.time()-a:.2f}s {b[:n].decode(errors='replace')}")
        try: return code,json.loads(b)
        except Exception: return code,b
    def later(s,*a,**k):
        out=[]; t=threading.Thread(target=lambda: out.append(s.call(*a,**k))); t.start(); t.out=out; return t
    def setup(s,folder):
        s.call("POST","/api/setup",{"name":"Robin","password":"paper-boat-77","folder":folder},timeout=300)
        if s.call("GET","/api/home",quiet=True)[0]!=200: s.call("POST","/api/login",{"name":"Robin","password":"paper-boat-77"})
    def settle(s,secs=60):
        e=time.time()+secs
        while time.time()<e:
            c,b=s.call("GET","/api/home",quiet=True)
            if c==200 and b["inspection"]["pending"]==0: return True
            time.sleep(.3)
        say("not settled"); return False
    def films(s):
        c,b=s.call("GET","/api/movies",quiet=True); return {i["title"]:i["id"] for i in b["items"]} if c==200 else {}
    def libs(s): return {l["name"]:l for l in s.call("GET","/api/libraries",quiet=True)[1]["libraries"]}
    def close(s,wait=40):
        a=time.time(); s.p.send_signal(signal.SIGTERM)
        try: s.p.wait(wait); say(f"   closed after {time.time()-a:.1f}s, exit {s.p.returncode}"); return time.time()-a
        except subprocess.TimeoutExpired:
            say(f"   NOT CLOSED after {wait} s; asking for its stacks"); s.p.send_signal(signal.SIGQUIT)
            try: s.p.wait(10)
            except subprocess.TimeoutExpired: s.p.kill()
            return None
    def tail(s,n=1500): return open(f"{s.run}/program.txt").read()[-n:]
class Hang:
    def __init__(h,where,name):
        h.where=where; h.pid=f"{S}/out/hang-{name}.pid"
        if os.path.exists(h.pid): os.remove(h.pid)
        h.p=subprocess.Popen(["python3",f"{S}/hangfs.py",where,h.pid,"killable"],stdout=open(f"{S}/out/hang-{name}.txt","w"),stderr=subprocess.STDOUT)
        for _ in range(100):
            if os.path.exists(h.pid): break
            time.sleep(.05)
        say(f"--- the drive under {os.path.basename(where)} does not answer from now on")
    def end(h):
        h.p.kill(); h.p.wait(); subprocess.run(["umount","-l",h.where],timeout=20); say(f"--- the drive under {os.path.basename(h.where)} answers again")
def home(name):
    H=f"{S}/home-{name}"
    if not os.path.exists(H): shutil.copytree(f"{S}/home",H)
    return H
