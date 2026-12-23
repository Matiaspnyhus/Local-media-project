## Where the work stands (23 December 2026, evening), for whoever carries on

This section is for a new chat that picks the project up. Everything it needs is in this repository, on the branch `claude/nice-ramanujan-2oa59h`. Read `CLAUDE.md` first (status, the owner's answers, the working rules), then the entries of `docs/decisions.md` of 23 December 2026.

**The work was stopped on purpose.** The owner asked for a good stopping point: what had been begun was finished, checked and put in, and nothing new is begun until they say to go on.

**Published**: v0.3.0 and v0.3.1 (M0 to M3). The newest is always at https://github.com/Matiaspnyhus/Local-media-project/releases/latest. The owner has checked M0 only; whether v0.3.1 is installed on the PC is not known (a test build from November never updates itself, so v0.3.1 has to be installed by hand once).

**In the program since 23 December, not in any version yet**

@@TABLE@@

**Not begun, in the order they are best done**

1. *The page's half of the repairs.* The server can do a great deal that no page offers yet: setting a new password, people, devices, marks for a film or a season, library folders, "try again" after a sleeping disk. The list, with the exact questions and answers of the server, is `page-half.md` (see below). Best split in three: the player, the shelves, and Settings with everything about signing in.
2. *What an ordinary evening needs*: the next episode by itself, what is new, a page for each film, finding things.
3. *Lessons per device and measured speeds* (M4, slices 4 and 6), with a cap on how many films are converted at once.
4. *Styled and picture subtitles in the picture* (M4, slice 5). The package that takes them out of the film is ready.
5. *The button for the graphics card's test*, and films on the card once a report from the owner's PC has been read (`docs/design/M4-hardware.md`).
6. *The library's second and third piece*: films that hide each other and episodes that are grouped wrongly, and look-ups at TMDB with a way to put a wrong one right.
7. *A first day on Windows without dead ends*, and out-of-the-ordinary films in the converter. There the first thing is silence: where a film has no sound for a while, or its sound ends before the picture, Chrome stands still, so the converter has to send silence instead.
8. *Keep on this phone* (`docs/design/M5.md`, slice 0), and then the question whether an app is wanted as well.
9. *Phone to TV* (`docs/design/casting.md`): waits for a TV to try it on, except the phone as remote control for the laptop's own screen.
10. *Music* (M7): wanted. The design round is prepared.

**Before the next version (v0.4.0) is published**

- The page `/new-password` has to exist: the entry "Set a new password" in the menu of the icon beside the clock opens it.
- `packaging/NOT-FOR-RELEASE.txt` stops the release step until then; take it away in the commit that publishes.
- What a repaired database brings back: when a damaged one is replaced by a copy, the sign-ins and passwords of that copy count again.
- An update from v0.3.1 and the way back, tried once on a real Windows PC. GitHub's Windows machine runs the test of it at every push; the owner's own PC has never done either.
- A checklist for the owner (`docs/checklists/M4.md`) and release notes in plain words.
- **The owner was promised that no new version is published without being asked first.**

**What was prepared and where it lies.** The working notes are not in the files of this branch but in its history: the commits called "Keep the helpers' unfinished work safe" have one extra parent for every piece, and the parent called "notes" holds `docs/design/round-december/`. There are the reports of all helpers, `page-half.md`, `later.md` (what nobody has taken up), and `next/` with the instructions for the pieces that were not begun. To look at it: `git log --merges --oneline -3`, then `git show <that commit>` names the parents, and `git show <parent>:docs/design/round-december/page-half.md` prints a file. (Bring code from such a parent in with `git cherry-pick <where it began>..<parent>`, never with `git merge`: git believes the contents are in already and would leave them out without a word.)

**Things that live outside the repository**

- The line the published versions were made from (v0.3.1 is commit `c8f50fa` plus the documents) existed as a local branch on the machine the work was done on; its commits are in this branch's history. Versions are published by commit message, as `CLAUDE.md` describes under "Releases".
- The tests need `ffmpeg` and `ffprobe`. The exact build that ships is named, with its checksum, in `packaging/ffmpeg.env`; the installed app has it in its own folder.
- A pull request (branch `docs/relay-media-handoff`) was opened on 26 November by another chat of the owner's. It adds a note about their program Relay to `CLAUDE.md`. The owner has been asked whether to take it in and has not answered; do not merge it without a yes. What it says matters all the same: Relay reads this program's database and asks for a scan, so the tables and routes it names may be added to but not changed.

**M6 to M9 are not started**, apart from people and devices (M6), which came with the repairs. M5 is designed only.
