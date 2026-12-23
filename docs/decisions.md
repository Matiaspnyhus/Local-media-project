# Decision log

What was decided, when, and why. Newest at the bottom. `PLAN.md` holds the plan; this file holds the choices made while carrying it out.

## 2026-11-11: M0

**Owner's answers.** Phone: iPhone. Repository: to be public (the owner changes the visibility). No Jellyfin on the owner's PC. Open: the server PC's operating system (Windows 11 assumed), whether there is a TV, and the other setup questions in the plan.

**Fixed in M0, as the plan requires.**
- IDs are random 128-bit values stored as 32 lowercase hex characters (`internal/ids`). `ids.GUID` renders the same value with dashes for Jellyfin-compatible apps. Nothing is ever re-encoded.
- The data model is item → versions → files (`internal/db`, schema 1). Items have a `kind` and an optional `parent_id`.
- Every route is declared once in `internal/server/routes.go` with a policy (public, setup-local, session, owner, signed-link). A route without a policy stops the server from starting. A test pins the public routes to exactly three: `/health`, `/api/state`, `/api/login`.
- Stream links carry a signature over the file, the expiry time and the session they were issued to (HMAC-SHA256, key kept in the database). They work without the session cookie, expire after 12 hours, and die when that session signs out.
- The database is copied to `backups/` before any schema upgrade, upgrades run in a transaction, and a database from a newer version is refused.
- Every schema version has a sample database in `internal/db/testdata/`, and a test upgrades each one and checks the watch progress in it survived.
- The data folder and internal name are `localmedia` and do not change: `%LOCALAPPDATA%\localmedia` on Windows, the user config folder elsewhere.
- Default port: 8177. Jellyfin's ports (8096, 8920, 7359) are never used.

**How music fits the model** (the one-page sketch the plan asks for). An artist is an item of kind `artist`. An album is an item of kind `album` whose parent is its album artist. A track is an item of kind `track` whose parent is the album; its disc and track numbers are columns added with the music schema in M7, so an album on several discs stays one album item. A track's file hangs off a version exactly as a film's does, which also covers the same album in two formats. Shows follow the same shape: show → season → episode through `parent_id`.

**Choices made while building.**
- One database connection, so every write is serialised. A separate read pool is deferred to M1, when library size makes it matter.
- Until setup is finished the server answers only the PC it runs on (decided from the real connection address, never from headers). Other devices get a short "setup is not finished" page. The health check is the one exception.
- Sign-in uses a cookie without the `Secure` flag, because the server must work over plain HTTP at home. It is `HttpOnly` and `SameSite=Lax`, and every write must also carry a header that only our own page sends and must not come from another origin.
- Wrong passwords: after 5 failures from one address within 10 minutes, further tries from that address are refused until they age out. Kept in memory, so a restart clears it.
- A file that has disappeared is marked missing, not deleted, so its watch progress survives a drive that is unplugged for a while.
- Symbolic links in a media folder are not followed by the scan, and file reads go through `os.Root`, which refuses any path that leaves the library folder.
- The scan in M0 lists files only. Reading each file's details with ffprobe starts in M1, as the plan says, so M0 ships no ffmpeg.
- The web app in M0 does not use Huma or sqlc yet. The M0 API is a dozen hand-written routes and a dozen queries; both tools arrive in M1 with the library, where the API and the queries grow. Nothing in M0 has to be rewritten for that.
- The player reports three things it can detect by itself: a file that will not play, a file with no picture, and (in Chrome) a file whose sound is not being decoded. Each shows a plain message and lands in the support bundle.
- The support bundle holds the program version, counts of files by type, the names of files that failed to play, and recent log lines with addresses and anything token-like removed. It never lists the whole library.
- Home addresses shown to the owner: private (home-network) addresses first, then any other non-loopback IPv4 address.

**Checks and where they run.**
- Here and on every push: Go tests, a build for six platforms with cgo off, and a keyboard-only browser test in Chromium against a plain-HTTP network address.
- On a Windows machine at GitHub: the Go tests, and the built program starts, serves the web app and answers.
- On a Mac at GitHub: the Go tests, and the same browser test in Safari's engine.
- ARM Linux at GitHub is only free for public repositories, so that check starts when the repository is public.
- While the repository is private these extra machines run only for release tags, on request, or when a commit message contains `[all-os]`.

## 2026-11-11: M1, slice 1 — recognising names

**The owner's M0 check passed** on a Windows PC: setup, play and resume worked. The support bundle showed one false alarm: the "no sound" note appeared on a file that most likely has no sound track. From M1 the note is only shown when the server knows the file has sound.

**The name recogniser** (`internal/naming`) is a pure function from a path to "film, title, year" or "episode, show, season, episode". It is tested two ways:

- *Conventional names:* 52 film titles and 32 show titles, chosen to be awkward (numbers, years, punctuation, words such as "Web", "French" and "Limited" that also appear as technical tags), each run through the folder layouts Plex and Jellyfin recommend, the names Radarr and Sonarr write, and plain release names. 872 paths, the right answer known by construction. Result: 872 of 872. The plan's 97% target is enforced on this set.
- *Independent torture set:* 744 names with answers written by the authors of two other parsers (guessit, LGPL-3.0, and PTT, MIT; see `internal/naming/testdata/README.md`). Result: 605 of 744 (81.3%). The test fails if this number drops.

**Where this departs from the plan.** The plan asked for about 1,500 independently labelled names at 97%. The independent sets that exist are built to break parsers: reversed text, scrambled file names, mixed languages, and conventions where those parsers and we reasonably disagree (they drop "Part III" from "The Godfather Part III" and "US" from "The Office US"; we keep both, because the lookup in M1 needs them). Reaching 97% there would mean re-implementing guessit. The target is therefore held on conventional names, the independent set is kept as a ratchet, and the real test is the owner's own library: the list of files M1 could not identify.

## 2026-11-11: M1, slice 2 — the library

**What exists now.** The scan turns paths into films, shows, seasons and episodes. ffprobe inspects each file once and what it reports is stored (length, every picture, sound and subtitle track, with the profile, level and HDR fields later milestones need). The home screen has Continue Watching and Next Up; there is search, a page per show, and a mark on files this browser cannot play.

