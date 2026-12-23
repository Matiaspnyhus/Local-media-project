export const meta = {
  name: 'evening-server',
  description: 'What an ordinary evening needs from the PC: the next episode, going on the next day, marks for many episodes, what is new, a page for a film, finding something; one piece per run, checked by someone who did not write it',
  phases: [
    { title: 'Build', detail: 'the piece named by the caller' },
    { title: 'Check', detail: 'an independent check, repairs, and a second look' },
  ],
}
const R = '/home/user/Local-media-project'
const S = '/tmp/claude-0/s/468649698126/scratchpad'
const W = R + '/.claude/worktrees/evening'
const BASE = args.base
const RULES = `
STANDING RULES
- Work only in ${W} (branch prog/evening). Commit locally, in steps that each make sense; never push, tag, release, open a pull request, or touch another branch or worktree. Commit messages say in plain words what changed and why, and end with these two lines:
Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_01KC2RSMke3wKgaX8A1SWevg
  No model names anywhere else.
- Others are working at the same time on: web/ (a new look; do not edit it, say exactly what the page needs: route, fields, when, suggested words), internal/hls, internal/subs, internal/hwprobe, sign-ins and people (internal/server/people.go, signins*.go), the scan, names and look-ups of the library (internal/library, internal/naming, internal/metadata), and lessons per device (internal/server/convert.go and what belongs to it). Keep your changes to shared files small and apart, put new code into new files, and do not edit docs/, PLAN.md or CLAUDE.md.
- If the database needs something new, add exactly one migration entry for this whole branch; the lead puts the entries of all branches in order. Everything from the databases of v0.3.0 and v0.3.1 must survive: ${S}/from-released/try.py BINARY v0.3.1 (and v0.3.0) starts a build on what those versions left behind and says what was lost; run both at the end.
- Another program of the owner's, "Relay", reads the database read-only (libraries id, name, path; files id, library_id, version_id, rel_path, missing, duration_ms; versions id, item_id; items id, title), signs in through POST /api/login, reads GET /api/libraries and sends POST /api/libraries/scan. Add to these, never change them.
- Pages of the published versions stay open on phones across an update: every present route and field keeps its meaning; new ones are added.
- Every list is asked for often and by weak phones: with 50,000 files the first page's answer stays under 100 ms, and no list may ask the database once per entry.
- Never delete files you did not make; put no folder-deleting commands into scripts or the Makefile. Never install Playwright. Never download or run an old browser. Never skip, loosen or remove a test to get green; if a test holds a rule this work changes on purpose, change it and say so. Stop only processes you started, by process id. Invented names only. Do not start other agents. Put scratch files in a new folder of your own under ${S}.
- The machine has 4 processors and many helpers use it. Test only the packages you touch (go test -p 2); a test that fails on time while the machine is busy is run again alone before you call it a fault or call it fine. At the end: gofmt -l, go vet ./... for linux, windows and darwin, go test ./... once, make build and E2E_PORT=18841 node e2e/run.mjs once.
- Follow the code's own style: comments explain why, in plain words. Any sentence a person would read is plain English for a household that is not technical, says what happened and what to do next, and never blames them.
- Report honestly: what you ran and what it said, what failed, what you did not do.
BACKGROUND. Somebody lived with the program for an evening and wrote down what was missing: ${S}/keep/audit-everyday-viewer.json; a second person tried each finding again and planned the repairs: ${S}/keep/audit-plan.json (points 1, 9, 10, 15, 27, 28, 29, 31, 32). Read both first, then docs/decisions.md on M1, M3 and the library branch's commit messages (git log). You are not bound by their suggestions, only by the decisions below.`
const DONE = { type: 'object', required: ['head', 'summary', 'tests', 'not_done', 'for_others'], properties: { head: { type: 'string' }, summary: { type: 'string' }, tests: { type: 'string' }, not_done: { type: 'array', items: { type: 'string' } }, for_others: { type: 'array', description: 'exactly what the page must now do or show (routes, fields, when, suggested words), what other packages must call, and what the documents must say', items: { type: 'string' } } } }
const FIND = { type: 'object', required: ['findings', 'held', 'not_checked'], properties: { held: { type: 'string' }, not_checked: { type: 'array', items: { type: 'string' } }, findings: { type: 'array', items: { type: 'object', required: ['severity', 'where', 'problem', 'evidence', 'fix'], properties: { severity: { enum: ['must', 'should', 'minor'] }, where: { type: 'string' }, problem: { type: 'string' }, evidence: { type: 'string' }, fix: { type: 'string' } } } } } }

