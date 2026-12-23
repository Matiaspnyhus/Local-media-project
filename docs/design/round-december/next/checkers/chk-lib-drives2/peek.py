from lm import *
m=LM("locked",18911); m.call("POST","/api/login",{"name":"Robin","password":"paper-boat-77"},quiet=True)
def show(): 
    b=m.call("GET","/api/home",quiet=True)[1]; say(time.strftime("%H:%M:%S",time.gmtime()),"inspection:",b["inspection"],"unreadable:",m.call("GET","/api/libraries/unreadable",quiet=True)[1])
show()
if len(sys.argv)>1:
    os.chmod(f"{S}/idle-locked/Winter Lanterns (2020).mkv",0o644); say("-- it may be opened now; the owner presses 'try again'"); m.call("POST","/api/libraries/unreadable",{}); time.sleep(4); show(); f=m.films(); say(f)
    print(m.tail(700)); print(open(f"{S}/run-locked/ffprobe-runs.txt").read())
