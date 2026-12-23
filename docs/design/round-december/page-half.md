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
