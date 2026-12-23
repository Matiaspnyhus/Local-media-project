# What the page (web/) must do once the film shelf look is in

Collected by the lead from builders and reviewers. Add to it; strike nothing without saying why.

## Saving the place in a film
- The last save on leaving (`pagehide`, `visibilitychange`, the player page closing) is sent without `keepalive: true`, so Safari drops it ("Fetch API cannot load .../progress due to access control checks", Mac job 158561254002, four times in one round of pictures). Up to 10 s of place is lost on every leave. `api.progress` needs `keepalive: true` (as `hlsStop` has).
- `visibilitychange` also fires when the page comes back, and `save(true)` sends whatever the player holds, also 0 before the film has started: this is what wipes "watched" and the saved place. Report only what was really played (a `playing`/`timeupdate` has happened since the page opened, or the person moved the place on purpose), and nothing on becoming visible.

## Facts the Play repair sends (prog/play, b4e2a88)
- List items carry `pcCannot` (it is this PC that cannot, not the device). `/api/diagnostics` carries `convertsPictures`: yes, no, unknown. `web/src/api.ts` has neither on Item or Diagnostics yet. In the first seconds after a start a film that needs converting can be `playable: "unknown"`.
- Play can answer 503 with Retry-After 5 and "This PC could not read the film in time. The disk it is on may have been asleep: try again in a moment." Shown as an error text; a "Try again" button would help.
- Untrue sentences: Watch.tsx line 17 ("Converting the picture of such files arrives in a later version (M4)"); about line 432 ("Showing those arrives in a later version (M4)", picture subtitles); about line 216 ("stopped while it was being repackaged", also shown for converted films); Settings.tsx about line 295 (says nothing about pictures: use convertsPictures).
- Watch.tsx line 371 hides the hint about other devices whenever pcCannot is set, although another device may play the file as it is. Suggested: "A device that plays this file as it is, without converting, may still be able to play it." The label "Does not play on this device" (words.ts) could name the PC where pcCannot is true.
- Show what is lost when converting (`Loses`).

## Camera and Safari's engine
- `unplayable` is photographed from an HDR film. A Mac plays it as it is, and once HDR conversion is in, nothing refuses it anywhere: the camera needs a film nobody can play (for instance an .mkv whose picture has a format no converter knows).

## From the audits (keep/audit-*.json has the evidence)
- Mark as watched / not watched; take out of Continue watching; next episode by itself.
- "Your folders" card in Settings: each folder with its number of films; add, change, remove, "the folder has moved"; name the folder in the empty message; ask before accepting a whole drive or the Windows folder.
- "The drive with your films is not connected" state instead of an empty library.
- "Wrong film?" screen (file name shown, choose the right title, not a film at all, own video), files passed over and why, parts CD1/CD2.
- A show without files: no raw error (ShowPage.tsx:39 `Cannot read properties of null (reading 'forEach')`).
- Password: show it while typing at setup; "Change password"; the page the tray's "Set a new password" opens; devices with "sign out"; people.
- Connect panel: "If the phone cannot connect" (network Private; run the installer again and say Yes), one code per address with a label, the `.local` name, "If the icon stops working, scan the code again".
- "Go back to version X": ask first, say when recent viewing would be lost; the taken-back version is not installed again by itself.
- "Keep this PC awake while it is plugged in" tick, suggested at setup.
- TMDB key: a link and three or four plain steps in the card.
- `/?updates` opens Settings at the Updates box with the result.

