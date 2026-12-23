#!/usr/bin/env python3
"""The parts of "Fit the pieces of this round together" that touch files whose
branches are still changing, so that a patch of them would soon no longer fit.
Run in the root of the joined program, after 0002. Stops at a surprise."""
import re
def one(p,a,b,n=1):
    s=open(p).read()
    if b and b in s and a not in s: print('  there already:',p); return
    assert s.count(a)==n,(p,s.count(a),a[:80]); open(p,'w').write(s.replace(a,b)); print('  fitted',p)
# 1. Play of a film whose file is gone is answered by the library now, in its words.
p='internal/server/convert_test.go'; s=open(p).read()
i=s.index('func TestAMissingFilmIsNotLookedAt('); j=s.index('\n}\n',i)
body=s[i:j]
if 'not available right now' in body:
    body=body.replace('not available right now','not where it was'); s=s[:i]+body+s[j:]; open(p,'w').write(s); print('  fitted',p)
# 2. The program also tells ffmpeg to open the one film and nothing else. The
#    graphics card's test works on films of its own and does without.
p='internal/hwprobe/pin_test.go'; s=open(p).read()
if 'onefile.' not in s:
    i=s.index('func asked('); j=s.index('\n}\n',i)
    body=s[i:j]; assert body.endswith('\treturn words'),body[-60:]
    s=s[:i]+body[:-len('return words')]+"return asItsOwn(words, f.file)"+s[j:j+3]+'''
// asItsOwn takes out the rule that ffmpeg may open this one film and nothing
// else. The program needs it, because films come from anywhere; those here are
// made by the test itself. It is no part of what the converter does with them.
func asItsOwn(words []string, file string) []string {
	rule := onefile.Film(file)
	for i := 0; i+len(rule) <= len(words); i++ {
		if slices.Equal(words[i:i+len(rule)], rule) {
			return slices.Concat(words[:i], []string{"-i", file}, words[i+len(rule):])
		}
	}
	return words
}
'''+s[j+3:]
    a='\t"github.com/Matiaspnyhus/Local-media-project/internal/hls"\n'; assert s.count(a)==1
    s=s.replace(a,a+'\t"github.com/Matiaspnyhus/Local-media-project/internal/onefile"\n')
    open(p,'w').write(s); print('  fitted',p)
