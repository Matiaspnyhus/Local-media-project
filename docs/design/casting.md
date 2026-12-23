# Sending a film to a TV: final design

For whoever builds this; what the owner is told is in section 14. Written on 23 December 2026, after the owner's answer that there is no TV for now, but that sending a film from the phone to a TV would be nice. Revised the same day after two critics had read it (section 19).

**Nothing of it is built, and no slice is begun before the owner says to go on.** There is no TV to try anything on: section 13 says what stand-ins prove, section 17 what only a real TV can show.

How sure a thing is stands beside it. **Checked**: tried here, with this program's own chunks or code. **Read**: in source code, a standard or a maker's page. **Summary**: only in a search engine's summary of a page that could not be opened from here. **Reported**: users say so. **Guess**: worked out, not seen. The sources are in section 16.

## 1. In short

A web page on an iPhone cannot reach every make of TV in one way. So there are three, each worth something alone:

- **Another screen that shows our page, steered by the phone.** First of all the laptop's own, with or without a TV on its cable. It works with every make of TV, can be proven completely without one, and is of use in a house that has none.
- **Google Cast**, the way of Chromecast sticks and of TVs and boxes with Google inside; LG and Samsung have begun to build it in. Safari cannot do it, so the phone only asks: the PC finds the TV and starts the film on it, and the phone is the remote control and may sleep. It needs the internet, because the TV opens a page of Google's for it.
- **AirPlay**, Apple's way. Safari gives the TV the film's address, and the TV fetches the film from the PC. Most of it is there; missing are subtitles on the TV, and a page that can be used for something else meanwhile.

Six slices. Three can be built without a TV: (1) small repairs, so that a first evening with AirPlay is not spoiled by our own page; (2) the phone steers another screen; (3) **Try this TV**, three minutes of made pictures on a TV with Google Cast, with questions about what one sees. **Then the work stops until a real TV has run that test.** Its make decides what follows: (4) a film on a TV with Google Cast; (5) AirPlay with subtitles; (6) the next episode by itself.

What should work today with nothing built, a cable first of all, stands in section 14.

## 2. Decisions

1. **Each way by the one who can.** AirPlay belongs to the phone: only Safari can start it, on a press (read). Google Cast belongs to the PC: Safari has no way to it, and Google's own button for Chrome needs a script from the internet and a secure (https) page. Our page has neither, and that stays so.
2. **A real TV comes before the big part.** Of the code whose worth hangs on a TV, only the connection, the lists and the test are built before one has run the test.
3. **One remote control for every screen,** built first against our own page on another screen, where all of it can be proven.
4. **AirPlay's everyday way stays as it is:** the TV gets what the phone was playing. The address changes only for subtitles, only after the TV has taken the film, and back again if the TV does not like it.
5. **A TV with Google Cast always gets chunks behind one main list, never the file.** That is one way of sending to prove, and subtitles come along. The engine in these TVs refuses our plain list and plays the same chunks behind a main list with one entry (checked).
6. **Start with what should work and learn from what happens, per TV.** What a TV does counts, not what it says: a film plays when its place moves.
7. **A TV is a viewer of its own** next to the phone that started it: for keeping the PC awake, for updates that wait, and for how many conversions the PC carries.
8. **TVs are found, never typed in.** The page names a TV by a number of ours. It cannot name an address, and none is stored.
9. **The button is always there, and the box behind it always says something useful.** Another screen is always near: the PC's own. Nothing is searched for before somebody presses.
10. **Google is told as little as possible, and the owner is told that:** a neutral title and no cover, unless the owner switches them on.
11. **The standard library is enough** (checked). `go.mod` and the page's strict header stay as they are; neither the PC nor our page loads anything from the internet for this, and nothing else in the program depends on it.

## 3. What a person sees and presses

The same from a phone and from a PC's browser, all of it within reach of Tab, the arrows and Enter.

**The button and the box** (slice 2). Every film has **Play on another screen**: under the player, and beside **Play** on the film's own page once there is one. While a screen of ours waits for a film, or once a TV has been used, it names that one (**Play on Living room**) and starts there at once; **Another screen** beside it opens the box.

The box, **Which screen?**, shows at once what is known and goes on looking while it is open. A line has a name, what it is, and what is known about it: *in use*, *shows YouTube*, *no answer*. Under **Not there, or does not work?** stands what helps:

- The TV is on, and in the same Wi-Fi as the PC, not in a guest Wi-Fi. On some TVs Google Cast has to be switched on in the settings.
- In Safari's player, **A TV with AirPlay…** opens Safari's list. AirPlay brings Dolby sound and often the film's own picture, but the phone has to stay with it. Where no TV with Google Cast has answered, this line stands among the screens.
- A cable to the laptop; the TV's own browser, with this page's address; a stick with Google inside.

**The PC's own screen, or another with our page** (slice 2).

1. On the laptop, open Local Media and press **Use this screen**. The page fills the screen and waits: *Choose a film on your phone and press "Play on another screen".* (A browser lets a page fill the screen and make sound only after a press.) A TV on the cable shows what the laptop shows.
2. On the phone the box has the line *The PC with your films*. Press it: the film plays there from where the phone was, and the phone is the remote control. Keyboard and mouse on the laptop work as always; Esc leaves.

This works in any browser that can fill the screen with a page (not on an iPhone), perhaps also in those inside TVs; nobody has tried that. The box shows only screens on which the same person is signed in, and what is watched there counts for that person.

**A TV with Google Cast** (slice 4; until then its line says *Found. Local Media cannot play films on it yet, only test it.* **Try this TV**).

1. The first time, the box asks: *This TV has not been used with Local Media before. Is it yours?* **Yes, play on it** and **Cancel**.
2. *Living room is getting the film…* The phone's own film stands still meanwhile. The TV opens its player, which can take a minute if it was asleep, and the film plays from where the phone was.
3. Lock the phone or put it away; the film goes on. The TV's own remote should work too, and the page follows it (reported for many sets; a stick needs a setting in the TV for it).
4. At the end the page offers the next episode with one press; from slice 6 it starts by itself.

