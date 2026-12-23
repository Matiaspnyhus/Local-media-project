import subprocess,sys,time,os
S="/tmp/claude-0/s/468649698126/scratchpad/chk-lib-drives2"
which=sys.argv[1]; root=f"{S}/mut-{which}"
L="internal/library/"; V="internal/server/"
M={
"lib":[
("M7 folders changed between question and change are not noticed",L+"libraries.go","if err == nil && places(folders) != among {","if false && err == nil && places(folders) != among {"),
("M2 the other folder's path is not kept in step in memory",L+"drives.go","		other.Path = f.Path\n","		_ = other\n"),
("M3 paths are exchanged with a folder on the same drive",L+"drives.go",'o.Path == p && o.serial != "" && o.serial != f.serial','o.Path == p && o.serial != ""'),
("M6 a folder that is away is waited for as long as any",L+"libraries.go","			patience /= 5 //","			patience /= 1 //"),
("M1 a film in common is enough although its own drive is there",L+"drives.go","if some > 0 && (some*2 >= of || len(own) == 0) {","if some > 0 {"),
("M4 a new drive with the films in order: only at a look",L+"drives.go","if thorough || !again {","_ = again\n	if thorough {"),
("M16 the next try is never known",L+"inspect.go","if err != nil || !at.Valid {","if true || err != nil || !at.Valid {"),
("M13 the waits do not grow",L+"inspect.go","return min(time.Minute<<min(max(tries, 1)-1, 10), 12*time.Hour)","return time.Minute"),
("M14 the owner is never told",L+"inspect.go","f.tries>=4)`","f.tries>=400)`"),
("M15 ffprobe is started for what cannot be opened",L+"inspect.go","if err = opens(j.path()); err == nil && !j.passed() {","if err = opens(j.path()); !j.passed() {"),
("M21 paths alone say nothing",L+"libraries.go","return w.in || below(p, q), w.around || below(q, p)","return w.in, w.around"),
("M20 its own drive with other films only",L+"drives.go","		func(p string) bool { return canBeRead(ctx, p) },\n","")],
"srv":[
("M17 a setup that fails leaves the account",V+"routes.go","				s.db.Exec(`DELETE FROM users WHERE id=?`, userID)\n",""),
("M10 whoever stood at the door is not told to give way",V+"looks.go","	giveWay() // whoever stood at the door before this has begun by now\n",""),
("M11 the door stays shut after giving up",V+"looks.go","		if err != nil {\n			s.keep.door.leave()\n			return err","		if err != nil {\n			return err"),
("M12 closing waits without limit",V+"server.go","	s.letGo() //","	s.background.Wait() //"),
("M22 the next try is not noted",V+"server.go","		s.keep.inspectIn(next)\n","		_ = next\n"),
("M9 a failed look is not told",V+"looks.go",'			s.cannot("look for new films", err)\n			s.troubled(err)\n','			s.cannot("look for new films", err)\n'),
("M18 Play says the film was moved",V+"reach.go","if c.away == library.Another {","if false {"),
("M23 setup says that it is done only at the end",V+"routes.go","	if err != nil && s.setupDone.Load() {","	if false {"),
("M24 given up files are not logged",V+"server.go","	if res.GivenUp > 0 {","	if false {")]}
sel={"lib":"Drive|Letter|Stick|Hang|Changing|Open|Inspect|Crash|Read|Folder|Move|Librar|Add","srv":"Hang|Look|Setup|Disk|Letter|Clos|Open|Folder|Inspect|Notice|Owner|Librar|Unread"}[which]
pkg={"lib":"library","srv":"server"}[which]
out=open(f"{S}/out/mut-{which}.txt","a")
for name,f,a,b in M[which]:
    p=f"{root}/{f}"; old=open(p).read()
    if old.count(a)!=1: print(name,"PATTERN",old.count(a),file=out,flush=True); continue
    open(p,"w").write(old.replace(a,b)); t=time.time()
    try:
        r=subprocess.run(["nice","-n","-5","go","test","-count=1","-timeout","5m","-run",sel,f"./internal/{pkg}"],cwd=root,capture_output=True,text=True,env=dict(os.environ,TMPDIR=f"{S}/tmp"))
        fails=[l for l in r.stdout.splitlines() if l.startswith("--- FAIL") or "[build failed]" in l or "panic:" in l]
        print(time.strftime("%H:%M:%S"),name,"->","CAUGHT" if r.returncode else "NOT NOTICED",f"{time.time()-t:.0f}s",fails[:6],(r.stderr[-300:] if "build failed" in r.stdout else ""),file=out,flush=True)
    finally: open(p,"w").write(old)
print("done",file=out,flush=True)
