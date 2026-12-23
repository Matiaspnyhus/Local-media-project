export const meta = {
  name: 'finish-piece',
  description: 'Repair what an independent check found in one piece that was begun already, and have the repair checked; nothing new is started',
  phases: [{ title: 'Repair' }, { title: 'Check' }],
}
// args: { key, dir, branch, base, look, findings (a file), repairUntil, checkUntil (times, UTC) }
const a = args
const S = '/tmp/claude-0/s/468649698126/scratchpad'
const PIN = `LOCALMEDIA_FFMPEG=${S}/pinned-ffmpeg/ffmpeg LOCALMEDIA_FFPROBE=${S}/pinned-ffmpeg/ffprobe LM_REQUIRE_FFMPEG=1`
const RULES = (until) => `
STANDING RULES
- The owner has asked for the work to stop at a good point this evening. HAND IN YOUR REPORT BY ${until} UTC, whatever is left then (ask "date -u" often): take what matters most to a household first, commit each repair as soon as it is tested, and say plainly what you did not get to. A report that comes later cannot be used. Finish what is here; begin nothing else.
- Work only in the folder you are given, on the branch checked out there (${a.branch}). Commit locally, in steps that each make sense; never push, tag, release, open a pull request, or touch another branch or worktree. Commit messages say in plain words what changed and why, and end with these two lines:
Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_01KC2RSMke3wKgaX8A1SWevg
  No model names anywhere else.
- Do not edit docs/decisions.md, PLAN.md or CLAUDE.md. Say in your report what those need because of your work.
- Never delete files you did not make; put no folder-deleting commands into scripts or the Makefile. Never install Playwright. Never download or run an old browser; the only browser here is the preinstalled Chromium. Never skip, loosen or remove a test to get green. Stop only processes you started, by process id. Invented names and generated media only; nothing personal. Do not start other agents. Put scratch files in a new folder of your own under ${S}.
- Two converters matter: ffmpeg 6.1.1 on the PATH, and the one that ships, 8.1.3, run with ${PIN}. Whatever touches ffmpeg must pass with both.
- The machine has 4 processors and several others are using it. Test only the packages you touch (go test -p 2 -timeout 30m); keep your own measuring scripts to about a minute. A test that fails on time while the machine is busy is run again alone before you call it a fault or call it fine. At the end run gofmt -l and go vet ./... for linux, windows and darwin, and the packages you touched once with each converter. The lead runs the whole program's tests afterwards.
- Follow the code's own style: its comments explain why, in plain words.
- Report honestly: what you ran and what it said, what failed, what you did not do, and anything you found that belongs to somebody else.`
const DONE = { type: 'object', required: ['head', 'summary', 'tests', 'not_done', 'for_others'], properties: { head: { type: 'string' }, summary: { type: 'string' }, tests: { type: 'string' }, not_done: { type: 'array', items: { type: 'string' } }, for_others: { type: 'array', description: 'what the page, other packages, the documents or later steps need because of this', items: { type: 'string' } } } }
const FIND = { type: 'object', required: ['findings', 'held', 'not_checked'], properties: { held: { type: 'string', description: 'what you tried to break and could not' }, not_checked: { type: 'array', items: { type: 'string' } }, findings: { type: 'array', items: { type: 'object', required: ['severity', 'where', 'problem', 'evidence', 'fix'], properties: { severity: { enum: ['must', 'should', 'minor'] }, where: { type: 'string' }, problem: { type: 'string' }, evidence: { type: 'string', description: 'the command or test that shows it, and what it printed' }, fix: { type: 'string' } } } } } }

const findings = `the file ${a.findings} (JSON: the author's own report under "state", what independent checks found under "findings", what held under "held")`
phase('Repair')
const repair = await agent(`Repair what independent checks found. Folder: ${a.dir}, branch ${a.branch}, which began at ${a.base}. ${a.look}
For each finding: first see it happen, then repair the cause, and add a test that fails without the repair. Repair every real "must" and "should", and the "minor" ones that are quick; where a checker has already tried a repair, judge it on its merits and use it if it is right. If a finding is wrong, show why; if you leave one, say which and why.
FINDINGS: ${findings}${RULES(a.repairUntil)}`, { label: `repair:${a.key}`, phase: 'Repair', schema: DONE })
if (!repair) return { repair: null }
phase('Check')
const check = await agent(`Independently check a repair you did not write. Folder: ${a.dir}, branch ${a.branch}, which began at ${a.base}. ${a.look}
The findings it answers: ${findings}
Its author claims: ${JSON.stringify(repair)}
Say of each finding whether it is really gone, and look hardest at what the repair itself changed: read that difference in full, run it for real, plant a few faults to see whether the new tests notice them, and try the odd cases an ordinary household would meet. Change nothing in the folder: work on a copy of your own. Report only what you have seen happen, with the command that shows it. "must" is something that loses data, stops the program or a film, or is unsafe; "should" is something people would notice; the rest is "minor".${RULES(a.checkUntil)}`, { label: `check:${a.key}`, phase: 'Check', schema: FIND })
return { repair, check }
