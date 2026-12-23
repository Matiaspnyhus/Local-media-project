# how often is SIGTERM not heard while a drive hangs? the same steps as "both", then closed
from lm import *
k=int(sys.argv[1]); H=home(f"thr{k}"); m=LM(f"thr{k}",19000+k); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"},quiet=True); m.settle()
h=Hang(H+"/nas",f"thr{k}"); a=m.later("POST","/api/libraries/scan",{},timeout=40,quiet=True); time.sleep(.4); b=m.later("POST","/api/libraries",{"folder":H+"/new"},timeout=40,quiet=True); time.sleep(1)
main=open(f"/proc/{m.p.pid}/wchan").read(); say("the main thread waits in:",main)
r=m.close(17); say("RESULT main thread in",main,"->","closed" if r is not None else "NOT CLOSED"); h.end()
