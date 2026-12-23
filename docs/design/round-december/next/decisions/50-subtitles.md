## 2026-12-23: Taking subtitles out of a film

`internal/subs` is finished as far as the file goes: nothing calls it yet. Its package comment is the description to build on (folder, errors, the exact words for putting a track into the picture); `burn_test.go` runs those words on both converters.

- **ffmpeg only copies.** The package judges each copied track and writes the files itself, so both converters give the same result.
- **One bad track costs only itself**, and one bad caption only that caption (`Track.Lost`). A film that is not all there yet is refused (`ErrNotReadThrough`) instead of giving half its subtitles for good; a hole in the middle is reported (`MissingMs`).
- **Limits**: 100 tracks; 300 fonts, 200 MB each and 600 MB together; what is left out is counted.
- **It never waits for ever**: it gives up after 3 minutes in which nothing moves (10 on a Mac), and after 1 minute when ffprobe or the drive does not answer.
- **Plain words from a styled track** follow what can be seen on the screen, as both converters draw it: hidden words are not shown, words revealed later appear later, drawings are left out, song syllables are marked as such.

What cannot be known or is not right yet: a recording (`.ts`, `.m2ts`, `.vob`) that was cut short looks like a shorter film; words hidden by `\clip` or turned edge-on still appear in the plain version; text in an old encoding other than Western European keeps its lines but shows wrong letters, as in the server today; a picture caption that has been up for more than two minutes is missing after a jump until the next one comes. Only films made for the tests were used, no real discs or fan-made scripts.

For whoever connects it: ask `Load` first, and `Extract` only when it says nothing is there; one folder per film, named by the file's size and date; something has to remove old folders (fonts alone can take 600 MB); all times are on the film's own clock (`StartMs`). A script beside a film has to go through `Script` before it is drawn into the picture.
