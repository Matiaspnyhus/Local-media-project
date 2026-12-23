## 2026-12-23: How Play decides, finished

The branch saved when the usage ran out in November (`m4/play-2`) and its 16 open findings. In the program since today; two rounds of checking by people who did not write it.

- **One place decides** (`planOf`). The lists, a film's page and Play all ask it, so a list cannot promise what Play then refuses.
- **What this PC's ffmpeg can do is asked in the background**, once after the start and again after a minute if it failed. A list waits at most 2 seconds for the answer and says "unknown" of a film that would need converting; Play waits up to 20 seconds, and only where the answer could change how the film is sent. If the PC is what is lacking, the words name the PC, not the device.
- **"Not smooth in 4K" is advice, not a ban.** Such a film is converted where the PC can; where it cannot, it is sent as it is. A copy the device had doubts about comes after every copy that plays without one, and before one that may not play at all.
- **Of two copies that both need converting, the one that comes out better is played**: size as shown, then setting, then amount of picture, then least work for the PC. The sizes old films come in (240, 288, 360, 576 lines) are told apart, so that a DVD does not pass for a 720p picture.
- **Facts about a picture, and looks that failed, are kept in memory**, not in the database. A failed look is remembered for a minute. A look that takes too long answers "try again in a moment" (503). Each library has its own places for looks, so films on a dead disk do not hold up films on a healthy one.
- **A film that is still being written** is searched once at a time; the last list of its cuts is used and lengthened. It used to be read through at every Play.
- **A file that was replaced by another** is played as the file it is now: it is inspected again when its size or date no longer match.

Open, on purpose: a cap on how many films are converted at once (with the measured speeds); the page does not use everything it is now told (`pcCannot`, `convertsPictures`, "try again"); a replaced file that is sent as it is still goes by the library's notes until the next look (15 minutes at most).