## From the everyday viewer (keep/audit-everyday-viewer.json has the evidence)
Server half nobody has yet (to build on prog/library once its first piece, marks and places, has passed its check):
- Play's answer names the episode that follows in plain order (specials left out, whether or not it was watched, must have a file).
- "Recently added": films, and shows with new episodes, newest first, at most 24, only once something arrived later than the library itself (items.created_at is stored and never sent).
- A page for a film: story, length, languages of sound and subtitles, copies, marks, place, without starting it.
- Genres from info files and TMDB, stored; search looks at genre, year and description too; lists carry what "Not seen", "Up to 90 min", "Shortest", "Newest" need.
- Until a person has saved a choice, the browser's first language is their subtitle language when the sound is in another one. Name the sound even with one track. Settings offers the languages that occur in the library.
- One entry per show in Continue watching (the latest); Next up leaves out what was not touched for a year.
- After a link has run out (12 h) or the program was restarted: Play again from the same place must work without a word (server answers so the page can tell "ask again" from "cannot play").
Page half, three parts that can be built side by side once the look is in:
- PLAYER: place saved only when really played (see above); next-episode button and a card at the end ("Next: ... in 10 seconds", Play now, Stop; same video element; after three untouched episodes wait for a press; on/off in Settings); keys (space, arrows 10 s, f, m), buttons 10 s back / on, volume remembered; "From the beginning"; ask Play once more from the present place before saying that something failed, and only then say so (before lessons learn from errors!); remember subtitles chosen in the video's own menu; sound named even with one track; what is lost; lessons.
- SHELVES: film page; menu on covers, episodes, seasons (Watched, Not watched, Take off this list, Watched up to here); recently added; filters, orders and letters; load again when the page comes to the front and the list is older than a minute; a show opens with "Continue: S6 E14" at the top and watched seasons folded; wrong film; own videos; not connected; files passed over.
- SETTINGS AND DOORS: folders, people, devices, passwords, connect help, keep awake, TMDB steps, updates box and going back, languages of titles.

- Leaving a film with Back sends no place at all today: the clean-up of the effect runs after the player is gone (ref is null). It has to be a layout effect. Tried by the everyday viewer together with `v.played.length === 0` (nothing has played: say nothing) and "less than a second from the last place sent: say nothing"; the patch is `scratchpad/evening/small-repairs.patch` (page part; the PC's part is built on prog/library).

## From the second reviewer (keep/audit-plan.json; the numbers are his)
- (1) `playedMs`: the time really played on this page since the last report goes with every report; nothing is reported before the first `playing` or a deliberate jump; on `visibilitychange` only when hidden; `keepalive: true`; clean-up in a layout effect; after three failed saves in a row say that the PC does not answer and the place is not being kept; lists show "Stopped at" before "Watched" when a film has both (Library.tsx 394 and 408, ShowPage.tsx 125 do the opposite); a page that comes into view, plays nothing and sees another version in /api/state loads itself again. The PC's half and the page's half are released together.
- (37) `web/src/api.ts` must send `X-Requested-With: localmedia` with GET calls too, at least for /api/folders and /api/setup/folders. The household branch refuses the folder picker without it, and browsers send `Sec-Fetch-Site` only on https or localhost, so from a phone the picker answers 403 until the page does this. **This line goes in together with the household branch.** e2e/run.mjs 275 asks without the header as well.
- (15) When a stream or a piece answers 403 or 404, or the PC does not answer: ask Play once more, go on from the present place without a word; only then say what Play said, or "The PC does not answer. Is it switched on and awake?". Must be in before the page reports playback errors as lessons.
- (12) Settings: "3 files could not be read" with names and "Try again".
- (22) Settings: "12 files left out" with the reason and examples.
- (24) "The PC's disk is full, your place is not being kept"; "Save a copy of what we have watched" and "Bring in a copy".
- (10) A menu button that works by touch and keyboard (not only hover) on covers, episodes, seasons; Undo for a few seconds after marking a season or show; "Watched up to here".
- (28) Lists older than a minute are asked for again when the page comes to the front, without moving the page or the keyboard's place.
- (30) Keys: space and k, arrows left/right 10 s, up/down volume, f, m; only when no field, list or button has the focus.
- (35) TMDB card: a link and four steps, and what is missing without a key. Untrue sentences named in audit-windows-first-day (11, 13, 14).
- (39) `/?updates` opens the updates box, which shows "Looking..." and then the result.
- (2) The film page says "2 files" and lets one choose; parts play in order.
- Before the look lands: measure the shelf with 800 films (reviewer on the old page: 15,585 elements, 1.4 s back to the shelf, 5.5 s with the browser slowed four times; 4,000 films 2.2 s and 8.7 s). PLAN.md promises long lists stay fast.