What the room sees (guess, from a summary of Google's description; the test asks): Google's sign for casting while the player opens; *Local Media* and a turning ring while the film is fetched, also after a change; then the film, with a bar that should go away after some seconds and comes back with every pause; a minute after the end, or after **Stop**, the TV's own start picture.

Until a real TV has played a film to its end, the box and the card in Settings say *New, and hardly tried on real TVs*, with one press for the support file.

**The remote control** shows cover and title, the time line, **Pause**, 10 seconds back, quieter, louder, **Stop**. Under **More**: 30 seconds ahead, sound off, sound, subtitles (with their size, and earlier or later), **Something wrong?** (*no picture*, *it keeps stopping*, *no sound*, *the subtitles are wrong*, *a bar stays on the picture*) and **Play here**.

- The page answers a press at once and keeps the place it wants: three presses on *10 seconds back* become one jump of 30.
- **Play here** stops the other screen and goes on on the phone at the same place. **Stop** stops it and keeps the place.
- Every other page has a strip at its foot, *On Living room: the film's title*, with **Pause** and **Open the remote**, on every device of the person who started the film.
- One person has one film on another screen at a time. Choosing another screen moves it there, at its place.

**A TV with AirPlay, on the iPhone.** Open a film, press Play, then the AirPlay sign in Safari's player (or the line in the box), and choose the TV; the first time it may show a code to type into the phone. The page says **Playing on the TV**. What one has to know:

- Pause and the time line are on the phone, probably also on its lock screen and on the TV's own remote (guess). The phone may be locked (read), but Safari has to stay open.
- The film lives in that page. Until slice 5, going back, another film or another sound end it on the TV, so **← Back** asks first: *This is playing on the TV. Stop it?* (Safari's own way back cannot be held up.) Every new episode needs the phone in the hand; for a series, on a TV that has both, Google Cast is the better way.
- A phone call stops the film for the whole room (read). Afterwards the page has **Go on**.
- When the TV lets go of the film, because somebody switched it off for instance, the phone does not start playing aloud: the film stands still and waits for a press.

**Somebody else in the house.** A TV that plays for somebody else says *in use*, never for whom or what. Its line in the box has **Pause**, 10 seconds back, quieter, louder and **Stop** for everybody who is signed in, because the TV's own remote gives them to everybody too (from M6 on not for children's profiles). Starting one's own film there asks first, and the first person is told.

## 4. The ways to a TV, built and not built

**What M5 brings.** On an Apple TV, or a TV or box with Google inside, an app on the TV itself is the better everyday way: the TV's remote in the hand, and no phone needed. M5 begins with a button on our own page that keeps a film on the phone; if that is not enough, Streamyfin and Moonfin are tried in one evening, and one of them stays (`docs/design/M5.md`). From the phone, Streamyfin's AirPlay sends only the sound (reported, December 2026) and its makers still call its Google Cast button experimental. In Moonfin, the AirPlay sign inside its player carries the picture (read); its own TV button would hand the TV the person's key, so it gets nothing from us. This design is for what they leave open: nothing to install and no second sign-in, any phone and the PC's browser, a film that goes on without the phone with its place kept, and TVs without an app of M5's, such as LG and Samsung sets.

| Way | Reaches | Built | Why |
|---|---|---|---|
| Our page on another screen, steered by the phone | The laptop, any TV on its cable, other devices with a browser | Slice 2 | Every make, provable here, useful without a TV |
| Google Cast, started by the PC | Chromecast; TVs and boxes with Google TV (Sony, TCL, Philips, Xiaomi and others); some Vizio; LG from 2024 and, by update, many of 2022 and 2023; Samsung from 2026 and, by update, 2024 and 2025 (trade press). Not Apple TV, Roku, or older Samsung and LG sets | Slices 3, 4, 6 | The largest family Safari cannot reach, and without a cable the only way that goes on without the phone |
| AirPlay, started by Safari | Apple TV; most Samsung and LG sets since 2018; many Sony, Vizio and Roku sets, some with Fire TV (guides, not a list of Apple's). TCL, Philips, Panasonic, Hisense: not confirmed | Slices 1, 5 | It is in the phone already, and little is missing |
| DLNA, handing one film to one TV | Nearly every Samsung, LG, Sony, Panasonic, Philips and Hisense set, old ones too; not Roku or Fire TV | No | Adds perhaps 10 to 20 of 100 homes with a smart TV in Europe, fewer each year (guess). Most of these TVs take no list of chunks, so converted films would need another way of sending, other subtitles, and habits learned make by make |
| AirPlay, started by the PC | As AirPlay | No | Possible from Windows (reported, October 2026), by copying a closed protocol that changes with Apple's updates; it would break unseen in a house without a TV |
| Google's button in Chrome | As Google Cast | No | Needs https and Google's script. Slice 4 takes the place of that experiment in M9 |
| Another player on Cast TVs: Google's own in our colours, or a page of ours | As Google Cast | Not now | Needs a registration with Google in the owner's name (5 dollars; summary), a page of ours also an address on the internet. It is the way out if the bar on the picture proves real: the owner's decision, after the test |
| Miracast, Matter Casting, Open Screen, Windows' own casting | Few TVs, or none for films | No | A web page or a server cannot use them for this today |

Also left out: typing in a TV's address, hiding or renaming a TV, a list of models and their abilities, a queue of films, a volume slider, and a PC that opens our page by itself when a phone asks (it needs a browser started in a special way; later, if it is missed).

## 5. How a TV with Google Cast is found, remembered and forgotten

**Found.** The PC asks the home network one question of 40 bytes: who takes Google Cast? (This is mDNS, the way printers are found.) It asks at 0, 1 and 3 seconds, through every network card that is up, is no tunnel, and has a private IPv4 address in a network with room for more than two devices; it takes answers for 6 seconds and shows each TV as it answers (checked in a closed network on Linux: within 1.5 seconds). While the box or the card is open it begins again; at any other time nothing looks or listens. Asking three times helps sleepy TVs, and keeps Windows' firewall open for the answers (section 16). A TV that was used and does not answer is tried at its last address, as long as the program has it in memory. Only answers count that say they show a picture (loudspeakers do not) and that pass the rules of section 11.

**Free or not.** A line says what the TV says about itself (*shows YouTube*), and never *free*: since November 2026 some TVs report nothing while something plays (reported). One that was reached and shows neither its idle screen nor a named program *may be showing something*.

**Remembered.** A TV that was never used has a number in memory only. The first test or film on it, after *Is it yours?*, makes a row in the table `tvs`: its permanent number, the name it gives itself, its model, and what it has been seen to show. Anybody who is signed in may answer that question. It comes again when two devices answer with the same number, or a known number comes with another model.

**Forgotten.** Settings gets a card **TVs**, for the owner: **Look now**; **Try this TV** and **Forget** for each; the switch *Show the film's title and cover on the TV* (off); and these sentences:

- *With Google Cast the TV opens a page of Google's, so it needs the internet. That page is given the film's title and cover only if you switch that on. The film itself goes from the PC to the TV inside your home.*
- *Anybody on your home network can ask a TV with Google Cast what it is playing.*
- *"Is it yours?" keeps films off a neighbour's TV. It does not help against somebody inside your network who pretends to be your TV: that person would get the film you send.*

Forgetting stops our film there and removes the row. **With AirPlay** all this is the iPhone's: the page never learns a TV's name (read) and keeps no notes about TVs.

## 6. Try this TV (slice 3)

The test asks *Is it yours? For three minutes it will show test pictures with a beep.* Then the PC makes four clips of 20 seconds with its own converter: a drawn picture with a running clock, and a beep every second (as `packaging/speed-probe.sh` does; the last takes longest, perhaps a minute: guess). They go the way of a film: through `internal/hls`, behind the main list, to the player on the TV. After each the card asks, with large buttons.

| Clip | What it is | Asked | Noted by the PC |
|---|---|---|---|
| 1 | H.264, 1080p, stereo AAC, with words from the start | *A moving picture? The beep? The words? Does a bar stay on the picture?* | Seconds until it moved; what the TV fetched, in which order |
| 2 | An old format, so that the picture is converted while it plays. The PC jumps once, and switches the words on half-way. *Now press Pause on the TV's own remote* | *Did the words come?* | Whether the jump landed, whether the TV's own remote was noticed |
| 3, 4 | HEVC, 10 bits: in 1080p, then in 4K with HDR | *A moving picture? The beep?* | As 1 |

For those who have twenty minutes more, the last clip stays paused for that long and is told to go on; then *Now switch the TV off with its own remote*, so that we learn how this TV says so.

At the end stands what was found (*Living room shows films with their own picture, up to 4K with HDR. It took 6 seconds to start.*), and **Make a support file**, which gets the codes, the times and what was fetched. The answers fill the TV's row, so its first film already goes out in the right form. If the first clip fails, the test ends there with the sentence of section 10. It cannot tell whether a whole evening goes well; that is the second list in section 14.

## 7. What a TV gets, and what happens when it fails

A browser reports what it plays (`web/src/caps.ts`), and `internal/playback` decides. A TV with Google Cast reports nothing to us, so the server keeps the report the TV cannot make, and the same decision code works on it. With AirPlay nothing is decided anew.

**The safe form** is H.264 in normal colour with stereo AAC sound, up to level 4.1: 1080p with up to 30 pictures a second, 720p with up to 60. The first two Chromecasts and Google's kitchen screens (Nest Hub) do no more, and some of those stop at 720p (summary; the last also read in Shaka, the engine in these TVs). No untouched chunk may be longer than 20 seconds: the player waits 30 for one (read), and ours can be 60 long. What is over a limit has its picture converted. So H.264 with Dolby sound keeps its picture and gets stereo; 10-bit H.264, HEVC, DivX and VP9 up to 1080p are converted in their size; 4K HEVC with HDR becomes 720p in normal colour (checked, but for the limits, which are new).

**Which form is sent.** What is kept about a TV is three answers, HEVC, 4K and HDR, each *yes*, *no* or *not known*. They come from the test, from a failure (*no*), and from ten minutes of a film without a complaint (*yes*). On a TV that was never tested, the very first film goes out in the safe form; from the second on, *not known* is tried. A new test starts the answers afresh. There is no table of models: makers' pages say what a chip can do, not what the player does with our chunks.

**A step down** is a new start at the same place, with one line on the phone; at most two in one play, and never the same form twice. It goes from the film's own picture to a converted one within the limits, and from any H.264 that failed straight to 720p.

| What happens | Taken as | What is done |
|---|---|---|
| Error 102, 104, 110, 316, 411 or 412, or a person says *no picture* | The TV cannot show this form | A step down, and *no* for this TV |
| Error 103, 300, 301, 311 or 312 | The network | Loaded again at its place, once; after that it counts as stopping |
| Any other error, such as 100, 905 or 999 | It says nothing | If the TV had fetched a whole chunk, as the first row; otherwise as the second |
| It keeps stopping: M4's rule (8 seconds of waiting, three stops in a minute, or one of 12 seconds; not within 10 seconds of a start or a jump), or a person says so | The Wi-Fi or the PC is too slow | `playback.Replan` with `Starved` and the converter's pace: a lighter picture, for this film only |
| A person says *no sound* | | *Is the sound of the TV on?*, with quieter and louder; then loaded again, once |
| A person says *a bar stays on the picture* | A habit of Google's player (read) | *Press Home on the TV's remote control and start the film again.* Noted for the support file |

**Last resort.** If the PC is too slow to convert a film for the TV, the film is sent with its own picture, and the page says that it may not show (checked: HEVC then goes out untouched; 10-bit H.264, DivX and VP9 are refused). A film that was never looked into is looked into first, and refused with a sentence if that fails; it is never sent on trust.

## 8. Subtitles and sound

**Text subtitles, Google Cast.** All of the film's text subtitles are named when the film is handed over, and are switched on, changed and off without a break: white letters with a black outline, in three sizes (read). A subtitle inside a big film has to be read out of it first; if one was chosen and is not ready, the page offers **Wait for the subtitles** and **Start without**. If the TV does not fetch the text when it is switched on (the PC sees that), the film is handed over again at its place with the subtitle on from the start. **Earlier** and **Later** (also behind *the subtitles are wrong*) move it by half a second a press: the server writes the text anew, and after the last press the film starts again at its place. What was chosen is kept with the film's file, and is then right on every device.

**Text subtitles, AirPlay** (slice 5) stand in the main list, each as one text for the whole film. Apple TVs have shown them (reported, July and October 2026); of other TVs nothing is known. So the TV first takes the film in the everyday way, and only when subtitles are on does the page give it the main list, at the same place. The PC sees what is fetched, and tells the TV from the phone by the address the requests come from:

- The list, but no chunk within 6 seconds: back to the everyday way, without subtitles, and the page says so. (An LG set of 2024 did this, reported on 21 December 2026.)
- Chunks, but the place stands still for 12 seconds: once more, in the safe form.
- Nothing helps: **Another way** and **Back to the phone**. It is noted for the support file; nothing is kept for the next evening.

**Styled ones** are shown as plain words. **Picture ones** (from discs) cannot go to a TV until burning them into the picture is built (M4, slice 5); then choosing one is a new start at the same place.

**Sound.** With Google Cast always stereo AAC: in chunks these players take AAC with two channels and nothing more (read in the player of a project that has done this for years). With AirPlay what the phone takes, Dolby untouched. **Another language** is a new start at the same place; with AirPlay the TV may let go of the film at that moment (guess).

## 9. The rest of the evening

**The place.** With Google Cast the PC saves it: every 10 seconds, on pause, on stop and at the end, in the film's own time, through `library.SaveReport` like any player's. Only a place that comes with *playing* or *paused* counts, and a leap nobody asked for only when the next answer goes on from it. How much was played is the smaller of how far the place moved and how much time went by. Nothing is saved until the TV has come within 30 seconds of the place it was told and moved on from there; one that starts at the beginning instead is told to jump, once. With AirPlay, and on another screen with our page, the page there saves it as always (Safari keeps it awake while on a TV: read, not seen on an iPhone).

**The end.** A film has ended when the TV says so in its last 30 seconds, when it stands still for 10 seconds in the last 5, or when the player is empty after such a place. The same word further from the end is a failure: the place is kept, and no next episode starts.

**The next episode.** Slice 4: one press at the end. Slice 6: by itself, after *Next: … in 10 seconds* on the phone. The next one is loaded standing still meanwhile, so that the room sees what is coming, and Play on the TV's own remote starts it too (to be tried). After three episodes that nobody touched it is loaded like that and waits. The TV's player is closed one minute after the end, after such a wait half an hour. With AirPlay the page's own rule holds, and will probably fail while the phone is locked (guess).

**Everybody asleep** (slice 6). The PC notes at which episode and place somebody last pressed anything, on the phone or on the TV's own remote. The next day it offers that place beside the one the TV had reached.

**A pause, and the PC's sleep.** While a TV holds a paused film the PC is kept awake for up to an hour (on battery Windows drops that request by itself). Then the place is saved, the TV's player is closed, and the PC may sleep. The first film on a TV says once: *Leave the laptop open and plugged in while a film is on the TV.* Closing the lid sends it to sleep whatever we ask; the page then says from when to when it slept.

**A phone call** stops the film with AirPlay. With Google Cast it goes on, and a phone that rings or is locked shows no Pause; the TV's own remote has one.

**Silence.** The film can go on while the TV no longer answers us, because it fetches from the PC by itself. As long as it does, the play goes on: the PC stays awake, updates wait, and the PC tries to reach the TV every 10 seconds. The place is then worked out from the chunks: where the last one begins, less 30 seconds. Only when answers and requests have both stopped for 2 minutes is the play over.

**Awake, and updates.** A TV whose place moved, or which fetched a chunk, in the last 5 minutes counts as somebody watching (`ActiveViewers`). A TV with a film open makes an update wait (`Watching`) and is named to the owner who presses Update: *Anna on the TV Living room*, also when the owner presses it on the very phone that started the film.

**Signing out.** The play belongs to the sign-in that started it. When that is signed out, there or from the list of devices, the film stops on the TV and its addresses end (`Server.ended`).

**Two people, two TVs.** Each person has their own place and steers their own film, from any of their devices. Two TVs are two conversions; the PC says so when it cannot carry both.

**The TV is taken:** another program is started, somebody else sends something, it is switched off or to another input. The place is saved and the page says what happened. The PC never fights for a TV. **When the program ends** in the ordinary way it stops its films on TVs first; after a crash nothing goes on by itself.

## 10. What is said when something fails

*Living room* stands for the TV's name. Words in bold are buttons. **Another way** opens the box at **Not there, or does not work?**. Wherever a film waits, its place is said, and the buttons are **Go on on Living room** and **Play here**.

| When | What the page says |
|---|---|
| Nothing has answered | No TV with Google Cast has answered yet. Still looking… |
| A TV does not answer the start | Living room does not answer. Switch it on and try again. **Try again** **Play here** |
| It is slow to open its player | Living room is waking up. This can take a minute. |
| It does not open it within a minute | Living room did not open its player. Is the TV connected to the internet? Google Cast needs it. If it is, press Home on the TV's remote control. **Try again** **Another way** |
| It is in use | Living room is showing YouTube. Start the film there anyway? **Start it anyway** **Cancel** *Or:* Something is playing on Living room. Start yours instead? **Start mine** **Cancel** |
| It asks for permission on its screen | Living room is asking whether this PC may play on it. Say yes on the TV. *Later:* Somebody said no on the TV. *Or, after 2 minutes:* Nobody answered on the TV. **Try again** **Play here** |
| It cannot ask | Living room cannot ask whether this PC may play on it, because messages are switched off in its settings. Switch them on there. **Try again** **Play here** |
| It has the film, but has asked the PC for nothing for 20 seconds | Living room has not reached this PC yet. If it stays like this, the TV is in another network (a guest Wi-Fi), or the firewall on the PC is in the way. Still waiting… *After a minute:* Living room could not reach this PC. **Try again** **Another way** |
| It could not show this form | Living room could not show it like this. It now comes in a simpler form. |
| It kept stopping | The film kept stopping. It now comes with a lighter picture. |
| No picture 30 seconds after the last step | Living room cannot play this film. **Another way** **Play here** |
| The film could not be looked into | This film has not been read yet. Try again in a minute. |
| The PC is too slow | This film has to be converted for Living room, and this PC is too slow for that. **Another way** **Play here** *Or, sent as it is:* This PC is too slow to convert this film, so Living room gets it as it is. It may not show. |
| Something is lost | On Living room this film is shown in 720p and normal colour, *and why:* it is the first film there, or the TV cannot show more. |
| The TV was taken | Another app is using Living room now. *Or:* Somebody else started a film there. *Or:* Living room is off or shows something else. Your film waits at 47:12. |
| It goes on fetching, but does not answer | The film goes on on Living room, but the PC cannot steer it at the moment. Trying again… |
| Both have stopped for 2 minutes | Living room stopped answering at about 47:12. Your place is saved. |
| A long pause, a PC that slept, a new start of the program | Living room closed the film while it was paused. *Or:* This PC was asleep from 21:50 to 22:10. *Or:* Local Media was started again. Your film waits at 47:12. |
| The PC runs on its battery | This PC runs on its battery, and Windows may put it to sleep in the middle of the film. Plug it in. |
| Our page on the other screen is gone | The page on the other screen was closed. Your film waits at 47:12. **Play here** |
| A subtitle is not ready, or is a picture | The subtitles are still being read out of the film. **Wait for the subtitles** **Start without** *Or:* These subtitles are stored as pictures and cannot be shown on the TV yet. |
| AirPlay: a call came | The call stopped the film. **Go on** |
| AirPlay: the TV refuses the form with subtitles | This TV does not take the film with subtitles. It now comes without them. |
| AirPlay: nothing helps | The TV has not started the film. **Another way** **Back to the phone** |
| AirPlay: the TV let go | The film is on the phone again, at 47:12. **Go on here** To go on on the TV, press the AirPlay sign once more. |
| AirPlay, and the page was opened by the PC's name | TVs find this PC only by its number address. Open Local Media by that address (it is in Settings), then try the TV again. |

## 11. Safety

Rules for the new code; each has a test.

1. **The page never names an address,** only our number for a TV, remembered or from the last look.
2. **A TV's address has to be the sender's own**, compared as numbers: the one in the answer is the one the answer came from, in the private network of the card that asked, and not one of the PC's own. Only the port is taken from the answer. At most 8 TVs are taken from one address and 64 in all. At a TV the PC speaks Google Cast and nothing else, so nothing can send it on to another place.
3. **Answers are strangers' words.** A packet over 9,000 bytes, more than 64 entries, or names that point in circles: thrown away. A message over 64 KB ends the connection. Names are cut to 60 letters, control characters are taken out, and the page shows them as text.
4. **Only what is ours is steered or stopped.** Before every command the address of what is playing is compared with the one we gave.
5. **A TV gets one film and nothing more:** addresses with a secret of 128 bits, made for this film and this sign-in, and title and cover if the owner allows them. No cookie, no path, no file name, no list of films. The addresses end with the play, whatever ended it, with sign-out, and at the latest 12 hours after they were made.
6. **With Google Cast the address belongs to the first device that asks for the main list after it was handed over;** any other gets 404, because anybody on the home network can ask a Cast TV what it plays and would read the address. If the TV itself moves to another address (from Wi-Fi to a cable), the film is loaded again under a new secret. With AirPlay phone and TV both need it, so there it is not tied.
7. **The TV's certificate is not checked**, as in the home programs this was learned from (read); Chrome does check it (read). What that leaves open is said in Settings. The check can come later, as one more reason to ask *Is it yours?*.
8. **Every look, start and command** needs a signed-in person and the page's own header, like every request that changes something. The test, forgetting, and the switch for title and cover are the owner's. Whose film is on a TV is told to nobody but the owner, and to them only when an update waits for it.
9. **A screen of ours takes orders only from sign-ins of the same person**, and only from the list in 12.1. An order carries numbers and ids of ours, nothing that is shown as text or opened as an address.
10. **Neither the log nor the support file has a TV's name, address or number.** The model is in both.
11. **Pages from elsewhere.** The player inside a TV is such a page, so the addresses with a secret answer with `Access-Control-Allow-Origin: *`. With the star a browser sends no cookies. No other route gets it.

## 12. Interfaces

### 12.1 Routes

| Route | Policy, and its line in `whose_test.go` | Slice |
|---|---|---|
| HEAD and OPTIONS on every SignedLink row | as its GET | 1 |
| POST `/api/screens/look`, GET `/api/plays` | Session, new line `screens`: the asker's own screens and plays, which TVs there are and whether one is in use, never by whom | 2; TVs from 3 |
| POST `/api/screens/me` | Session, `own` | 2 |
| POST `/api/items/{id}/play-on` | Session, `films` | 2 |
| POST `/api/plays/{id}/{do}` | Session, `own` | 2 |
| GET `/hls/{token}/main.m3u8`, `/hls/{token}/sub-{n}.vtt` | SignedLink, `handedOut` | 3 |
| POST `/api/tvs/{id}/try`, DELETE `/api/tvs/{id}` | Owner, `owners` | 3 |
| POST `/api/screens/{id}/{do}` | Session, `screens`: the five commands everybody has | 4 |
| PUT `/api/settings/tv-title` | Owner, `owners` | 4 |
| GET `/hls/{token}/poster` | SignedLink, `handedOut` | 4 |
| GET `/hls/{token}/sub-{n}.m3u8` | SignedLink, `handedOut` | 5 |

- **A SignedLink row answers GET, HEAD and OPTIONS** from its one line in the table; `guard` answers OPTIONS itself (204). Every answer, errors too, carries `Access-Control-Allow-Origin: *`, `-Allow-Methods: GET, HEAD, OPTIONS`, `-Allow-Headers: Content-Type, Accept-Encoding, Range`, `-Expose-Headers: Content-Length, Content-Range, Accept-Ranges`. Chunks and headers go out through `http.ServeContent`. AirPlay needs this too: an Apple TV first asks a file for two bytes and wants a 206 (reported), and on some TVs AirPlay seems to be a web page inside (summary).
- The new addresses of a film join `filmRoutes`. In `watched`, a request for a TV's film is a sign of the TV, not of the phone that started it.
- `look` answers at once with what is known: `{"screens": [{"id", "kind": "page" | "cast", "name", "model", "known", "answers", "shows", "inUse": "" | "mine" | "others"}]}`. The server goes on looking for 6 seconds after the last such request; the page asks every 2.
- `play-on` takes `{"screen", "atMs"?, "audio"?, "subtitle"?, "mine"?, "takeOver"?}`; `atMs` is the film's own time, without it the saved place counts. 202 with `{"play": …}`, or 409 with `{"error", "why"}`: `new` (never used, and `mine` is missing) or `in-use` (somebody else's film, and `takeOver` is missing). Another *program* shows only once the TV is reached; the play is then over with `other-app`, and the page asks and sends `takeOver`.
- `GET /api/plays` gives `{"plays": [play…], "named": {"id", "name"}}`; `named` is the screen the button names: a page of the asker's that waits for a film, else the TV used last in this house. A play is `{"id", "screen": {"id", "name", "kind"}, "item": {"id", "title", "show", "season", "episode"}, "state", "why", "app", "words", "placeMs", "ageMs", "lengthMs", "audio": {"on", "all": [{"id", "name"}]}, "subtitles": {"on", "size", "byMs", "all": [{"key", "name", "ready"}]}, "volume": {"fixed", "muted"}, "next": {"id", "title"}}`. `words` is the sentence of section 10, and its buttons follow from `state` and `why`. `ageMs` is how old the place is, so that the page counts on by its own clock.
- `do` is `pause`, `play`, `jump {"toMs"}`, `sound {"audio"}`, `subtitles {"key", "size", "byMs"}`, `volume {"by": 1 | -1}` or `{"muted"}`, `wrong {"what": "picture" | "stops" | "sound" | "subtitles" | "bar"}`, `next`, `stop`; for everybody `pause`, `play`, `back`, `volume`, `stop`. Anything else is 404. The answer is 202 with the play as it is now; the page sees the result when it asks next (every 2 seconds while it can be seen, sooner after a press).
- `try` serves the whole test: `{"begin": true}`, then each answer as it is given (`{"clip": 1, "picture": true, "sound": true, "words": true, "bar": false}`), `{"long": true}`, `{"stop": true}`; an empty body only asks. It answers `{"clip", "state", "asks": ["picture", …], "words", "found"}`.

### 12.2 A page that is a screen (slice 2)

The page asks `POST /api/screens/me` once a second, `{"id", "done", "state", "item", "placeMs", "lengthMs", "audio", "subtitles", "volume", "words"}`, and hears `{"id", "orders": [{"n", "do", …}]}`. The first order is `open {"item", "atMs", "audio", "subtitle"}`, the others are those of 12.1. They are numbered and repeated until `done` has reached them, so a lost answer loses none. A screen that has not asked for 5 seconds is gone. All of it is in memory (`internal/server/screens.go`).

The page on that screen plans, plays, saves the place and steps down as if somebody had pressed there: it asks Play itself, with its own sign-in and its own report. The server only carries words between two pages of one person. The screen has its name from the list of devices (*Windows PC, Chrome*), or *The PC with your films* where the page was opened as `localhost`; there the browser also lets it keep the screen on during a pause (`navigator.wakeLock`, for an hour at most). Both kinds of play stand behind one interface:

```go
type elsewhere interface {
	view() playView                            // what the remote control shows
	do(ctx context.Context, order order) error // returns at once; the result shows in view
}
```

### 12.3 Play

`POST /api/items/{id}/play` gains, both optional:

- `"here": true` (slice 2) takes the film back: the other screen is stopped, its place saved, and the answer goes on from there. Without it, a film the asker has on another screen is answered with `{"elsewhere": play}` and nothing is opened.
- `"tv": "words"` (slice 5) gives the film with its main list (`"list"` next to `"url"`) by the device's own report, `"tv": "safest"` the same by the safe form.

The body of `handlePlay` becomes a function that the page, a TV and M5's store apps share, with the names M5 uses: `openPlay(ctx, user, playAsk) (*opened, *notOpened)`. Whoever comes first makes it. This design adds `Screen` to `playAsk` ("" or the TV's number): whose conversion it is, and that `noteClock` is left alone, because the keeper (12.7) turns a TV's times into film time itself. While a TV takes over, the phone's own conversion is stopped but its session kept, so that **Play here** is quick.

