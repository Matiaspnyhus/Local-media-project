import json,glob,os,sys
P='/root/.claude/projects/-home-user-Local-media-project/4d5601c7-0fe4-56c1-8770-42a1b3210155/subagents/workflows/wf_9502f87e-0f3'
fs=sorted(glob.glob(P+'/agent-*.jsonl'),key=os.path.getmtime)
since=sys.argv[1]
for l in open(fs[-1]):
    d=json.loads(l); t=d.get('timestamp','')[11:19]
    if t<since: continue
    m=d.get('message',{})
    if m.get('role')=='assistant':
        for c in m.get('content',[]):
            if c.get('type')=='text' and c['text'].strip(): print(t,c['text'].strip()[:900])
