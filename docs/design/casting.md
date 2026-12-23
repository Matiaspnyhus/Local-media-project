# Sending a film to a TV: final design

A working document for whoever builds this (not written for the owner; what the owner is told, and the checklist for the first real TV, are in section 13). Written on 23 December 2026, after the owner's answer that there is no TV for now, but that sending a film from the phone to a TV would be nice. It came out of four reports (AirPlay from Safari, Google Cast started by the PC, DLNA and the rest, this program's own side) and of a check of every claim it stands on that could be checked without a TV.

**Nothing of it is built, and no slice is begun before the owner says to go on.** There is no TV to try anything on. What can be proven without one is proven against stand-ins; section 12 says what that leaves open.

How sure a thing is stands beside it. **Checked**: tried here, with this program's own chunks or its own code. **Read**: in source code, a standard or a maker's page. **Summary**: only in a search engine's summary of a maker's page that could not be opened from here. **Reported**: users say so. **Guess**: worked out, not seen. Section 15 has the sources and their age.

## 1. In short

Two ways are built, because from a web page on an iPhone no single one reaches every make of TV:

- **AirPlay**, Apple's way. Safari on the iPhone gives the TV the film's address, and the TV fetches the film from the PC. Most of it is there already. Missing are subtitles on the TV, a button in the page, and a page that knows the film is on the TV.
- **Google Cast**, the way of Chromecast sticks and of TVs and boxes with Google inside; LG and Samsung have begun to build it in too. Safari cannot do it. So the phone only asks: the PC finds the TV and starts the film on it, and the phone is the remote control. The phone may sleep; the film goes on, and the place is saved.

In four slices: (1) AirPlay made good; (2) one film on a TV with Google Cast, by hand; then a stop until a real TV has played one film; (3) the next episode by itself; (4) what each TV takes is remembered. The first is worth having alone, and about half of its work on the server is wanted by the store apps of M5 too.

Works today with nothing built, as far as can be told without a TV: AirPlay by the sign in Safari's own player, without subtitles; a cable from the PC to the TV, with the page filling the screen; the TV's own browser on LG, Samsung and Fire TV, in a layout not made for it (M8).

## 2. Decisions

1. **Two ways, each by the one who can.** AirPlay belongs to the phone: the page may only open Safari's list of TVs, on a press (read), and Apple offers no other program on a Windows PC a way to start it. Google Cast belongs to the PC: Safari has no way to it, and Google's own button for Chrome needs a script from the internet and a secure (https) page. This page is not allowed the one, is not the other, and stays so.
2. **"The PC does it, the phone is the remote control" is right for Google Cast.** It works from any browser, goes on when the phone sleeps, keeps the place and can start the next episode. For AirPlay it would mean copying a closed protocol that changes with Apple's updates; there the phone stays in charge.
3. **A TV always gets chunks behind one main list, never the file as it is.** One way of sending is one thing to prove, and subtitles come along. Both ways need the main list: the engine inside Cast TVs refuses our plain list of chunks and plays the same chunks behind a main list with one entry (checked), and over AirPlay subtitles reach the TV only when they stand in the main list (read, reported).
4. **Start safe, learn from what happens, per TV.** Nothing tells us what a TV plays, and no maker publishes it. It starts with what all of them play, goes down by itself when a film fails, and up when a person has tried it and seen the picture.
5. **What a TV says is not what it does.** A film counts as playing when its place moves, and nothing is saved before the TV has reached the place it was told.
6. **A TV is a viewer of its own**, next to the phone that started it: for keeping the PC awake, for updates that wait, and for how many conversions the PC carries.
7. **TVs are found, never typed in.** The page names a TV by a number of ours. It cannot name an address, and none is stored.
8. **The button is there only where there is a TV.** A household without one sees nothing of all this but a card in Settings.
9. **The standard library is enough** (checked: search, connection and commands; builds for Linux, Windows and macOS). `go.mod` and the page's strict header stay as they are, and nothing is loaded from the internet.
10. **After slice 2 the work stops until a real TV has played one film.** More code on an unproven base would be more to throw away.
11. **It can be taken out again.** Slices 2 to 4 are one package, two files in the server, one folder in the page and one table, and nothing else depends on them.

## 3. What a person sees and presses

### On the iPhone, a TV with AirPlay (slice 1)

1. Open a film and press Play, as always.
2. When Safari finds a TV with AirPlay, **Play on a TV** appears beside the other buttons under the film. Without such a TV it never appears.
3. Press it. Safari's own list opens. Choose the TV. The first time, a TV may show a code to type into the phone.
4. The film goes on on the TV from where it was, and the page says **Playing on the TV**. Pause, the time line and the subtitles stay on the phone, and on its lock screen. The phone may be locked, but Safari has to stay open: with AirPlay it is the phone that holds the film.
5. To come back, press the button again and choose the iPhone.

### On the iPhone, a TV with Google Cast (slice 2)

1. Open a film, on its page or in the player. When the PC has found a TV, or remembers one, **Play on a TV** stands beside the other buttons. (Looking takes about three seconds, so the first time the button can come a moment after the page.)
2. Press it. A box opens, **Which TV?**, with a line for each: its name, what it is, and whether it is free, showing something else, or not answering. At the foot: **Look again**.
3. Press a TV. The first time the box asks: *This TV has not been used with Local Media before. Is it yours?*, with its name in a field that can be changed, **Yes, play on it** and **Cancel**.
4. *Living room is getting the film…* The phone's own film stands still at its place meanwhile, and **Play here** takes everything back.
5. The TV plays from where the phone was. The page is now the remote control: cover and title, the time line, **Pause**, 10 seconds back, 30 seconds ahead, sound, subtitles, quieter, louder, sound off, **No picture?**, **Play here**, **Stop**.
6. Lock the phone or put it away. Whoever started the film finds the remote control again on any device they are signed in on: every page has a strip at its foot, *On Living room: the film's title*, with **Pause** and **Open the remote**.
7. **Play here** stops the TV and goes on on the phone at the same place. **Stop** stops the TV and keeps the place. The TV's own remote control works at any time, and the page follows it.
8. At the end the page offers the next episode with one press. (From slice 3 it starts by itself.)

### From a browser on a PC

The same button, box, remote control and strip, all within reach of Tab, the arrows and Enter. TVs with AirPlay appear only in Safari on a Mac.

### Both kinds of TV in one house

One button. If only AirPlay is there, it opens Safari's list at once. Otherwise it opens the box, which in the player on an Apple device has one line more: *A TV with AirPlay…*, which opens Safari's list.

### Somebody else, another TV

A TV that plays for somebody else says *in use*, never for whom. Pressing it asks first: *Somebody is watching on Living room. Starting your film stops theirs.* **Start it anyway**, **Cancel**. One's own film there is replaced without a question, its place saved. One person can play on two TVs; the strip then has two lines.

