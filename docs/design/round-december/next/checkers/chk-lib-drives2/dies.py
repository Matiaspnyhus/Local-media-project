# An empty folder on a drive that answers the first n questions, and none after that. FUSE by hand; no caching.
import os, sys, struct, ctypes
mp,pidf,n=sys.argv[1],sys.argv[2],int(sys.argv[3]); libc=ctypes.CDLL(None,use_errno=True); fd=os.open("/dev/fuse",os.O_RDWR)
if libc.mount(b"diesfs",mp.encode(),b"fuse",0,("fd=%d,rootmode=40000,user_id=0,group_id=0,allow_other"%fd).encode())!=0: print("mount failed",os.strerror(ctypes.get_errno())); sys.exit(1)
NAMES={1:"LOOKUP",3:"GETATTR",27:"OPENDIR",28:"READDIR",29:"RELEASEDIR",26:"INIT",2:"FORGET",34:"ACCESS",22:"GETXATTR",44:"READDIRPLUS",17:"STATFS",25:"FLUSH"}
def reply(u,body=b"",err=0): os.write(fd,struct.pack("<IiQ",16+len(body),err,u)+body)
asked=0
while True:
    b=os.read(fd,1<<17); ln,op,u,node,uid,gid,pid_,pad=struct.unpack("<IIQQIIII",b[:40])
    if op==26:
        major,minor,ra,flags=struct.unpack("<IIII",b[40:56]); body=struct.pack("<IIIIHHII",7,min(minor,31),ra,0,12,9,4096,1).ljust(64,b"\0"); reply(u,body); open(pidf,"w").write(str(os.getpid())); print("ready",flush=True); continue
    if op==2: continue
    asked+=1; print("asked",asked,NAMES.get(op,op),"" if asked<=n else "- no answer",flush=True)
    if asked>n: continue
    if op==3: reply(u,struct.pack("<QII",0,0,0)+struct.pack("<QQQQQQIIIIIIIIII",1,0,0,0,0,0,0,0,0,0o40755,2,0,0,0,4096,0))
    elif op==27: reply(u,struct.pack("<QII",7,0,0))
    elif op in(28,44): reply(u,b"")
    elif op==29: reply(u)
    else: reply(u,err=-38)
