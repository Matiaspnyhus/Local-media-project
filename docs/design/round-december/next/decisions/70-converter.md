## 2026-12-23: The converter keeps going when something is wrong

The first of two converter pieces. The second (films that are out of the ordinary: absurd lengths, odd picture sizes) is not begun.

- **Never half a chunk.** What is open when ffmpeg ends is a whole chunk only if ffmpeg came to the end of its work. Otherwise it is dropped and ffmpeg is started once more, also for the request that started it.
- **A converter that falls silent is ended**: after 30 seconds in which it does nothing at all while somebody waits (a sleeping disk may take that long), then once more with 15. Reading on, sending, or saying that another picture is done is not silence; one that only keeps the processor busy gets a minute. Ending one takes three seconds at most, whatever it does.
- **The pace of a converted picture is set by the program, not by ffmpeg.** ffmpeg's own limit stopped altogether while a film stood still: twenty seconds of still picture sent nothing for twenty seconds.
- **The viewer is where they were last given a chunk, or where they are waiting for one now**, not where a request was once given up. A jump that is given up costs nothing.
- **What went wrong is said in words for the viewer**: what happened to which film, and what to do next. The log has the reason once for each film that is open. Neither names a folder.
- **The first chunk's header is kept in memory**, and is the first one that has the sound in it.
- **A film whose sound ends before its picture, or pauses in the middle, plays on.** Started at such a place, ffmpeg sends nothing until the sound is back and keeps all it reads in memory. There the picture is sent alone, and the sound joins in again where it comes back. Nobody can say beforehand where these places are; they are found while the film plays, and remembered as long as it is open.
The tests put a stand-in in ffmpeg's place that they direct over a connection (`standin_test.go`): send this, fall silent, use the processor, end. It ends by itself when the test program is gone.

Only compiled, not run, for Windows and the Mac by hand: how much of the PC a program uses (`usage_*.go`). GitHub's Windows and Mac machines run the package's tests at every push.
