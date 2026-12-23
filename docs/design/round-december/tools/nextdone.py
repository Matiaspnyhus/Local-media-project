# Waits until any helper of any running workflow hands in its result (or a new
# one starts that was not running), says which, and ends.
import json,glob,time,sys
base='/root/.claude/projects/-home-user-Local-media-project/4d5601c7-0fe4-56c1-8770-42a1b3210155/subagents/workflows/'
runs=['wf_9502f87e-0f3','wf_1fed6a65-df9','wf_d4dd25e4-26c','wf_6969f606-e4e','wf_b254ac4f-ae0','wf_fe187dd4-1f1','wf_e7c448d3-2d5']
def state():
    out=set()
    for r in runs:
        lab={}
        for l in open(base+r+'/journal.jsonl'):
            try: d=json.loads(l)
            except ValueError: continue
            if 'key' not in d: continue
            if d['type']=='started': lab[d['key']]=d.get('label')
            out.add((r,d['type'],lab.get(d['key'],d.get('label')),d.get('agentId') or ''))
    return out
was=state(); end=time.time()+float(sys.argv[1] if len(sys.argv)>1 else 7000)
while time.time()<end:
    time.sleep(15); now=state()
    new=[x for x in now-was if x[1] in ('result','started')]
    if any(x[1]=='result' for x in new):
        time.sleep(20); new=[x for x in state()-was]
        for r,t,l,_ in sorted(new,key=lambda x:x[1]): print(time.strftime('%H:%M'),'finished:' if t=='result' else 'began:',l,'('+r+')')
        break
    was=now if new else was
    for r,t,l,_ in new: print(time.strftime('%H:%M'),'began:',l,'('+r+')',flush=True)
else: print('nothing finished')
