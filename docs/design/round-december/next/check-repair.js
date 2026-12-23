export const meta = {
  name: 'check-and-repair-one-piece',
  description: 'Two people who did not write a finished piece check it side by side, what they find is repaired, and the repair is looked at once more; nothing new is started',
  phases: [{ title: 'Check' }, { title: 'Repair' }, { title: 'Look again' }],
}
// args: { key, dir, branch, base, task (file), report (file), lenses: [{ name, text }],
//         checkUntil, repairUntil, againUntil } ; times are UTC, "HH:MM"
const a = args
const S = '/tmp/claude-0/s/468649698126/scratchpad'
const rules = (until) => `
RULES FOR THIS EVENING
- The rules this piece was built under are in ${a.task} (read it first: it says what the piece has to do, which folders are its own, how to commit, and what must never be done). They all go on.
- The owner has asked for the work to stop at a good point this evening. HAND IN YOUR REPORT BY ${until} UTC, whatever is left then: ask "date -u" often, begin with what matters most to a household, and say plainly what you did not get to. A report that comes later cannot be used. Begin nothing new beyond this piece.
- The machine has 4 processors and several others use it. Run long things in the background and read on meanwhile. Never run the whole program's tests: only the packages in question (go test -p 2 -timeout 30m), and parts of them where that answers the question. The lead runs everything afterwards.
- Never download or run an old browser; the only browser here is the preinstalled Chromium. Invented names and generated media only. Do not start other agents. Stop only processes you started, by process id. Scratch files go in a new folder of your own under ${S}, no more than 400 MB.`
const DONE = { type: 'object', required: ['head', 'summary', 'tests', 'not_done', 'for_others'], properties: { head: { type: 'string' }, summary: { type: 'string', description: 'finding by finding: what was done' }, tests: { type: 'string' }, not_done: { type: 'array', items: { type: 'string' } }, for_others: { type: 'array', description: 'what the page, other packages, the documents or later steps need because of this', items: { type: 'string' } } } }
const FIND = { type: 'object', required: ['findings', 'held', 'not_checked'], properties: { held: { type: 'string', description: 'what you tried to break and could not' }, not_checked: { type: 'array', items: { type: 'string' } }, findings: { type: 'array', items: { type: 'object', required: ['severity', 'where', 'problem', 'evidence', 'fix'], properties: { severity: { enum: ['must', 'should', 'minor'] }, where: { type: 'string' }, problem: { type: 'string' }, evidence: { type: 'string', description: 'the command or test that shows it, and what it printed' }, fix: { type: 'string' } } } } } }
const about = `The piece: branch ${a.branch}, checked out in ${a.dir}; what it changes is "git -C ${a.dir} diff ${a.base}..${a.branch}" (log: the same with "log"). What it was asked to do: ${a.task}. What its author reports: ${a.report}.`

phase('Check')
const checks = await parallel(a.lenses.map(l => () => agent(`Independently check work you did not write. ${about}
Somebody else checks it at the same time from another side; yours is this: ${l.text}
Do not change the branch or its folder: work in a copy of your own (git worktree add --detach in your scratch folder). "must" = something watched is lost, a film that played no longer does or plays wrong, the program stops or hangs, or something unsafe; "should" = a real fault an ordinary household would meet; "minor" = the rest. Report only what you have seen happen or can prove, with the command that shows it.${rules(a.checkUntil)}`, { label: `check:${a.key}:${l.name}`, phase: 'Check', schema: FIND })))
const handedIn = checks.map((c, i) => c && { side: a.lenses[i].name, ...c }).filter(Boolean)
if (!handedIn.length) return { checks: [] }
const all = handedIn.flatMap(c => c.findings.map(f => ({ side: c.side, ...f })))
const real = all.filter(f => f.severity !== 'minor')
log(`${a.key}: ${all.length} findings from ${handedIn.length} checks, ${real.length} worth repairing`)
if (!real.length) return { checks: handedIn }

phase('Repair')
const repair = await agent(`Repair what two independent checks found. ${about}
Work in ${a.dir} on the branch checked out there. For each finding: first see it happen, then repair the cause, and add a test that fails without the repair. Take them in this order: every "must", then the "should" ones a household would meet most, then quick "minor" ones; two findings may be one and the same. If a finding is wrong, show why; if you leave one, say which and why. Commit each repair as soon as it is tested, so that nothing is lost if time runs out, and never leave the branch in a state that does not build. At the end gofmt -l and go vet ./... for linux, windows and darwin, and the packages you touched.
FINDINGS: ${JSON.stringify(all)}${rules(a.repairUntil)}`, { label: `repair:${a.key}`, phase: 'Repair', schema: DONE })
if (!repair) return { checks: handedIn }

phase('Look again')
const again = await agent(`Look once more at a repair you did not write. ${about}
These were the findings: ${JSON.stringify(all)}
The repair's author says: ${JSON.stringify(repair)}
Read the whole difference the repair made, and say of every "must" and "should" whether it is really gone (see it with your own eyes where that takes minutes, not hours). Look hardest for what the repair may have broken. Do not change the branch or its folder: work in a copy of your own.${rules(a.againUntil)}`, { label: `again:${a.key}`, phase: 'Look again', schema: FIND })
return { checks: handedIn, repair, again }
