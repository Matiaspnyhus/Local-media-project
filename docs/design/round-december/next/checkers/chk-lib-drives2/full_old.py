# within unshare -m: a real ext4 disk that is full. First setup on it, then everything the owner may do.
from lm import *
D=f"{S}/diskold-{sys.argv[1]}"; os.makedirs(D,exist_ok=True); img=f"{S}/diskold-{sys.argv[1]}.img"
subprocess.check_call(["truncate","-s","12M",img]); subprocess.check_call(["mkfs.ext4","-q","-F","-m","0","-O","^has_journal",img]); subprocess.check_call(["mount","-o","loop",img,D])
def fill(leave=0):
    f=open(D+"/holiday-photos","ab")
    for n in (65536,4096,1024,1):
        try:
            while True: f.write(b"x"*n); f.flush()
        except OSError: pass
    try: f.close()
    except OSError: pass
    if leave: os.truncate(D+"/holiday-photos",os.path.getsize(D+"/holiday-photos")-leave)
    s=os.statvfs(D); say("   disk filled:",s.f_bavail*s.f_frsize//1024,"KB free")
def free(): os.remove(D+"/holiday-photos"); say("   there is room again")
H=home("fullold"+sys.argv[1])
def rows(m):
    c=sqlite3.connect(f"file:{m.data}/localmedia.db?mode=ro",uri=True); r=(c.execute("select name from users").fetchall(),c.execute("select path from libraries").fetchall()); c.close(); return r
if sys.argv[1]=="setup":
    m=LM("fullsetupold",18941,data=D+"/data"); m.start()
    for leave in (0,4096,8192,12288,16384,20480,24576,32768,40960):
        fill(leave)
        m.new(); c,b=m.call("POST","/api/setup",{"name":"Robin","password":"paper-boat-77","folder":H+"/here"}); say("   in the database:",rows(m)); st=m.call("GET","/api/state",quiet=True); say("   state:",st)
        free()
        if c==200 or rows(m)[0]: break
    say("-- with room, setup again"); m.new(); m.call("POST","/api/setup",{"name":"Robin","password":"paper-boat-77","folder":H+"/here"}); say("   in the database:",rows(m)); say("   state:",m.call("GET","/api/state",quiet=True))
    m.close(); m.start(); m.new(); say("after a restart, state:",m.call("GET","/api/state",quiet=True)); m.call("POST","/api/login",{"name":"Robin","password":"paper-boat-77"}); say("   films:",m.films()); m.close(); print(m.tail())
else:
    m=LM("fullrest",18932,data=D+"/data"); m.start(); m.setup(H+"/here"); m.settle(); time.sleep(3); m.films(); film=m.films()["Paper Boats"]; lib=m.libs()["here"]["id"]
    fill(); shutil.copy(H+"/new/Low Tide (2009).mkv",H+"/here/Low Tide (2009).mkv")
    notices=lambda: [n["text"] for n in m.call("GET","/api/home",quiet=True)[1].get("notices",[])]
    say("   first screen:",notices())
    m.call("POST","/api/libraries/scan",{}); say("   first screen:",notices()); m.call("POST","/api/libraries",{"folder":H+"/new"}); m.call("POST",f"/api/libraries/{lib}/moved",{"folder":H+"/here2"}); m.call("DELETE","/api/libraries/"+lib)
    n=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar())); m.call("POST","/api/login",{"name":"Robin","password":"paper-boat-77"},op=n)
    say("   libraries:",{k:v["path"][len(H):] for k,v in m.libs().items()}); os.rename(H+"/here/Paper Boats (2018).mkv",H+"/here/Paper Boats again (2018).mkv"); m.call("POST",f"/api/items/{film}/play",{}); time.sleep(3); m.call("POST",f"/api/items/{film}/play",{})
    m.call("POST","/api/libraries/unreadable",{}); m.call("PUT",f"/api/items/{film}/progress",{"positionMs":11000,"durationMs":20000}); say("   first screen:",notices())
    say("-- closed and started again on the full disk"); m.close(); ok=m.start(20); say("   started:",ok); print(m.tail(700))
    free()
    if not ok: m.start()
    time.sleep(1); m.call("POST","/api/libraries/scan",{}); 
    for i in range(80):
        if not notices(): break
        time.sleep(1)
    say("   first screen after",i,"s:",notices(),m.films()); m.close(); print(m.tail())
subprocess.run(["umount",D]); say("end")
