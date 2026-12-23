from lm import *
# 1. nobody has noticed yet that the drive hangs: add (15 s expected); meanwhile the first screen, a scan, taking the dead folder out
def one():
    H=home("one"); m=LM("one",18921); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"}); m.settle(); say(m.films())
    dead=m.libs()["nas"]["id"]; here=m.films()["Paper Boats"]
    h=Hang(H+"/nas","one"); time.sleep(.5)
    t=m.later("POST","/api/libraries",{"folder":H+"/new"},timeout=60); time.sleep(1)
    m.call("POST",f"/api/items/{here}/play",{},timeout=20,n=80)
    m.call("PUT",f"/api/items/{here}/progress",{"positionMs":11000,"durationMs":20000},timeout=20)
    m.call("DELETE","/api/libraries/"+dead,timeout=40)
    t.join(); say("libraries:",{k:(v["path"][len(H):],v.get("why")) for k,v in m.libs().items()})
    m.call("POST","/api/libraries/scan",{},timeout=40)
    say("-- the dead folder is added again while it hangs"); m.call("POST","/api/libraries",{"folder":H+"/nas"},timeout=60)
    say("-- a folder in it"); m.call("POST","/api/libraries",{"folder":H+"/nas/sub"},timeout=60)
    m.close(); h.end()
# 2. closed while an add waits for the silent drive, and again while a move does
def two():
    H=home("two"); m=LM("two",18922); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"}); m.settle()
    h=Hang(H+"/nas","two"); time.sleep(.3)
    t=m.later("POST","/api/libraries",{"folder":H+"/new"},timeout=60); time.sleep(2); say("-- closed while the add waits"); m.close(); t.join(); h.end()
    m.start(); say("after:",{k:(v["path"][len(H):],v.get("why")) for k,v in m.libs().items()}, m.films())
    lib=m.libs()["here"]["id"]
    h=Hang(H+"/nas","two"); t=m.later("POST",f"/api/libraries/{lib}/moved",{"folder":H+"/here2"},timeout=60); time.sleep(2); say("-- closed while the move waits"); m.close(); t.join(); h.end()
    m.start(); say("after:",{k:(v["path"][len(H):],v.get("why")) for k,v in m.libs().items()}, m.films())
    h=Hang(H+"/nas","two"); t=m.later("POST","/api/libraries/scan",{},timeout=60); time.sleep(2); say("-- closed while a look waits"); m.close(); t.join(); h.end()
    m.start(); h=Hang(H+"/nas","two"); film=[v for k,v in m.films().items() if k in("Harbour Lights","Quiet Orchard")][0]
    t=m.later("POST",f"/api/items/{film}/play",{},timeout=60); time.sleep(2); say("-- closed while Play waits"); m.close(); t.join(); h.end()
# 3. the dead folder itself is said to be elsewhere (the network drive has a new address), then comes back
def three():
    H=home("three"); m=LM("three",18923); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"}); m.settle()
    f=m.films()["Harbour Lights"]; m.call("PUT",f"/api/items/{f}/progress",{"positionMs":9000,"durationMs":20000})
    shutil.copytree(H+"/nas",H+"/nas again",dirs_exist_ok=True)
    lib=m.libs()["nas"]["id"]; h=Hang(H+"/nas","three")
    m.call("POST",f"/api/libraries/{lib}/moved",{"folder":H+"/nas again"},timeout=60); say(m.films())
    m.call("GET","/api/home",n=700); m.call("POST",f"/api/items/{f}/play",{},n=80)
    say("-- and back to the one that hangs"); m.call("POST",f"/api/libraries/{lib}/moved",{"folder":H+"/nas"},timeout=60)
    m.close(); h.end()
{"one":one,"two":two,"three":three}[sys.argv[1]]()
say("end")
