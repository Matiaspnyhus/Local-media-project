# within unshare -m: the disk is full, but places can still be saved (the file beside the database has room already). What is the owner told?
from lm import *
D=f"{S}/disk-flaptwo"; os.makedirs(D,exist_ok=True); img=f"{S}/disk-flaptwo.img"
subprocess.check_call(["truncate","-s","24M",img]); subprocess.check_call(["mkfs.ext4","-q","-F","-m","0","-O","^has_journal",img]); subprocess.check_call(["mount","-o","loop",img,D])
H=home("flaptwo"); m=LM("flaptwo",18935,data=D+"/data"); m.start(); m.setup(H+"/here"); m.settle(); time.sleep(2); film=m.films()["Paper Boats"]
put=lambda ms: m.call("PUT",f"/api/items/{film}/progress",{"positionMs":ms,"durationMs":20000},quiet=True)[0]
notices=lambda: [n["text"][:110] for n in m.call("GET","/api/home",quiet=True)[1].get("notices",[])]
say("places saved:",[put(5000+i) for i in range(60)])
many=f"{S}/many"; 
if not os.path.exists(many):
    for i in range(3000): d=f"{many}/Paper Film {i} ({1950+i%70})"; os.makedirs(d); open(f"{d}/Paper Film {i} ({1950+i%70}).mkv","w").write(f"film {i}"*200)
f=open(D+"/holiday-photos","ab")
for n in (65536,4096,1024,1):
    try:
        while True: f.write(b"x"*n); f.flush()
    except OSError: pass
try: f.close()
except OSError: pass
os.truncate(D+"/holiday-photos",os.path.getsize(D+"/holiday-photos")-900*1024); s=os.statvfs(D); say("disk filled:",s.f_bavail*s.f_frsize//1024,"KB free; places:",[put(6000+i) for i in range(3)],"first screen:",notices())
os.rename(H+"/here",H+"/here0"); shutil.copytree(many,H+"/here"); [os.rename(H+"/here0/"+n,H+"/here/"+n) for n in os.listdir(H+"/here0")]
for i in range(3):
    m.call("POST","/api/libraries/scan",{}); say("   first screen:",notices(),"places:",[put(7000+j) for j in range(2)],"first screen:",notices())
say("films known:",len(m.films())); time.sleep(3); say("first screen after a while:",notices()); m.close(); print(m.tail(900)); subprocess.run(["umount",D]); say("end")
