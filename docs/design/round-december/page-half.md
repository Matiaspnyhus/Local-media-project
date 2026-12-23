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

## From the accounts piece (prog/household fe62539; its checker may still change details)
Decided by the lead when the piece was put in: a forgotten password set anew on the PC ends only the OWNER'S other sign-ins, nobody else's. The texts below say so.
The entry "Set a new password" in the icon's menu must not be in a version people install before the page `/new-password` exists.
- PAGE, FIRST: send the header on every request, not only on writes. In web/src/api.ts, call(): `const headers: Record<string, string> = { 'X-Requested-With': 'localmedia' }` and then `if (method !== 'GET') headers['Content-Type'] = 'application/json'`. Without it GET /api/setup/folders and GET /api/folders answer 403 "This request did not come from the Local Media page.", except where the browser itself says the request is the page's own. Chromium does that at http://localhost (seen); browsers do not do it at the PC's home network address.
- PAGE /new-password?code=<32 characters>: take this address before deciding between setup, sign-in and library, whether or not somebody is signed in. (1) Read the code, remove it from the address with history.replaceState. (2) POST /api/new-password/check {code} -> {ok, name}. On 403 show the server's sentence and no form; on 409 (not set up yet) go to '/'. (3) Show the user name (autocomplete=username, not editable) and one field for the new password (autocomplete=new-password, a Show button, at least 8 characters). Say before the button: "This signs you out on your phone and your other devices; sign in there again with the new password. Everybody else stays signed in." Button: "Set the new password". (4) POST /api/new-password {code, password} -> {ok, name, ended}; the browser is signed in then, so ask /api/state again and open the library. A 400 (too short) leaves the code good.
- PAGE, sign-in: a line "Forgot your password?" that opens: "On the PC that runs Local Media, right-click the Local Media icon beside the clock and choose \"Set a new password\". If somebody else is the owner, ask them to set a new one for you." Show the server's own sentences for 429 ("Too many wrong tries. Wait 5 minutes and try again.") and 503 ("Local Media is busy with several sign-ins at once. Wait a few seconds and try again."); both carry Retry-After in seconds.
- PAGE, own password (everybody): fields "The password you have now" and "New password" with Show. PUT /api/account/password {current, new} -> {ok, ended}. 403 = the present one was wrong; it is not a 401, so do not go to the sign-in page. 409 = changed somewhere else a moment ago. 400, 429 and 503 as above. Afterwards: "Your password is changed. Your other devices have been signed out." (leave out the second sentence when ended is 0).
- PAGE, "Your devices" (everybody): GET /api/sign-ins -> {signIns: [{id, name, kind, signedInAt, lastUsedAt, thisDevice, watching, signIns}]}, last used first, times in Unix seconds. Show name; kind below it if it differs; "This device"; "Watching now"; otherwise when it was last used. lastUsedAt can be an hour behind, so say "in the last hour", "today", "3 December", never minutes. signIns above 1 is a program that signs in every time it runs: "signed in 12 times", and Sign out ends all of them. Rename: PUT /api/sign-ins/{id}/name {name}, at most 64 letters, '' gives the made name back (an iPad calls itself a Mac, so offer renaming). Sign out: DELETE /api/sign-ins/{id} -> {ok, ended}; if it was this device, go to the sign-in page. "Sign out all other devices": POST /api/sign-ins/end-others -> {ok, ended}. 404 = "That device is not signed in any more.": load the list again.
- PAGE, "People" (owner only): GET /api/people -> {people: [{id, name, role: 'owner'|'member', you, addedAt, signIns: [as above]}]}. Add: POST /api/people {name, password} -> {ok, id}; 409 = name taken; hint: "Tell them the name and this first password. They can change the password themselves." New password: PUT /api/people/{id}/password {password} -> {ok, ended}; hint: "This signs them out everywhere."; not for the owner (409). Remove: ask first: "Remove Kim? What Kim has watched, where Kim stopped and what Kim chose is deleted too, and Kim's devices are signed out. This cannot be undone.", then DELETE /api/people/{id}. Devices of a person: DELETE /api/people/{id}/sign-ins/{signIn} for one, DELETE /api/people/{id}/sign-ins for all (for the owner, the asking device stays signed in).
- PAGE, what a member must not be offered: when /api/state says role 'member', hide "Look for new files", folders, settings, updates, the support file and People. The server refuses these anyway. On purpose, members can still ask for the PC's addresses (/api/connect), whether it can convert (/api/diagnostics) and how many files are still to be looked at (/api/home).
- PAGE, small: a Show button at the password in setup too. Beside "Export support bundle": "Addresses, secrets and the names of the people who sign in are taken out." Browser test steps worth adding with the page: change a password, sign another device out and see it asked to sign in, add and remove a person, set a new password from the address that --new-password prints.
- DOCUMENTS, decisions and release notes: a sign-in lasts 180 days from its last use, and nobody has to sign in again because of the update; changing your password signs your other devices out; setting a forgotten one on the PC signs the owner's other devices out; the owner can add people, who watch with their own places, marks and languages and never see folders, settings, updates, the support file or other people; wrong passwords on one device never lock the PC itself; a network folder must be given a drive letter in Windows before the folder list can open it; a file that is only a list of other files is not a film and is refused; what is taken out of the support file.
- DOCUMENTS, checklist in the owner's words: "Right-click the Local Media icon beside the clock and choose 'Set a new password'. A page opens. Type a new password. You are signed in on the PC; your own phone and tablet have to sign in again." And: "Look at Your devices, give your phone a name, sign it out, and see that it asks for the password." For the README, without the icon: `localmedia --new-password`, on Windows `"%LOCALAPPDATA%\Programs\LocalMedia\localmedia.exe" --new-password`; it prints the address and opens the page. A Start-menu entry with that option in packaging/installer.iss would help whoever cannot find the icon.

## From the colours (prog/picture)
- PAGE: one new sentence, for `Outcome.Combed` (half-pictures that could not be made whole, only with an ffmpeg other than the one we ship): "Moving edges may show fine lines."

## From Play (prog/play), once more
- PAGE: Play can answer 503 with Retry-After 5 and one of two sentences (the disk may have been asleep; the PC is still busy with other films). Try again by itself once, then show the sentence with a "Try again" button.
- PAGE: `Plan.Doubtful` is not sent yet (json "-"). To say "this may stutter", give it a name, add it to PlayPlan in web/src/api.ts; TestThePageKnowsEveryFieldOfTheDecision checks that the two agree.

## From the repair of the accounts piece (prog/household 964835e)
- PAGE, devices: `lastUsedAt` and `signedInAt` can be later than now, after the PC's clock was wrong for a while. Show such a time as "in the last hour", never as a date to come.
- PAGE, sign-in: 429 comes after five DIFFERENT wrong passwords, so do not write "five tries" anywhere. Show the server's own sentences for 429 and 503.
- PAGE, own password, after a change: "If a program signs in here with your password, give it the new one."
- PAGE, people, after the owner set a new password for somebody: "Kim can sign in with it right away."
- CHECKLIST, in the owner's words: "On a phone, type five different wrong passwords for somebody else in the household; it asks you to wait. On the PC, give that person a new password. Sign in with it on the same phone: it works at once."