### 12.4 The lists

`main.m3u8`, tried here in this form (but for `AVERAGE-BANDWIDTH`):

```
#EXTM3U
#EXT-X-VERSION:7
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="English",LANGUAGE="en",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,URI="sub-1.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=12000000,AVERAGE-BANDWIDTH=6000000,CODECS="avc1.640028,mp4a.40.2",RESOLUTION=1920x1080,FRAME-RATE=23.976,SUBTITLES="subs",CLOSED-CAPTIONS=NONE
index.m3u8
```

- `CODECS` is read from the finished header, as RFC 6381 and ISO/IEC 14496-15, annex E, say: `avc1.` or `hvc1.` from `avcC` or `hvcC`, then `mp4a.40.2`, `mp4a.40.5`, `ac-3` or `ec-3`, and no sound half for a film without sound. List and header are made once, from the first run that has written both, and kept with the session.
- `RESOLUTION` and `FRAME-RATE` are those of what is sent; they have to be true, because Shaka asks the TV about them before it starts (read). `BANDWIDTH` is the ceiling of the converted picture plus the sound, or twice the file's average where nothing better is known. Without `CLOSED-CAPTIONS=NONE` Shaka fetches the first chunk of the film before the wanted one (checked).
- `VIDEO-RANGE` (HDR) is written only for a Cast TV that gets an HDR picture untouched, so that one without HDR says no. For AirPlay it is left out: an Apple TV set to normal colour refuses such a list without a word (reported).
- For a Cast TV the subtitle lines are left out; its subtitles are named in LOAD. Names of subtitles are unique (a second *English* is *English 2*) and without quotation marks, because the page finds them by name. Other sound tracks are not listed.

