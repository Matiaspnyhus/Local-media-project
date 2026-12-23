# One film in the library may not be opened by the program (its owner on the
# disk is somebody else, or another program holds it). How busy is the
# program with it when nobody does anything?
import json, os, signal, subprocess, sys, time, urllib.request, http.cookiejar
S="/tmp/claude-0/s/468649698126/scratchpad/chk-lib-drives2"
mode=sys.argv[1]; port=int(sys.argv[2]); secs=int(sys.argv[3])
run=f"{S}/run-{mode}"; os.makedirs(run,exist_ok=True)
films=f"{S}/idle-{mode}"; os.makedirs(films,exist_ok=True)
old=time.time()-86400*3
for n in ["Paper Boats (2018)","Winter Lanterns (2020)"]:
    if not os.path.exists(f"{films}/{n}.mkv"): os.link(f"{S}/home/here/{n}.mkv",f"{films}/{n}.mkv") if False else open(f"{films}/{n}.mkv","wb").write(open(f"{S}/home/here/{n}.mkv","rb").read())
    os.utime(f"{films}/{n}.mkv",(old,old))
if mode=="damaged":
    subprocess.check_call(["mount","--bind","/sys/class/net/lo/speed",f"{films}/Winter Lanterns (2020).mkv"])
if mode=="locked":
    os.chmod(f"{films}/Winter Lanterns (2020).mkv",0)
wrap=f"{run}/ffprobe"
real=subprocess.check_output(["which","ffprobe"],text=True).strip()
open(wrap,"w").write(f"#!/bin/sh\necho \"$(date +%H:%M:%S) $*\" >> {run}/ffprobe-runs.txt\nexec {real} \"$@\"\n"); os.chmod(wrap,0o755)
log=open(f"{run}/program.txt","w")
t0=time.time()
def say(*a): print(f"[{time.time()-t0:6.1f}s]",*a,flush=True)
env=dict(os.environ,LOCALMEDIA_FFPROBE=wrap)
cmd=["setpriv","--bounding-set","-dac_override,-dac_read_search","--inh-caps","-dac_override,-dac_read_search",f"{S}/bin/localmedia","-data",f"{run}/data","-port",str(port),"-no-browser","-no-tray","-no-update"]
p=subprocess.Popen(cmd,stdout=log,stderr=log,env=env)
jar=http.cookiejar.CookieJar()
op=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPCookieProcessor(jar))
def call(m,path,body=None,timeout=60,quiet=False):
    r=urllib.request.Request(f"http://127.0.0.1:{port}{path}",method=m,data=None if body is None else json.dumps(body).encode(),headers={"X-Requested-With":"localmedia","Content-Type":"application/json"})
    a=time.time()
    try:
        with op.open(r,timeout=timeout) as x: code,b=x.status,x.read()
    except urllib.error.HTTPError as e: code,b=e.code,e.read()
    except Exception as e: code,b=None,repr(e).encode()
    if not quiet: say(f"{m} {path} -> {code} in {time.time()-a:.2f}s {b[:260].decode(errors='replace')}")
    try: return code,json.loads(b)
    except Exception: return code,b
for _ in range(100):
    if p.poll() is not None: sys.exit("my own program did not start")
    if call("GET","/health",quiet=True)[0]==200: break
    time.sleep(.1)
call("POST","/api/setup",{"name":"Robin","password":"paper-boat-77","folder":films})
if mode=="unplugged": time.sleep(3); os.rename(films,films+"-off"); call("POST","/api/libraries/scan",{})
time.sleep(20)
def io():
    return {l.split(":")[0]:int(l.split(":")[1]) for l in open(f"/proc/{p.pid}/io")}
def wal():
    try: st=os.stat(f"{run}/data/localmedia.db-wal"); return (st.st_size,int(st.st_mtime))
    except FileNotFoundError: return None
runs=lambda: open(f"{run}/ffprobe-runs.txt").read().count("\n") if os.path.exists(f"{run}/ffprobe-runs.txt") else 0
a,r0=io(),runs(); say("nobody does anything from now on; runs of ffprobe so far",r0,"wal",wal())
end=time.time()+secs; last=wal(); changes=0
while time.time()<end:
    time.sleep(1)
    w=wal()
    if w!=last: changes+=1; say("the database was written to: wal",last,"->",w); last=w
b=io()
say(f"in {secs}s of quiet: ffprobe started {runs()-r0} times, the database written {changes} times, bytes written {b['write_bytes']-a['write_bytes']}, written calls {b['syscw']-a['syscw']}")
call("GET","/api/libraries/unreadable")
print(open(f"{run}/ffprobe-runs.txt").read())
print(call("GET","/api/home",quiet=True)[1].get("inspection"),call("GET","/api/home",quiet=True)[1].get("notices"))
p.send_signal(signal.SIGTERM); p.wait(30); say("closed",p.returncode)
print(open(f"{run}/program.txt").read()[-900:])

if mode=="damaged": subprocess.call(["umount",f"{films}/Winter Lanterns (2020).mkv"])
