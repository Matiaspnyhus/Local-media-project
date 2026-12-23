# The real program: two good folders; a third is added whose drive answers at first and then not any more.
# The third is a FUSE folder that answers the first N questions (dies.py) and is silent after that.
from lm import *
n=sys.argv[1]; H=home("diest"+n); m=LM("diest"+n,18990+int(n)%30); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"}); m.settle(); film=m.films()["Paper Boats"]
os.makedirs(H+"/share",exist_ok=True); pid=f"{S}/out/diest{n}.pid"
h=subprocess.Popen(["python3",f"{S}/dies.py",H+"/share",pid,n],stdout=open(f"{S}/out/diest{n}.txt","w"),stderr=subprocess.STDOUT)
for _ in range(100):
    if os.path.exists(pid): break
    time.sleep(.05)
t=m.later("POST","/api/libraries",{"folder":H+"/share"},timeout=120); t.join(60)
m.call("POST","/api/libraries/scan",{},timeout=60); say({k:(v.get("why"),v.get("files")) for k,v in m.libs().items()})
m.call("POST",f"/api/items/{film}/play",{},n=200)
m.close(); h.kill(); h.wait(); subprocess.run(["umount","-l",H+"/share"]); say("end"); print(open(f"{S}/out/diest{n}.txt").read()[-1500:])