`sub-1.m3u8` is a finished list with one entry as long as the film: `sub-1.vtt?clock=1`. That text begins with `WEBVTT` and `X-TIMESTAMP-MAP=MPEGTS:<90 x (1000 + LeadMs)>,LOCAL:00:00:00.000` and keeps the film's own times. Without `?clock=1` it has no such line, and its times are moved by `LeadMs` as those of `<track>` are today; that is the copy a Cast TV gets. Checked in the two players that stand in for a TV (Shaka 4.15.56 and hls.js 1.7.4), with `LeadMs` 0 and 5,000: captions and picture together to within 0.1 second. Not tried in Apple's player.

### 12.5 `internal/playback` and `internal/hls`

```go
// playback.Caps gains
Name        string // what sentences call the device; "" for "this browser" and "this device"
PiecesOnly  bool   // always chunks, never the file; "is packaged as MP4" is then no reason
MaxChannels int    // the most sound channels it takes; 0 for any
MostBlocks  int    // the most picture a second, in H.264's own blocks (level 4.1: 245,760); 0 for any
LongestMs   int64  // the longest chunk it takes untouched; 0 for any

// hls.Spec gains
Screen string    // "" for the sign-in's own browser, else a TV's number
Note   any       // the server's own note on the film, kept as long as the session
Until  time.Time // when its addresses end at the latest; zero for the usual rule

func (m *Manager) Note(token string) any
// Ready makes the chunk that holds placeMs (the film's own time) and, with it, the header.
func (m *Manager) Ready(ctx context.Context, token string, placeMs int64) error
// Converting counts the pictures being converted, without those that except names.
func (m *Manager) Converting(except func(owner, screen string) bool) int
```

