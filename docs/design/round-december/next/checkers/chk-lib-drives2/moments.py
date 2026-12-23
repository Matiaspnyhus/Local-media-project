# Closed at other bad moments: a film is being played from the drive that falls silent; files are being inspected on it; a change waits for a look that hangs
from lm import *
def play():
    H=home("mplay"); m=LM("mplay",18971); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"}); m.settle(); f=m.films()["Harbour Lights"]
    c,b=m.call("POST",f"/api/items/{f}/play",{},n=600); url=b.get("url") or b.get("stream") or (b.get("source") or {}).get("url") if isinstance(b,dict) else None; say("url:",url)
    h=Hang(H+"/nas","mplay"); time.sleep(.5)
    if url: m.call("GET",url,timeout=3,n=60)
    say("-- closed while a film is played from the silent drive"); m.close(); h.end(); m.start(); say(m.films()); m.close(); say("end")
def inspect():
    H=home("minsp"); m=LM("minsp",18972,env={"LOCALMEDIA_FFPROBE":f"{S}/slowprobe"}); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"}); time.sleep(.6)
    h=Hang(H+"/nas","minsp"); m.call("GET","/api/home",n=300); say("-- closed while files are inspected on the silent drive"); m.close(); h.end()
    m.start(); m.settle(90); say(m.films(),m.call("GET","/api/libraries/unreadable",quiet=True)); m.close(); say("end")
def both():
    H=home("mboth"); m=LM("mboth",18973); m.start(); m.setup(H+"/here"); m.call("POST","/api/libraries",{"folder":H+"/nas"}); m.settle(); L=m.libs()
    h=Hang(H+"/nas","mboth"); a=m.later("POST","/api/libraries/scan",{},timeout=90); time.sleep(.5); b=m.later("POST","/api/libraries",{"folder":H+"/new"},timeout=90); time.sleep(.5)
    c=m.later("POST",f"/api/libraries/{L['here']['id']}/moved",{"folder":H+"/here2"},timeout=90); time.sleep(.5); d=m.later("DELETE","/api/libraries/"+L["nas"]["id"],timeout=90)
    for t in (a,b,c,d): t.join()
    say({k:(v["path"][len(H):],v.get("why")) for k,v in m.libs().items()}, m.films()); m.close(); h.end(); say("end")
{"play":play,"inspect":inspect,"both":both}[sys.argv[1]]()
