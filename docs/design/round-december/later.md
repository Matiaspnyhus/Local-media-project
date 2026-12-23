# What nobody is building yet (lead's list, from the second reviewer's "missing" and my own notes)

- The regular look for new files (every 15 minutes) wakes a sleeping plugged-in disk and works on battery. Idea: when nobody has used the program for an hour it rests, and looks at once when somebody opens the page. (library)
- No check for free disk space anywhere: before a copy of the database, before subtitles are taken out, before an update is fetched; one plain sentence in Settings when the disk is nearly full. (server)
- Two people watching converted films at once on the laptop: what the second one is told. The cap comes with the speeds (prog/play, lessons piece); check it with two real browsers.
- A first start after an update that takes longer than 60 s is taken back as "did not start": the rearrangement of a large library must never run before the program answers. Try with 50,000 files. (grouping piece must hold this)
- Going back from the next version to v0.3.1 with a changed database was tried on 23 December and repaired the same evening (see the entry about people and sign-ins). Try it once more with a large library before the version is published.
- Copies of discs: BDMV/STREAM/00800.m2ts is on the shelf as the film "00800" today. (grouping piece h)
- A film folder in OneDrive (files kept online only): the look must not fetch whole films. Windows marks such files (FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS); reading size and date is safe, opening is not. (library, needs the owner's PC to see)
- A second Windows user on the same PC; uninstall and install again; installing over the old test build. (installer)
- A PC whose clock jumps: sign-ins, links, order of Continue watching.
- Open a support file made from a library with family videos and read it as a stranger would. (after grouping)
- TMDB's terms: is their logo needed beside the sentence? May a key be shipped with the program? (read their terms again before M5)
- Language of the program itself: English only. A question for the owner.
- The new screens (menus on covers, the card at the end of an episode, people, folders) with a screen reader and with large text. (reviewers of the page half)
- packaging: an automatic trial of an update from the last published version in the Linux job (`from-released/make.py` and `try.py` are the start of it).
- A library folder that is itself a link to another folder is looked through as if it were empty, and nothing says why (seen on Linux by the check of Play; links and junctions on Windows not tried). Work out where the folder really is before walking it, or say it plainly when the folder is added. (library: put it into the 'finding' piece or the rehearsal of all lanes)
- A file still being written (a recording, a film being copied in) starts a new read-through at every Play. The repair of Play has it; check it once more when everything is joined.
- e2e/look.mjs: when the PC's window closes, the page saves its place once more, after the camera has stopped holding such messages back. So the phone's and TV's pictures show the first film a few seconds earlier than the PC's. Harmless; the head of the file says every picture is taken from the same state.
- DVD-type files (.mpg, .mpeg, .vob) whose first caption comes later than about five seconds show no subtitle track at all; practically every such film is affected, today as well. ffprobe and ffmpeg need `-probesize 200M -analyzeduration 200M` for the format `mpeg`, in three places at once, because otherwise the numbers of the tracks no longer agree: internal/probe/probe.go, internal/subs (inspect) and internal/subs (the reading itself). Found by the check of the subtitle package on 23 December.
- A recording with one caption track that names its language twice (`eng,eng`) has no language in internal/subs and `ENG,ENG` in the list (internal/probe/probe.go): take the part before the first comma in both.
- When the library's first piece is released: write its sample database (`LM_WRITE_SAMPLE=1`), say in the support file's README which new lines the log can hold (a file's name can stand there), and tell the owner that every film is opened once in the background after the update.
- The library's points for the owner's checklist: unplug the drive with the films and see them stay, marked as not connected; plug it in again and see them play within half a minute; mark something watched and not watched; take something out of Continue watching; rename a film's folder and see its mark kept; put the drive on another letter.

# Found on the evening of 23 December and left for later

- Some HDR films are not recognised as HDR with the converter that ships: when the film's container notes only part of what is known about its colours, 8.1.3's ffprobe reports `color_transfer=unknown`, although the picture itself says `smpte2084` (6.1.1 reads it). Such a film is converted as if it were an ordinary one, so its colours should come out pale. The first frame tells: `-show_entries frame=color_transfer`. (internal/hls, ProbePicture)
- A plain list of chunks can end in chunks that are never made; the page then closes the film with an error just before its end. What is left of it: a film played within about a minute after it was downloaded. (internal/hls)
- A film's length as the file tells it can be weeks, because of one stray caption: internal/subs goes by pictures and sounds now, internal/probe does not yet.
- The library, left on purpose: a show whose seasons lie in two library folders is two shows (the grouping piece); marks that were kept for a film that is gone could also be found by its title; the sound and subtitles chosen for a show are forgotten when its folder is taken out of the library; an info file beside a film is read only once.
- The strongest colours of Dolby Vision 5 drift by up to 78 of 255 with the shipped converter; films stored whole but marked as half-pictures lose a little fine detail.
- Whoever connects internal/subs to the server: show `EndMissing`, `FileDamaged` and `MissingMs` beside the film; wait until a file has stopped changing; remove old folders; leave out a picture track without one caption when it is put into the picture.

# From the last checks of 23 December, left for later

- Play: a film that is played within a minute after its last byte came in keeps its rough list of chunks until it is opened again. A network drive whose clock is over a minute behind makes every Play search anew. When the copy that would be preferred was replaced by a file that cannot be read, it is still opened by what was known of the old one.
- HDR and DVDs: a DVD that is mostly video, with film between the eight places that are looked at, loses one picture in twelve there. (Cure: ask for `HalfTicks` whenever not all places are in step.)
- Subtitles: `FileDamaged` can still be a false alarm in rare films. A Bluetooth-like delay, a second language that starts late and the like have no test of their own.
- Library: after a folder was taken out, a film can be listed twice (`Remove` in libraries.go should ask `t.find(name)` before `t.become`). A new copy whose name has a year where the old one has none, or the other way round, does not inherit the marks.
- People: the program's own notes about a damaged database say nothing of sign-ins that count again. A power cut between the two renames of the program's file leaves none under its name (Windows only; the updater's helper puts it back at the next update, not before).
- Converter: `ps` is started too often on a Mac; a disk for the chunks that hangs holds a lock that every open film needs; how the iPhone's own player goes on after a 500 is not known.
- **Silence where a film has no sound** (`internal/hls/sound.go`): Chrome stands still there, for good and without a word. The first thing to do when the converter is taken up again.
- The page: say `why` in the list of files that cannot be read; the reason "another drive"; an answer of 500 from `/api/state` must not lead to the sign-in page; the notice "copy" is longer now; with Settings open on a phone, the phone's own way back leaves the page instead of closing Settings.
- The look: two films without posters can still get the same drawing in one row, one row in ten. The list of drawings must not change after it is released, or every such film gets another cover.

# From the very last checks on the evening of 23 December, left for later

Going back to the version before:
- When going back does not work, the reason stands on the settings page but not in the log (`stays` in cmd/localmedia/goback.go; the server's log is closed by then, so write it at the next start).
- The new page must take `failed` for the result of an install only when `lastAt` has changed since the button was pressed. Otherwise somebody who went back and then presses "Install it now" sees the old red text again after 1.5 seconds, although the installing goes on. (The published pages have the same rule and cannot be changed: one line in the release notes.)
- Tests that are missing (the program does it right today): the replaced database comes back when the program's files cannot be exchanged; an error in the middle of carrying people over undoes everything; two folders that have changed places; rows that point to nothing; a damaged result; a full disk is called by its name.
- Never tried: a disk on which a file cannot have two names (exFAT), and all of it on a real Windows PC.

A disk that is full, or nearly:
- The first setup on a nearly full disk can store the account and not the folder, although it says that nothing was changed; with the same name it then fails until the program is started again. Both rows belong into one transaction.
- When only what a *look* finds cannot be saved, the owner reads "Nothing can be saved at the moment", which is untrue, and after the next saved place nothing at all, although new films keep failing. Failed looks need a sentence of their own.
- Starting on a disk with no room at all says "mkdir ... no space left on device", with a path, and not in plain words.

The library:
- Said "not watched" after the last copy was made, and then the database was damaged: the film is watched again (`join` in internal/db/rescue.go).
- Tests that are missing: the folders changed between the questions and the change; the other folder's path kept in step in memory; paths exchanged with a folder on the same drive; a folder that is away already is waited for 3 seconds and not 15; two rows of the setup; a failed look tells the owner; the rescue compares size and fingerprint of a film at the same path; what lies beside a half-made database is removed before the next try.
- On Linux only: when the program's very first thread waits for a silent drive, the request to stop can go unheard. `runtime.LockOSThread()` in an `init` of cmd/localmedia cured it in a trial.

The converter:
- Tests that are missing: a converted chunk that is up to one and a half seconds short; a first piece without sound while the disk fails; the same when the header could not be written.
- At both edges of a pause in the sound up to one chunk of real sound is lost.

The support file: names joined to other words without a capital letter or a digit between them stay in (all small letters, all capitals). The file says so itself now.

## From the last checks after 19:20 on 23 December

- **The look** (the check was stopped at 19:45, before its report): on a television, a long name in "Continue watching" pushes everything below it down by up to 163 dots when the keyboard comes to it (75 before). On a slow phone (this processor slowed down four to six times) a list of 1000 films scrolls a little less smoothly than before the repairs. Not judged: faults F2 to F6 (but for "Carry on"), F9, F10 and F15 of the four reviewers. Its scripts are in `next/checkers/final-look-check/scripts`.
- **The library** (what was not repaired is in `docs/decisions.md` under "Known and left"): the year a look-up found counts more than the year in a file's name when a better copy comes to another folder (`fromNamesakes` in `store.go`); the checker's repair, not tried: compare the years in the file names and pass over only if both have one.
- **Going back**: the sound and subtitles chosen since do not come along for a folder that was added again; two films that are one now: only one of them gets the place; a mark somebody took back since can be there again; a folder whose path is written another way is not recognised.
- **Relay and other programs**: nothing changed for them tonight.
- **GitHub's Windows machine**: its words for a missing graphics card (`TestWhatWindowsSays`) belong into section 3.8 of `docs/design/M4-hardware.md` once a run there has passed.