- **`PiecesOnly` is looked at before the planner's two early exits** ("not looked into yet" and "has reported nothing"), where a film would come out as the file it is. For the same reason `safeForm(name)`, the only place where the safe report is made, gives it an *empty* map of containers and not a missing one. `openPlay` looks into a film first that never was (`insideNow`). Tests hold the plan for every kind of film, for one that was never looked into, and after the report went through the database and back.
- The file's own level is in the library (`streams.level`), but files lie about it, so size times pictures a second counts as well.
- **`Ready` is called only before a film is loaded, and again directly before `Load` if the TV kept us waiting**, because an unused run of the converter ends after 75 seconds. Never before a jump: the player goes on asking for the chunk it was at, which takes the converter back there, and it gives up (checked by a critic: failed after 2.5 and 4.7 seconds; a jump simply sent played after 3.3).
- How many films may be open is counted for each sign-in and screen; signing out goes by `Owner` alone. The note holds the film, the file, the screen, the subtitles in the page's order, `LeadMs` and the device the address belongs to. With `Name` set no sentence may say *browser* or *this device*.

### 12.6 `internal/cast` (slice 3)

Google Cast, as far as one film on one TV needs it. It knows nothing of the library, of people or of the database.

```go
func Look(ctx context.Context, found func(TV)) error // calls found for each TV as it answers
type TV struct { ID, Name, Model, Shows string; At netip.AddrPort }

type Film struct {
	List, Title, Show, Poster string // List is the address of the main list
	Season, Episode           int
	LengthMs                  int64
	Subtitles                 []Subtitle // numbered from 1: URL, Name, Language
	Subtitle                  int        // the one that is on from the start, 0 for none
	Size                      float64    // of the letters
	Still                     bool       // load it standing still
}
type Status struct {
	State              State // none, opening, loading, playing, paused, waiting, ended, failed, taken, closed
	Code, Detail       int   // the TV's own number for what failed, and its engine's
	PlaceMs            int64 // on the TV's clock, as it was at At
	At                 time.Time
	Muted, VolumeFixed bool
	App                string // another program that is on the TV
	Idle               bool   // its idle screen is on: the only time it is known to be free
	Asks               bool   // it is asking on its own screen
	Dark               bool   // it went into stand-by or to another input during the film
}
```

`Dial(ctx, at)` gives a `Remote` with `OurEnd` (the PC's own address on this connection), `Status`, `Changed`, `Done`, `Open(takeOver)`, `Load(film, placeMs)`, `Play`, `Pause`, `Jump`, `Subtitle(n, size)`, `Louder`, `Mute`, `Stop` (closes the TV's player if what it plays is ours) and `Close` (lets go and leaves the film alone). The keeper holds it through an interface of its own, so that it can be tested without a network.

### 12.7 The keeper (`internal/server/tvplay.go`, slice 4)

One goroutine for each play, all of it in memory, started with `survive`. It alone speaks to its TV; routes hand it commands and read its last state.

1. **Find and connect:** the last look, a new one, or the last address; 10 seconds for the connection, and a second try. Another program there and no `takeOver`: over.
2. **`openPlay`** with the TV's report. Not possible: over, with the words Play has for it.
3. **Side by side,** open the player (60 seconds; `CANCELLED` once more; 2 minutes more if the TV asks on its own screen) and `Ready` at the place. The film is loaded when the player has answered for the first time, not straight after opening it: that made the bar stay (read).
4. **`Load`** at the place plus `LeadMs`, with addresses that begin with `OurEnd()` and the program's port. After 20 seconds without a request comes the hint of section 10, after a minute the end. The place moves: `playing`, and the phone closes its own film.
5. **While it plays:** a sign of life both ways every 5 seconds, and 12 without one count as gone; the place asked for and saved every 10. Failures by section 7, the end and silence by section 9. If our own address has changed, `Load` again at the place.
6. **Commands:** several jumps become one, sent half a second after the last press. What the TV has not answered in 10 seconds shows as not done.
7. **`over`**, with `why`: `finished`, `stopped`, `other-app`, `other-person`, `silent`, `asleep`, `closed`, `refused`, `unreachable`, `cannot`, `signed-out`. Kept for the page for 10 minutes, `finished` and `asleep` until the next day.

It joins what is there: `Watching()` gets a line for each play (without a sign-in, so that `watchingBesides` leaves none out), `ActiveViewers` counts the plays that moved or fetched, `ended` stops those of a sign-in, `Close` stops them all and waits 2 seconds at most.

### 12.8 The database

The next free schema number when each lands, with a sample of the old database for the upgrade test, as always.

- `tvs` (slice 3): `id`; `cast_id`, the TV's own permanent number, unique; `name`, `model`; `shows`, the three answers of section 7; `tested`, what the test noted; `played`, whether a film has played on it; `last_used_at`.
- `subtitle_moves` (slice 4): `file_id`, `key`, `by_ms`.
- `last_press` (slice 6), one row for each person: `user_id`, `item_id`, `place_ms`, `at`.

### 12.9 The page

A folder `web/src/elsewhere/`: `plays.ts` (asks the server, counts on between two answers), `WhichScreen.tsx`, `Remote.tsx`, `Strip.tsx`, `ThisScreen.tsx`, `TVs.tsx` (slice 3), `airplay.ts` (slices 1 and 5). The time line jumps when it is let go of, not while it is dragged. The volume buttons are missing where the TV says its volume is fixed. The button has a sign of its own, neither Google's nor Apple's, and the card says *Google Cast is a trademark of Google LLC*.

