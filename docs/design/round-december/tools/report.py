# report.py RUN LABEL [field ...] : what a helper reported, short fields first.
import json,sys
B='/root/.claude/projects/-home-user-Local-media-project/4d5601c7-0fe4-56c1-8770-42a1b3210155/subagents/workflows/'
run,label,want=sys.argv[1],sys.argv[2],sys.argv[3:]
s={}
for l in open(B+run+'/journal.jsonl'):
    d=json.loads(l)
    if d['type']=='started': s[d['key']]=d.get('label')
    if d['type']=='result' and s.get(d['key'])==label:
        r=d['result']
        if isinstance(r,str): print(r); continue
        for k,v in (r or {}).items():
            if want and k not in want: continue
            print('##',k)
            if k=='findings':
                for i,f in enumerate(v): print(f"{i+1}. [{f['severity']}] {f['where']}\n   {f['problem']}\n   EVIDENCE: {f['evidence'][:900]}\n   FIX: {f['fix'][:700]}\n")
            elif isinstance(v,list):
                for x in v: print('-',x if isinstance(x,str) else json.dumps(x,ensure_ascii=False)); print()
            else: print(v,'\n')
