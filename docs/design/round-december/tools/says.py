# The last words each running helper wrote to itself (not to anyone else).
import json,glob,os,sys,time
base='/root/.claude/projects/-home-user-Local-media-project/4d5601c7-0fe4-56c1-8770-42a1b3210155/subagents/workflows/'
runs=['wf_9502f87e-0f3','wf_1fed6a65-df9','wf_d4dd25e4-26c','wf_6969f606-e4e','wf_b254ac4f-ae0','wf_fe187dd4-1f1','wf_e7c448d3-2d5']
n=int(sys.argv[1]) if len(sys.argv)>1 else 3
want=sys.argv[2] if len(sys.argv)>2 else ''
for r in runs:
    lab={};done=set()
    for l in open(base+r+'/journal.jsonl'):
        d=json.loads(l)
        if d.get('type')=='started': lab[d['agentId']]=d.get('label')
        if d.get('type')=='result': done.add(d.get('agentId'))
    for a,l in lab.items():
        f=base+r+'/agent-%s.jsonl'%a
        if a in done or not os.path.exists(f) or time.time()-os.path.getmtime(f)>1500 or want not in (l or ''): continue
        out=[]
        for line in open(f):
            try: d=json.loads(line)
            except ValueError: continue
            if d.get('type')!='assistant': continue
            for c in d['message']['content']:
                if c.get('type')=='text' and c['text'].strip(): out.append(c['text'].strip().replace('\n',' ')[:420])
                elif c.get('type')=='tool_use': out.append('   -> '+str(c['input'].get('description') or c['name'])[:150])
        print('##',l,'('+r+')'); print('\n'.join(out[-n:]))