### 12.10 AirPlay: what is used of Safari

All of it exists on a page without https (read).

- **Slice 1.** `webkitcurrentplaybacktargetiswirelesschanged`, then `video.webkitCurrentPlaybackTargetIsWireless`. On the TV: say so, and do not judge a missing picture or sound (the page may then see a film without a size: guess). Off it is believed after 1 second. If the page can be seen and has no picture after 3, Play is asked for a new address, and the film is loaded at its place and stands still; if it cannot be seen, nothing is loaded until it can. After an error while on the TV: a new address, once, at the same place. (The waiting times, here and in section 8, are those of a page that does this: read, den-edge, `Player.svelte`.)
- **Slice 2.** **A TV with AirPlay…** calls `video.webkitShowPlaybackTargetPicker()` in the press itself, with nothing awaited before it, or Safari refuses. `webkitplaybacktargetavailabilitychanged` says whether Safari sees more than one way out for the sound (read), so the line says *Safari sees a TV or a loudspeaker*. It looks only while somebody listens and the film can be seen.
- **Slice 5.** One `<video>`, laid over the pages by `App.tsx` and never taken out of the document: leaving the player leaves the film running on the TV, and the next one goes into the same `<video>`. With subtitles on, and the film on the TV, Play is asked with `"tv": "words"`, and `list` becomes the address at the same place, without emptying the `<video>`. The page finds its subtitle by name in `video.textTracks` and sets it to `showing` after it has fetched the whole text once itself. `GET /api/hls/{token}/state` (planned for M4, slice 6) also says what was fetched from another address than the phone's; by that the page takes the steps of section 8. A WebM film sent as it is cannot go to a TV (read); once a TV is chosen it is asked for as chunks.

### 12.11 Google Cast: what is used of the protocol

Google does not document this protocol. It is known from programs that have used it for years (read: pychromecast, which Home Assistant uses; go-chromecast; node-castv2; go2tv; VLC; Chromium). No Google account, key or script is needed on our side. Whether Google minds: no text was found.

**The question**, to 224.0.0.251 port 5353, from an ordinary port and with the top bit of the class set, so that the answer comes straight back (RFC 6762, sections 5.4 and 6.7): `0001000000010000000000000b5f676f6f676c6563617374045f746370056c6f63616c00000c8001`. **The answer**: SRV (port), A (address), TXT with `id`, `fn` (name), `md` (model), `ca` (abilities: 1 picture, 4 sound, 32 group), `rs` (what it shows). The card to ask through is set with `IP_MULTICAST_IF` in two small files, one for Windows and one for the rest.

**The connection**: TLS to that port (8009), the TV's own certificate. A message is its length in 4 bytes and a protobuf of six fields: version (0), source, destination, namespace, kind (0, text), text. The first and fifth are written although they are 0. The first message, which a test holds byte for byte: `000000580800120873656e6465722d301a0a72656365697665722d30222875726e3a782d636173743a636f6d2e676f6f676c652e636173742e74702e636f6e6e656374696f6e280032127b2274797065223a22434f4e4e454354227d`.

**The messages.** JSON; the namespaces begin with `urn:x-cast:com.google.cast.`; `requestId` is ours and above 0, and a message with 0 came unasked. What we do not know is written to the log and passed over.

| Namespace | We send | We hear |
|---|---|---|
| `tp.connection` | `CONNECT` to `receiver-0`, then to the player's `transportId` | `CLOSE`: the player has ended |
| `tp.heartbeat` | `PING`, `PONG` | the same |
| `receiver` | `GET_STATUS`, `LAUNCH {appId: "CC1AD845"}`, `STOP {sessionId}`, `SET_VOLUME {volume: {level} or {muted}}` | `RECEIVER_STATUS` (`applications[{appId, displayName, sessionId, transportId, isIdleScreen}]`, `volume{level, muted, controlType, stepInterval}`, `isStandBy`, `isActiveInput`); `LAUNCH_STATUS` with `USER_PENDING_AUTHORIZATION` or `USER_ALLOWED`; `LAUNCH_ERROR` with `reason` (`CANCELLED`: once more) and `extendedError` (`USER_NOT_ALLOWED`, `USER_NOTIFICATIONS_DISABLED`). Both may name our request as `launchRequestId` |
| `media`, to the player | `LOAD`, `PLAY`, `PAUSE`, `SEEK {currentTime, resumeState}`, `EDIT_TRACKS_INFO {activeTrackIds, textTrackStyle}`, `GET_STATUS`; all but the first and last with `mediaSessionId` | `MEDIA_STATUS` (`playerState`, `idleReason`, `currentTime`; often only what changed, so it is merged; an empty list after the end; `IDLE` with `extendedStatus` `LOADING` while a film is being loaded), `LOAD_FAILED` and `ERROR` with `detailedErrorCode` and sometimes `playerErrorCode`, `LOAD_CANCELLED`, `INVALID_REQUEST`, `INVALID_PLAYER_STATE` |

```
{"type":"LOAD","requestId":7,"sessionId":"…","autoplay":true,"currentTime":1525.5,"activeTrackIds":[],
 "media":{"contentId":"http://<PC>/hls/<token>/main.m3u8","contentType":"application/x-mpegURL","streamType":"BUFFERED",
  "duration":6000,"hlsSegmentFormat":"fmp4","hlsVideoSegmentFormat":"fmp4",
  "metadata":{"metadataType":1,"title":"Local Media"},
  "textTrackStyle":{"backgroundColor":"#00000000","foregroundColor":"#FFFFFFFF","edgeType":"OUTLINE","edgeColor":"#000000FF","fontScale":1},
  "tracks":[{"trackId":1,"type":"TEXT","subtype":"SUBTITLES","trackContentId":"http://<PC>/hls/<token>/sub-1.vtt",
             "trackContentType":"text/vtt","language":"en","name":"English"}]}}
```

- With title and cover allowed: `title` and `images: [{"url": ".../poster"}]`; an episode has `metadataType` 2 with `seriesTitle`, `season`, `episode`. `currentTime` is always sent, so that nothing depends on whether a player follows the list's own word on where to begin.
- A TV is known to be free only when it reports its idle screen (`isIdleScreen`, or `appId` `E8C28D3C`), or the ready-made player with nothing in it, which is then joined instead of opened.
- `IDLE` with `INTERRUPTED` and another program in the status: the TV was taken. The same after a `LOAD` of our own for the old `mediaSessionId`: nothing to worry about.
- `isActiveInput` turning false, or `isStandBy` turning true, during a film: it is paused. Only the change counts: some sets say it wrongly all the time (read: Home Assistant has a setting to ignore it).
- When only our side goes away, no `CLOSE` is sent: it can end the player (reported).
- `CC1AD845` is Google's ready-made player. It needs no registration, and Home Assistant and Streamyfin use it. Nothing in it can be changed, and Google recommends it only for trying things out (summary).

## 13. Proof

**First of all in slice 3: what do receivers answer that somebody else wrote?** Our own stand-ins share our mistakes. So before `internal/cast` is written, the trial's commands go to two others, at GitHub, in a job without secrets: OpenChromecast (free, one author, December 2026; it takes opening, loading and jumping), and Google's own receiver script, unmodified, in a browser, through chromecast-emulator (free, November 2026) and a small bridge from our connection to it. What they answer is written down, and our pretended TV answers like that and refuses a message with an unknown or missing field.

| Part | Proven without a TV by |
|---|---|
| AirPlay: the page (slice 1) | The events of 12.10 sent by a test, with a pretended answer to *is it on a TV*; HEAD, OPTIONS, lengths and ranges by `go test` |
| The phone steers another screen (slice 2) | All of it: a keyboard-only journey with two pages, the box, the remote, sound, subtitles, *Play here*, the other page closed in the middle |
| Lists, subtitles, headers of answers (slice 3) | `go test`: the text of the lists; `CODECS` for H.264, HEVC and each sound; a film without sound; a list of 4,000 chunks. In the browser test, from another address: Shaka 4.15.56 (Apache-2.0; for tests only, never shipped) and hls.js play a copied and a converted film and jump in both; a white flash and its caption come together, also in a clip whose clock runs ahead |
| The search (slice 3) | Two network cards in a closed network on Linux, with the pretended TV; answers that lie, are too long, come from the wrong place, or share a number; builds and starts on Windows and macOS. One browser journey finds the pretended TV by the search itself, not by a setting |
| The protocol (slice 3) | The two receivers above; bytes held by tests; a pretended TV in Go that fetches the film as a page from elsewhere would, and can be slow, refuse, ask, fail with a number, stall, fall silent while it goes on fetching, be taken over, close, or go to stand-by |
| The keeper (slices 4, 6) | Each line of sections 7, 9 and 10 as a sequence with a pretended screen and a clock the test moves; two people, two TVs, sign-out, update, restart, a PC that slept |
| AirPlay: list and subtitles (slice 5) | GitHub's Mac, twice: Safari's engine plays the main list and lists its subtitles; a small program around Apple's own player plays it, finds the subtitles and reads their times. **This comes first in that slice**, because the clock line has not been tried there |