**Choices.**
- *Moved and renamed files* are recognised by size plus a hash of the first and last 64 KB, read once when a file is first seen (at most 128 KB per file). A file found under a new path whose old path is gone keeps its item, so it stays watched. A different file under an old name is a new item.
- *Shows are matched by title*, ignoring case and punctuation, so `Good Show`, `good.show` and `Good Show (2015)` in three folders are one show. Two different shows with the same title would be merged; online lookups (slice 3) are what can tell them apart.
- *Two copies of one film* (same title and year) are two versions of one item. The largest plays; choosing between them comes with M3.
- *Trailers, samples and extras* (by folder name or file-name suffix, following the Plex and Jellyfin conventions) are not listed.
- *Next Up*: for each show, take the episode watched most recently. If it is unfinished it belongs to Continue Watching. If it is finished, the next unwatched episode after it is next, across season boundaries. Specials are never next.
- *"Can this browser play it?"* is `internal/playback.Decide`, a pure function with table tests: what ffprobe stored and what the device reports go in, a yes/no/unknown with reasons in plain words comes out. This is the function M3 extends; M1 only asks about playing the original file. The browser reports what it can play by being asked (`canPlayType`), once per visit. One correction is applied on the server: Firefox claims MKV but reads the whole file before playing.
- *The sound track that counts* is the default one unless it is a commentary; a film with a Dolby commentary and an AAC main track is playable.
- *Without ffprobe* the answer is "unknown": nothing is marked, and the player falls back on noticing problems while playing. With ffprobe, the "no sound" note is never shown for a file that has no sound track (the false alarm from the owner's M0 check).
- *Search* quotes every word typed and matches it as a prefix, so nothing typed can act as search syntax.
- *Sidecar subtitles* (`Film.en.srt`, `Film.no.forced.srt`) are recorded with language and forced flag; they are used from M3.
- *The pinned inspector*: jellyfin-ffmpeg 8.1.3-2. The Windows download now contains `ffprobe.exe` beside the program, fetched in the build and checked against a fixed SHA-256 (`packaging/ffmpeg.env`), with its licence text and a link to its source. `ffmpeg.exe` joins it in M3, when conversion needs it. On macOS and Linux the program uses an `ffprobe` it finds beside itself or on the PATH.

**Still to do in M1.** Online posters and descriptions (needs the owner's TMDB key and that site allowed in the build environment), reading NFO info files, the 50,000-item speed targets, a separate pool of read connections, generated API description and database code, and the check against the oldest supported browser engine.

## 2026-11-11: M1, slice 3 — posters and descriptions

**What exists now.** With a TMDB key saved, films and shows get their proper title, year, description and poster, and episodes get their names. The owner pastes the key into a settings card; a switch turns lookups off.

**Choices.**
- *Either TMDB credential works*: the short API key or the long read-access token. The settings card asks for the short one.
- *The key lives in the database on the owner's PC.* No call returns it, the support bundle never holds it, and errors from the lookup code never include the address that carried it. It is not in the repository or in any download. Whether TMDB's terms allow shipping one shared key (as Jellyfin does) is still unread; until then each install uses its own.
- *Only titles and years are sent*, taken from what the recogniser read. A test checks that no path, file name or release tag goes out.
- *Finding nothing beats finding the wrong film.* A hit must have the same title, ignoring case, accents, punctuation and "&"/"and", against either the title or the original title. With a year in the file name the hit must be within one year of it. Without a year the best-known hit with that title wins. So `The Office` with no year becomes the 2005 one; a folder named `The Office (2001)` gets the British one.
- *A `{tmdb-603}` tag in a folder or file name* names the film or show exactly and skips the search.
- *Nothing is asked twice.* Found and not-found are both remembered. A refused key or an unreachable TMDB stops the round and changes nothing, so it resumes later.
- *The scan matches on its own key*, the title as the file names it, stored beside the item. The shown title can then change to TMDB's without the next scan thinking the files are new.
- *Search finds a film under both names*, TMDB's and the file's.
- *Posters* are stored in an `artwork` folder beside the database and served only to signed-in devices. The route takes an item ID; the file name comes from the database.
- *The lookup client can only talk to TMDB's two sites*: addresses are built from two fixed bases, redirects are refused, poster paths from TMDB are still pattern-checked, and answers are size-capped.
- *Rate*: at most 10 requests a second, one at a time.
- *What was not found online* is listed in the support bundle (titles as read from file names), which is how the recogniser gets improved from a real library.
- *Tests* run against answers recorded from the real TMDB (`internal/metadata/testdata`), so they need no network. One test talks to the real service and runs only when asked.

**Build environment.** A separate cloud environment for this project now allows TMDB's two sites, with the owner's read-access token saved on it and added to requests on the way out; no key is in the repository or in this session.

**Still to do in M1.** Reading NFO info files, the 50,000-item speed targets, a separate pool of read connections, generated API description and database code, and the check against the oldest supported browser engine.

## 2026-11-11: M1 finished

**Local information wins.** The scan reads Kodi-style info files (`Film.nfo` or `movie.nfo`, `tvshow.nfo`, an episode's own `.nfo`) and pictures beside the media (`poster.jpg`, `folder.jpg`, `Film-poster.jpg`). An item named by an info file keeps that title, year and description; an online lookup only fills what is missing. A local picture is served straight from the library and is never replaced by TMDB's. Info files are read through the library's root, so one linked from outside the library is not read, and files that are not XML (some hold only a web address) are ignored. An info file is read once; later edits to it are not picked up yet.

**Reading while writing.** The database now uses a few connections. Every transaction takes the write lock at its start and waits its turn, so pages keep loading during a long scan and two writers queue instead of failing. A test holds a write open and checks that a read goes through and a second write waits, then succeeds.

**Speed at 50,000 files**, measured on the four-core build machine with empty files laid out as 2,000 films and 400 shows of 120 episodes:

| | Target | Measured |
|---|---|---|
| First scan (finding and recognising) | 10 minutes | 11 seconds |
| Unchanged rescan | 60 seconds | 1.3 seconds |
| First screen, 95th percentile | 100 ms | 40 ms |
| All films / all shows / one show / search | none set | 93 / 24 / 7 / 7 ms |

Inspecting files with ffprobe is separate and runs in the background after the scan: 12 ms per small local file here with four at a time, so roughly ten minutes for 50,000, and longer for large files on a network drive. The library is usable while that runs; marks appear as files are inspected. The plan's "under 10 minutes including probing" is therefore met for the scan and only borderline for inspection. A smaller version of the test (3,000 files) runs with every test; `LM_BIG=50000` runs the full size.

Getting there needed three things: each episode now stores its show directly (schema 4), the Next Up query became two short indexed steps, and the scan refreshes SQLite's table statistics when it adds files. One index I added first made things slower by tempting the planner to start from the files table; it was replaced by a narrow one.

**Malformed IDs.** A test puts traversal strings, over-long values, wrong-case IDs and injection attempts where an ID belongs on every route that takes one; all are refused and none crashes.

**Not done, and why.**
- *The check in the oldest supported browser engine (Chromium 87).* The web app is built for that target, so its syntax is down-levelled, but loading it in a real Chromium 87 was blocked: downloading and running that old browser build was refused by a safety check in the build environment. It needs the owner's decision (allow it here, or run it at GitHub).
- *Generated API description and generated database code (Huma, sqlc).* The plan listed these so that the web app cannot drift from the server and SQL is checked before it runs. Today that risk is covered differently: every query and every call the web app makes is exercised by tests against a real database and by the end-to-end browser test. Adopting the two tools now would mean rewriting working, tested code for no change the owner can see. They are deferred until the API has outside consumers to keep in step with, which is M5.

## 2026-11-11/12: M2 — install and safe updates (built while the owner was away)

**What exists now.** A Windows installer, an icon beside the clock, start with Windows, and updates that install themselves, back up first, and undo themselves if the new version does not start. The owner can also go back to the earlier version with one button.

**The order of an update is fixed** (`internal/update`, orchestrated in `cmd/localmedia/updater.go`):

1. Find a newer release; download its package.
2. Check the package against the release's own SHA-256 list. A package that does not match is deleted.
3. Unpack it beside the installed files without touching them. Anything but plain files in one folder is refused.
4. Back up the database.
5. Stop the server, then swap the files. Every replaced file is kept as `name.previous`. A running program can be renamed on Windows, which is what makes this work without a helper program.
6. Start the new version and watch for it to answer with the new version number.
7. If it stops straight away or does not answer within a minute: put the files back, restore the database backup, start the earlier version again, and record why in plain words.

**Proved by a test that updates the real program** (`cmd/localmedia/update_e2e_test.go`): it builds three versions, serves them from a stand-in release page, and goes v1.0.0 → v1.1.0 (good) → back to v1.0.0 → v1.1.0 → v1.2.0 (a build that cannot start, undone by itself). After every step the same sign-in still works and the watch progress is still there. It runs on Linux, Windows and macOS.

**Choices.**
- *Only plain releases update.* A version that is not of the form `v1.2.3` (every build from a branch) never looks for or installs updates.
- *Automatic by default, never while someone is watching.* A check 20 seconds after start and every 12 hours. An update installs by itself only if the owner has left that on, nothing has been streamed for 15 minutes, and that exact version has not already failed once.
- *Going back restores the database backup only if the update changed the database's layout.* Otherwise the earlier version reads the database as it is, and nothing watched since the update is lost.
- *Downloads may only come from GitHub's hosts*, over HTTPS, and a redirect to anywhere else is refused.
- *No signature check yet; this departs from the plan.* The plan says updates are signature-checked. Today an update is trusted because it was downloaded over HTTPS from this project's release page and matches that release's checksum list. That protects against a damaged or swapped download, but not against someone who has taken over the GitHub account. A separate signing key would close that gap; it has to be created and stored as a repository secret by the owner, because the build environment cannot create or read repository secrets. Until that exists, automatic updates rest on the GitHub account's own security.
- *Per-user install.* The installer needs no administrator rights and puts the program in the user's own Programs folder, so updates need none either. The single exception is the firewall rule: Windows asks once, during install. If the owner says no, the install still succeeds.
- *The data folder is never the installer's business.* It is somewhere else, the installer does not list it, and uninstalling leaves it. The loose program from M0/M1 used the same folder, so the installed program simply carries on with the same library and watch history.
- *The packaged Windows program has no console window.* Its sign of life is the icon beside the clock, with Open, Start with Windows, Check for updates and Quit. Problems that stop it from starting are shown in a message box.
- *Start with Windows* is one value under the signed-in user's own Run key. No service: a service cannot see mapped network drives.
- *No tray on macOS or Linux*: the library used needs C code on macOS, which would break building every system from one machine.

**Blocked on the owner.**
- Updates download from the project's release page, which only answers without a login once the repository is public.
- Publishing a release means pushing a version tag, which is outside the one branch the build environment may push to.
Until both are settled the updater has nothing to fetch; the settings screen says so in plain words.

## 2026-11-12: M3 — plays most things

**What exists now.** A file a device cannot play as it is no longer stops at "this browser cannot play this file". If its picture is one the device can show (H.264, HEVC or AV1), the file is repackaged while it plays, and its sound is converted to stereo AAC when the device cannot play the sound either. The picture is never touched in this milestone. Sound tracks and text subtitles can be chosen in the player, the choice is remembered for the show (or the film), each viewer has their own language preferences, and a panel under the player says in one sentence what is being done and why.

**How it works** (`internal/playback` decides, `internal/hls` does it):

1. The decision is still a pure function: play the original, repackage, repackage and convert the sound, or cannot play. 1,890 combinations of file and device are checked against rules that must always hold, plus track-choice cases (commentary, a dub in another language, forced subtitles, a remembered choice).
2. The player is given a list of chunks for the whole film at once, so the timeline is complete and it can jump anywhere. ffmpeg is started at the chunk the player asks for; a jump beyond what it has made restarts it there.
3. **The server cuts the chunks itself.** ffmpeg writes one continuous stream (a fragment per key frame), and the server puts each fragment into the chunk its start time belongs to. Where the cuts are is decided beforehand from the film's real key frames (`hls.FindCuts`), so a chunk holds exactly the same frames whether ffmpeg played through to it or was started there.

**Why the server cuts, which is a change from the first design.** The first version let ffmpeg's own chunk writer do the cutting, with a list that assumed a cut every 6 seconds. Tests against the real ffmpeg showed two faults: a run started after a jump wrote its times from zero and a different header, and its chunks began at whatever key frame was nearest, up to several seconds from where the list said. A player trusts the list for the first chunk it fetches, so after resuming or jumping the whole timeline would have been off by that much: subtitles out of step and resume positions wrong. Cutting on known key frames makes the list exact. `TestEveryChunkBeginsWhereTheListSays` checks every chunk both ways, with copied and with converted sound, on a film with irregular key frames.

**Choices.**
- *Finding the key frames.* An MKV file carries its own list of key frames (the list players use to jump around); the server reads it directly, which takes one small read (`internal/hls/cues.go`). For other files, or an MKV whose list is missing or lists only one key frame in many, ffprobe is asked to jump to every sixth second and report the key frame it lands on. 1,200 such jumps took 0.1 seconds on a fast disk; on a slow hard disk a long film may take several seconds, once. Either way the result is kept in the database (`cuts`), tied to the file's size and date.
- *One second is added to every time ffmpeg writes.* Sound often starts a few hundredths of a second before zero, which the chunk format cannot express. Players only use the differences, so it is invisible; it is the same in every run.
- *The app's own player (hls.js) is used wherever it can run, except on Apple devices*, which play chunk lists themselves and always have. The end-to-end test found that the test browser (a recent Chromium) has started to play chunk lists itself; that path is new and untested by this project, so it is not used.
- *One run's chunks are never mixed with another's*, and a restart deletes the earlier run's. Disk use per viewer is bounded: ffmpeg is made to wait when it is 50 chunks ahead, and chunks more than 20 behind the viewer are deleted.
- *Stopping.* Leaving the player tells the server, which stops ffmpeg at once. If the browser simply vanishes, ffmpeg is stopped after 75 seconds without a request and its chunks deleted. Signing out stops everything for that sign-in. At start, anything a previous run left behind is deleted.
- *Chunk addresses need no cookie* (phones and TVs fetch media with players that do not send one). They are reachable only through a random 128-bit token, die when their sign-in is signed out, and one sign-in can hold at most six films open.
- *Subtitles are text only.* Files beside the video (.srt, .vtt) are converted by the server itself, whatever encoding they were saved in. Tracks inside the video are taken out by ffmpeg, sent to the browser while that happens, and kept for next time. Taking a track out means reading the whole file once, so on a long film the first use can lag behind a jump far ahead; the second use is instant. Picture subtitles (as on discs) and styled ones are M4.
- *If the preferred sound track cannot be reached* (no converter on this PC, or the device cannot play repackaged video), the film plays with its own main track instead of not playing.
- *ffmpeg.exe is now shipped* beside ffprobe.exe, from the same pinned build. The download grows accordingly. Linux and macOS test machines fetch the same version, checked against a fixed checksum, and a test that needs the converter fails rather than being skipped there.
- *The page's security header* now allows media and helper scripts from `blob:` addresses, which is how hls.js hands video to the browser. Nothing else was loosened.

**Departures from the plan, and what was not done.**
- *No second player (mpv) in the tests.* The plan asks for headless mpv to play every test stream. mpv is not available in the build environment. In its place every produced stream is decoded from end to end by ffmpeg with errors fatal, which catches a broken stream but is not an independent player.
- *The stricter numbers are checked on made-up films, not a library of real ones.* Picture and sound start within 50 ms at the beginning of a stream and within 100 ms at the start of any single chunk (sound comes in frames of about 23 ms and is not cut at exactly the same instant as the picture). Frame counts are compared exactly, which is stricter than the plan's "duration within 0.1 s".
- *Built with a different ffmpeg than is shipped.* The build environment has ffmpeg 6.1; what ships is jellyfin-ffmpeg 8.1.3. The tests at GitHub run on the shipped version on all three systems.
- Still open from M1: the Chromium 87 check, and Huma/sqlc.

## 2026-11-12: M3 — what an independent review changed

Before the first release, the M3 code was read by seven independent reviewers, each looking at one area, and every finding was then tested by a second reviewer who tried to disprove it. 31 findings held. Three fixers, each owning separate files, repaired them, and their work was checked again. This entry records the decisions those repairs brought with them.

**The converter (`internal/hls`).**
- *A chunk is filed by when its first picture is shown, not by when it is decoded.* In films whose frames are stored out of order (x265's usual output, many Blu-ray copies) or unevenly timed, the two differ, and every chunk was filed one key frame late.
- *TV recordings (MPEG-TS) are read through once for their key frames.* They carry no list of key frames and jumping in them does not land on one, so the quick search found nothing and such files did not start. Reading through is as slow as the disk (a minute or more for a long recording on a hard disk), happens once, and is kept. Their clock starting hours in is now tested.
- *No chunk may be longer than a minute.* A list with one in it means the key frames were not found; the film is then cut every few seconds on its own clock instead, which plays but is less exact after a jump. Such a list is never kept.
- *A film does not wait for a long search.* Play waits at most 20 seconds for the cuts, then starts with the plain list. The search carries on for up to 20 minutes and the next Play uses what it found. A search that fails is not tried again for 30 minutes.
- *AAC sound passed on from a TV recording is rewrapped* (`-bsf:a aac_adtstoasc`); without that the converter stopped at the first chunk.
- *A jump to where the sound has already ended* (sound shorter than picture) restarts with the picture only, and the player keeps the header that has sound.
- *A clip cut out of a longer film without re-encoding* keeps frames from before its start that must be sent but not shown. Every time is moved later by that much (`Grid.LeadMs`) so none is below zero, the player is told to begin after them, and the server moves the subtitles by the same amount (`?shift=` on the subtitle address).
- *Every run of a film is made to agree with the header the player already has*, since a player keeps the first header it was given.
- *Restarts, closing and the idle check no longer trip over each other.* A second jump during a restart waits for it; a session closed during a restart leaves no converter running; a request the viewer has given up never moves the converter. A request that was overtaken is answered "try again in a second" (503), which players do, rather than a refusal (409).
- *Folder names stay out of what the converter says.* Its error text names the film's file, never the folder, in the log and in the support bundle.

**The server and the decisions (`internal/server`, `internal/playback`).**
- *Database schema 6*: what each signed-in device says it can play is kept (`device_reports`), so a page left open across a restart or an update still gets files converted for it; the pick of sound track and subtitles is kept as a pick, not only as two languages; each track's four-letter codec label is kept (`streams.codec_tag`).
- *Remembered choices.* Within a show the remembered track is used where an episode has the same layout; otherwise the language and kind (commentary, forced, for the hard of hearing) decide. Forced subtitles no longer count as "subtitles on".
- *A file with several sound tracks is sent as it is only when there is no doubt which one the browser will play* (one track, or the wanted track is first and is the one browsers pick). Chromium ignores the "main track" mark in MKV files, which had played the wrong language.
- *10-bit H.264* plays as it is where the browser says it can (Chromium does; Safari and Firefox do not). *WebM* is told apart from MKV and sent with its own type. *HEVC labelled "hev1"* in an MP4, which Apple devices refuse, is repackaged for them (the label is corrected on the way).
- *A file that does not say how long it is* is answered "cannot be repackaged", with that reason, instead of being given a list one second long.
- *Subtitle files beside a film have an address that survives a scan* (derived from the file's name, not from a counter).
- *Helper programs are shared and limited.* However many requests ask for one subtitle track, ffmpeg reads the film once; at most two subtitle jobs and two key-frame searches run at a time. A subtitle taken out of a film is kept only if the whole copy was written (a full disk used to leave half of one, served from then on).
- *Chunk addresses and stream links end when their sign-in runs out*, not only when it is signed out.
- *A second copy of the program stops before it touches anything.* It used to delete the running copy's chunks before noticing the port was taken.

**The web player.**
- *A film starts without waiting for its subtitles*: tracks are switched on once the film is playing. A subtitle track still being taken out of a long film used to hold the first frame.
- *"This device cannot show the picture" is judged after three seconds of playing* for repackaged films, since an iPhone reports the picture's size late; the false warning there is gone.
- *Changing the sound twice in a row keeps the place*: requests are numbered and only the newest answer is used; the session opened for an answer that is not used is stopped.
- *A page the browser only puts aside* (the back/forward cache, or leaving Safari and coming back) keeps its film open; pages that never return are covered by the 75-second idle stop.
- The browser test grew from 15 steps to 20 and now covers each of these.

**The second check.** Each set of repairs was then checked by a reviewer who had not written it. All but one repair held (the one that did not, sound from TV recordings, needed the server to tell the converter what it was passing on, which the joining commit added). The check found 13 further faults, most of them small, and a repair round fixed those in the server and the page: a change of sound alone is no longer remembered as a wish about subtitles; a file is called WebM by what is inside it, not by its name; a device's report is kept in memory when it cannot be written down; the program's own folder stays out of the log; Safari's claim to play 10-bit H.264 is not believed (it shows no picture). The repairs to the converter from this round are **not in**: the helper making them was stopped early to save the owner's usage, and what it had committed failed at GitHub (one test on the shipped converter, one on Windows), so the converter is as it was after the first round of fixes, which passed on every system.

**Not done.** Nothing here has run on a real iPhone or in Safari itself, only in Safari's engine on the macOS test machine; the owner's checklist is the first real test. Two copies started on purpose with different ports on the same data folder are still not caught.

**Known and not yet fixed** (found by the review's last pass, which looked for what the first seven reviewers had no brief for; each was confirmed by a second reviewer; none stops ordinary use):
- A read error or a cut-short file in mid-film is taken for the end of the film: chunks after it answer "not found", nothing is logged, and there is no fresh try when the file is back (a network drive that drops out). Medium.
- A TV recording whose clock jumps forward part-way stops at the jump. Medium.
- The automatic update can restart the program under a viewer: "nobody is watching" is checked once, before the download, and counts only chunk requests (not a film sent as it is). Medium. To fix before the second release, which is the first one that installs itself.
- When the converter dies between two pieces, the half-written chunk is served as whole and a few seconds are skipped silently. Low.
- A converter that hangs is not noticed or replaced. Low.
- A subtitle file beside a film in .ass/.ssa/.sub form saved in an old Western European encoding loses its lines with accented letters, and that result is kept. Low.
- The installer and uninstaller stop only the program itself; a subtitle or key-frame helper still running can block replacing ffmpeg.exe. Low (reasoned, not run on Windows).
- A forced end leaves temporary files that nothing removes (cache/subtitles/making-*.tmp; the chunk folder if the program is never started again). Low.
- Two versions of one film: the list judges the largest file while Play opens the first one found, so the list can say "plays" for a film that Play then refuses. Low.
- Three small faults in the converter that the second check found, whose repairs were taken out again (see above): when a player asks for the header and a chunk at the same moment at a point where the film's sound has already ended, one of the two can fail and has to be asked for again; a film whose key frames are more than a minute apart is cut every few seconds instead of at its key frames, so jumping in it is less exact; a jump given up while the converter is being stopped can leave that run's chunks on disk until the film is closed. Low. The repair attempts are in the local history of the session that made them (branch `fix/hls-r2`) and were not pushed; the Windows failure was `TestClosingDuringAJumpLeavesNothingRunning/a_seventh_film_is_opened`.
- For a clip trimmed without re-encoding (see above), the saved position is a few seconds off between a device that gets it repackaged and one that plays it as it is.

## 2026-11-12: Release v0.3.0, and how versions are published

The commit for v0.3.0 is **c4c470d** ("Let a release made by hand on GitHub get its files; refuse to release a marked commit"). Its code passed on every system as commit 70dc372; c4c470d adds only a change to the release step.

The session that built it could not publish it the planned way: its access to GitHub allows pushing the working branch and nothing else, and pushing the tag was refused ("403"). That limit was not worked around on the session's own decision. The owner was asked and chose to let the project's own checks do the publishing, so there are now three ways a version gets published, all of which test the commit on every system first and publish only if everything passes:

1. *By commit message.* The newest commit pushed to the working branch says `[release vX.Y.Z]` in its message. That commit must hold `docs/release-notes/vX.Y.Z.md`, must not hold `packaging/NOT-FOR-RELEASE.txt`, and the version must not exist yet (a later commit that only quotes an old message publishes nothing). It is tested on every system and the release step then makes the tag on it. A run that publishes is not cancelled by a later push, but nothing should be pushed to the branch until it has finished. The decision is made by `packaging/release-plan.sh`, which can be run by hand to see what a message would do.
   Only the newest commit can be published this way. The first attempt named an older, tested commit to be published from a branch whose newest commits held unfinished work; every test passed and GitHub then refused the tag ("403, Resource not accessible by integration"). A probe showed why: the checks may tag the commit they are running on, but not an older commit whose checks file differs from the running one (GitHub wants a permission for that which checks cannot have). So when the branch holds unfinished work, that work is taken out for one commit (a revert), that commit is published, and the work is put back in the next commit.
2. *By tag*, pushed from somewhere that may push tags.
3. *By a release made on GitHub's page*, which makes the tag: the release step adds the files and the notes to it.

One fault was found and fixed on the way to this commit: which film is closed when a sign-in opens a seventh was decided by clock time, which ties on Windows (its clock moves in steps of several milliseconds); it is now decided by order of use.

**v0.3.0 was published on 2026-11-12** by commit message, from a commit whose code is line for line the code that had passed on every system. Afterwards the updater's own code was run against the real release (`LM_LIVE_UPDATE=1 go test ./internal/update -run TestLive`): it is offered v0.3.0, the download matches the release's checksum list, and the package unpacks with every file in it. The ARM Linux check failed in that run on a test that looked at an update's result a moment too early (the new version answers before it has noted that the update went well); the test now waits. ARM does not gate a release.

Installed copies only update themselves from the *second* release on. See "Known and not yet fixed" above for what to repair before that one.

## 2026-11-12: M4 — started, not finished (stopped to save the owner's usage)

The design is `docs/design/M4.md` (three independent designs, three judges, one synthesis), with measured speeds in its section 8. Three parts were built by helpers, each in its own branch, and are merged into the working branch **after** the commit meant for v0.3.0 so that they are not lost; none of it is in v0.3.0, and `packaging/NOT-FOR-RELEASE.txt` makes the release step refuse any commit that holds them:
- *The picture converter* (`internal/hls`: `lattice.go`, `facts.go`, `abilities.go`, `Spec.Convert`). Nothing calls it yet. Its two independent checks were stopped before they reported.
- *The decision rules* (`internal/playback`: `DecideFor`, `Want`, `Limits`, the five rungs, `StepDown`). `Decide` is a wrapper that gives M3's answers, so nothing changes yet. Its check finished and found four medium faults that are **not repaired**: a wish for a lighter picture is treated as a demand, so a step after "PC too slow" can refuse a film that would play; a rung never measured is trusted even when a lighter one is recorded as too slow or the PC is already converting; the connection lesson (4 Mbit/s) rules out both 720p rungs (ceiling 5 Mbit/s); `StepDown` writes the viewer's sentence before the outcome is known.
- *Open in another player* (`internal/server`, the page, the browser test; routes `open-local`, `handoff`, `handoff.xspf`). It is reachable, starts a program on the PC, and has **not been independently checked**: do that (security first) before any release that contains it. The Windows launcher has never run outside the test machine.

Next for M4, in the design's order: repair and check the three parts above; wire the planner and converter into Play and the page (slice 2); sizes, HDR, deinterlacing (3); speed table and benchmark (4); burned-in subtitles (5); devices, lessons and stepping down (6); the hardware test (7); drawn subtitles (8); checklist and status (10).

## 2026-11-12: M4 — Play converts pictures (slice 2); what the checks of the first three parts found

Work was taken up again the same day (the owner: "as many helpers as before"; the shipped converter may be run in the cloud container; versions are published by commit message, see the entry on v0.3.0).

**Merged since the entry above**
- *The decision rules, repaired* (`m4/planner-2`): a wish for a lighter picture is a wish, not a demand; a setting is never trusted as faster than a lighter one was measured; the cap after a slow connection is read off the ladder so that a setting always meets it; the sentence for the viewer is written from what really changed (`Replan`, `Outcome.Notice`). A second check of these repairs is running.
- *Four server faults from the M3 review* (`fix/server-gaps`): old-encoding `.ass`/`.ssa`/`.sub` files keep every line; a subtitle that cannot be made is an error, not an empty success; a film kept as several files is judged and played from the same copy; the place a viewer stopped is saved in the film's own time. Eight small further points from its check are being repaired.

**Slice 2: Play is joined to the picture converter** (`internal/server/convert.go`, `handlePlay`, `judge`, the page)
- What the converter can do is asked of ffmpeg once, in the background, when the program starts. A request that needs the answer waits for it; if asking fails it is asked again after a minute.
- Play decides with how many pictures the PC is converting *for other sign-ins* (`hls.Manager.Converting`): a viewer's own earlier film is about to be closed and must not push their next play a setting down. The lists decide as if the PC were idle, so a film is not marked unplayable because someone else is watching.
- The facts about a film's picture are kept in memory for now, one look shared by simultaneous Plays. They move to a table with the rest of schema 7 (slice 6).
- A film faster than 30 pictures a second is converted at half its rate on the one setting that says so (rung 4), and cut by the halved rate's clock.
- A capability report without a word about sizes above 1080p comes from the released page and is read as that version read it (what the device plays, it plays at any size). The new page asks the device (`mediaCapabilities`, 4 seconds at most; no answer means the field is left out, not "nothing").
- The server no longer hides "plays chunks" from a device's report when the PC has no converter; the decision is told the PC has none and names the PC in its reasons.
- The Play answer carries the whole decision. `TestThePageKnowsEveryFieldOfTheDecision` holds its field names against `PlayPlan` in `web/src/api.ts`.
- Not yet, and said plainly to the viewer where it bites: HDR is not turned into normal colour (an HDR film that needs converting is refused with that reason until slice 3); nothing is measured, so the safe settings are used (slice 4); subtitles are not put into the picture (slice 5).

**What the two independent checks of the picture converter found** (being repaired on `m4/hls-2`; nothing here is in v0.3.0 except where said)
- With the shipped converter, sound passed through beside a converted picture lands in the wrong chunk where the picture stands still for seconds; the acceptance test for it fails on 8.1.3 every time. A picture that stands still for more than about ten seconds loses or misplaces its sound on both converters.
- The shipped converter reads far slower than asked when frames are far apart (`-readrate` behaves differently in 8.1.3).
- Sound that runs on a minute and a half or more after the picture: the last chunk cannot be made.
- **Also in v0.3.0:** a film whose key frames are very far apart (one key frame in 90 seconds in the test) cannot be repackaged at all; the converter stops with an answer that says nothing. Such files are rare (screen recordings, some camera files).
- Smaller: a jump that was given up still moves what the converter goes by; a run the cutter ends gives no reason; `PictureFacts` misreads where a Matroska file ends when its clock starts late.

**What the check of "Open in another player" found** (being repaired on `m4/handoff-2`): the request's Host is not checked, so a page under a foreign name that resolves to the PC could start the PC's player (and, before setup, claim the server: that part is older than this slice); nothing limits how often the player is started. The Windows and macOS launchers have still never run outside a test.

**Decisions waiting on the lead** (from the planner's repair): one speed row serves every film up to 1080p, so a small film is judged by a full-HD figure; for a film that already fits 720p the ladder's order is not the order of work. Both go to slice 4, where the speeds are measured.

## 2026-11-12: The owner's PC is a laptop with an NVIDIA RTX 3060 and an Intel Core i7

The owner answered the question that the M4 design left open ("graphics card and processor of the server PC"). What changes:

- **NVIDIA's encoder first, Intel's second, AMD's last.** The design had the three side by side. This PC has the first two (a laptop of this kind has Intel graphics beside the NVIDIA card); AMD's cannot be tried by anyone and stays a line in the command builder with a test of its arguments.
- **Decoding and colour conversion on the graphics card move from "deferred" to "designed now, switched on only after the owner's test passes".** The measured weak spot of the software path is the 4K HDR film: decoding it is what costs (3.7x on four processors before anything else is done). That is exactly the work this PC's card takes over. The shipped converter has what it takes (`cuda` and `qsv` decoding, `scale_cuda`, `tonemap_cuda`, `bwdif_cuda`, `overlay_cuda`, `h264_nvenc`, `h264_qsv`: read from the pinned build's own lists).
- **Nothing of this can be run where the app is built or at GitHub.** The only machine with the card is the owner's. So the hardware test is built first as a *report*: it tries each path on a generated clip, changes nothing about how films are played, and writes what worked, how fast, and what the driver said into the support bundle. The paths are switched on from what those reports show.
- **A laptop sleeps.** Idle, it goes to sleep with a film still being sent to a phone, because Windows does not count sending as use. The program will ask Windows to stay awake while someone is watching (the definition of "watching" is the one the update fix introduced). Closing the lid is a Windows setting the app must not change; the checklist says where it is.
- **The owner's bundle of this date came from a test build of 11 November, not v0.3.0** (schema 4, version shown as the branch name). Test builds refuse to update themselves, by design, so v0.3.0 has to be installed by hand once. Nothing in that bundle is committed anywhere.

## 2026-11-12: The server repairs, second round; what the other systems said once they ran again

**Merged (`fix/server-gaps`, final).** An independent check of the first round found eight further points; six are repaired, two are left and listed below.
- Subtitle files in two bytes a letter (UTF-16) are recognised by the server with or without the mark at their start, and for the kinds ffmpeg converts they are handed to ffmpeg as text on its standard input. A subtitle *file* in which no caption is found is an error, never an empty success; an empty track *inside* a film is still kept.
- An `.srt` or `.vtt` file is judged UTF-8 or old Western European by counting, so one stray byte no longer spoils the whole file.
- "Needs chunks but does not say how long it is" is one rule (`withLength`) shared by the lists and Play, applied before Play falls back to the film's main sound. Converted pictures go through it as well. Whoever changes how Play decides must keep both calls going through it, and keep Play's fallback plan the one `judge` ranks by.
- Play and the remembering of a pick skip a copy that is gone from the disk when another copy is there; the lists do not open files and may describe the missing copy until the next look at the library.
- **Play's `durationMs` is the length of the timeline of the player the answer is for** (the film's length plus `clockAheadMs`). For nearly every film the two are the same. Anything new on the page that reads it must know.
- Kept copies of subtitles made by v0.3.0 are not used again (their names lack the `-r2` at the end); any later change to how kept copies are decoded must change that ending.

**Fixed by the two rounds, from the list under "Known and not yet fixed" above:** old-encoding `.ass`/`.ssa`/`.sub` files; two versions of one film judged and played differently; the saved position of a trimmed clip.

**Known and not yet fixed, added by this check**
- The copy of a film is chosen by the file's main sound, not by the sound the viewer will get: a film may play with its sound converted although another copy has the wanted language as it is. Doing it properly needs the page to say which copy it holds.
- Text in an old encoding other than Western European (Central European, Cyrillic) keeps every line but shows wrong letters, and is kept so.
- The page says nothing when a subtitle fails to load.
- `.sub` files are not offered on the page (their address works).
- "Open in another player" takes the first copy the database gives and does not look at the disk.

**GitHub's other systems** had not run since the M4 parts were merged, because they waited for the Linux job, which one converter test keeps red. They now run on every push (the release rule is unchanged: Linux, Windows and Mac must all pass). First results:
- Windows: everything passes, including installing and uninstalling, after one test of the lead's was taught about Windows line endings.
- ARM Linux: passes (the updater test that read a result a moment early is confirmed fixed there).
- Mac: the Go tests pass except the known converter test, which fails there some runs and not others. In Safari's engine the browser test plays a converted film and jumps in it. It fails later, in "Open in another player": the box with the link does not select its text when the keyboard reaches it. To fix after the security repair of that part (`m4/handoff-2`) is merged, so that the two do not collide.

## 2026-11-12: Updates wait for viewers; helper programs end with the program (`fix/update-install`, merged)

This replaces three entries under "Known and not yet fixed" (the update that restarts under a viewer, the installer and helpers, the temporary files) and changes what the M2 entry says about updates.

- **Who is watching** is one question with one answer (`Server.Watching`): a sign-in that fetched part of a film, a list of chunks, a subtitle, or sent its place in a film within the last 15 minutes, or holds a repackaged film open that was asked for within the last 4 hours. When the database cannot be asked, the answer errs towards "someone is".
- **An update asks that question three times**: before it downloads, after it has unpacked, and at the moment of the restart (after the database backup, which is now made last). If someone is watching it waits, keeps the unpacked version (also across restarts of the program), looks again every minute, and Settings says that it is waiting and for whom. "Install it now" does the same unless the owner, told who is watching, says "Install anyway"; the device the owner pressed on does not count for that try.
- A kept unpacked version is tied to its package's checksum, and the release's list is asked again before it is used.
- **Helper programs** (ffmpeg, ffprobe) cannot outlive the program. Everywhere, the program stops the ones it started when it ends in a way it can catch. On Windows they are also put into a job object that Windows ends with the program however it ends; only helpers are in it, because a new version, the browser and a player opened from the app must outlive the program. The installer and uninstaller stop helpers running from the install folder and wait for the files; they do not use `taskkill /T`, for the same reason. The Windows check at GitHub now starts a busy helper before installing over the top and before uninstalling, and requires that it was stopped and that the installer said so.
- **At start, whatever a forced end left behind is removed** (the chunk folder, half-written subtitles), with or without a converter.

**Known and not closed:** a film opened in the few milliseconds between the last look and the server closing is cut off; two copies started on purpose with different ports on one data folder are not kept apart (no lock file); a helper younger than two seconds when the program is killed on Windows is not yet in the job; a request the owner made and that was put off cannot be taken back short of restarting the program; "Go back to version X" does not name who is watching. None of the Windows-only parts has run anywhere but GitHub's test machine.

## 2026-11-12/13: The owner's usage ran out a second time; what was saved, and where everything stands

About 19:00 UTC on 2026-11-12 every helper stopped in the middle of its work (the usage limit). Nothing was lost:

- **Their code** is in the working branch's history, recorded but not applied (the commit "Keep the helpers' unfinished work safe" says how to apply a branch later): `m4/hls-2` (the converter's sound made to wait for the picture; unfinished), `m4/handoff-2` (the security repair of "Open in another player"; a second check's findings not repaired), `m4/subs` (the subtitle groundwork; checked, mostly repaired), `m4/lessons` (schema 7, devices, lessons, stepping down: server half done but unchecked, page half begun), `m4/play-2` (part of the repair of the Play join), and the converter check's measurements.
- **Their reports** are in `docs/design/M4-open-findings.md` (every problem found and not yet repaired, with its evidence), `docs/design/M4-hardware-research.md` (what the owner's graphics chips can do and how a laptop is kept awake, with sources) and `docs/design/M4-hardware.md` (the design draft for the graphics-card path and the report-only hardware test, with one critic's problems, **not yet revised**).

**The line the next version is made from** (`release-0.3`, merged into the working branch after every change): the first release plus the two finished sets of repairs (`fix/server-gaps`, `fix/update-install`), the checks for every system, and keeping the PC awake while someone is watching. It holds none of the unfinished M4 parts. It is published by making its tree the newest commit of the working branch for one commit, as the first release was.

**Keeping the PC awake** (decided 2026-11-12, built on that line): while a sign-in showed a sign of watching within the last five minutes, the program holds a Windows power request ("system required" and "execution required", with the reason "Local Media: someone is watching a film"). It never asks for the screen to stay on, never changes a power setting, and uses the short rule on purpose: a film paused and left for the night must not keep a PC awake until morning (the four-hour rule that protects a paused film from an update is not used here). It looks every 20 seconds; when the clock has jumped it writes "this PC was asleep from … to …" into the log and takes the request afresh. What it cannot do, to be said in the checklist: closing the lid, the power button and "Sleep" end every request, and on battery many laptops put the request aside a few minutes after their sleep timer. Other systems: nothing yet. There is no switch to turn it off yet.

**Order of work from here** (one thing at a time unless the owner says helpers may run again): read what GitHub's Windows machine said about the update, installer and keep-awake code and fix it; publish v0.3.1 from the release line; then apply the saved branches one by one, each verified on both converters (subtitle groundwork and the "Open in another player" repair first, they collide with nothing; then the converter's sound repair, which is what keeps one test red; then lessons and the Play repair, which touch the same files); then the hardware test as a report, from the revised design.

## 2026-11-13: v0.3.1 is published; three of the saved branches are applied

**v0.3.1** was published by the commit-message rule from the line it was put together on (see the entry before this one): every system passed at GitHub on that exact tree, including the Windows-only code that could not be run anywhere else (the installer and uninstaller stopping a busy helper, helpers tied to the program, and Windows itself listing the request to stay awake while it is held and not after). The live update check then fetched v0.3.1 the way an installed copy does. The M4 tree was put back in the next commit.

**Applied since, each verified here on both converters before it was committed**
- *The subtitle groundwork* (`internal/subs`): a new package that nothing calls yet.
- *The security repair of "Open in another player"*: a request sent to a name that is not the PC's own is refused, the player is started at most a few times a minute. Joined by hand with the update fix (one test sent its request to a made-up name). Safari's engine not selecting the link's text is repaired in the page and waits for the Mac machine to confirm.
- *The converter repair*: sound waits for a converted picture when the sound lasts to the picture's end. The test that failed with the shipped converter passes five times out of five, and the whole converter package passes with both converters, which the helper had not got to verify.

**Still saved and not applied:** `m4/lessons` (schema 7; never independently checked; its kept picture facts must take a new stamp now that the facts hold which sound tracks last) and `m4/play-2` (unfinished). Both touch the Play code that has since been changed by two merges, so they are applied by hand, one at a time.

## 2026-12-23: A jump could wait 15 seconds: ffmpeg's reading limit

**The fault.** In the Mac's browser test a jump to one minute waited 1 to 6 seconds in some runs and 10 to 16 in others (five runs failed on it). ffmpeg was told to read the first 60 seconds of a film at once and the rest at 8 times playing speed. The chunk at one minute is the first one past the fast part, and the server rightly waited for it rather than starting ffmpeg afresh. But the limit in the shipped 8.1.3 breaks down when the computer wakes ffmpeg late from its many short sleeps. How late is too late depends on the film: the test's film keeps its 8 times up to 15 ms late and falls below playing speed at 40; a film without sound is down to 1.5 times at 15 ms; an old DivX kind of film falls below playing speed at 30. The older ffmpeg (6.1.1) does not do this.

**A worse fault with the same cause, in both published versions (v0.3.0 and v0.3.1).** The limit also sleeps through any stretch without frames in full, on any computer. A film with an 80 second gap in its sound, or a picture that stands still for 45 seconds, failed there: "the converter did not produce this part in time". With the repair the longest wait in such films was 1.1 seconds.

**What was measured and what is inferred.** With every sleep of the shipped ffmpeg made 60 ms late on Linux, the same step of the browser test waited 15.8 seconds before the repair and 0.6 after. That the Mac at GitHub does wake it that late is inferred, not measured: its next run has to confirm the repair. The converter repair of 13 November (sound waits for a converted picture) is not the cause: it changed only what ffmpeg is told for a converted picture, and this film is repackaged. Runs with 3 to 6 and with 15 seconds used the same Mac image.

**The repair.** For an untouched picture ffmpeg is no longer told `-readrate`. `internal/hls` keeps the same pace itself, by when it takes ffmpeg's output (`Manager.hold`, `tooSoon`), and never holds back the chunk a viewer asked for or the one after it.

**Checked by someone who did not write it** (some 9,500 answers over 11 made films, both converters, with and without late sleeps, under the race detector): the cause could not be refuted and nothing in the repair had to change. Two older faults came to light on the way and go to the next repair of the converter:
- *Sound that ends well before the picture.* Past that point ffmpeg keeps the rest of the film in memory and sends nothing until it has read to the end; it used to do so at 8 times the film's speed and now does it as fast as the disk allows (7.8 GB within 6 seconds for a very large film). And in Chromium such a film stands still for good where a converted sound ends. "Known and not yet fixed" above calls this case handled; the server does answer, but the page does not play on.
- *A jump that was given up* moves the mark the pace goes by, so the converter runs on to that place unheld and throws away chunks the viewer needs next. (The one-line repair is in `docs/design/M4-open-findings.md`.)

**Not changed: a converted picture** still uses ffmpeg's own limit, and has the same weakness: with sleeps 60 ms late, a 90-second film took 61 seconds with the limit and 1.4 without. A PC that wakes ffmpeg late would fall behind the viewer after the first minute. The same repair will do, but tests of rough treatment use that limit to slow a conversion down and need another way to do it first.

## 2026-12-23: Seeing the app in Safari's engine

The owner's phone is an iPhone, and nothing here can show what Safari makes of the page. So a job called `safari` in `.github/workflows/checks.yml` runs on GitHub's Mac when, and only when, the newest commit's message contains `[safari]` (Mac machines are scarce, and pictures are only wanted when the look has changed). It runs the browser test in Safari's engine and then `e2e/look.mjs`, the camera that photographs every screen, by day and by night. The pictures are kept as a download for 14 days; small copies are also printed into the job's log as text (`packaging/pictures-into-log.sh`), because a cloud session can read a log but not fetch the download. `packaging/pictures-from-log.sh` takes them out again.

What it said the first time (run of 463906a): the browser test passed all its steps, and 63 pictures were taken. Two things came of it:
- *Leaving a film did not save the last few seconds in Safari.* The page sends the place once more as it is left, but does not ask the browser to finish sending it, and Safari drops such a request ("due to access control checks" in its own words). To be repaired with the page's other everyday faults.
- *The screen for a film that cannot be played has to be photographed with another film.* It used an HDR film, which a Mac plays as it is.

It is Safari's engine on a Mac, not an iPhone: the phone's own full-screen player, its touch controls and its memory limits are still only the owner's to check.

## 2026-12-23: What a published version leaves behind is kept as test data

Several pieces of this round change the database and the answers the page gets. An installed copy updates itself over what is on the PC, so each of them could quietly lose what somebody has watched, sign everybody out, or stop another program on the PC that reads the library. Nothing tested that against a real earlier version: the tests started from sample databases written by hand.

`internal/server/testdata/left-by` now holds what v0.3.0 and v0.3.1 really leave behind: their database after three people's devices signed in and watched a few made-up films, and a list of the places, the marks, and the fields of every answer their page asks for. `internal/server/left_by_test.go` starts the present version on it and demands that
- every place, mark and sign-in is there: at once, after two looks at the library, and after another start;
- everything another program on the PC reads from the database is where it was, and its sign-in still works. What it reads may be added to and never changed;
- every answer the older page asks for still has every field, of the same kind. A page that was open during the update keeps running until it is loaded again, so its reports are also tried.

Four faults planted on purpose were all noticed (a field renamed, a length sent as text, a step of the database that loses marks, sign-ins that run out). `GET /api/folders` is left out of the list: no published page asks for it.

**When a version is published:** run `left-by.py` in that folder with the published program (its first lines say how) and add the version to the list in the test.

## 2026-12-23: Two designs settled, nothing of them built: apps from the App Store, and phone to TV

Both were written from fresh studies, read by two critics each (one against the sources, one as a household would) and then revised. They are `docs/design/M5.md` and `docs/design/casting.md`; the last section of each says what was changed and what was refused.

**Apps from the App Store (M5).** What an app gives that our page does not is one thing: a film kept on the phone for a journey. So M5 begins with a small button on our own page, *Keep on this phone*, which hands a film to Safari's own download or to the free player VLC, and then with a question to the owner: is that enough? Only if it is not, a second way into the program is built for such apps, on a port of its own that is shut until the owner opens it, and in two halves with the phone tried in between. Streamyfin and Moonfin are tried in the same evening and one of them stays. Infuse is no longer planned. Before the second way in is begun, the owner has to agree to two exceptions from the plan's rules (section 17 there).

**Phone to TV.** An iPhone's own AirPlay comes with the player. For Google Cast the PC itself starts the film on the TV and the phone becomes the remote control. Nothing can be proven without a TV, so its slices wait for one, except the remote control for the laptop's own screen.

What was recorded and tried for them (a real server's answers, the apps' operations, a model of our own side) is kept in this branch's history, in the parent called "notes" of the commits that keep unfinished work safe: `docs/design/round-december/next/`.

## 2026-12-23: The film shelf: the mark, the covers and the library page

The owner chose look B of `docs/design/look-round-1.md`, the film shelf. This is the first part of finishing it: what stands before the library (setup, signing in), the library page, the covers, and the icons.

**Decided**
- *Films, not books.* The mark is a film case with its disc half out, on a board; the first pages show a lit screen between films. The oak board is a flat strip half a letter high and nothing else.
- *A film without a poster keeps its cover.* Its title and year alone choose one of 18 drawings, one of 12 sets of colours, which of the two lighter colours leads, and which way round the drawing is. The film's neighbours are not asked, because then adding a film would change other films' covers; two covers alike in one row are therefore rare but possible (counted over 400 invented titles: the same drawing on the same colour in 4 of 50 rows of eight). Adding to those two lists, or changing their order, gives most films another cover, so after the release it should be left alone.
- *Only covers near the screen are drawn.* With 1,000 invented films and the processor slowed six times, the first list stands after about 0.9 to 1.1 seconds (1.6 to 1.8 before), with 8,600 page elements instead of 19,400, and scrolling stops noticeably 8 to 22 times instead of about 60. For the same reason nothing moves when the mouse is over a cover; only its shadow grows.
- *The board is the upper edge of the words under a cover*, not a thing of its own. So those words may take as many lines as they need, also with large letters, and the board stays level.
- *A long word makes a title smaller instead of being cut in two.* `covers.tsx` holds the width of each letter of the headings' typeface for this.
- *The colours stand twice in `styles.css`*, once for the day and once for the evening (also used for televisions and while a film is open). `main.tsx` says which holds. Before, there were three copies.
- *The line under a wrong password* says "Use the ones chosen when Local Media was set up". That is true while there is one account; when M6 gives others in the household their own, it needs other words.

**The icon of the Windows program** (`cmd/localmedia/icon.ico`: beside the clock, in the Start menu, on the installer) shows the same mark. `packaging/draw-icon.mjs` draws it; the small sizes are drawn on their own pixel grid, because a shrunk drawing turns to mud at 16 pixels. It has not been seen on a real PC yet.

**Not checked:** Safari's engine, Chromium 87, a screen reader, a real television, Windows. The pictures were taken in the Chromium of the build machine; the television ones in the same Chromium under a television's name.

## 2026-12-23: The film shelf: the show page, the player, the lists and the drawers

The second part of finishing look B: a show's page, the page a film plays on, "Open in another player", and the settings.

**Decided**
- *The big button on a show's page names one episode and plays it.* It is the episode furthest into the show that the person has seen anything of, if that was stopped halfway, and otherwise the one after it; specials are not counted, and a show never begun or watched to the end starts with its first episode. The home page's "Next up" goes by the episode watched *most recently*, which the show's page is not told. Watched in order, the two always agree; for somebody who jumps back and forth they can name different episodes. If the PC ever sends the next episode along with the show, the page should use that instead of working it out (`nextEpisode` in `ShowPage.tsx`).
- *Cover, board, title, button and story stand on one left edge*, and the cover gives way where the window is low, so that the button is seen without scrolling. Measured at 19 window sizes with three shows; the one exception is a 320 by 454 window (the smallest old iPhone with every bar showing) and a show whose small facts take two lines, where the button's lower quarter is cut off.
- *The wall behind the cover takes a little of the cover's colour.* By day the colours are made chalky first, in the evening darker, or a pale cover would shine like a lamp. It is left out on televisions, whose browsers are slow at blurring, and in Windows' high contrast. Text and outlines were measured against covers that are entirely black, white, red, yellow, blue and green.
- *The picture's place is kept from the first moment*, in the shape of a wide screen and by an old method every browser knows. Only a picture that is taller than that makes it grow (on phones and tablets), so nothing jumps when a film is opened from the library or from its show (followed picture by picture with a PC that answers late). The film's name comes from the library at once for the same reason; only when a film's page is loaded anew can a name of two lines still move the picture by one line. How a film plays was not touched: the size of the picture is read beside the player's own handlers.
- *Lists show all of what is picked* (`Choice.tsx`). Browsers cut a list's choice off at one line, so the page writes it itself, on as many lines as it takes, and the browser's own list lies over it unseen. It is still that list which the keyboard, a remote control, a finger or a screen reader uses.
- *Settings and "Open on another device" are dialogs that do not shut off the page.* A screen reader hears the drawer's name; Tab leads through it and out to the shelves; Close and Escape put it away and return to the button that opened it.
- *When a film does not play here*, the page says so first, then offers what can be done, then gives the reasons, in that order for the eye, the keyboard and a screen reader.
- *No message on the pages speaks of a later version any more.* They say what the program can and cannot do today, so three of them must be changed when the work behind them lands: that subtitles stored as pictures cannot be shown, and that the picture is missing while the sound plays (both in `Watch.tsx`), and what the converter can do (`Settings.tsx`).
- *Letters at double size* (320, 390, 768 and 1440 wide) need no sideways scrolling and break no word (a name such as E-AC-3 can part at its hyphen): rows, buttons and the two halves of a page fold by themselves.

**Known, and left alone:** two sentences of the PC's own still end in "arrives in a later version" (`internal/playback/playback.go`). They are seen only where the PC's converter cannot convert pictures at all, and the work on how Play decides, which is still on its own branch, keeps them from being told to anyone who is watching. And the settings say that this PC can convert sound and picture whenever it has a converter: true of the one that comes with the program, but the page is not told if somebody has put another in its place that cannot do pictures.

**Not checked:** Safari's engine, Chromium 87 itself, a real screen reader, a real television, a real phone, and Windows' own high contrast (only the Chromium of the build machine pretending to be in it).

## 2026-12-23: The film shelf: large collections, letters, televisions, old browsers and large text

The third part of finishing look B. Two things written above no longer hold: the colours stand in one list now, not two, and the figures for 1,000 films are the ones below.

**Decided**
- *What is far from the screen has no pictures on it* (`Wall.tsx`). A long list is looked after in stretches of 24 films. What is on the screen gets its covers at once, what is near it one stretch for each picture the screen shows, and what is far away is an empty sheet again. The first 72 films are there from the first moment and the rest follow in parts; who comes back from a film gets everything down to that film at once, so the page stands where it stood, with the keyboard on the same film.
- *A cover is one thing, not a stack of them* (`covers.tsx`). A poster is the background of the same sheet the drawn covers use. When a poster cannot be fetched, the drawn cover takes its place, as before.
- *Letters to jump to, from 40 films on* (`Letters.tsx`; shows get them by the same rule). On a PC and a television they are a row beside "Films" and "Shows"; on a phone or tablet one button, A–Z, which stays at the top while scrolling and brings up large letters from the lower edge, within reach of a thumb. For the keyboard they are one stop: arrow keys go along them, Enter goes to the first film, and Shift and Tab go back to the same letter. Only letters that some film begins with are shown.
- *They follow the PC's own order.* "The", "A" and "An" at the beginning do not count; figures and signs come first and share one place, `#`; letters English does not have (Å, É, Ø) come after Z, each with its own place; titles in other alphabets share the last one, `…`. The rule is written down twice, in the PC's `sortTitle` and in the page's `letterOf`, so the browser test now copies in 36 files with awkward names and checks that every letter leads to the first film the PC puts there.
- *On a phone, everything that stood only below the last film is in Settings as well* (looking for new files, opening on another device, signing out). It still stands at the foot of the page too.
- *On a television one whole row of films is seen without scrolling while one film is begun* (its captions end at line 1,025 of 1,080). A twentieth of the screen is kept free on every side, because many sets cut off the edge. What the remote control is on has a frame of 8 pixels. The player keeps its picture small enough that its own buttons and the choice of sound and subtitles stay inside those edges.
- *One list of colours*, with the daytime and the evening value side by side (`styles.css`). `web/colours_test.go` reads it and fails when a colour is set anywhere else, when the browser's own bar (`index.html`) has another colour than the wall, or when words fall below 4.5 to 1 or edges below 3 to 1 against what they stand on, by day, in the evening and while a film is open.
- *Old browsers are tried by taking away what they lack.* `node e2e/look.mjs --old` takes every rule out of the styles that Chromium 87 does not know, and hides from the page the newer parts of the browser, before it takes the pictures (`e2e/older.mjs`). All 66 pictures come out, and differ in where lines break, how thick underlines are and the colour of a tick box. In two of them the subtitle in the film differs as well, once in each set: the browser draws it itself, and the camera caught it a moment early.
- *With very large letters* the covers get smaller where only one would stand in a row, and "Look for new files" is left to Settings, so that the bar stays on one line.

**Measured** with 1,000 invented films and none with a poster: the processor time the page takes, times six (the pretended slow device), because the machine was busy with other work and the clock could not be trusted. "Best other look" is the one that measured best in round 1 (the cinema), on the same machine at the same time.

| | before | now | best other look |
|---|---|---|---|
| PC: until the first films stand | 1,821 ms | 1,027 ms | 2,634 ms |
| PC: longest pause in that | 581 ms | 137 ms | 1,344 ms |
| PC: scrolling past about 300 films | 8,969 ms | 6,432 ms | 11,349 ms |
| PC: longest pause in that | 170 ms | 164 ms | 197 ms |
| PC: back from a film | 1,644 ms | 1,014 ms | 1,820 ms |
| Phone: until the first films stand | 1,992 ms | 1,214 ms | 2,804 ms |
| Phone: scrolling | 7,290 ms | 3,293 ms | 3,212 ms |
| Phone: back from a film | 2,076 ms | 949 ms | 2,215 ms |

By the clock, with posters on six films in ten: 2.4 seconds to the first films instead of 6.4, 1.4 to come back instead of 3.5, and 6,413 page elements instead of 8,427 (6,851 instead of 11,058 after scrolling). On the same machine in a quieter hour the first films stood after 0.7 seconds instead of 1.3.

**Known, and left alone**
- *Pauses while scrolling are not down to the 50 ms the review asked for.* They are shorter in quieter hours (83 to 99 ms) but never that short, here or in the best other look. Each picture the browser paints costs a little for every film on the page, seen or not; making that go away means taking far films off the page altogether, and then the browser's own search on the page and the scroll bar no longer tell the truth.
- *É is not beside E.* Moving it there means changing the order the PC keeps (`sortTitle` and the names already in the database), not the page.
- At 1,024 pixels wide, "Next up" still stands on a second board.
- The camera's pictures of the home page can differ from one run to the next: a film it opens for the pictures of the player is sometimes remembered as begun. And on a very busy machine its pictures of a film that is being converted can run out of time (30 seconds): in the last full runs, made two at once, 7 of 132 did, and all of them came out when taken again by themselves.

**Not checked:** a real Chromium 87, Safari's engine, a real television and its remote control, a real phone, a screen reader.

## 2026-12-23: The film shelf: what four independent reviewers found

Four reviewers looked at the finished look, each from one side: the iPhone, the designer's eye, people who hear the page or use only the keyboard, and whether everything works. What they found was measured first, then repaired; what was left is listed below.

**Decided**
- *On a phone turned on its side, the title and the whole picture together are as tall as the window.* The picture used to be as tall as the window and to begin below the title, so its foot, where subtitles and the time line are, was out of sight (from 74 to 412 in a window 338 high). The browser test now holds this at three phone sizes and in a low window on a PC, with a short and a very long name.
- *The height of a window on a phone is asked for with `@supports (height: 100svh)`.* `svh` is the height with the browser's own bars, and Chromium 87 and the first Safari 15 do not know it. The usual way, the same line twice with the newer value second, fails when the newer line also has `var()` or `env()` in it: such a line is never passed over when it is read, so an old browser ends up with neither. `e2e/look.mjs --old` cannot show this fault, because it takes out every line with `svh` in it.
- *Films and Shows each keep a place of their own* (`pickTab` in `Library.tsx`). Far down in one list, the other begins just below the bar the first time, and goes on where it was left after that.
- *The page keeps its place itself where the browser does not* (`redraw` in `memory.ts`). Safari does not hold the page still when something above what is seen comes or goes; until its version 27 the page moves by the difference itself.
- *In a low window, on a television and on a larger phone on its side, an episode on the upper boards is two lines*: its show, then "S2 E3 · 44 min". Otherwise the films below would be out of sight on most laptops. A screen reader hears "Season 2, Episode 3" there too, and the mouse gets the episode's name.
- *What a film is about is no longer written on the shelves.* The page before the film shelf had it under every film. Now it is seen when the mouse rests on a film, in the search, beside the first begun film on a PC, and on a show's own page. A phone has no mouse: until films have a page of their own, the search is the only place there to read what a film is about before starting it.
- *Names on the shelves stop at a word*, after about 44 letters (28 on a television, 24 on its upper boards), and only a single word longer than that is cut inside. The whole name is always there for a screen reader, for the mouse, and for the keyboard, which shows it in full on the film it is on.
- *A cover without a poster has a band along its top* with FILM or SHOW and the year, and there are 22 drawings now instead of 18. So most such films have another cover than yesterday. After the release the list should be left alone, as said above.
- *Behind a cover the wall is painted in the order saturate, contrast, brightness.* The same three in another order leave faint stripes by day.
- *The two pages the PC writes itself* (for a device that comes before the setup is finished, and for one that comes by a wrong name) have the wall's and the words' colours by day and in the evening. They get nothing of the web app, so the colours are repeated in `server.go`, and `web/colours_test.go` holds them against the list.
- *Windows' contrast themes* get their own colour where colour alone said something: which list is open, how far a film was watched, which letter one is at.
- *A message is put on the page anew when it is said twice* (`said.tsx`), in a box that is always there; otherwise a screen reader stays silent the second time.

**Left alone**
- *With the settings open on a phone, the phone's own way back leaves the page and does not close the settings.* Changing that means giving the settings an address of their own, which changes how the page goes back everywhere. The reviewer left the choice open.
- *Two covers alike can still stand in one row*: in 10 of 100 rows of eight instead of 11, counted over 20,000 invented names. Ruling it out would mean that a film's cover depends on its neighbours, and changes when a film is added.
- *The two sentences of the PC's own that end in "arrives in a later version"* (see above) still belong to the work on how Play decides.

**How it was checked:** by the reviewers and the repairer in the preinstalled Chromium only, in light and dark, at seven sizes of a phone on its side, five of a phone upright, several of a PC and three of a television, with no film, one, three, 21 with awkward names and 400 invented ones, with letters at double size, with Chromium's imitation of the contrast themes, and with its holding of the page switched off as in Safari. For Chromium 87 and Safari 15 every style and every browser function in the page's own code was gone through by hand. That found one more gap, now closed: the first Safari 15 does not know `overflow-wrap: anywhere`.

**In Safari's engine**, on GitHub's Mac: the browser test passes, all 29 steps, and the pictures of every screen on a phone (by day and in the evening) and on a PC were looked at. Nothing is wrong in them.

**Not checked:** a real iPhone, VoiceOver or any other real screen reader, a real Chromium 87, a real television, and the contrast themes on Windows itself.

## 2026-12-23: How Play decides, finished

The branch saved when the usage ran out in November (`m4/play-2`) and its 16 open findings. In the program since today; checked twice by people who did not write it, and what they found is repaired.

- **One place decides** (`planOf`). The lists, a film's page and Play all ask it, so a list cannot promise what Play then refuses.
- **What this PC's ffmpeg can do is asked in the background**, once after the start and again after a minute if it failed. A list waits at most 2 seconds for the answer and says "unknown" of a film that would need converting; Play waits up to 20 seconds, and only where the answer could change how the film is sent. If the PC is what is lacking, the words name the PC, not the device.
- **"Not smooth in 4K" is advice, not a ban.** Such a film is converted where the PC can; where it cannot, it is sent as it is. A copy the device had doubts about comes after every copy that plays without one, and before one that may not play at all.
- **A copy that Play passes over is still played when the other one turns out to be no better**, or is gone. (The first form of this rule answered that the film was not available.)
- **Of two copies that both need converting, the one that comes out better is played**: size as shown, then setting, then amount of picture, then least work for the PC. The sizes old films come in (240, 288, 360, 576 lines) are told apart, so that a DVD does not pass for a 720p picture.
- **Facts about a picture, and looks that failed, are kept in memory**, not in the database. A failed look is remembered for a minute. A look that takes too long answers "try again in a moment" (503). Each library has its own places for looks, so films on a dead disk do not hold up films on a healthy one.
- **A film that is still being written** is searched once at a time; the last list of its cuts is used and lengthened. It used to be read through at every Play. The rough list that a failed search leaves behind is used only while the file still grows. Once the film is all there, a search from the time of the copying is stopped and the film gets its exact list; before, the last chunks of such a film were never made.
- **A file that was replaced by another** is played as the file it is now: it is inspected again when its size or date no longer match. If the new file does not play, the other copies are weighed again without it.
- **A pick of sound or subtitles is read against what Play last offered** that sign-in for that film (kept in memory), because that is the list the page shows. Read against the library's notes, the wrong language was remembered for a file that had been replaced.
- **Leaving a film with Back keeps the place** at the very second. The page saved it only after the player had been taken off the page, so there was nothing left to read the time from, and up to ten seconds were lost (or a whole jump). The browser test holds it now.
- **The program closes even while a disk is silent.** Whatever waits for a film's disk in the background gets two seconds, and is then left to itself. Before, it never closed.

Known, and left: for about a minute after the last write to a file that keeps no older date (a download), the rough list is still used, and its last chunks fail. If a film's file is replaced while somebody watches it and they then change the sound, the number of the track is read against the new file. The silent disk was a pretended one, on Linux.

Open, on purpose: a cap on how many films are converted at once (with the measured speeds); the page does not use everything it is now told (`pcCannot`, `convertsPictures`, "try again"); a replaced file that is sent as it is still goes by the library's notes until the next look (15 minutes at most).

## 2026-12-23: The library never loses what was watched

The first of three library pieces. The other two are not begun: films that hide each other because their names are alike (and episodes grouped wrongly), and look-ups at TMDB with a way to put a wrong one right. Database step 7 only adds columns, tables and indexes; the released layout is brought up to date in a test, with every kind of row in every table.

- **A drive that is away is not an empty folder.** A look first reads everything, with patience for a slow drive and an end to it for one that hangs, and then stores it in one short go. What a drive did not say does not count: a folder that cannot be read leaves what is known of it as it was, and so does a library folder that was full and is suddenly empty. Such files are "away" (`files.away`), which is not the same as `missing`; `missing` keeps its meaning, because Relay reads it.
- **A film is known by its content.** A fingerprint is taken in the background (two readers, at most half of the time), and again when size or date change. A moved or renamed film keeps its marks, also into another library folder or on a drive with a new letter. A file with the same content as a film that is known already is one more copy of it, whatever its name; two files that are both new are one film only if their names agree.
- **A folder can be taken out and put back.** What was watched in it is kept aside (`kept_marks`) and given back by content, or by place and size. A folder inside another one, or around it, is refused.
- **One rule for "watched"** (`library/marks.go`): a film counts as watched from 92 % on, and stays so until the viewer says otherwise; watching it again never undoes it. A place counts from one minute or 2 % of the film on, whichever comes first. A page that has played nothing changes nothing.
- **A damaged or lost database does not mean starting over.** It is looked over at every start (about a quarter of a second for 50,000 files), given a name that says so, never deleted, and replaced by the newest good copy. There is one copy a day, seven are kept, apart from the updater's own.
- **How often it looks**: every folder every 15 minutes, a folder that is away every 15 to 30 seconds. After the update, every film is opened once in the background, two at a time and at most half of the time, to take its fingerprint; that wakes a sleeping disk once, and a folder kept in the cloud may fetch its files for it.
- **No file name can stop the program.** A Turkish capital letter did, again and again. A file that makes the program stumble is left out alone, and its name is in the log.

Three people who did not write it checked it the same day. What they found is repaired:

- **A drive that does not answer locks nothing.** Drives are asked before the lock on the library folders is taken, all at once and with a limit (15 seconds, 3 for a folder that is away already), and never while somebody holds it. The program closes whatever a drive does: it waits at most 10 seconds for work in the background.
- **Two drives that exchanged letters** exchange the paths of their folders; three in a circle work too. A new drive with the old letter is taken for the new one when most films are on it by name and size. A drive with the known serial number is accepted under any letter, also when all its films are new.
- **What was watched since the last copy is read out of a damaged database**, row by row: marks, kept marks and the people added since, as far as they can be read. The notice tells the owner how much that was. The file put aside is never changed. A new database is called `localmedia.db.restoring` while it is made and `localmedia.db.restored` when it is ready, so that a power cut in between does no harm. At the first start after an update, where there is no copy yet, a new database is made from what can be read, and everybody signs in again. Not carried over: sign-ins, settings, chosen sound and subtitles, folders added since, and a password changed since (the old one counts again; the notice says so).
- **A copy gets its name only once it is complete and has been looked over.** Until then it is called `making-a-copy.tmp`.
- **When the sign-ins cannot be read**, people are told that and what helps, instead of "Wrong user name or password".
- **Marks, and the sound and subtitles chosen, go with the file** as they were when the look began, so they no longer run through a season when many episodes are renamed at once. A new copy in another library folder gets what everybody had watched of the film of the same title and year; the two stay two entries.
- **Nothing is stored for the wrong film**: not what was read from a file that changed or was renamed meanwhile, and not the answer of a look-up for a name the film no longer has.
- **A film that cannot be opened is left in peace**: tried again after 1 minute, then 2, 4 and so on up to 12 hours, and after the fourth try the owner's list says why. ffprobe used to be started for it over and over.
- **A full disk is called by its name** wherever something is saved, and a look that could not save anything says so (`POST /api/libraries/scan` answers 500 then).

Three more people looked at those repairs in the evening. What they found, repaired too:

- **Renumbering episodes.** An episode deleted in both qualities, with those after it moved up, made the look end with an error, and so did every later one: no new film would ever have been found again. The marks go with the files now, also when whole seasons move on, and when a wrong season or title is put right and the right one comes in its place. A better copy that came under a wrong title or season gets the marks of the episode it is once its name has been put right.
- **Two shows of one name from different years** (more than one year apart) give each other no marks. An old series and its remake are two series.
- **When a folder is put on its drive's new letter by hand**, the drive that folder is on is asked first, so one other drive that does not answer stands in nobody's way. A whole drive that is a library folder is called after its new letter.
- **A drive with only a few of the films on it is not the drive.** A stick to which some films were copied used to be taken for the drive itself when both came with one letter. It has to have at least half of them, by name and size.
- **A look that failed is always told.** (That a folder was taken out while it was being looked through is not a failure.)

- **How it was tested**: a test lives through random months of moving, renaming, copying, unplugging and watching (`LM_SEEDS` says how many), and compares with what a person would expect. Most of the faults above that nobody had thought of came from it.

New for the page, not offered by any page yet: `PUT /api/items/{id}/watched`, `DELETE /api/items/{id}/place`, the library folders with their state (add, take out, moved), `GET` and `POST /api/libraries/unreadable` (each file with a sentence, `why`), `DELETE /api/notices/{id}`.

Relay (another program of the owner's) keeps working: its tables, columns and routes are still there. One thing is different for it: a film on an unplugged drive used to become `missing` at the next look and so left Relay's list; now it stays, and `files.away` says that it cannot be reached. Relay should ask for `missing=0 AND away=0`. Columns it may use later: `files.away`, `libraries.away_since`, `items.presence` (0 no file, 1 playable, 2 not reachable now).

Known and left: when the first of only two seasons is deleted and the second gets its number, or another show the name of a deleted one, the new one is shown as watched, because it looks the same as a wrong name that was put right; so does an episode deleted in both qualities before the films have their fingerprints; if the look-up took a show without a year in its name for its namesake of another year, better copies with the year in their names get no marks from it; when a drive is replaced by a larger one with the same films, what is watched on the old one *after* the new one was added does not come along when the old folder is taken out, and neither does anything if the old folder is taken out first; two home videos with one name and one year in two folders share their marks, because nothing tells them from two copies of one film; a film that was replaced under another file name while its folder was taken out loses its mark, and the sound and subtitles chosen are forgotten when a folder is taken out (both need more columns); a mark can be lost if a folder is taken out and put back before the films in it have their fingerprints; on Linux, a folder that is suddenly empty and was a mount point shows its films as there until the next look; adding a folder at a path that belongs to a drive in the drawer is refused; the window for choosing a folder asks drives without a limit; a name written in two forms of Unicode is still two films; a page that does not send `playedMs` can still move a place; the sample database for the new layout is written when it is released (`LM_WRITE_SAMPLE=1`).

What nobody can know, and the program does not pretend to: which of two identical files was moved while neither was seen. Not run on a real Windows PC: everything about drive letters and serial numbers, tried with pretended drives only (GitHub's Windows PC runs a test of the call itself), and how long a dead network drive makes the program wait there. Two USB drives plugged in the other way round belong on the owner's checklist.

## 2026-12-23: Accounts that can be put right, more than one person, and safety

The server's half. **The pages for it do not exist yet**, so until they do nobody can reach most of it, and the entry "Set a new password" in the menu of the icon beside the clock must not be released before the page `/new-password` is there (it would open the ordinary sign-in page).

- **A sign-in lasts 180 days from its last use**, no longer from when it was made. The use is written at most once an hour. Sign-ins from earlier versions carry on; nobody has to sign in again because of the update.
- **A forgotten password is set anew on the PC itself**: from the icon's menu, or with `localmedia --new-password`, also while a copy is running. Both open a page with a code that is good for 15 minutes, for one new password, and only on that PC. It ends the owner's other sign-ins and nobody else's. Wrong tries never stand in its way.
- **Changing one's own password** asks for the present one and ends that person's other sign-ins.
- **Everybody sees their own devices**, can name them, sign one out, or all the others. The owner sees everybody's. Signing out also stops what is playing there.
- **The owner can add people**, give them a new password and take them out. Each has places, marks and languages of their own; none of them sees folders, settings, updates, the support file or other people. A table in `internal/server/whose_test.go` says of every route whose it is; a new route without a line there fails the test.
- **Wrong passwords**: after five *different* ones from one place within ten minutes, that place waits (one IPv6 network counts as one place). The same wrong one for the same name counts once, so a program that goes on with an old password keeps nobody out. They are counted before the slow check: 60 wrong sign-ins at once now cost at most 93 MB of memory; it was 1.1 GB. A new password forgets the wrong tries at that person's old one, and so works at once on the device that had tried them, but never those at anybody else's: whoever finds a phone left signed in as the owner must not get new guesses at the owner's password by setting somebody else's again and again.
- **A PC whose clock was years behind for a while signs nobody out**: a last use is never written down as earlier than the sign-in itself.
- **A program keeps the name it was given** when it signs in anew; a browser does not, because two that look the same are two devices.
- **Only the program itself begins a line of its log.** Whatever else is written there (what a page reports, a file's name, ffmpeg's complaints) is set in by four spaces, so nobody can put words into the program's mouth in a support file.
- **The folder picker** answers only the program's own page, judges a path before opening anything and follows links only within the PC. A network folder has to be given a drive letter in Windows first.
- **A helper program opens one file and no other** (`internal/onefile`): a file made to look like a film but holding a list of other files is refused. Every start of ffmpeg or ffprobe on a file goes through it; a test looks through the source for ones that do not.
- **The support file** loses IPv6 addresses, people's names (also where they are joined to digits or written in capitals), and account names in folder paths, besides what was taken out before.
- **Going back to the version before keeps what was decided since the update.** That version cannot read the new layout of the database, so the copy from before the update takes its place. The copy is first given the people, passwords, sign-ins, settings and folders of today, and what has been watched and chosen, all in one step. Before that repair, a phone that had been signed out was signed in again, and the old password counted again; the published versions have no way of putting that right. If it cannot be done, nothing is changed and the page says why. **What stays behind**: the places in films that were added since the update, and the names given to devices. A device that signed in more than 180 days ago signs in once more. A library folder that was taken out and added again since the update is known by its path, and the films in it by where they are; without that, all of them were back at their beginning.
- **From a data folder with a # in its path there is no going back** to v0.3.1 or earlier, and the page says so: those versions cut the path at that sign and would open the database of another place, the one from before the update.
- **The database is exchanged before the program's files**, because this version reads the earlier layout and not the other way round: a power cut at any moment leaves a program that starts, and one whole database or the other.
- **Going back is written down as "failed"** (with `wentBack` beside it), because the published versions install every newer version by themselves, except one that failed. Without that they would be back on the new one after 20 seconds.
- **A password's length is counted in letters**, not in bytes: four Norwegian letters used to count as eight.
- **When the database cannot be read at the moment**, signing in and every other page say so (500) instead of "Wrong user name or password", and nobody is signed out for it.
- **The log is put aside at 5 MB also while the program runs**, and not only when it starts.

A test goes back to v0.3.1 as it was published, built from the repository's history (`TestGoingBackToThePublishedVersion`). GitHub's Linux, Windows and Mac machines must run it at every push (`LM_REQUIRE_RELEASED=1`); elsewhere it is left out when that version is not at hand.

Known and left: when a damaged database is replaced by a copy, the sign-ins and passwords of that copy count, so a phone that was signed out since is signed in again (**to be looked at before the next version**); what a page may report has no limit per minute yet; the page has to say before going back what stays behind. For a library folder that was taken out and added again since the update, what was watched comes along on going back, but not the sound and subtitles chosen since; and nothing does if its path is written another way now (behind a link, or with other capitals).

To tell the owner when it is released: another program that signs in here (Relay) needs the new password after a change, and has to sign in once more.

## 2026-12-23: HDR in normal colour, interlaced films, upright clips, true colours

What a converted picture looks like. Built in `internal/hls` (`plan.go`, `size.go`, `convert.go`), switched on in the server the same day. `docs/design/M4.md` section 3 has the order of the steps.

- **HDR becomes normal colour**: HDR10, HDR10+ (treated as HDR10), HLG, and Dolby Vision 7, 8.1 and 8.4 through either of ffmpeg's two ways (`tonemapx`, or `zscale` and `tonemap`); Dolby Vision 5 only through the first, which the converter we ship has. An ffmpeg that can do neither gives a refusal in plain words, never a grey picture. The notes about HDR alone make a 10- or 12-bit film HDR, because some files say it nowhere else.
- **The design's own numbers were wrong.** With them a lamp of 4,000 nits came out darker than one of 1,000. The curve is now `mobius` with a peak of 1,000, and `reinhard` for HLG. Greys come out within one step of 255, colours within three; with the shipped converter HLG is up to 13 steps lighter in dark greys, and strong colours of Dolby Vision 5 drift, the strongest by up to 78 of 255 (a pure blue comes out as a lighter one).
- **A film that does not say its colours** counts as BT.709 from 720 stored lines and as BT.601 below, as browsers do. The steep gamma that European DVDs claim is ignored, as browsers do too.
- **Half-pictures** (TV recordings, many DVDs) are made whole wherever a frame is marked as made of two. HEVC half-pictures and clips stored turned are left alone. Films marked as whole that do have comb lines are not found out.
- **Sizes**: an upright clip is fitted as if it lay down (1080x1920 stays as it is), and a picture up to an eightieth larger than its setting is left alone (1920x1088 and 1920x1090).
- **Recordings that change in the middle** (size, colours, half-pictures) keep the form of their beginning. Without that, a chunk played through to and the same chunk jumped to were one picture apart.
- An ffmpeg without `colorspace`, `setparams`, `sidedata` or `setpts` counts as one that cannot convert pictures. Both that we use have them.

Found by two checks the same day, and repaired:

- **Films stored in nothing but grey** had milky blacks and dull whites with the shipped converter, which takes every such picture for full range. They are told to it as full range now, and get their (empty) colours before anything is made smaller.
- **Cinema films on American DVDs**, kept in Matroska, lost up to one picture in ten. Eight places of six seconds are looked at. If all of them hold a film's pictures and are in step with each other, it is converted at 23.976 pictures a second; if only some do, or the turns of the pictures are broken somewhere (at a chapter, for example), it stays at 29.97 and is moved by a quarter of a tick, so that no two pictures share one.
- VP8's one word about its colours is ignored, as browsers do. The label "gbr" counts only where the pixel format is not known. Films with a palette, grey films of 9 to 14 bits and films of less than 16 lines are converted too.
- `hls.FactsVersion` is 2. Whoever stores the facts about a picture stores that number with them.

Known, and left: films stored whole but marked as half-pictures lose a little fine detail where things move; a DVD that is film in all eight places but has video between them loses a fifth of the pictures in the video parts; a TV recording that begins a few seconds before the channel's clock starts again loses those seconds.

Not tried: real recordings in Dolby Vision, HDR10+ or from an iPhone (the test films carry notes made by hand), and the converted colours on an iPhone or a TV. Not kept yet: what a look at a film found out is lost at a restart (`hls.FactsVersion` is there for when it is stored).

## 2026-12-23: Taking subtitles out of a film

`internal/subs` is finished as far as the file goes: nothing calls it yet. Its package comment is the description to build on (folder, errors, the exact words for putting a track into the picture); `burn_test.go` runs those words on both converters.

- **ffmpeg only copies.** The package judges each copied track and writes the files itself, so both converters give the same result.
- **One bad track costs only itself**, and one bad caption only that caption (`Track.Lost`). **A film that lacks its end gives what there is, and says so** (`EndMissing`). It was refused at first, but then a download that will never be whole would never have subtitles. It is still refused (`ErrNotReadThrough`, worth another try later) when the drive fails, when the file changes while it is read, or when nothing can be made of it yet.
- **Three marks say that something is wrong with the film's file itself**: `EndMissing`, `MissingMs` (how much is missing in the middle; only when the converter complained, never in an MP4, never more than an hour at a stretch) and `FileDamaged` (the converter complained, so captions may be missing). A film in good order has none of them, also with long pauses in its sound.
- **A film's length goes by its pictures and sounds**, not by one stray caption at the end.
- **Limits**: 100 tracks; 300 fonts, 200 MB each and 600 MB together; what is left out is counted.
- **It never waits for ever**: it gives up after 3 minutes in which nothing moves (10 on a Mac), and after 1 minute when ffprobe or the drive does not answer.
- **Plain words from a styled track** follow what can be seen on the screen, as both converters draw it: hidden words are not shown, words revealed later appear later, drawings are left out, song syllables are marked as such.

What cannot be known or is not right yet: a hole in the middle of a DVD's file is never noticed, and one in a TV recording only sometimes; a film of the kind `.mpg` or `.vob` whose first caption comes later than about five seconds shows no subtitles (it needs a longer look in three places at once, see `internal/probe`); a recording (`.ts`, `.m2ts`, `.vob`) that was cut short looks like a shorter film; words hidden by `\clip` or turned edge-on still appear in the plain version; text in an old encoding other than Western European keeps its lines but shows wrong letters, as in the server today; a picture caption that has been up for more than two minutes is missing after a jump until the next one comes. Only films made for the tests were used, no real discs or fan-made scripts.

For whoever connects it: ask `Load` first, and `Extract` only when it says nothing is there; one folder per film, named by the file's size and date, and not before the file has stopped changing; something has to remove old folders (fonts alone can take 600 MB); a picture track without one caption is not to be put into the picture, because ffmpeg then refuses the whole film; all times are on the film's own clock (`StartMs`). A script beside a film has to go through `Script` before it is drawn into the picture.

## 2026-12-23: The graphics card's test is built, but has no button

`internal/hwprobe`, designed in `docs/design/M4-hardware.md` (which replaces what `M4.md` said about graphics cards). It makes its own short films, tries the exact commands on the NVIDIA card, the Intel graphics and the processor, looks at what comes out, measures speeds, and writes a report in which no names or paths should be left. It changes nothing about how films are played. Films go to the card only once a report from the owner's PC has been read.

**No part of it has run on a graphics card.** The Windows job at GitHub runs what can be run there without one. The rest waits for the owner's PC.

What the checks changed, beyond single words:
- a card that stood still while its speed was measured is slow, and the report says how slow; it used to be "too slow" without a number;
- when the program or the PC goes down right after a run, the report says that the test did not get far enough, and blames neither the card nor itself;
- what was not done in time because the PC was busy gets a second turn, but after two that did not help there are no more: something hangs then, and the test would take three times as long;
- small mistakes in a picture (2 in 100 brighter, a slight green cast) are noticed with ordinary films and not with HDR ones. The limits are guesses until a report from a real card has been read.

Whoever builds the button has to know:
- closing the program has to end the test *and wait for it*, or the next start says that the PC went down while the card was being tried;
- a film that starts ends the test;
- the words for the owner are in section 4 there.

## 2026-12-23: The converter keeps going when something is wrong

The first of two converter pieces. The second (films that are out of the ordinary: absurd lengths, odd picture sizes) is not begun.

- **Never half a chunk.** What is open when ffmpeg ends is a whole chunk only if ffmpeg came to the end of its work, and a converted one only if its picture reaches the next cut. Otherwise it is dropped and ffmpeg is started once more, also for the request that started it. The same goes for one that something else on the PC ended before it had sent anything. (On Windows that is told by the number 1, or that of a crash; elsewhere such a program has no number.)
- **When the disk with the film drops out**, ffmpeg says so and ends as if the film were over. The program heeds what it says: the half chunk is dropped, it tries once more, and then the viewer is told, within a second. That holds for a disk that fails as the film is opened, too, which happens at every jump. The film goes on when the disk is back. (What ffmpeg calls invalid data is damage in the file and not the disk; then the film goes on behind it.)
- **A bad spot in a film can be skipped**: a jump beyond where ffmpeg gave up starts it there anew.
- **When the PC's own disk is full and somebody jumps**, the chunks of the place they left are given up first.
- **A converter that falls silent is ended**: after 30 seconds in which it does nothing at all while somebody waits (a sleeping disk may take that long), then once more with 15. Reading on, sending, or saying that another picture is done is not silence; one that only keeps the processor busy gets 45 seconds, and no second try. Ending one takes three seconds at most, whatever it does.
- **The pace of a converted picture is set by the program, not by ffmpeg.** ffmpeg's own limit stopped altogether while a film stood still: twenty seconds of still picture sent nothing for twenty seconds.
- **The viewer is where they were last given a chunk, or where they are waiting for one now**, not where a request was once given up. A jump that is given up costs nothing.
- **What went wrong is said in words for the viewer**: what happened to which film, and what to do next. The log has the reason once for each film that is open. Neither names a folder.
- **The first chunk's header is kept in memory**, and is the first one that has the sound in it.
- **A film whose sound ends before its picture, or pauses in the middle, is sent on without sound.** Started at such a place, ffmpeg sends nothing until the sound is back and keeps all it reads in memory. There the picture is sent alone, and the sound joins in again where it comes back. **That does not help in Chrome yet**: it takes a stretch without sound for one that has not come, and stands still where it begins (it did so before as well; three seconds at the very end do no harm). Up to one chunk of sound is lost at each edge of a pause. The cure for both is to send silence where there is no sound; it is not begun. Nobody can say beforehand where these places are; they are found while the film plays, and remembered as long as it is open. In a large film with an untouched picture such a place used to take up to 5 GB of memory; it is about half a gigabyte now.

The tests put a stand-in in ffmpeg's place that they direct over a connection (`standin_test.go`): send this, fall silent, use the processor, end. It ends by itself when the test program is gone.

Known, and left: a disk for the chunks that hangs at the moment a folder is made or removed holds up every film that is open; damage inside a film makes the two chunks behind it come out as "past the end"; key frames more than a minute apart.

For the page, not done yet: when a chunk is answered with 500, go on asking as today, because a drive that is back after a second must not end the film; when that does not help, show the sentence that comes with the answer (`{"error": …}`).

Only compiled, not run, for Windows and the Mac by hand: how much of the PC a program uses (`usage_*.go`). GitHub's Windows and Mac machines run the package's tests at every push.

## 2026-12-23: The last repairs of the evening

Two more people looked at the repairs that had come last, and GitHub's Windows machine ran everything. Repaired:

- **The library**: whole seasons that move on (see "The library never loses what was watched"). Before that the real first season, put in the place of what had wrongly been called so, was shown as watched.
- **Going back to the version before**: a film that is two films since the update (two copies that were told apart) is watched if either is, and at the place reached last. A large folder that was added again takes less than a second instead of a quarter of a minute.
- **The place in a film is kept when the film is left with Back.** It was meant to be and never was: the player was gone from the page by the time it was asked. A film that has not moved on in this window says nothing, so whoever pauses on the PC, watches on with the phone and then leaves the film on the PC finds the phone's place. Every film gets a player of its own, so the place of one cannot be kept under another.
- **On a phone turned on its side** the button "Carry on" is in sight at once on every size of iPhone from the SE of 2020 on, and the bar that shows how far a film has been watched no longer cuts through the title on its cover. Somebody who had not worked on the look went through it once more and found these two. They were stopped when the time was up, before they had written down everything: of the 26 faults that the four reviewers had found, they called 17 gone and two smaller than before (one is this button, repaired since; the other is the keyboard going backwards through the settings in a low window, where at least 71 % of each thing is in sight now), and had written nothing yet about the other seven.
- **The converter on Windows**: ended from PowerShell counts as ended from outside too.
- **How much memory a converter may fill** (1 GB from one piece it sends to the next): when a piece came at the very moment the converter was looked at, or was still being put away at that look, what the converter needs anyway was counted too. A real film would hardly have shown it. The test did, on Windows, where the made-up converter alone takes up more than half of what the test allows.
- **Tests that depended on a fast machine**: the made-up converter's clock ran ahead of its own start on Windows, and three steps of the browser test pressed keys or left a film faster than anybody can.
