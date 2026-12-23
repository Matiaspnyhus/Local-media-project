import json,sys
# found.py RUN [n]: prints the findings of the checks of a run (the last n results that hold findings)
run=sys.argv[1]; want=int(sys.argv[2]) if len(sys.argv)>2 else 1
p='/root/.claude/projects/-home-user-Local-media-project/4d5601c7-0fe4-56c1-8770-42a1b3210155/subagents/workflows/%s/journal.jsonl'%run
rs=[]
for l in open(p):
    d=json.loads(l); r=d.get('result')
    if isinstance(r,dict) and 'findings' in r and 'held' in r: rs.append(r)
for last in rs[-want:]:
    print('=================')
    for f in last['findings']:
        print('#',f['severity'],'|',f['where']); print('  problem:',f['problem']); print('  evidence:',f['evidence'][:1300]); print('  fix:',f['fix']); print()
    print('HELD:',last['held'][:2500]); print('NOT CHECKED:',last['not_checked'])
