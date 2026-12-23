# The first day: a big folder is chosen at setup and the program is closed while it is still being looked through; then it is started again.
from lm import *
big="/tmp/claude-0/s/468649698126/scratchpad/chk-drives/big2"; after=float(sys.argv[1])
m=LM(f"first-{sys.argv[1]}",18950+int(after)); m.start()
t=m.later("POST","/api/setup",{"name":"Robin","password":"paper-boat-77","folder":big},timeout=300); time.sleep(after)
say("-- somebody presses the button again meanwhile"); m2=m.later("POST","/api/setup",{"name":"Robin","password":"paper-boat-77","folder":big},timeout=300); time.sleep(1)
say("   state:",m.call("GET","/api/state",quiet=True)); say("-- closed"); m.close(60); t.join(5); m2.join(5)
c=sqlite3.connect(f"{m.data}/localmedia.db"); say("in the database: users",c.execute("select count(*) from users").fetchone(),"folders",c.execute("select count(*) from libraries").fetchone(),"files",c.execute("select count(*) from files").fetchone()); c.close()
m.start(); m.call("POST","/api/login",{"name":"Robin","password":"paper-boat-77"})
for _ in range(120):
    c,b=m.call("GET","/api/home",quiet=True)
    if c==200 and b["counts"]["movies"]: break
    time.sleep(1)
say("films after the next start:",b["counts"]); say("-- closed while they are being inspected"); m.close(60); print(m.tail(1200)); say("end")
