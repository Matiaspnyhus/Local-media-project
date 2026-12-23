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