const PIECES = {
  'going-on': { lens: 'Live with it for a week as a household of two with a phone, a laptop and shows of every shape: double episodes, specials, gaps, episodes that are missing, a show watched twice, a mark set by mistake, a film left paused over night, an update in the middle of a film, subtitles in a language nobody set. Then read the queries with 50,000 files in mind.', task: `
PIECE: GOING ON. Decisions of the lead:
a) Play's answer names what follows (field next, absent when nothing does): the episode after this one in plain order within the show, whether or not it was watched; specials are left out unless this one is a special, and then the next special follows; after a double episode comes the one after its second half; one without a present file is passed over; a film in parts goes on with its next part once such entries exist (leave a clear place for it). It carries id, show title, season, episode, episodeEnd, title, length, whether it has a poster, and playable/method/pcCannot for this device, as the lists do, so that the page can offer "Next: ... in 10 seconds". It costs no noticeable time.
b) Next up, seen twice: an episode finished again after everything had been watched is followed by the one after it; otherwise as the library branch has it. A show this person has not touched for a year leaves Next up until one of its episodes is played again. Continue watching holds one entry per show, the latest place; the others of that show stay on the show's page.
c) Marks for many at once: "watched up to here" for an episode (this one and all before it in plain order, no specials), beside the present marks for an episode, a season and a show. Every change of marks that touches more than one entry can be taken back for ten minutes: its answer says how many entries changed and gives an id, and one route puts exactly those marks and places back as they were, except where something newer was reported since. It belongs to the sign-in that made it.
d) Asking again: a link or a chunk list that has run out, or that the program no longer knows because it was restarted or cleaned up, is answered so that the page can tell "ask Play again and go on" from "you are signed out" and from "this cannot be played": 410 with a fixed word in the JSON for the first, today's 403 for the second. An altered link stays 403 and learns nothing. Prove with a running program that a play asked for again after a restart goes on at any place, for a file sent as it is, a repackaged and a converted one, and that nothing is left behind of the old one. Say what hls.js and Safari do with each answer.
e) The first evening's subtitles: until a person has saved a choice in Settings or made one for this show or film, their browser's first language (the Accept-Language header) is what they understand. When the sound that will play is in another, known language: full subtitles in theirs, else in English unless the sound is English; when the sound is in theirs: only the forced ones. A saved choice always wins. Settings' answer says what is in force and that it was assumed, not chosen. A pick from the video's own menu will be reported by the page like any other pick: make sure the present route takes it.
f) One route for the languages that occur in this library's sound and subtitles, with how often, for the choices in Settings.
g) A page that was left open: /api/state (or the cheapest present answer) carries what the page needs to notice that the lists are stale (a counter that moves when this person's marks or the library change) and that the program is another version than the page.` },
  'finding': { lens: 'Be somebody who sits down at 21:00 with 90 minutes to spare, somebody looking for a film they half remember, and somebody who copied three films in yesterday. Then a household with 4,000 films, one with only shows, one with only own videos, and one that has just updated from v0.3.1.', task: `
PIECE: FINDING SOMETHING. Decisions of the lead:
a) What a page about a film or an episode needs, without starting it: one route that answers from the database alone: title, year, story, length, size of the picture in words ("4K HDR", "1080p"), the languages of its sound and subtitles as the player would name them, genres, the copies and parts it has (each with size, picture, and how this device would get it; file names for the owner only), this person's mark and place, when it was added, for an episode its show with the one before and after. For a show the present answer gets where to go on ("Continue: S6 E14"), its story and genres.
b) What is new: files remember when they were first seen, kept through moves, renames, rearrangements, a changed drive letter and a database brought in from a copy; what the library's first look found, and everything from before this change unless its entry is clearly younger than the library, counts as having been there from the start. The first page gets a row "Recently added": films, and shows with new episodes (how many, the newest), newest first, at most 24, nothing older than 60 days, and no row at all when nothing has arrived since the library was made. What the person has watched already is left out.
c) Genres: read from info files, and from TMDB with the look-ups the library already makes (no extra request for a film where the search's answer has them; what is already matched is asked for once more at the present pace, only while look-ups are on). Stored as fixed words in English; the page translates later if it must.
d) Finding: lists of films and shows carry what the page needs to filter and order them by itself: length, year, genres, added, watched, place. Search looks at titles first, then other names, genres, years and the story, and understands a genre or a year typed as a word ("comedy", "1998"); results say why they were found when it is not the title.
e) Own videos, if the library branch has them as a kind of their own: listed by folder and date by the same routes, never mixed into films, never counted as films.` },
}
const p = PIECES[args.piece]
if (!p) throw new Error('args.piece must be one of ' + Object.keys(PIECES).join(', '))

phase('Build')
const built = await agent(`Build one piece of the program. Folder: ${W}, branch prog/evening, which begins at ${BASE}. ${args.note || ''}${p.task}${RULES}`, { label: 'build:' + args.piece, phase: 'Build', schema: DONE })
if (!built) return { built: null }
log(`${args.piece} built at ${built.head}`)
const rounds = []
let state = built
for (let i = 1; i <= 2; i++) {
  const check = await agent(`Independently check work you did not write: the newest piece on branch prog/evening in ${W} (git log ${BASE}..prog/evening).${p.task}
Its author claims: ${JSON.stringify(state)}
${i > 1 ? 'An earlier check found the problems below and the author says they are repaired. Say which are really gone, and look hardest at what the repair changed.\n' + JSON.stringify(rounds[i - 2].check.findings) : ''}
${p.lens} Run the program for real, read the whole difference, plant faults to see whether the tests notice. Do not change the branch: work in a copy of your own (git worktree add --detach in your scratch folder). "must" = loses something, shows one person another's, breaks an open page of the published version, or the program does not start; "should" = a real fault an ordinary household would meet; "minor" = the rest. Report only what you have seen happen or can prove.${RULES}`, { label: `check${i}:${args.piece}`, phase: 'Check', schema: FIND })
  if (!check) { log(args.piece + ': a check did not finish'); break }
  const real = check.findings.filter(f => f.severity !== 'minor')
  log(`${args.piece} check ${i}: ${check.findings.length} findings, ${real.length} worth repairing`)
  rounds.push({ check })
  if (!real.length) break
  const repair = await agent(`Repair what an independent check found in the newest piece on branch prog/evening (${W}, from ${BASE}).${p.task}
For each finding: first see it happen, then repair the cause, and add a test that fails without the repair. Repair every real "must" and "should" and the quick "minor" ones. If a finding is wrong, show why; if you leave one, say which and why.
FINDINGS: ${JSON.stringify(check.findings)}${RULES}`, { label: `repair${i}:${args.piece}`, phase: 'Check', schema: DONE })
  rounds[rounds.length - 1].repair = repair
  if (!repair) break
  state = repair
}
return { piece: args.piece, built, rounds, head: state.head }