## 4. The ways to a TV, built and not built

**What M5 brings anyway.** Streamyfin (free, read at version 0.55.2 of October 2026) has a Google Cast button that its makers still call experimental; no code was found in it that saves the place while it casts, and none of its own for AirPlay in its film player. Infuse does AirPlay and Cast, some of it possibly behind its paid upgrade (its App Store text; not confirmed for today). On an Apple TV or a Google TV box the app on the TV itself will be the better everyday way: the TV's remote in the hand and no phone needed. This design does not compete with that. What it has that M5 has not: nothing to install and no second sign-in; the PC's browser and any phone, not only a phone with the app; a film that goes on without the phone, with its place kept; and TVs that have Google Cast but no app of M5's, such as LG sets from 2022 and Samsung sets from 2024. That is worth two ways, and no third.

| Way | Reaches | Built | Why |
|---|---|---|---|
| AirPlay, started by Safari | Apple TV; most Samsung and LG sets since 2018; many Sony, Vizio and Roku sets, some with Fire TV (guides of 2025 and 2026, not a list of Apple's). TCL, Philips, Panasonic, Hisense: not confirmed | Slice 1 | It is in the phone already, and little is missing |
| Google Cast, started by the PC | Chromecast; TVs and boxes with Google TV (Sony, TCL, Philips, Xiaomi and others); some Vizio; LG from 2024, and by update the OLEDs of 2022 and most sets of 2023; Samsung from 2026, and by update those of 2024 and 2025 (trade press, March and April 2026). Not Apple TV, Roku, or older Samsung and LG sets | Slices 2 to 4 | The largest family Safari cannot reach, and the only way that goes on without the phone |
| DLNA, handing one film to one TV | Nearly every Samsung, LG, Sony, Panasonic, Philips and Hisense set, old ones too. Not Roku or Fire TV | No | Next to the two above it adds perhaps 10 to 20 of 100 homes with a smart TV in Europe, under 10 in the US, fewer each year (guess). Most of these TVs take no list of chunks, so a converted film would need another way of sending (one long stream), other subtitles, and habits learned make by make. Old LG and Samsung sets have a browser, which M8 covers. The plan's rule against a DLNA *server* that TVs browse stands as well |
| AirPlay, started by the PC | As the first row | No | An unofficial program does it from Windows (read, October 2026) by copying a closed protocol. It would break with updates, unseen, in a house without a TV |
| Google's button in Chrome | As the second row | No | Needs https and Google's script. Slice 2 does more, so it takes the place of that experiment in M9 |
| A receiver page of our own on Cast TVs | As the second row | No | Needs an https address on the internet and a registration with Google. Stays past 1.0 |
| Our page in the TV's browser, steered by the phone | LG, Samsung, Fire TV | Not here | Belongs to TV mode (M8) |
| Miracast, Matter Casting, Open Screen, Windows' own casting | Few TVs, or none for films | No | A web page or a server cannot use them for this today |

**The order.** AirPlay first: the least work, the most makes, and part of it serves M5. Google Cast second: more work and the greater gain, but resting on things that only a real TV can confirm. Everything else after that TV.

Also left out: typing in a TV's address, hiding a TV, a list of models and their abilities, a queue of films, a volume slider.

## 5. How a TV is found, named, remembered and forgotten

**Found.** The PC asks the home network one question of 40 bytes: who takes Google Cast? (This is mDNS, the way printers are found.) It asks through every network card that is up, is no tunnel, and has a private IPv4 address in a network with room for more than two devices; at 0 and at 1 second, from an ordinary port; and takes answers for 3 seconds. Checked in a closed network on Linux: found within 1.5 seconds. There are two looks, and nothing listens in between:

- a **pressed** look (the box, or the card in Settings), at most every 3 seconds;
- a **quiet** look when a signed-in person opens a film, at most every 2 minutes for the whole PC. It connects to nothing. It only decides whether the button is there; once a TV is remembered, the button is there anyway.

Only those answers count that say they show a picture (`ca`, bit 1; loudspeakers and groups of them do not) and that pass the rules in section 10.

**Named.** A TV is called what it calls itself, until the person who uses it first gives it another name. The owner can change it later.

**Remembered.** A TV that was found but never used has a number in memory only. The first film on it, after the question *Is it yours?*, makes a row in the table `tvs`: its permanent number, its names, its model. Anybody who is signed in may answer that question (from M6 on not the profiles of children). The address is not kept, because TVs get new ones: each start looks the TV up by its number. A remembered TV that does not answer is listed as *no answer*, so that one sees it was looked for.

**Forgotten.** Settings gets a card **TVs**: the remembered ones, each with **Rename** and **Forget** (the owner's), **Look now** (everybody's), and the sentence *Anybody on your home network can see what a TV with Google Cast is playing.* Forgetting stops our film there and removes the row and what was learned. The TV can be used again, as a new one.

**With AirPlay** all this is the iPhone's. The page never learns a TV's name (read). It only keeps a note in its own browser that a TV was seen, for 30 days.

## 6. How it is decided what a TV gets

A browser reports what it plays (`web/src/caps.ts`), and `internal/playback` decides. A TV reports nothing to us, so the server keeps the report the TV cannot make, and the same decision code works on it.

**The safe start** is H.264 up to 1080p in normal colour with stereo AAC sound:

`Caps{Name: "Living room", PiecesOnly: true, HLS: true, Video: {h264}, Audio: {aac}, MaxChannels: 2}`, everything else empty.

Google's table names no Cast device with a screen that does less (summary), Apple's rules for chunks demand stereo AAC and recommend this H.264 (read), and it is what the TVs in the reports played. What today's decision code makes of it (checked, except for the limit on channels, which is new):

| Film | What the TV gets |
|---|---|
| H.264 with stereo AAC | Picture and sound untouched |
| H.264 with Dolby or 5.1 sound | Picture untouched, sound made stereo |
| 10-bit H.264, HEVC, DivX, VP9, up to 1080p | Picture converted, same size |
| 4K HEVC with HDR | Converted to 720p in normal colour, stereo |

**Down, by itself.** The TV reports an error, and the PC saw it ask for the film (otherwise it is the network, section 9). `playback.Replan` is asked with trouble decoding, as for a browser: at most two steps in one play, first to a converted picture, then to a smaller one. The person sees one line and presses nothing.

**Down, by hand.** A TV can also fail without a word: sound and no picture. Only the person can see that, so the remote has **No picture?**, which takes the same step.

**Up, by hand.** Where something was lost, the remote says what, and offers **Try the film's own picture**. The film is planned again with its own format, size and colour allowed. Once the place has moved for 10 seconds the page asks *Can you see the picture?* **Yes, keep it** or **No, go back**. No is a step down like any other.

**Last resort.** If the PC is too slow to convert a film for the TV, the film is planned once more with its own picture allowed and sent like that, and the page says that it may not show. Checked: HEVC films then go out untouched instead of being refused; 10-bit H.264, DivX and VP9 stay refused.

**Remembered (slice 4).** Up: a *yes* is written into the TV's report (`tvs.caps`), and the next film of that kind goes out untouched. Down: a failure becomes a lesson as for any device (M4, section 4): the first counts for that film, a second film for that kind of picture, for 30 days. A TV is a device with the same number in both tables (`devices.id = tvs.id`), so nothing new is invented for it. Until slice 4, both hold for the film at hand only.

**Per TV, not per model.** The model is noted with the TV and goes into the support file. When people have tried a model, a later version can start it higher. A table made from makers' pages would be a guess: they say what the chip can do, not what the player does with our chunks.

**With AirPlay** the first try is what the phone itself reported, but always as chunks: phone and TV mostly take the same, and Dolby sound stays untouched. If the TV does not start within 12 seconds, the page offers **Try a simpler form**, which is the safe start (with *the TV* for a name). That it was needed is kept in this browser for 30 days, and the next film then goes to the TV in that form at once.

## 7. Subtitles and sound

**Text subtitles, Google Cast.** All of the film's text subtitles are named when the film is handed over, and are switched on, changed and off without a break in the film. One is switched on only when its text is complete: a subtitle inside a big film has to be read out of it first, and the page says so. If the TV does not fetch the text when it is switched on (the PC sees that), the film is handed over again at its place with the subtitle on from the start. White letters with a black outline, in the size the TV chooses.

**Text subtitles, AirPlay.** They stand in the main list, each as one text for the whole film, which is what the server has already; the page switches on the one that was chosen. Real Apple TVs have shown both shapes, one text for the film and one for each chunk (reported, July and October 2026).

**Styled ones** are shown as plain words. **Picture ones** (from discs) cannot go to a TV until burning them into the picture is built (M4, slice 5); then choosing one is a new start at the same place. Until then the page says so.

**Sound, Google Cast.** Stereo AAC. In chunks the player in Cast TVs takes AAC with two channels and nothing more (read in the receiver of a project that has done this for years, which points to Google's own list of faults). Surround through Cast is not promised at any point here.

**Sound, AirPlay.** What the phone takes, Dolby untouched; stereo in the simpler form.

**Another language.** A new start at the same place, some seconds long. During AirPlay the TV may let go of the film at that moment (guess), and the page says how to get it back.

## 8. The rest of the evening

**The place.** With Google Cast the PC saves it: every 10 seconds, on pause, on stop and at the end, in the film's own time, through `library.SaveReport` like any player's. How much was played is the smaller of how far the place moved and how much time went by. Nothing is saved until the TV has come within 30 seconds of the place it was told and moved on from there; a TV that starts at the beginning instead is told to jump, once. With AirPlay the page saves it as always: Safari keeps the page awake while the film plays on a TV (read in WebKit's newest source, not seen on an iPhone).

**The next episode.** Slice 2: one press at the end. Slice 3: by itself, after *Next: … in 10 seconds* on the phone; after three episodes that nobody touched it waits for a press. One minute after the end the TV's player is closed. With AirPlay the page's own rule for the next episode holds, and may fail while the phone is locked (guess).

**Keeping the PC awake.** A TV whose place moved in the last 5 minutes counts as somebody watching (`ActiveViewers`). A film paused for longer lets the PC sleep, as on a phone.

**Updates.** A TV with a film open counts as watching, for up to 4 hours of pause (`Watching`), and is named to the owner who presses Update: *Anna on the TV Living room*. That holds also when the owner presses it on the very phone that started the film. The TV's own requests for chunks do not count for that phone.

**Signing out.** The play belongs to the sign-in that started it. When that is signed out, there or from the list of devices, the film stops on the TV and its addresses end (`Server.ended`).

**Two people.** Each has their own place. Whoever started a film steers it, from any of their devices. Others may take the TV after the question in section 3; the first person is told. The TV's own remote control is everybody's.

**Two TVs.** Each has its own play and its own conversion. The PC counts them like two viewers, and says so when it cannot carry both.

**Something else happens at the TV.** Another program is started on it, somebody else sends something, it is switched off or to another input: the place is saved and the page says what happened. The PC never fights for a TV.

**The program ends.** In the ordinary way it stops its films on TVs first. After a crash nothing goes on by itself; the place is saved to the last 10 seconds.

## 9. What is said when something fails

*Living room* stands for the TV's name. Words in bold are buttons.

| When | What the page says |
|---|---|
| No TV found | No TV found. A TV has to be switched on and in the same home network as the PC, not in a guest network. On some TVs Google Cast has to be switched on in their own settings first. **Look again** |
| A remembered TV is silent | Living room: no answer. Is it switched on? |
| It answered the look, but not the start | Living room does not answer. Switch it on and try again. **Try again** **Play here** |
| It shows something else | Living room is showing YouTube. Start the film there anyway? **Start it anyway** **Cancel** |
| Somebody else's film is on it | Somebody is watching on Living room. Starting your film stops theirs. **Start it anyway** **Cancel** |
| The TV asks for permission on its screen | Living room is asking whether this PC may play on it. Say yes on the TV. |
| Nobody said yes for 2 minutes | Nobody answered on the TV. **Try again** **Play here** |
| Its player does not open | Living room did not open its player. Press Home on the TV's remote control, then try again. **Try again** **Play here** |
| It took the film but asked the PC for nothing within 10 seconds | Living room was given the film but cannot reach this PC. Usually the TV is in another network (a guest network), or the firewall on the PC is in the way. **Play here** |
| It cannot play the film like this | Living room could not play it like this. Sending it in a simpler form… |
| Not in any form | Living room could not play this film. **Play here** |
| The PC is too slow, and there is no other way | This film has to be converted for Living room, and this PC is too slow for that. **Play here** |
| The PC is too slow, sent as it is | This PC is too slow to convert this film, so Living room gets it as it is. It may not show. |
| Something was lost | On Living room this film is shown in 720p and normal colour, because Local Media does not know yet what the TV can do. **Try the film's own picture** |
| Another program took the TV | Another app is using Living room now. Your film stopped at 47:12. **Go on on Living room** **Play here** |
| Another person took it | Somebody else started a film on Living room. Yours stopped at 47:12. **Play here** |
| It was switched off, or to another input | Living room is off or shows something else. Your film waits at 47:12. **Go on on Living room** **Play here** |
| It falls silent | Living room is not answering. Trying again… |
| It stays silent for 2 minutes | Living room stopped answering at 47:12. Your place is saved. **Play here** |
| It closed the film during a long pause | Living room closed the film while it was paused, at 47:12. Your place is saved. **Go on on Living room** **Play here** |
| The program was started again | This film is no longer playing on a TV. Your place is saved. **Play here** |
| A subtitle is not ready | The subtitles are being read out of the film. They come on by themselves. |
| A picture subtitle was chosen | These subtitles are stored as pictures and cannot be shown on the TV yet. |
| AirPlay: nothing moves for 12 seconds | The TV has not started the film. **Try a simpler form** **Back to the phone** |
| AirPlay: the TV let go | The film is on the phone again. To go on on the TV, press Play on a TV once more. |
| AirPlay, and the page was opened by the PC's name | TVs find this PC only by its number address. Open Local Media by that address (it is in Settings), then try the TV again. |

## 10. Safety

Rules for the new code; each has a test.

1. **The page never names an address.** It names a TV by our number for it, remembered or from the last look.
2. **A TV's address has to be the sender's own**, compared as numbers: the one in the answer is the one the answer came from, in the private network of the card that asked, and not one of the PC's own. Only the port is taken from the answer. At a TV the PC speaks Google Cast and nothing else, so nothing can send it on to another place.
3. **Answers are strangers' words.** A packet over 9,000 bytes, more than 64 entries, or names that point in circles: thrown away. A message over 64 KB ends the connection. Names are cut to 60 letters, control characters are taken out, and the page shows them as text.
4. **Only what is ours is steered or stopped.** Before every command the address of what is playing is compared with the one we gave.
5. **A TV gets one film and nothing more:** the title, the cover and addresses with a secret of 128 bits, made for this film and this sign-in. They end with Stop, with sign-out, and 12 hours after they were last used. No cookie, no path, no file name, no list of films.
6. **Anybody on the home network can ask a Cast TV what it shows**, and would read the title and that address. That is how Google Cast is made, with every program that uses it. Settings says it in one sentence. Tying the address to the TV's own was considered and left out: a TV with a cable and Wi-Fi may fetch from another address than it answers from.
7. **The TV's certificate is not checked**, as in the programs this was learned from (read). Somebody inside the home network who pretends to be a TV would get what a TV gets.
8. **Every look, start and command** needs a signed-in person and the page's own header, like every request that changes something. Renaming and forgetting are the owner's. Whose film is on a TV is told to nobody but the owner, and to them only when an update waits for it.
9. **Neither the log nor the support file has a TV's name, address or number.** The model is in both.
10. **Pages from elsewhere.** The player inside a TV is such a page, so the addresses with a secret answer with `Access-Control-Allow-Origin: *`. With the star a browser sends no cookies, and without the secret there is nothing to read. No other route gets it.

## 11. Interfaces

### 11.1 Routes

| Route | Policy, and its line in `whose_test.go` | Slice |
|---|---|---|
| GET `/hls/{token}/main.m3u8` | SignedLink, `handedOut` | 1 |
| GET `/hls/{token}/sub-{n}.m3u8`, `/hls/{token}/sub-{n}.vtt` | SignedLink, `handedOut` | 1 |
| GET `/hls/{token}/poster` | SignedLink, `handedOut` | 2 |
| POST `/api/tvs/look` | Session, new line `tvs`: which TVs there are and whether one is in use, never by whom | 2 |
| PUT, DELETE `/api/tvs/{id}` | Owner, `owners` | 2 |
| POST `/api/items/{id}/play-on-tv` | Session, `films` | 2 |
| GET `/api/tv-plays` | Session, `own` | 2 |
| POST `/api/tv-plays/{id}/{do}` | Session, `own` | 2 |

The lists live in `internal/server/tvlist.go` (slice 1), TVs and their routes in `tvs.go`, plays in `tvplay.go` (slice 2).

- **A SignedLink row answers GET, HEAD and OPTIONS** from its one line in the table. `guard` answers OPTIONS on these rows itself (204); all other rows stay as they are. Every answer, errors too, carries `Access-Control-Allow-Origin: *`, `-Allow-Methods: GET, HEAD, OPTIONS`, `-Allow-Headers: Content-Type, Accept-Encoding, Range`, `-Expose-Headers: Content-Length, Content-Range, Accept-Ranges`. Chunks and headers go out through `http.ServeContent`, so that lengths and ranges are right: an Apple TV first asks a file for two bytes and wants a 206 (reported).
- The main list, the subtitle lists and their texts join `filmRoutes`. In `watched`, a request for the film of a TV is a sign of the TV, not of the sign-in.
- `POST /api/tvs/look` `{"quiet": true}` answers at once with what is known and starts a look if one is due; `"looking": true` then tells the page to ask again after 4 seconds. Without `quiet` it answers when the look is over. Answer: `{"looking": false, "tvs": [{"id", "name", "model", "known": true, "answers": true, "shows": "YouTube", "inUse": "" | "mine" | "others"}]}`.
- `PUT /api/tvs/{id}` `{"name"}`.
- `POST /api/items/{id}/play-on-tv` `{"tv", "atMs"?, "audio"?, "subtitle"?, "mine"?: true, "name"?, "takeOver"?: true}`. `atMs` is the film's own time; without it the saved place counts. 202 with `{"play": …}`. 409 with `{"error", "why": "new"}` if the TV was never used and `mine` is missing; with `"why": "person"` if somebody else's film is on it and `takeOver` is missing. Where the look has said that another *program* is on the TV, the page asks before it sends anything. If that turns out only when the TV is reached, the play is over with `"why": "other-app"`, and the page asks and sends the request again with `takeOver`.
- `GET /api/tv-plays` `{"plays": [play]}`, the asker's own. A play is `{"id", "tv": {"id", "name"}, "item": {"id", "title", "show", "season", "episode"}, "state", "why", "app", "words", "placeMs", "ageMs", "lengthMs", "audio", "subtitles", "volume": {"fixed", "muted"}, "lost": [], "can": ["simpler", "better", "keep"], "next": {"id", "title"}}`. `words` is the sentence of section 9; its buttons follow from `state`, `why` and `can`. `ageMs` is how old the place is, so that the page counts on by its own clock. `audio` and `subtitles` are as in Play's answer, subtitles with `"ready"`.
- `do` is `pause`, `play`, `jump {"toMs"}`, `sound {"audio"}`, `subtitles {"key"}` (`""` for none), `volume {"by": 1 | -1}` or `{"muted"}`, `simpler`, `better`, `keep {"yes"}`, `stop`. Anything else is 404. The answer is 202 with the play as it is now; the command runs on its own, and the page sees the result when it asks next.

### 11.2 Play

`POST /api/items/{id}/play` gains, all optional:

- `"tv": "along"`: the film may be handed to a TV by Safari. The device's own report, with `PiecesOnly` set. `"tv": "safest"`: the safe start instead of the report. The answer to either has `"list"`, the address of the main list, next to `"url"`, and the first chunk is begun at once (`Ready`, 11.4).
- `"here": true`: take the film back from a TV. The TV is stopped, its place saved, and the answer goes on from there. Without it, a film the asker has on a TV is answered with `{"onTV": play}` and nothing is opened.

The body of `handlePlay` becomes a function that the page, a TV and M5's store apps share: `openPlay(ctx, user, playAsk) (*opened, *notOpened)`. M5 wants the same, and its trial made this cut in about 70 lines with the play tests unchanged; whoever comes first makes it. `playAsk` names the film, the sound, the wish for lighter, the report to decide by (`caps`; the choice among several copies of a film goes by it too) and, new here, `screen` ("" or the TV's number): whose conversion it is, and that `noteClock` is left alone, because the keeper (11.6) turns a TV's times into film time itself.

### 11.3 The lists

`main.m3u8`, tried here in this form (but for `AVERAGE-BANDWIDTH`):

```
#EXTM3U
#EXT-X-VERSION:7
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="English",LANGUAGE="en",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,URI="sub-1.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=12000000,AVERAGE-BANDWIDTH=6000000,CODECS="avc1.640028,mp4a.40.2",RESOLUTION=1920x1080,FRAME-RATE=23.976,SUBTITLES="subs",CLOSED-CAPTIONS=NONE
index.m3u8
```

- `CODECS` is read from the finished header (`avcC`: the three bytes after the version, in hex; `hvcC`: `hvc1.` with profile, reversed flags, tier and level, and the constraint bytes without trailing zeros), so the main list waits for it. `RESOLUTION` and `FRAME-RATE` are those of what is sent. They have to be true: Shaka, the engine in Cast TVs, asks the TV about them before it starts (read), and a TV that says no is something we can learn from.
- `BANDWIDTH` is the ceiling of the converted picture plus the sound, or twice the file's average where nothing better is known. With one entry nothing is chosen by it.
- Without `CLOSED-CAPTIONS=NONE` Shaka fetches the first chunk of the film before the wanted one (checked).
- `VIDEO-RANGE` (HDR) is written only for a Cast TV that gets an HDR picture untouched, so that one without HDR says no. For AirPlay it is left out: an Apple TV set to normal colour refuses such a list without a word (reported).
- For a Cast TV the subtitle lines are left out; its subtitles are named in LOAD. Names of subtitles are unique (a second *English* is *English 2*) and without quotation marks, because the page finds them by name. Other sound tracks are not listed.

`sub-1.m3u8` is a finished list with one entry as long as the film: `sub-1.vtt?clock=1`. That text begins with `WEBVTT` and `X-TIMESTAMP-MAP=MPEGTS:<90 x (1000 + LeadMs)>,LOCAL:00:00:00.000` and keeps the film's own times. Without `?clock=1` it has no such line, and its times are moved by `LeadMs` as those of `<track>` are today; that is the copy a Cast TV gets. Checked in the two players that stand in for a TV (Shaka 4.15.56 and hls.js 1.7.4), with `LeadMs` 0 and 5,000: captions and picture together to within 0.1 second. Not tried in Apple's player.

### 11.4 `internal/playback` and `internal/hls`

```go
// playback.Caps gains
Name        string // what sentences call the device; "" for "this browser" and "this device"
PiecesOnly  bool   // always chunks, never the file; "is packaged as MP4" is then no reason
MaxChannels int    // the most sound channels it takes; 0 for any

// hls.Spec gains
Screen string // "" for the sign-in's own browser, else a TV's number
Note   any    // the server's own note on the film, kept as long as the session

func (m *Manager) Note(token string) any
// Ready makes the chunk that holds placeMs (the film's own time) and, with it, the header.
func (m *Manager) Ready(ctx context.Context, token string, placeMs int64) error
// Converting counts the pictures being converted, without those that except names.
func (m *Manager) Converting(except func(owner, screen string) bool) int
```

- A test goes through all planner cases with `Name` set: no sentence may say *browser* or *this device*.
- How many films may be open is counted for each sign-in and screen; signing out goes by `Owner` alone. The phone's own film does not count as busy when a TV takes over: it is about to be closed.
- `Ready` is called before the film is handed over and before every jump. Shaka waits about 10 seconds for a chunk, asks once more, and gives up (checked; 7 seconds are fine). One call for chunk and header starts the converter once, not twice.
- The note holds the film, the file, the screen, the subtitles in the page's order and `LeadMs`. The list and subtitle routes need nothing else.

### 11.5 `internal/cast` (slice 2)

Google Cast, as far as one film on one TV needs it. It knows nothing of the library, of people or of the database.

```go
type TV struct {
	ID, Name, Model string
	Shows           string         // what it is showing, "" for nothing
	At              netip.AddrPort
}

func Look(ctx context.Context, wait time.Duration) ([]TV, error)

type Film struct {
	List, Title, Show string // List is the address of the main list
	Season, Episode   int
	Poster            string
	LengthMs          int64
	Subtitles         []Subtitle // numbered from 1
	Subtitle          int        // the one that is on from the start, 0 for none
}

type Subtitle struct{ URL, Name, Language string }

type Status struct {
	State              State // none, opening, playing, paused, waiting, ended, failed, taken, closed
	Code               int   // the TV's own number for what failed
	PlaceMs            int64 // on the TV's clock, as it was at At
	At                 time.Time
	Muted, VolumeFixed bool
	App                string // another program that is on the TV
	Asks               bool   // the TV is asking on its own screen
	Dark               bool   // it went into stand-by or to another input during the film
}

func Dial(ctx context.Context, at netip.AddrPort) (*Remote, error)

func (r *Remote) OurEnd() netip.Addr       // the PC's own address on this connection
func (r *Remote) Status() Status
func (r *Remote) Changed() <-chan struct{} // Status has changed
func (r *Remote) Done() <-chan struct{}    // the connection is gone
func (r *Remote) Open(ctx context.Context, takeOver bool) error
func (r *Remote) Load(ctx context.Context, f Film, placeMs int64) error
func (r *Remote) Play(ctx context.Context) error
func (r *Remote) Pause(ctx context.Context) error
func (r *Remote) Jump(ctx context.Context, placeMs int64) error
func (r *Remote) Subtitle(ctx context.Context, n int) error
func (r *Remote) Louder(ctx context.Context, steps int) error
func (r *Remote) Mute(ctx context.Context, on bool) error
func (r *Remote) Stop(ctx context.Context) error // closes the TV's player, if what it plays is ours
func (r *Remote) Close()                         // lets go of the TV and leaves the film alone
```

The server holds a `Remote` through a small interface of its own with these methods (`screen`), so that the keeper can be tested without a network. There is one kind of screen and no plan for a second.

### 11.6 The keeper (`internal/server/tvplay.go`, slice 2)

One goroutine for each play, all of it in memory, started with `survive`. It alone speaks to its TV; routes hand it commands and read its last state.

1. `starting`: look the TV up by its number (the last look, if it is under a minute old), `Dial` (5 s), read what the TV shows. Something else there and no `takeOver`: over.
2. `openPlay` with the TV's report. Not possible: over, with the words Play has for it.
3. Side by side: `Open` on the TV (20 s) and `Ready` at the place. Then `Load`, with addresses that begin with `OurEnd()` and the program's port, at the place plus `LeadMs`.
4. `asking` while the TV asks on its own screen (2 minutes). `playing` when the place moves, and now the phone closes its own film. That may take 30 s from `Load` (9.5 s were seen on a Sony set, reported); longer counts as an error. `paused` and `waiting` as the TV says.
5. While it plays: a sign of life both ways every 5 s, and 12 s without one count as gone; the place asked for and saved every 10 s.
6. An error: section 6. No request for the film within 10 s of `Load`: section 9.
7. The connection breaks: the film goes on by itself, since the TV fetches it from us. Try again after 5 s, then every 10 for 2 minutes, then look once more by number. Our player is still there: take it up again. Our own address has changed: `Load` again at the place.
8. `over`, with `why`: `finished`, `stopped`, `other-app`, `other-person`, `silent`, `closed`, `refused`, `unreachable`, `cannot`, `signed-out`. Kept for the page for 10 minutes. The TV's player is closed 60 s after the end.

The page asks for its plays every 2 s while it can be seen.

It joins what is there: `Watching()` gets a line for each play (without a sign-in, so that `watchingBesides` leaves none out), `ActiveViewers` counts the plays that moved, `ended` stops those of a sign-in, `Close` stops them all and waits 2 seconds at most.

### 11.7 The database (slice 2)

The next free schema number when it lands, with a sample of the old database for the upgrade test, as always.

```sql
CREATE TABLE tvs (
  id TEXT PRIMARY KEY,
  cast_id TEXT NOT NULL UNIQUE,      -- the TV's own permanent number
  name TEXT NOT NULL,                -- as it calls itself
  own_name TEXT NOT NULL DEFAULT '', -- as the household calls it
  model TEXT NOT NULL DEFAULT '',
  last_used_at INTEGER NOT NULL      -- the last one used stands first
);
```

Slice 4 adds `caps TEXT NOT NULL DEFAULT ''`: what this TV has been seen to play, empty for the safe start.

### 11.8 The page

A folder `web/src/tv/`: `airplay.ts` (11.9, slice 1); `plays.ts` (asks the server, counts on between two answers), `WhichTV.tsx`, `Remote.tsx`, `Strip.tsx` and `tv.css` (slice 2). `Watch.tsx` and the film page get the button, `App.tsx` the strip, `Settings.tsx` the card. The time line jumps when it is let go of, not while it is dragged. The volume is never set at the start, and its buttons are not shown where the TV says it is fixed. The page says *TV*; it says *Google Cast* and *AirPlay* only where a person has to look for them in a TV's own settings. The button has a sign of its own, neither Google's nor Apple's, and the card in Settings has the line *Google Cast is a trademark of Google LLC*.

### 11.9 AirPlay: what is used of Safari

All of it exists on a page without https (read).

1. A listener for `webkitplaybacktargetavailabilitychanged` on the `<video>`. `event.availability === 'available'`: show the button, note the day in this browser. Safari looks for TVs only while somebody listens and the film can be seen.
2. The button calls `video.webkitShowPlaybackTargetPicker()` in the press itself, with nothing awaited before it, or Safari refuses.
3. `webkitcurrentplaybacktargetiswirelesschanged`, then `video.webkitCurrentPlaybackTargetIsWireless`. On the TV: say so; do not judge a missing picture or sound (the page may then see a film without a size; guess); choose the subtitle again. Off it: believed after 1 second; if there is no picture on the phone after 3, load again at the place.
4. **The phone's everyday way stays as it is** until this browser has seen a TV in the last 30 days: plain list, `<track>`, files as they are. After that Play is asked with `"tv": "along"`, the page uses `list`, drops its `<track>`s, and finds its subtitle by name in `video.textTracks`. If that list fails on the phone itself, the film is asked for once more in the everyday way.
5. The first time, the TV is picked while the everyday form plays. If subtitles are on, the address is changed once, at the same place, without emptying the `<video>`.
6. A subtitle's `mode` is set to `showing` after the page itself has fetched its whole text once.
7. A WebM film that is sent as it is cannot go to a TV (read). From the next time on it goes as chunks, like everything else.

### 11.10 Google Cast: what is used of the protocol

Google documents its own kits, not this protocol. It is known from programs that have used it for years (read: pychromecast, which Home Assistant uses; go-chromecast; node-castv2; go2tv; VLC; Chromium). No Google account, key or script is needed. Whether Google minds such programs: no text was found.

**The question**, to 224.0.0.251 port 5353, from an ordinary port and with the top bit of the class set, so that the answer comes straight back (RFC 6762, sections 5.4 and 6.7): `0001000000010000000000000b5f676f6f676c6563617374045f746370056c6f63616c00000c8001`. **The answer**: SRV (port), A (address), TXT with `id`, `fn` (name), `md` (model), `ca` (abilities: 1 picture, 4 sound, 32 group), `rs` (what it shows). The card to ask through is set with `IP_MULTICAST_IF` in two small files, one for Windows and one for the rest.

**The connection**: TLS to that port (8009), the TV's own certificate. A message is its length in 4 bytes and a protobuf of six fields: version (0), source, destination, namespace, kind (0, text), text. The first and fifth are written although they are 0. The first message, which a test holds byte for byte: `000000580800120873656e6465722d301a0a72656365697665722d30222875726e3a782d636173743a636f6d2e676f6f676c652e636173742e74702e636f6e6e656374696f6e280032127b2274797065223a22434f4e4e454354227d`.

**The messages.** JSON; the namespaces begin with `urn:x-cast:com.google.cast.`; `requestId` is ours and above 0, and a message with 0 came unasked.

| Namespace | We send | We hear |
|---|---|---|
| `tp.connection` | `CONNECT` to `receiver-0`, then to the player's `transportId` | `CLOSE`: the player has ended |
| `tp.heartbeat` | `PING`, `PONG` | the same |
| `receiver` | `GET_STATUS`, `LAUNCH {appId: "CC1AD845"}`, `STOP {sessionId}`, `SET_VOLUME {volume: {level} or {muted}}` | `RECEIVER_STATUS` (`applications[{appId, displayName, sessionId, transportId, isIdleScreen}]`, `volume{level, muted, controlType, stepInterval}`, `isStandBy`, `isActiveInput`), `LAUNCH_ERROR`, `LAUNCH_STATUS` with `USER_PENDING_AUTHORIZATION` |
| `media`, to the player | `LOAD`, `PLAY`, `PAUSE`, `SEEK {currentTime, resumeState}`, `EDIT_TRACKS_INFO {activeTrackIds}`, `GET_STATUS`; all but the first and last with `mediaSessionId` | `MEDIA_STATUS` (`playerState`, `idleReason`, `currentTime`; often only what changed, so it is merged), `LOAD_FAILED {detailedErrorCode}`, `LOAD_CANCELLED`, `INVALID_REQUEST` |

```
{"type":"LOAD","requestId":7,"sessionId":"…","autoplay":true,"currentTime":1525.5,"activeTrackIds":[],
 "media":{"contentId":"http://<PC>/hls/<token>/main.m3u8","contentType":"application/x-mpegURL","streamType":"BUFFERED",
  "duration":6000,"hlsSegmentFormat":"fmp4","hlsVideoSegmentFormat":"fmp4",
  "metadata":{"metadataType":1,"title":"…","images":[{"url":"http://<PC>/hls/<token>/poster"}]},
  "textTrackStyle":{"backgroundColor":"#00000000","foregroundColor":"#FFFFFFFF","edgeType":"OUTLINE","edgeColor":"#000000FF"},
  "tracks":[{"trackId":1,"type":"TEXT","subtype":"SUBTITLES","trackContentId":"http://<PC>/hls/<token>/sub-1.vtt",
             "trackContentType":"text/vtt","language":"en","name":"English"}]}}
```

- An episode has `metadataType` 2 with `seriesTitle`, `season`, `episode`. `currentTime` is always sent, so that nothing depends on whether a player follows the list's own word on where to begin.
- A TV is free when no program is on it, or only its idle screen (`isIdleScreen`, or `appId` `E8C28D3C`), or the ready-made player with nothing in it, which is then joined instead of opened.
- Of `detailedErrorCode`: 104 not supported, 301 a chunk not fetched, 311 and 312 a list not fetched, 411 and 412 a list not understood (read). Every code goes to the log.
- `IDLE` with `INTERRUPTED` and another program in the status: the TV was taken. The same after a `LOAD` of our own for the old `mediaSessionId`: nothing to worry about. `IDLE` with `FINISHED`: the end.
- `isActiveInput` turning false, or `isStandBy` turning true, during a film: it is paused. Only the change counts: some sets say it wrongly all the time (read: Home Assistant has a setting to ignore it).
- When only our side goes away, no `CLOSE` is sent: it can end the player (reported, Home Assistant issue 191584).
- `controlType: "fixed"`: the volume is not ours to change.
- The player is Google's ready-made one (`CC1AD845`). It needs no registration, and Home Assistant and Streamyfin use it. Nothing in it can be changed, and Google recommends it only for trying things out (summary). If it ever goes away, a receiver of our own is the only way on, which is outside this plan.

## 12. Proof

| Part | Proven without a TV by | Only a real TV shows |
|---|---|---|
| Lists, subtitles, headers of answers | `go test`: the text of the lists; `CODECS` for H.264 and HEVC; HEAD, OPTIONS and ranges; everything ends at sign-out. In the browser test, from another address: Shaka 4.15.56 (Apache-2.0; for tests only, never shipped) and hls.js play the program's real chunks; a white flash and its caption come together, also in a clip whose clock runs ahead | HEVC, HDR and 4K in our chunks; how long it takes to start |
| AirPlay: list and subtitles | GitHub's Mac, twice: Safari's engine plays the main list and lists its subtitles; a small program around Apple's own player, the one in iPhones and Apple TVs, plays it, finds the subtitles and reads their times. **This is the first thing to try in slice 1**, because the clock line has not been tried there | Whether a TV shows them; what happens when the sound is changed |
| AirPlay: the page | The events of 11.9 sent by a test, with a pretended answer to *is it on a TV* | Whether Safari sends them as its source says; the locked phone |
| The search | Two network cards in a closed network on Linux, with a pretended TV; answers that lie, are too long, or come from the wrong place; builds and starts on Windows and macOS | Being found over Wi-Fi; a Windows PC with several network cards |
| The protocol | Bytes held by tests; a pretended TV in Go that speaks it, fetches the film as a page from elsewhere would, and can refuse, ask, fail with a code, fall silent, be taken over, close, or go to stand-by. (The trial's stand-in reads with pychromecast's own message format, and pychromecast could steer it too) | The habits of real ones: Samsung's and LG's own Cast, long pauses, Google's updates |
| The keeper | Each line of section 9 as a sequence with a pretended screen and a clock the test moves; two people, two TVs, sign-out, update, restart | Wrong or missing words from a real TV |
| The page | The keyboard-only journey, with the pretended TV: choose, *Is it yours?*, pause, jump, subtitles, *Play here*. Where that TV is, the program is told by a setting that exists only in a build for tests | |

What stays open even with every test green, and is said to the owner: whether a real TV is found, starts, and shows a film at all.

## 13. The owner

### What is said now

> There is no TV to try on, so here is what I know and what I do not. When a TV with AirPlay comes into the house (Apple TV, most Samsung and LG sets since 2018, many Sony and Roku sets), start a film on the iPhone, make it fill the screen, press the AirPlay sign and choose the TV. The TV fetches the film from your PC, and the phone is the remote control. It should work, but nobody has tried it with this program, and subtitles do not come along yet. If a TV refuses, use the iPhone's screen mirroring and leave the film in the page, not filling the screen; then subtitles can be seen too.
>
> For TVs and sticks with Google Cast, Safari can do nothing by itself. There the PC would start the film and the phone would steer it. I can build that and test it against stand-ins. I cannot promise that it works on your TV until there is one, and the first evening with a real TV will probably find faults. If you get a TV, tell me the make. Until then a borrowed stick is enough to try it: it works in any screen with an HDMI socket, a PC's screen too.

### Five minutes with a real TV

*Before: the TV is on and in the same home network as the PC and the phone, not in a guest network. The laptop is open and plugged in. The newest version is installed. Write down what you see, also what goes well.*

1. Open a film on the iPhone and press Play. Does **Play on a TV** appear within ten seconds? If not: Settings, TVs, **Look now**. What does it say?
2. Press it and choose the TV. How many seconds until there is a picture?
3. Is the picture right, is there sound, and do lips and words fit?
4. Jump ten minutes ahead on the phone. Pause, wait a minute, play.
5. Switch subtitles on. Do they come, and at the right moment?
6. Lock the phone for a minute. Unlock it. Does it show the right place?
7. Press **Play here** (with AirPlay: choose the iPhone in the list). Does the film go on on the phone from the same place?
8. If you have a 4K film, start it on the TV. How does it look? With Google Cast: press **Try the film's own picture**. Better, the same, or black?
9. Settings, Support file. Send it to me with the make and model of the TV.

## 14. Slices, in order

Sizes are lines of program and lines of tests, estimated from the trial code.

1. **AirPlay made good.** *Gives:* text subtitles on the TV, a button in the page, a page that knows where the film is, and a simpler form when a TV refuses. An iPhone that has never seen a TV notices nothing. If no TV ever comes, `openPlay` and the limit on sound channels still serve M5, and the main list serves its apps that use Apple's own player. *Proof:* section 12, the first three rows, Apple's own player before anything else. *Size:* 450 and 450. *Needs:* the new look, how Play decides (`prog/play`) and the accounts (`prog/household`) landed. It is best built next to the start of M5. M4's decision 14 put these subtitles off; this slice takes them up.
2. **One film on a TV with Google Cast, by hand.** *Gives:* everything in section 3 for these TVs, from any browser, with the phone asleep: find, choose, play, steer, take back, the strip, the card in Settings, the place, two people, and up and down for the film at hand. *Proof:* the other rows. *Size:* 1,650 (`internal/cast` 550, server 650, page 450) and 1,300. Three parts can be built side by side once 11.1 and 11.5 are fixed: the package with the pretended TV, the keeper with a pretended screen, the page. *Needs:* slice 1, and `library.SaveReport` (`prog/library`).

   **Stop.** A real TV has played one film, by the list in section 13, and what it found is repaired.
3. **The next episode by itself.** *Gives:* a series that goes on with the phone in the pocket, and waits after three episodes nobody touched. *Proof:* the keeper's test with a clock that is moved. *Size:* 200 and 200. *Needs:* the stop above, and the server's answer to which episode is next (planned with the everyday evening).
4. **What a TV takes is remembered.** *Gives:* a 4K film goes out untouched the second time, and what failed is not tried again for 30 days; **Forget** clears it. *Proof:* tables of what was learned and what is then planned. *Size:* 150 and 150. *Needs:* the stop above, and the lessons per device (M4, slice 6).

## 15. What is known, and from where

| Claim | How sure | From |
|---|---|---|
| Our chunks play behind the main list of 11.3 from another address; the plain list does not in Shaka (error 3014) but does in hls.js; captions fit | Checked, 23 December 2026 | Shaka 4.15.56, hls.js 1.7.4, Chromium 158 |
| Cast TVs use Shaka for such lists by default | Summary; the pages give November 2025 and May 2026 for the change | developers.google.com/cast/docs/release-notes, web_receiver/shaka_migration |
| Search, connection and commands work with the standard library | Checked, against a stand-in | pychromecast 14.0.10 |
| Without `Access-Control-Allow-Origin` nothing plays | Checked, both players | as above |
| Shaka on a Cast TV asks the TV about format, size, frame rate and HDR before it starts | Read | Shaka, `lib/polyfill/media_capabilities.js` |
| Plain http is allowed for a film on a Cast device | Read | Chromium, `cast_content_browser_client.cc`, `cast_web_contents_impl.cc` |
| Sound in chunks: AAC with two channels only | Read | jellyfin-chromecast, citing Google's issues 69112577 and 330548743 |
| Every Cast device with a screen plays H.264 to at least level 4.1; HEVC and 4K differ by model | Summary | developers.google.com/cast/docs/media |
| Google Cast on Samsung and LG sets | Trade press | 9to5google.com 2 April 2026 and 14 October 2024, sammobile.com 24 March 2026, whathifi.com |
| The ready-made player is used by Home Assistant and Streamyfin; go2tv gave it up in April 2026 because the progress bar could stay on the picture | Read, reported | github.com/alexballas/go2tv, pychromecast issue 431 |
| A Cast TV took a film and showed only a logo until the PC's firewall let it in | Reported, June 2026 | go2tv issue 152 |
| Safari gives the TV the address alone, no cookie; the TV fetches it itself | Reported with a recording, Mac to LG, November 2026 | pyatv pull request 2941 |
| A web page with a home server's chunks of our kind plays over AirPlay on an Apple TV and an LG set | Reported, November 2026 | den-edge issue 1202 |
| AirPlay to a Samsung set from Safari plays video | Reported, December 2026 | streamyfin issue 2657 |
| An LG set of 2024 refuses such chunks, not explained | Reported, open since 21 December 2026 | AetherEngine issue 1356 |
| `<track>` does not reach a TV; subtitles in the main list do | Read (two makers of players), reported | THEOplayer and Flowplayer guides; send-airplay2 pull request 32; AetherEngine |
| What Safari does while on a TV: page kept awake, list only on a press, WebM left out, subtitle choice passed on | Read; the newest source, which can be ahead of an iPhone | WebKit: `HTMLMediaElement.cpp`, `MediaElementSession.cpp`, `MediaPlayerPrivateWebM.mm`, `MediaPlayerPrivateAVFoundationObjC.mm` |
| The 12 seconds and the 1 second of 11.9 | Read in a page that does this | den-edge, `Player.svelte` |
| Which TVs have AirPlay | Guides, not Apple's list | igeeksblog.com, macrumors.com 14 July 2021, lg.com help |
| Apple's rules for lists and chunks | Read | HLS authoring specification, June 2025 |
| Windows lets answers to such a question in for 3 seconds where no rule allows more. The installer's rule names the whole program and no protocol | Read (an old Microsoft page); checked in `packaging/installer.iss`. That no protocol means every protocol is from memory, to be seen on GitHub's Windows machine | learn.microsoft.com, Windows Server 2003 pages on the firewall |
| What the safe start makes of each kind of film; the last resort | Checked, 23 December 2026 | the planner on `prog/play` |

## 16. Not known

- Whether Apple's player keeps subtitles in step with the clock line of 11.3 (first try of slice 1), and what it makes of an HDR film behind a main list without `VIDEO-RANGE`.
- Whether HEVC, 4K and HDR in our chunks play on any Cast TV.
- Whether a Cast TV fetches a subtitle that is switched on later, or needs it from the start (the PC notices and helps itself, section 7).
- How long the ready-made player stands a pause. Google asks others to close after 20 minutes (summary).
- Whether its progress bar still stays on the picture on some TVs.
- Whether Samsung's and LG's own Cast differs from Google's.
- Whether AirPlay keeps the film when the next one starts or the sound changes, with the phone locked.

## 17. What changes in the plan when this is taken up

- `PLAN.md`, M9: the sentence on a Cast button in Chrome goes; slice 2 takes its place.
- `PLAN.md`, the list of devices: Chromecast by slice 2; LG and Samsung sets get *AirPlay, or Google Cast on newer ones* next to TV mode; the iPhone's AirPlay with text subtitles.
- `PLAN.md`, *What we are not building*: DLNA stays, now also for handing over one film. A receiver of our own stays past 1.0.
- `docs/design/M4.md`, decision 14: text subtitles for AirPlay are no longer put off.
- The list in section 13 becomes `docs/checklists/TV.md` when slice 2 is built.