What stays open even with every test green, and is said to the owner: whether a real TV is found, starts, and shows a film at all.

## 14. The owner

### What is said now

> There is no TV to try on, so here is what I know and what I do not, in the order in which I would try it.
>
> 1. **A cable.** Any TV with an HDMI socket, also at a friend's house. Connect the laptop to the TV with an HDMI cable, press the Windows key and P, and choose *Duplicate*. Open Local Media on the laptop and let the film fill the screen. What the laptop shows, the TV shows, with subtitles. If the sound stays on the laptop, press the loudspeaker sign at the bottom right and choose the TV.
> 2. **AirPlay**, if the TV has it (Apple TV, most Samsung and LG sets since 2018, many Sony and Roku sets). Start the film on the iPhone, make it fill the screen, press the AirPlay sign and choose the TV. The TV fetches the film from your PC. It should work, but nobody has tried it with this program, and subtitles do not come along yet. A phone call stops the film.
> 3. **Showing the phone's screen on the TV** (*Screen Mirroring* on the iPhone), if the TV refuses the film. Turn the phone on its side first, leave the film in the page, and leave the phone unlocked. Held upright, the film is only about a quarter as wide as the TV.
> 4. **A stick with Google inside** (a Chromecast, or a stick with Google TV). For these I would have to build something first: the PC starts the film, and the phone steers it. Such a stick needs the internet, and to set it up Google's Home app on a phone, a Google account and your Wi-Fi password. The TV then opens a page of Google's; the film itself goes from the PC to the TV inside your home.
>
> What I can build and fully test without a TV is the phone as the remote control for the laptop's own screen, with or without a TV on the cable. What I cannot promise is anything about a real TV before there is one; the first evening with one will probably find faults. If you get a TV, or can borrow a stick for an evening, tell me the make, if possible some days before. I then first build a test of three minutes that finds out what it can do.

### The first five minutes with a TV (after slice 3)

*Before: the TV is on, connected to the internet, and in the same Wi-Fi as the PC and the phone, not in a guest Wi-Fi. The laptop is open and plugged in. The newest version is installed. Write down what you see, also what goes well.*

1. Settings, **TVs**, **Look now**. Is your TV there, and under which name?
2. **Try this TV**, and answer its questions.
3. Make the support file and send it to me with the make and model of the TV.

With a quarter of an hour more:

4. If the TV has AirPlay: start a film on the iPhone, press the AirPlay sign and choose the TV. Is there a picture, and sound? How many seconds did it take?
5. Lock the phone for five minutes. Does the film go on? Can you pause it on the lock screen, and with the TV's own remote? Then have somebody ring you. What does the film do?
6. If you have a cable: connect the laptop and press **Use this screen**.

### One evening (after slice 4)

1. Open Local Media from its sign on the Home Screen, choose a film, **Play on another screen**, the TV. Watch it to its end. In the middle, pause for twenty minutes.
2. Did it ever stop by itself? Do lips and words fit? Did subtitles come at the right moment, and can they be read from the sofa?
3. Lock the phone for half an hour. Unlock it. Does it show the right place? Then have somebody ring you.
4. A second person opens Local Media on their phone and presses Pause.
5. Two episodes in a row.
6. Switch the TV off with its own remote. What does the phone say? Switch it on and press **Go on**.
7. Close the lid of the laptop in the middle of a film, and open it again after a minute.
8. The support file.

## 15. Slices, in order

Sizes are lines of program and lines of tests, estimated from the trial code and from parts of the program of the same kind.

1. **AirPlay is not spoiled by our page.** *Gives:* a page that knows when the film is on a TV, does not complain about a missing picture there, asks before Back ends the film, takes a new address after an error, and keeps still when the TV lets go; answers with lengths, ranges and permissions as players outside our page expect them, which M5 needs too. *Proof:* its row in section 13. *Size:* 120 and 150. *Needs:* the new look landed.
2. **The phone steers another screen.** *Gives:* the button, the box, the remote control and the strip; the laptop's screen, with or without a TV on its cable, steered from the sofa. *Proof:* complete, in the browser test. *Size:* 700 (server 200, page 500) and 500. *Needs:* the new look, how Play decides (`prog/play`) and the accounts (`prog/household`).
3. **Try this TV.** *Gives:* TVs with Google Cast found and named, and an honest answer to what one of them can do, in the support file. *Proof:* the receivers others wrote come first; then the rows on lists, search and protocol. *Size:* 1,100 (`internal/cast` 550, lists 200, test and card 350) and 900. *Needs:* slice 1. It proves nothing before there is a TV, so it is best built in the days before one, or a borrowed stick, can be tried.

**Stop.** A real TV has run the test. Then its make decides:

- *Google inside, or a box or stick with Google TV:* the app on the TV first (M5); slice 4 if the phone as the remote is still missed.
- *Samsung or LG with Google Cast:* slices 4 and 6.
- *AirPlay but no Google Cast:* slice 5; until then AirPlay as it is, and the cable.
- *Apple TV:* the app on it (M5), or AirPlay as it is; slice 5 if subtitles are missed.
- *None of these:* the cable with slice 2; TV mode (M8) where the TV has a browser.

4. **A film on a TV with Google Cast.** *Gives:* everything in section 3 for these TVs, from any browser, with the phone asleep; the steps down of section 7; what the TV shows is remembered. *Proof:* the row on the keeper, and the journey with the pretended TV. *Size:* 750 (keeper 450, planner 120, subtitles 80, page 100) and 700. *Needs:* slices 2 and 3, `library.SaveReport` (`prog/library`), stepping down (M4, slice 6). *After it:* one evening by the second list in section 14, before slice 6.
5. **AirPlay with subtitles, and a page that is free meanwhile.** *Gives:* text subtitles on TVs that take them; Back, other pages and the next episode without ending the film. *Proof:* its row, Apple's own player before anything else. *Size:* 350 and 350. *Needs:* slice 3 (the lists), the strip of slice 2, the route that tells what was fetched (M4, slice 6), the page's rule for the next episode (planned with the everyday evening), and a TV with AirPlay to try it on.
6. **The next episode by itself.** *Gives:* a series that goes on with the phone in the pocket, waits after three episodes nobody touched, and finds back to where somebody was last awake. *Proof:* the keeper's test with a clock that is moved. *Size:* 250 and 250. *Needs:* slice 4, and the server's answer to which episode is next (planned with the everyday evening).

## 16. What is known, and from where

Read and checked on 23 December 2026 unless another date stands there.

