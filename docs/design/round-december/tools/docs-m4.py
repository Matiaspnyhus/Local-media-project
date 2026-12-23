# Brings docs/design/M4.md in line with what was built in December 2026.
# Run in the root of the repository once the colours, the subtitles and the
# graphics card's test are in: python3 -I docs-m4.py
p='docs/design/M4.md'; s=open(p).read()
def put(a,b):
    global s
    assert s.count(a)==1,(a[:70],s.count(a))
    s=s.replace(a,b)
put("Nothing has run on the shipped 8.1.3-2; slice 1 is that gate.\n",
"""Nothing has run on the shipped 8.1.3-2; slice 1 is that gate.

**State on 23 December 2026.** Slices 0 to 3 and the first half of slice 5 (taking subtitles out of a film) are built, and so is the graphics card's test, which nothing starts yet. Where building them changed the design, the text below was corrected and says so. The exact words of every ffmpeg command are in the code and held by its tests, not here: `internal/hls/convert.go` for the picture, the package comment of `internal/subs` for subtitles, `docs/design/M4-hardware.md` for graphics cards. Not built: slice 4 (measured speeds), putting subtitles into the picture, slice 6, the card's button and films on the card, slice 8.
""")
put("A graphics card only swaps the encoder, is off until the owner's test passes, and is switched off by its first failure.",
"A graphics card is another set of words for the same job; how, and the test that comes first, is in `M4-hardware.md`, which replaces what stood here.")
put("so the track is sought 120 s back (1.4 s); and `-ss` there counts from the track's first caption (`-seek_timestamp 1` did not help), so that time is recorded at extraction and subtracted.",
"so the track is sought 120 s back (1.4 s); and `-ss` there does not count from the film's zero. *Corrected when it was built:* what it does count from differs from one kind of file to the next, and `internal/subs` works it out (`Track.JumpBaseMs`). Some files do not say how large their captions' canvas is, so ffmpeg is told (`-canvas_size`).")
put("14. **Deferred**: graphics-card decoding and filters (after the owner's test result); swapping streams on surface change; text subtitles inside the chunk list for AirPlay.",
"14. **Deferred**: films on the graphics card (after the owner's test result, see `M4-hardware.md`); swapping streams on surface change; text subtitles inside the chunk list for AirPlay (taken up again in `casting.md`, slice 5).")
a=s.index("**Command, chunk N > 0.**"); b=s.index("**Cutter and manager.**")
s=s[:a]+"""**The command, step by step** (*rewritten when the colours were built*; `convertArgs` in `convert.go` has the words). A chunk N > 0 reads from `Cuts[N]` − lead on, without `-accurate_seek`. The picture then goes through these steps, in this order:

1. *What the film is.* Every frame is told the colours the film has been found to have (`setparams`) and brought to the size of the film's first frames. Recordings change size, colours and half-pictures in the middle; without this step ffmpeg builds all later steps anew there, and the count of frames starts over. ffmpeg is told not to do that by itself (`-reinit_filter:v 0`).
2. *Half-pictures* become whole frames (`bwdif`), only where a frame is marked as made of two. This has to come before the size changes.
3. *The clock*: `fps` with `start_time` at the anchor, then `trim` to three frames (at least 0.1 s) before the cut.
4. *The size* (`hls.Fit`): never enlarged, square pixels, even numbers, and a picture that is only a few lines too large is left as it is.
5. *The colours*: BT.709 in limited range, whatever the film has. Only a film in other colours pays for a step of its own (`colorspace`). HDR goes through `tonemapx`, or through `zscale` and `tonemap` where a build lacks it; Dolby Vision profile 5 needs `tonemapx`. **The values that stood here (`bt2390` with a peak of 100) were wrong**: a lamp of 4,000 nits came out darker than one of 1,000. The curve is `mobius` with a peak of 1,000 for HDR10, and `reinhard` for HLG.
6. *Notes about HDR* are taken off the frames, and every frame says what it is now.

The encoder's row, the forced key frames, the sound and the ending are as decided above. ffmpeg is no longer told how fast to read (`-readrate`): the program keeps the pace itself (`docs/decisions.md`, 23 December).

- What decides all this, from the facts about the film and what this PC's ffmpeg can do, is one function: `hls.Prepare`. `hls.Foresee` says beforehand what the viewer loses by it.
- *Subtitles in the picture* (not built): the words are in the package comment of `internal/subs`, and its `burn_test.go` runs them on both converters. A styled track is one more filter with the film's own fonts from `fonts/`; a picture track is a second file, read from 120 s before the moment. Blu-ray captions keep their shape; those of a DVD or a broadcast are stretched with the picture as it is stored.
- ffmpeg runs with `cmd.Dir = Spec.Dir` (the server-named subtitle folder); no library path enters filter text.
- *Graphics cards*: `M4-hardware.md`, section 1.2.
- Length: 4,000 entries of up to six characters, about 24,000 (not 20,300: recordings start at large times). Unit test: under 30,000 with a 259-character path. Reserve on 8.1.3: `-/force_key_frames FILE`.

"""+s[b:]
a=s.index("**Subtitles** (`internal/subs`): one ffmpeg pass"); b=s.index("**Header** gains")
s=s[:a]+"""**Subtitles** (`internal/subs`, built; nothing calls it yet): the film is read through once and every subtitle track and font copied out of it into a folder of its own, `cache/subs/<file>-<stamp>/`. The package comment describes the folder, the errors and what each asks for. While a styled track is read, play answers `wait` with a percentage and offers "Start now with plain words". Sidecars gain `.sup` and `.idx`.

**The graphics card's test**: `M4-hardware.md`, sections 3 to 5 (`internal/hwprobe`, built; nothing starts it yet).

"""+s[b:]
put("3. **Failing graphics card**: a session forced to `h264_nvenc` (exits 255 on every runner) is served by x264, `starts == 2`, encoder marked failed. A fake converter (the test binary re-executed) dies after two chunks: 410, next plan software. A stub proves the probe rejects an encoder with no key frame at the forced time. The broken-file test keeps `starts == 1`.",
"3. **Failing graphics card**: `M4-hardware.md`, section 5.")
put("7. **Hardware test and fallback.** Tests: acceptance 3; the rest is the owner's button.",
"7. **Hardware test and fallback**: `M4-hardware.md`; the test is built, the button is next.")
put("These runs had no `fps` filter, forced key frames or sound; the real command will be a little slower.",
"""These runs had no `fps` filter, forced key frames or sound; the real command will be a little slower.

*Since then* the script measures the very command the program runs (a test compares the two), and the steps for colours were added. Measured side by side on a busy machine, in processor time for a whole conversion: full HD +3 %, 1080i +6 to 8 %, a DVD-size film whose colours have to be changed +31 to 36 %, 4K HDR10 to 1080p +18 % with `tonemapx` and +45 to 48 % with `zscale`, 4K HLG +10 % and +39 %. The table above has to be made anew at GitHub (a commit message with `[speed-probe]`) before measured speeds are built on it.""")
open(p,'w').write(s); print('M4.md:',len(s.splitlines()),'lines')
