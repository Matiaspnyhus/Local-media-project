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