| Claim | How sure | From |
|---|---|---|
| Our chunks play behind the main list of 12.4 from another address; the plain list does not in Shaka (error 3014) but does in hls.js; captions fit; without `Access-Control-Allow-Origin` nothing plays | Checked | Shaka 4.15.56, hls.js 1.7.4, Chromium 158 |
| A jump in a converted film: simply sent, it plays; with the chunk made first, the player fails | Checked by a critic | the same engine, this program's converter |
| What the safe form makes of each kind of film; the last resort; which reports send the file itself | Checked, the last by a critic | the planner on `prog/play` |
| Search, connection and commands work with the standard library | Checked, against a stand-in; builds for Linux, Windows and macOS | pychromecast 14.0.10 |
| The player waits 10 seconds for an answer and 30 for a whole chunk, and asks twice; some kitchen screens stop at 720p; the TV is asked about format and size before the start | Read | Shaka: `lib/net/backoff.js`, `lib/device/chromecast.js`, `lib/polyfill/media_capabilities.js` |
| Cast TVs use Shaka for such lists by default | Summary (the change came between November 2025 and May 2026); another project's player still switches it on by hand (read, 10 November 2026) | developers.google.com/cast/docs/release-notes, web_receiver/shaka_migration; jellyfin-chromecast |
| The first two Chromecasts: H.264 to level 4.1; the kitchen screens 720p; HEVC and 4K differ by model | Summary | developers.google.com/cast/docs/media |
| The numbers of errors; the size of letters in `EDIT_TRACKS_INFO` | Read | type descriptions of Google's receiver, 7.0.1, which makers of Shaka help to keep |
| The answers to opening a player; Chrome checks the TV's certificate; plain http is allowed for a film | Read | Chromium: `cast_message_util.cc`, `cast_auth_util.cc`, `cast_content_browser_client.cc`, `cast_web_contents_impl.cc` |
| The bar can stay when a film is loaded straight after opening the player: go2tv worked around it in April 2026, took that back, and now uses a player of its own. A third of its converted films stopped after 3 seconds on real TVs, which no stand-in had shown (November 2026). It connects up to 5 times and takes at most 8 TVs from one address. Pressing Home first avoids the bar | Read; the last reported, 2020 to 2022 | go2tv 2.10.1; commits 0c28be0, 852a2bd, e92ea07, a647dc1; pychromecast issue 431 |
| Google asks receivers to close after 5 minutes idle and 20 paused; what the ready-made one does was not measured | Reported | home-assistant/frontend, pull request 57016 |
| New versions turn away programs like ours | One article of June 2026, which nothing confirms | remio.ai |
| Since Cast version 3.74 some TVs report nothing while something plays; partly repaired. A `CLOSE` from our side can end the player | Reported, the first by about 15 people since 19 November 2026 | Home Assistant issues 193360 and 191584 |
| Receivers written by others, both under the MIT licence | Read, 19 December and 23 November 2026 | github.com/yukarikaname/openchromecast, github.com/MattiasBuelens/chromecast-emulator |
| Sound in chunks: AAC with two channels only | Read | jellyfin-chromecast, citing Google's issues 69112577 and 330548743 |
| Google Cast on Samsung and LG sets | Trade press | 9to5google.com 2 April 2026 and 14 October 2024, sammobile.com 24 March 2026, whathifi.com |
| A Cast TV took a film and showed only a logo until the PC's firewall let it in | Reported, June 2026 | go2tv issue 152 |
| Safari gives the TV the address alone, no cookie, and the TV fetches it itself (an LG set of 2022); chunks of our kind from a home server play on an Apple TV and an LG set | Reported, the first with a recording, November 2026 | pyatv issue 2393 and pull request 2941; den-edge issue 1202 |
| A Samsung set plays what Safari sends; Streamyfin's AirPlay sends only the sound | Reported, December 2026 | streamyfin issue 2657; `docs/design/M5.md` |
| An Apple TV plays a main list in normal colour with its subtitles; one that says HDR it refuses without a word while it is set to normal colour | Reported with a measurement, 27 July 2026 | AetherEngine, `docs/formats.md` |
| AirPlay started from Windows works on an Apple TV; no TV of another make was tested | Reported, 21 October 2026 | send-airplay2, README, commit ed77f87 |
| An LG set of 2024 fetched the main list and no chunk; the plain list did not help it either; an Apple TV in the same house was fine | Reported, 21 December 2026, not explained | AetherEngine issue 1356 |
| LG's AirPlay seems to be a web page with hls.js inside | Summary, undated | a question in Bitmovin's forum, not reachable from here |
| `<track>` does not reach a TV; subtitles in the main list do | Read (two makers of players), reported | THEOplayer and Flowplayer guides; send-airplay2 pull request 32; AetherEngine |
| What Safari does while on a TV: page kept awake, held through the lock screen but not through a call, list only on a press, WebM left out; "available" means more than one way out for the sound | Read; the newest source, which can be ahead of an iPhone | WebKit: `HTMLMediaElement.cpp`, `PlatformMediaSession.cpp`, `MediaSessionHelperIOS.mm`, `MediaElementSession.cpp`, `MediaPlayerPrivateWebM.mm` |
| Which TVs have AirPlay | Guides, not Apple's list | igeeksblog.com, macrumors.com 14 July 2021, lg.com help |
| Windows lets answers to such a question in for 3 seconds after each question where no rule allows more; the installer's rule names the whole program, for private and work networks | Read (an old Microsoft page); checked | learn.microsoft.com, Windows Server 2003 pages on the firewall; `packaging/installer.iss` |

## 17. What only a real TV can show, and what else is not known

- Whether any real TV shows our chunks (HEVC, 4K and HDR above all), and how long it takes to start.
- Whether TVs are found over a real Wi-Fi, and by a Windows PC with several network cards.
- Whether a Cast TV fetches a subtitle that is switched on later, or needs it from the start (the PC notices and helps itself).
- How long the ready-made player stands a pause, and whether it can hold the next episode standing still.
- Whether its bar stays on the picture, and on which TVs. If Home does not help, another player is the only cure (section 4).
- How a TV says that it was switched off, and whether its own remote reaches the film.
- Whether Samsung's and LG's own Cast differs from Google's, and whether new versions turn away programs like ours.
- What Google's page on the TV tells Google.
- Whether Safari sends its events as its source says, with the phone locked and after a call.
- Whether Apple's player keeps subtitles in step with the clock line of 12.4, and what it makes of an HDR film behind a main list without `VIDEO-RANGE`.
- Whether AirPlay keeps the film when the next one starts or the sound changes, with the phone locked.
- Why some LG sets refuse chunks over AirPlay. If it is their packing, only Google Cast and the cable help there.
- Whether the browsers inside TVs take our page.

## 18. What changes in the plan when this is taken up

- `PLAN.md`, *Works entirely inside your home network*: one sentence more. A TV with Google Cast opens a page of Google's; the film stays in the house.
- `PLAN.md`, M9: the sentence on a Cast button in Chrome goes; slice 4 takes its place.
- `PLAN.md`, the list of devices: the laptop's screen steered by the phone; Chromecast by slices 3 and 4; LG and Samsung sets get *AirPlay, or Google Cast on newer ones* next to TV mode.
- `PLAN.md`, *What we are not building*: DLNA stays, now also for handing over one film. A player of our own on Cast TVs stays past 1.0.
- `docs/design/M4.md`, decision 14, put text subtitles for AirPlay off; slice 5 takes them up.
- The function `openPlay` is shared with `docs/design/M5.md`: whoever comes first builds it. (M5 no longer needs the main list; 12.4.)
- The lists in section 14 become `docs/checklists/TV.md` when slice 3 is built.

## 19. What was changed after two critics, and what was refused

One critic lived through evenings with the first version, the other held it against the code and the protocol.

**The order.** It built AirPlay and the whole of Google Cast, about 2,100 lines and 1,750 of tests, before a real TV had shown anything. Now a test comes first, half as large, and what follows depends on the TV. The phone steering another screen is new: it is the one part that is useful and provable today.

**Corrected, because it would not have worked:**

- The safe form left the list of containers out and would have sent the file itself; so would a film that had not been looked into (12.5). It took no account of pictures a second, long chunks and small screens (7).
- A jump waited for its chunk, which made the player fail. It is now sent at once (12.5).
- Every error counted as "cannot show this", and a film that keeps stopping was not noticed (7).
- A TV that no longer answered was given up although it went on playing. Its requests now count (9).
- The end was believed whenever the TV said so, and missed when it did not (9).
- A slow TV had 3 seconds to be found, 5 to connect and 20 to open its player. Now 6, twice 10, and 60 (5, 12.7).
- AirPlay changed its way of sending from the second evening on. Now the way that worked is left alone (8).
- Only our own stand-ins vouched for the protocol. Two receivers written by others come first (13).

**Added:** what the owner is told, with the cable first (14); Google's page and the internet said openly, with title and cover off until the owner wants them (5, 11); a box that always says what to try, and *Another way* where something fails (3, 10); Back asks while AirPlay plays, and what the room sees (3); calls, long pauses, a PC that slept, everybody asleep (9); size and timing of subtitles (8); five commands for everybody in the house (3); addresses that end with the play and belong to one device (11); *hardly tried on real TVs* beside the button (3); one evening as a second list (14).

**Taken out, because it was not needed:** the quiet look when a film is opened, and the button that came and went with it; a name of one's own for a TV; two films on two screens for one person; *Can you see the picture?* and *Try the film's own picture*; the note about AirPlay TVs for 30 days; lessons with an end date for TVs. A critic's switch *We have a TV* is not needed either: the button is always there.

**Refused, and why:**

- *A silent sound on the phone, so that its lock screen shows Pause.* It takes the phone's sound away from everything else and uses its battery.
- *Pause and Stop for everybody in the strip on every page.* It would tell the whole house on every page that somebody is watching. The TV's line in the box has them.
- *Asking the owner to install a program that turns the PC into an AirPlay receiver, to try events and the locked phone.* It is unsigned, comes from a stranger, and says nothing about what a TV shows.
- *Another player on the TV now, against the bar.* It needs a registration in the owner's name, for a fault nobody has seen on a TV of the owner's.
- *Checking the TV's certificate now.* None of the home programs this was learned from does it, and how it fails on cheap or old TVs is not known. It stands as a later step (11).
