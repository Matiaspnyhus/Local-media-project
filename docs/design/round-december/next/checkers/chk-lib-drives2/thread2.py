# ten rounds at once, each its own program; only the question whether SIGTERM is heard. Many questions to the silent drive, so that the main thread is hit now and then.
from lm import *
k=int(sys.argv[1]); H=home(f"thx{k}"); m=LM(f"thx{k}",19040+k); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"},quiet=True); m.settle()
films=[v for t,v in m.films().items() if t in("Harbour Lights","Quiet Orchard")]
h=Hang(H+"/nas",f"thx{k}"); ts=[m.later("POST","/api/libraries/scan",{},timeout=20,quiet=True)]
for i in range(6): ts.append(m.later("POST",f"/api/items/{films[i%2]}/play",{},timeout=20,quiet=True))
time.sleep(1.2); main=open(f"/proc/{m.p.pid}/wchan").read(); r=m.close(17); say("RESULT main thread in",main,"->","closed" if r is not None else "NOT CLOSED"); h.end()
