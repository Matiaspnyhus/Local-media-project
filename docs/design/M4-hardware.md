# M4, the graphics card: the design, and the test that comes first

**State on 2026-12-23: the test of section 3 is built (`internal/hwprobe`) and was checked by two people who had not built it. What they found is repaired (3.15). Nothing starts the test yet; the button is next (5.6, S2). Films on the card (section 5) are not built. No graphics card has run any of it.** The design is the revision of the draft of 2026-11-12: the lead's decisions and a critic's 21 problems are worked in (section 9 says where each went), and every command was checked against the converter the program ships (section 2 says how, and what was wrong). Section 3 says what was built. Where building it changed the design, 3.14 says so and why.

It replaces these parts of `M4.md`: decisions 1 and 14, "Hardware rows" and the relaunch rule (section 3), "Hardware probe" (section 4), acceptance test 3, and slice 7. The research behind it is in `M4-hardware-research.md`.

Nobody who worked on this has a graphics card, and GitHub's machines have none. So every claim that matters says where it comes from:

- *ran*: done here with the shipped converter (jellyfin-ffmpeg 8.1.3-2, the Linux build), always on a processor;
- *source*: read in the source code of that same version, Jellyfin's changes included;
- *guess*: neither of the two. The report from the owner's PC settles it.

Numbers marked *provisional* are a start and are kept as named constants.

Sections: 1 the design, 2 what was checked and what was wrong, 3 the test (`internal/hwprobe`), 4 what the owner reads, 5 stage two, 6 keeping the PC awake, 7 still open, 8 what cannot be tested here, 9 where the 21 problems went.

## 1. The design

### 1.1 What is decided

1. **The processor's path carries everything and is never switched off.** A card path is another set of words for the same job: the same cuts, the same way of jumping, the same ending, the same check by the cutter. A film plays on one path from its first chunk to its last. Reason: chunks from different runs fit together only if every run gives every frame the same time and writes the same header, and two different encoders cannot be expected to write the same header.
2. **Two stages.** Stage one is a test the owner starts with a button (sections 3 and 4). It writes a report and changes nothing about how films are played. Stage two lets films use the card (section 5). It is built when a report from the owner's PC has been read.
3. **Four card paths, tried in this order, then the processor:**

   | path | decodes | sizes and colours | encodes | plan |
   |---|---|---|---|---|
   | `nvidia-full` | NVIDIA | NVIDIA | NVIDIA | built in stage two |
   | `nvidia-encode` | processor | processor | NVIDIA | built in stage two, for the films `nvidia-full` cannot take |
   | `intel-full` | Intel | Intel; HDR on the processor | Intel | only tried by the test, unless the report shows that the NVIDIA card cannot be used |
   | `intel-encode` | processor | processor | Intel | built in stage two |
   | `software` | processor | processor | processor | what all others are measured against, and the end of every way |

   NVIDIA comes first because its path does more: it also makes HDR normal on the card. What speaks against it is that a laptop may have put that card to sleep. The test measures what waking it costs.
4. **AMD** gets words (1.2) but no test and no switch: nobody can try them.
5. **A card decodes only as the helper of ffmpeg's own decoders** (`-hwaccel cuda`, `-hwaccel d3d11va`). ffmpeg still reads the file, orders the frames and gives them their times; the card only fills in the pixels. The decoders called `…_cuvid` and `…_qsv`, and `-hwaccel qsv`, send the times through clocks of their own (*source*) and are never used.
6. **Not planned,** so that nobody builds them by accident: taking interlaced frames apart on the card, laying subtitles over on the card, Intel's own HDR conversion (on chips of the 10th generation and older it does nothing and says nothing: *source*), OpenCL.

### 1.2 The exact words

A play's command has the same shape on every path:

```
-hide_banner -nostdin -loglevel error GLOBAL INPUT [-ss JUMP -noaccurate_seek] -reinit_filter:v 0 -i FILE
-filter_complex "[0:v:0]PICTURE[v]" -map "[v]" ENCODER [-force_key_frames T,T,…] SOUND ENDING
```

`SOUND` and `ENDING` are the program's own and the same for every path. So is how a run is paced and followed: today `-readrate` in front of `-i`; on the branch `prog/converter` the program keeps the pace itself, and has ffmpeg report every picture that is done (`-stats_enc_post:v pipe:2 -stats_enc_post_fmt:v made:{t}` before `pipe:1`). That works with any encoder. The test leaves it out, because those lines would crowd out what the drivers say.

- `R` is the lattice's frame rate, `24000/1001` for every test film. `A` = clock(anchor). `P` = clock(Cuts[N] − max(100, 3000·Den/Num)): three frames before the cut. clock(ms) writes seconds with three decimals: `5.881`.
- `W` and `H` are the size of the converted picture, `FW` and `FH` that of the film's own frames. `M` is the most it may take, in thousands of bits a second (10000 at 1080p, 5000 at 720p), and `M6` = 0.6·M. `G` is the frames in two chunks and two more: 146.

| path | GLOBAL | INPUT |
|---|---|---|
| `software`, `nvidia-encode` | nothing | nothing |
| `nvidia-full` | `-init_hw_device cuda=cu:0 -filter_hw_device cu` | `-hwaccel cuda -hwaccel_output_format cuda -noautorotate -threads 1` |
| `intel-encode` | `-init_hw_device d3d11va=dx11:,vendor_id=0x8086 -init_hw_device qsv=qs@dx11` | nothing |
| `intel-full` | the same, then `-filter_hw_device qs` | `-hwaccel d3d11va -hwaccel_device dx11 -hwaccel_output_format d3d11 -noautorotate -threads 2` |

`PICTURE` is one string without spaces, made of these pieces (the last three have the names they have in `internal/hls`, and the last is also what an ordinary film is told it is):

```
CLOCK       fps=R:start_time=A                 and in a jump: fps=R:start_time=A,trim=start=P
SAME        scale=FW:FH:flags=bicubic:interl=-1
WHOLE       bwdif=mode=send_frame:parity=auto:deint=interlaced
FILM        setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv
FILM, HLG   setparams=color_primaries=bt2020:color_trc=arib-std-b67:colorspace=bt2020nc:range=tv
CURVE       tonemap=mobius:desat=0:peak=1000:t=bt709:m=bt709:p=bt709:r=tv:apply_dovi=0
CURVE, HLG  tonemap=reinhard:param=0.7:desat=0:peak=40:t=bt709:m=bt709:p=bt709:r=tv:apply_dovi=0
noHDRNotes  sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL
noNotes     sidedata=mode=delete
inBT709     setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv
```

```
software, nvidia-encode
  ordinary  inBT709,SAME,WHOLE,CLOCK,scale=W:H:flags=bicubic,noHDRNotes,setsar=1,format=yuv420p,inBT709
  HDR       FILM,SAME,CLOCK,scale=W:H:flags=bicubic,format=yuv420p10le,tonemapx=CURVE:format=yuv420p,noNotes,setsar=1,format=yuv420p,inBT709
intel-encode
  ordinary  inBT709,SAME,WHOLE,CLOCK,scale=W:H:flags=bicubic,noHDRNotes,setsar=1,format=nv12,inBT709
  HDR       FILM,SAME,CLOCK,scale=W:H:flags=bicubic,format=yuv420p10le,tonemapx=CURVE:format=nv12,noNotes,setsar=1,format=nv12,inBT709
nvidia-full
  ordinary  inBT709,CLOCK,scale_cuda=w=W:h=H:interp_algo=bicubic:format=yuv420p,noHDRNotes,setsar=1,inBT709
  HDR       FILM,CLOCK,scale_cuda=w=W:h=H:interp_algo=bicubic,tonemap_cuda=CURVE:tonemap_mode=max:tradeoff=disabled:format=yuv420p,noNotes,setsar=1,inBT709
nvidia-full, brought down to memory at the end (for subtitles that go into the picture)
  ordinary  inBT709,CLOCK,scale_cuda=w=W:h=H:interp_algo=bicubic:format=yuv420p,hwdownload,format=yuv420p,noHDRNotes,setsar=1,format=yuv420p,inBT709
  HDR       FILM,CLOCK,scale_cuda=w=W:h=H:interp_algo=bicubic,tonemap_cuda=CURVE:tonemap_mode=max:tradeoff=disabled:format=yuv420p,hwdownload,format=yuv420p,noNotes,setsar=1,format=yuv420p,inBT709
intel-full
  ordinary  inBT709,CLOCK,hwmap=derive_device=qsv,vpp_qsv=w=W:h=H:format=nv12:passthrough=0,noHDRNotes,setsar=1,inBT709
  HDR       FILM,CLOCK,hwmap=derive_device=qsv,vpp_qsv=w=W:h=H:passthrough=0,hwdownload,format=p010le,tonemapx=CURVE:format=nv12,noNotes,setsar=1,format=nv12,inBT709
```

`WHOLE` stands there for the kinds of film for which the program puts it there: everything but HEVC, VVC, AV1, VP8, VP9, turned pictures and RGB. `SAME` and `-reinit_filter` are left out for turned pictures and RGB.

`ENCODER`:

```
software  -c:v libx264 -preset veryfast -crf 22 -maxrate Mk -bufsize 2Mk -profile:v high -bf 0 -sc_threshold 0 -g G -forced-idr 1 -fps_mode vfr
NVIDIA    -c:v h264_nvenc -preset p4 -tune hq -profile:v high -rc vbr -cq 23 -maxrate Mk -bf 0 -g 10000000 -forced-idr 1 -rc-lookahead 0 -no-scenecut 1 -fps_mode vfr
Intel     -c:v h264_qsv -preset veryfast -profile:v high -b:v M6k -maxrate Mk -bufsize 2Mk -bf 0 -g G -forced_idr 1 -idr_interval 0 -adaptive_i 0 -adaptive_b 0 -look_ahead 0 -fps_mode vfr
AMD       -c:v h264_amf -usage transcoding -quality speed -profile:v high -rc vbr_peak -b:v M6k -maxrate Mk -bufsize 2Mk -bf 0 -g G -forced_idr 1 -fps_mode vfr
```

For the lighter settings (rungs 2, 4 and 5) the preset is `superfast` for the processor (`ultrafast` where `M4.md` says so) and `p1` for NVIDIA. Intel has nothing faster than `veryfast`. AMD's picture ends in `format=nv12` like Intel's. Mind the two spellings: `-forced-idr` (libx264, NVIDIA) and `-forced_idr` (Intel, AMD).

### 1.3 The program's own words win

The words of `PICTURE` for the processor are those of `internal/hls` (`colour.go`, `convert.go`) as they stood on 2026-12-23 on the branch `prog/picture` (at `ff7fdd1`), unfinished. They differ from the older ones in `M4.md` and on the working branch, so this work can be held to the program itself only when that branch has landed. If a step changes, the card's step changes with it, by this table, and the pin test (3.13) fails whenever the two part. That has happened once already, on the day the test was built: a film's colours are now said first, and frames of another size are made like the others (`FILM`, `SAME`, `-reinit_filter`). For the test's films every frame stayed the same to the last bit (*ran*, both ffmpeg versions), so the figures in section 2 stand.

| the processor's step | on NVIDIA | in `intel-full` |
|---|---|---|
| `-reinit_filter:v 0` | the same. It keeps ffmpeg from building all steps anew when the frames begin to say other colours. When a card's frames change their size, ffmpeg does it all the same (*source*) | the same |
| `scale=FW:FH:…:interl=-1` (`SAME`) | left out: it cannot follow card frames. A film that may need it is not for this path (1.5) | left out |
| `bwdif=…` | left out: the path takes no film that needs it | left out |
| `fps=…`, `trim=…`, `setparams=…`, `sidedata=…`, `setsar=1` | the same, in the same place: they change what is written on a frame, never its pixels, and pass card frames on (*source*) | the same |
| `scale=W:H:flags=bicubic` | `scale_cuda=w=W:h=H:interp_algo=bicubic` | `hwmap=derive_device=qsv,vpp_qsv=w=W:h=H:passthrough=0` |
| `format=yuv420p` after sizing | `:format=yuv420p` inside `scale_cuda` | `:format=nv12` inside `vpp_qsv` |
| `format=yuv420p10le` before `tonemapx` | nothing: a 10-bit film's frames are 10-bit on the card already | `hwdownload,format=p010le` |
| `tonemapx=CURVE:format=yuv420p` | `tonemap_cuda=CURVE:tonemap_mode=max:tradeoff=disabled:format=yuv420p` | `tonemapx=CURVE:format=nv12`, after the download |
| any step that needs the pixels in memory | `hwdownload,format=yuv420p` in front of it, or the film goes to `nvidia-encode` | the film goes to `intel-encode` |

`format=` by itself cannot follow card frames: ffmpeg then ends the run with "Impossible to convert between the formats" (*ran*).

### 1.4 Why these words

- **`fps` and `trim` come before anything that looks into a card's frames, side by side.** They hand card frames on untouched and repeat a frame by pointing at it (*source*). Intel's filter counts in a clock made from the frame rate it is given, which is exact only after `fps` (*source*).
- **Key frames, NVIDIA.** Without `-forced-idr 1` a key frame that was asked for is one a player cannot start at, and ffmpeg does not mark it (*source*). `-bf 0`: no frames stored out of order, so decode time equals show time and the header does not depend on where a run began. Key frames at scene changes exist only with look-ahead. `-rc-lookahead 0` is no off switch: it leaves that to the preset, and p6 and p7 may use it (ffmpeg's own source says so), so those two are never used. `-no-scenecut 1` reaches the driver only when look-ahead is asked for (*source*); it is there in case somebody does ask for it one day.
- **`-g 10000000`** is a distance between key frames longer than any film. NVIDIA nowhere says whether a key frame that was asked for starts the count again. If it does not, `-g 146` would put one nobody asked for 146 frames after wherever a run began. ffmpeg accepts the number (*ran*) and hands it on in a field of 32 bits (*source*). What the driver says is a *guess*, so the test tries both, and 500 should the driver refuse the large number (3.5).
- **Key frames, Intel.** This build would use three out-of-order frames and a distance of 250 by itself (*source*), and Intel's runtime may add key frames at scene changes when it is not told otherwise (*source*). Here `-g` cannot be huge: the field has 16 bits. Never `-extbrc`, `-look_ahead_depth` or `-scenario`.
- **How many bits.** With `-cq`, ffmpeg throws away `-b:v` and `-bufsize`, so they are not given (*source*). Intel gets a plain target and a ceiling, the one way every Intel driver accepts. `-cq 23` and 0.6 are *guesses*; the test tries others beside them.
- **HDR on NVIDIA** needs `tonemap_mode=max:tradeoff=disabled`. Without them the card's filter picks a newer method that works in other colours than the processor's. Worked out here from both sources: about 28 dB against the processor's picture without the words and 38 with them on a PQ frame, 23 and 41 to 43 on an HLG one. The filter goes by what the frames say of themselves (*source*), and so `FILM` is said to every frame first, as in the program. `scale_cuda` and `vpp_qsv` hand on what is said on a frame (*source*).
- **`-profile:v high`, and never `-level`.** Left alone, NVIDIA's encoder makes "main", and Intel's lets its runtime choose (*ran*: the help texts). A level that does not fit keeps NVIDIA's from starting, which is why Jellyfin gives none (*source*).
- **Captions stay.** All three encoders carry the captions of American television over by themselves, and the program keeps them on purpose. The draft had switched them off on the card.

### 1.5 Which films each path takes

Decided before a run, from the film's facts and the report's decoding table. ffmpeg does not fall back usefully by itself: a card that cannot decode a format ends the run.

| film | `nvidia-full` | `nvidia-encode` | `intel-full` | `intel-encode` |
|---|---|---|---|---|
| H.264 8-bit 4:2:0 that says it is progressive, not in a transport stream | yes | yes | yes | yes |
| HEVC 8- or 10-bit 4:2:0 | yes | yes | yes | yes |
| HDR10, HDR10+, HLG, Dolby Vision 7 and 8 | yes | yes | yes | yes |
| VP9, AV1, 8- or 10-bit | if the decoding table says so | yes | the same (AV1 only with Intel's newer runtime, 2.x) | yes |
| Dolby Vision 5 | not until the owner has looked (section 7) | yes | no | yes |
| H.264 10-bit, HEVC 12-bit, any 4:2:2 or 4:4:4 | no | yes | no | yes |
| MPEG-2, VC-1, MPEG-4, VP8 | no: light work for a processor | yes | no | yes |
| interlaced, or a recording that may turn so | no: `bwdif` has to come first | yes | no | yes |
| a recording whose frames may change their size (anything in a transport stream, HEVC too) | no: ffmpeg then builds all steps anew and counts the film's frames from its start again (*source*; seen on the processor by those who built `SAME`) | yes | no | yes |
| turned (a phone's clip) | no: turning cannot be done on card frames | yes | no | yes |
| other colours: full range, BT.601, wide colour that is not HDR, RGB | no: `scale_cuda` changes neither range nor colours (*source*) | yes | no | yes |
| with subtitles put into the picture | yes, brought down to memory | yes | no | yes |

So the planner needs, beside what it has: bit depth, chroma, range and colours, field order, and the kind of file.

## 2. What was checked, and what was wrong

### 2.1 How it was checked

1. Every encoder, decoder, filter, option and value here was held against what the shipped converter prints about itself (`-encoders`, `-filters`, `-hwaccels`, `-h encoder=…`, `-h filter=…`) (*ran*).
2. Every card command was given whole to the converter, which reads it up to the point where it looks for the hardware (*ran*, table below).
3. What only the Windows build can read was looked up in the source, and its option names were found among the texts inside the Windows `ffmpeg.exe` (*source*).
4. The whole test of section 3 was played through with a stand-in (the "twin", 3.13) that turns a card's words into the processor's and then runs the real converter: real films, real chunks, every check (*ran*, 2.4).
5. The twin was made to go wrong in the ways a card could, and each was noticed by the check meant for it (*ran*, 2.4).

How far the commands get where there is no card. None of our own words was refused in any of them:

| commands | end at | exit code |
|---|---|---|
| `nvidia-encode` (14 forms), `nvidia-full` (8 forms) | `Cannot load libcuda.so.1` | 255 |
| `nvidia-full` without the words that open the card, so that its filters are read as well (5) | `Impossible to convert between the formats supported by the filter …` | 218 |
| `intel-encode`, likewise (6) | `Error creating a MFX session: -9.` | 171 |
| `intel-full`, likewise (3) | `Mapping requires a hardware context …` | 234 |
| `intel-encode` with those words, which this build does not know | `Device creation failed: -12.` | 244 |
| AMD | `DLL libamfrt64.so.1 failed to open` | 171 |
| two with a word misspelt on purpose | refused at once, by name | 234, 8 |

### 2.2 What only Windows can read

`-init_hw_device d3d11va=dx11:,vendor_id=0x8086`, `-init_hw_device qsv=qs@dx11`, `-filter_hw_device qs`, `-hwaccel d3d11va`, `-hwaccel_device dx11`, `-hwaccel_output_format d3d11`. In the source of the same version: the first goes through Windows' adapters in Windows' order and takes the first of vendor 0x8086 (looking may wake the NVIDIA card, so NVIDIA is started first); the second opens Intel's runtime on that adapter; `hwmap=derive_device=qsv` then finds and uses `qs`. GitHub's Windows machine has the shipped `ffmpeg.exe`. The tests of 3.13 give it these words, and that will be the first time anything reads them.

### 2.3 What was wrong in the draft

| the draft | what is right | found by |
|---|---|---|
| HDR on the card without `tonemap_mode` | needs `tonemap_mode=max:tradeoff=disabled`, or the colours differ clearly from the processor's | *source*, and worked out |
| `-a53cc 0` for both cards | drops the captions the program keeps; left out | *source* |
| `-rc-lookahead 0 -no-scenecut 1` switches scene changes off | neither does (1.4). The presets p1 to p5 are what does it | *source* |
| the HDR test film | so bright and colourful that even the right words came to 23.5 dB, and without any flip of the picture, so that a picture one frame late passed as "the same" (33 dB). Now calmer, and it flips | *ran* |
| test films made with noise that is new each time | `all_seed=1` makes the same pictures every time, so two reports can be compared | *ran* |
| a converter without Direct3D says `Invalid device type` | it says `Device creation failed: -12` and `Cannot allocate memory`. What a converter can do is read from its lists, never from an error | *ran* |
| a card that cannot decode AV1 goes on quietly with the processor | the run ends: `Your platform doesn't support hardware accelerated AV1 decoding.` | *source* |
| failure words, in this order: driver, card, busy | a full card prints `OpenEncodeSessionEx failed: out of memory (10)` and then `No capable devices found`, so "busy" has to be looked for before "no card" | *source* |
| an option an encoder does not have ends the run | it is only a warning (`… has not been used for any stream`), and the run ends well. The test calls it a fault of ours | *ran* |
| telling lines `LowPower`, `AdaptiveI` | never printed; the word is `VDENC` | *source* |
| cleaning removes any run of 32 letters, digits, `_`, `-` | would remove `CUDA_ERROR_SHARED_OBJECT_SYMBOL_NOT_FOUND` | *ran* |
| speed runs with `-progress pipe:1 … -f null -` | go on for ever when their reader is gone. `-f framecrc pipe:1` ended 0.18 s after, and gives a line for every frame | *ran* |
| the comparison with the film itself | counted the two sides on different clocks | *ran* |
| "no line marked `[error]`" as a condition | a jump in `gaps.ts` prints a few with the processor too (`Missing reference picture, default is 0`) | *ran* |
| "one frame late gives 18 dB" | 26 to 30 dB on average, but under 10 for the worst frame. So "wrong" now looks at the worst frame too | *ran* |
| the facts of a test film from `hls.ProbePicture` | takes a full path, which must never be an argument. The films' facts are constants now, checked after making | *source* |
| `Error creating a MFX session` means failure | can be printed by a run that then starts in the older way and works | *source* |
| a session forced to `h264_nvenc` "exits 255 on every runner" (`M4.md`) | the same converter ends with 8, 171, 218, 234, 244 or 255, by what is missing | *ran* |

What the draft had right: the names of all encoders, filters and options, the two spellings of `-forced-idr`, the whole recipe for cutting and jumping, and the driver version needed (522.25 on Windows, 520.56.06 on Linux: *source*, and the number is in the Windows program).

### 2.4 The test played through without a card

The words of sections 1 and 3, run by the twin on the shipped converter, with the films at their full size, before the package was built. (The package's own tests now play the same through on very small films, with these and more mistakes: 3.13.) Every run ended well, every key frame lay on its cut and nowhere else, decode time equalled show time, and the frame times and the header were those of the processor's own run.

| film | paths | key frames (ms) | picture against the processor's, average / worst frame | after a jump | worst frame at the join |
|---|---|---|---|---|---|
| `sdr` | `nvidia-encode`, `nvidia-full`, `intel-encode` | 0, 3003, 6006, 9009 | 44.5 / 39.5 | 42.8 / 39.1 | 39.1 |
| `hdr` | `nvidia-full`, `intel-full` | 0, 3003 | the same picture | 47.6 / 44.8 | 44.8 |
| `gaps` | `nvidia-full` | 1502, 5005, 8008, 11011, 14014 | 44.3 / 37.7 | 42.5 / 36.9 | 41.5 |
| `hlg` | `nvidia-full` | 0 | the same picture | | |

(In dB, for the mix of brightness and colour; 100 is the same picture, and two fair encodes of one film differ by 40 or so. A real card will be further away: its scaler and its encoder are others. How far, and that HDR stays above the limit of 3.7, is a *guess*.) The older ffmpeg 6.1.1 gives the same results for the ordinary films. HDR ends there with `No such filter: 'tonemapx'`, which the test reports as "not in this converter".

Faults made on purpose, and what noticed them: no key frames asked for (keys missing; with `-g 146` also one extra at 6089 ms); scene changes left on (six extra keys); frames stored out of order (decode time, times and header); the clock 21 ms off (times, first key frame, one frame fewer); the picture one frame late (only the picture check: 23.8 on average, 5.8 at worst); the two colour planes changed over (picture, 11.7); another size after the jump (header).

**What wrong pictures look like in figures**, for whoever reads a report. Both sides made on the processor, before any encoder, average / worst frame in dB:

| what is wrong | `sdr` | `hdr` | `hlg` |
|---|---|---|---|
| one frame late | 25.9 / 5.8 | 30.1 / 7.1 | 28.4 / 9.7 |
| the two colour planes changed over | 13.9 / 13.9 | 17.0 / 16.9 | 19.5 / 19.4 |
| HDR not made normal at all | | 19.3 / 19.1 | 25.2 / 24.9 |
| taken for the other kind of HDR | | 22.6 / 22.4 | 22.6 / 22.2 |
| wide colours not brought in | | 28.4 / 28.0 | 24.5 / 24.1 |
| the brightness range squeezed twice | 29.2 / 29.2 | | |
| the card's own choice of method (no `tonemap_mode`), worked out | | 28.5 to 29.1 | 23.0 to 23.5 |
| the card with our words, worked out | | 37.9 to 38.6 | 40.9 to 43.1 |
| sized by another method | 46.7 / 45.2 | 46.8 / 45.9 | |

**The mix hides pale colours,** because two thirds of it are brightness. At full size, average (*ran*):

| what is wrong | the mix | brightness | the two halves of the colour |
|---|---|---|---|
| `hdr`, the colours a fifth too weak | 31.2 | 46.3 | 27.4, 25.8 |
| `sdr`, the colours a tenth too weak | 34.1 | 44.5 | 29.8, 29.4 |
| for comparison: a fair second encode of `sdr`, with a little more than half the bits | 40.0 | 41.0 | 38.9, 38.3 |
| the same of `hdr`, with a little more than a third of them | 43.4 | 43.8 | 43.9, 41.8 |

By the mix alone both would have passed as "the same", which was 30 and more at first. So the three are judged each by itself, and the lowest counts (3.7). The check then calls "wrong" what is certainly wrong (a wrong frame, swapped colours), and leaves wrong colours to a person: from 20 up to 33 in the lowest of the three they come out as "needs a look", with a small picture of both sides in the report. The other colour faults of the table before this one fall into that as well, and so do ordinary films whose colours are taken for those of old television (BT.601), at 26. Not found this way are colours that are off by very little: a tint of 4 in 255, or 2 % more brightness (*ran*, on small films).

`scale_cuda` shrinks more roughly than the processor does, most of all from 4K to 720p and below (worked out from the source: 47 dB from 4K to 1080p, 35 to 720p). That is a matter of taste for the owner's eyes, not a fault.

## 3. The test: `internal/hwprobe`

### 3.1 Rules

- One new Go package without cgo. Nothing else in the repository changes in this step. From the rest of the program it uses only `hls.Lattice`.
- It keeps its own copy of the processor's row for now, held to the program's by a test (3.13). `internal/hls` exports its rows in a later step, and the copy goes.
- **Arguments are made only of whole numbers and fixed words.** Nothing ffmpeg, Windows, the environment or the caller said ever becomes part of one. Files have fixed names, and every process runs with `cmd.Dir = WorkDir`, so no path is ever an argument.
- One test at a time, because there is one card: a second `Run` returns `ErrRunning` at once.
- One process at a time, except the pair and the `nvidia-smi` beside the long run.
- It writes and removes only files whose fixed names are in this section, by name, never a folder: leftovers before the test, each file as soon as nothing needs it, the rest at the end. At most some 140 MB lie there at one time (added up from the sizes of the films; what a card writes without a ceiling is a *guess* in it), and 500 MB have to be free, or the test does not begin.
- It decides nothing. `Judge` puts the report into words for the page, and nothing reads them but the page.

### 3.2 From outside

```go
const Version = 1 // of the report; raised when a field changes its meaning

type Options struct {
	FFmpeg, FFprobe string         // the two programs, as the server found them
	WorkDir         string         // for the test films; made if missing
	Dir             string         // for the reports, in the data folder; made if missing
	App             string         // the program's version, for the report
	Private         []string       // words that must not be in a report: the sign-ins' names
	Budget          time.Duration  // no run is started after this; 0 means 12 minutes
	Progress        func(Progress) // may be nil
}

type Progress struct {
	Stage       string // a fixed word from 3.5
	Step, Steps int    // Steps is 0 while it is not known yet, which is during step 1
}

func Run(ctx context.Context, o Options) (*Report, error)
func Latest(dir string) (*Report, error)    // nil when there is none
func LastWhole(dir string) (*Report, error) // the newest one of a test that went to its end; nil when there is none
func Recover(dir string) error              // at every start of the program, before any test
func Sweep(workDir string)                  // at every start too: films that a test left behind when it went down
func Bundle(dir string) ([]byte, error)     // the up to four reports as one JSON list, newest first: the download
func Judge(r *Report) Verdict               // pure

var ErrNoConverter, ErrSilent, ErrNoRoom, ErrRunning error // what Run may return
var ErrFilmStarted, ErrStopped, ErrClosing error           // what it is cancelled with
```

`Run` returns an error only when there is nothing to report: a program is missing or does not start (`ErrNoConverter`), or did not say its version within a minute (`ErrSilent`: a virus scanner that looks at it for the first time may be all that is wrong); a test is running already (`ErrRunning`); fewer than 500 MB are free for the films or 2.5 MB for the reports (`ErrNoRoom`); a folder cannot be made, or the first report cannot be written. In every other case it returns the report, also when it was cut short.

**How the server stops it.** It cancels with a cause (`context.WithCancelCause`): `ErrFilmStarted`, `ErrStopped` (the owner), `ErrClosing` (the program ends). A context that ends for any other reason counts as the last of these. A film that starts does not wait for the test. **A program that ends does: it cancels with `ErrClosing` and then waits for `Run` to come back.** Otherwise the report on the disk says that a run is going on, nobody ever says that it ended, and the next start takes that for a PC that a graphics card brought down (*ran*: of twelve tests in a program that ended without waiting all twelve became "went down"; with waiting all twelve "cancelled, closing", after 83 ms at most). How long it can take: 5 seconds for a process that does not end when it is killed, and 2 for a file that something else has open.

### 3.3 The films

Each is made by `-hide_banner -nostdin -loglevel error -y -f lavfi -i SOURCE ENCODE NAME`. The quotes around the `lt(…)` belong to the argument. The common parts:

```
MOVE  noise=alls=12:allf=t:all_seed=1,negate=enable='lt(mod(t,2.6),1.3)'
CALM  lutyuv=y=64+(val-64)*0.62:u=512+(val-512)*0.35:v=512+(val-512)*0.35
FILM  as in 1.2
```

| film | SOURCE | ENCODE, NAME |
|---|---|---|
| `sdr` | `testsrc2=size=1920x1080:rate=24000/1001:duration=10,MOVE,format=yuv420p` | `-c:v libx264 -preset veryfast -b:v 8000k -maxrate 12000k -bufsize 16000k -profile:v high -g 50 -keyint_min 50 -sc_threshold 0 -bf 2 -f matroska sdr.mkv` |
| `hdr` | `testsrc2=size=3840x2160:rate=24000/1001:duration=6,MOVE,format=yuv420p10le,CALM,FILM` | `-c:v libx265 -preset ultrafast -b:v 25000k -x265-params keyint=48:min-keyint=48:scenecut=0:bframes=2:hdr-opt=1:repeat-headers=1:log-level=error -f matroska hdr.mkv` |
| `hlg` | `testsrc2=size=1280x720:rate=24000/1001:duration=3,MOVE,format=yuv420p10le,CALM,FILM` (HLG) | `-c:v libx265 -preset ultrafast -b:v 6000k -x265-params keyint=48:min-keyint=48:scenecut=0:bframes=2:repeat-headers=1:log-level=error -f matroska hlg.mkv` |
| `far` | `testsrc2=size=1280x720:rate=24000/1001:duration=14,MOVE,format=yuv420p` | `-c:v libx264 -preset veryfast -b:v 4000k -maxrate 6000k -bufsize 8000k -profile:v high -g 132 -keyint_min 132 -sc_threshold 0 -bf 2 -f matroska far.mkv` |
| `gaps` | the same as `far` | `-c:v libx264 -preset veryfast -b:v 4000k -maxrate 6000k -bufsize 8000k -profile:v high -g 144 -keyint_min 144 -sc_threshold 0 -bf 2 -f mpegts gaps.ts` |

Why like this: the noise makes every frame differ from the next, and the fixed seed draws the same pictures every time (the files made from them still differ a little from run to run and between versions, so nothing may compare their bytes). The picture turns negative every 1.3 seconds, so an encoder that adds key frames at scene changes shows it, and so does a picture one frame late. The films' own key frames never fall on a cut. `CALM` keeps the HDR films inside what an ordinary screen can show, where the ways of making HDR normal can be compared. `far` has key frames five and a half seconds apart, so that a jump has much to decode before the place it is for: a card may do that badly. `gaps` has them 6 seconds apart in a transport stream, a kind of file without a list of them. Such films never go to `nvidia-full` (1.5), so `far` is for that path and `gaps` for `nvidia-encode`. The colours have to be set in `SOURCE`: as output options they do not reach the file (*ran*).

What is known of them (all times in ms, all *ran* on both ffmpeg versions). The package keeps these as constants and gives them to `hls.Lattice(first, last, end, num, den)`. A made film is checked with `FFprobe -v error -select_streams v:0 -show_entries packet=pts_time -of csv=p=0 NAME`: the number of times, the smallest and the largest must be these. If not, or if it cannot be made, everything that needs it is not tried ("no film"). A film that was only not done in time is made once more, in its turn like any other program and with twice the time (3.6): on a busy PC everything about HDR hangs on `hdr`, which is the slowest of them. `hdr` and `hlg` are made only where the converter can also convert them (`tonemapx` in its list).

| film | frames | first, last, end | anchor, container start | cuts | targets (s) | jump to chunk | lead | converted size, M |
|---|---|---|---|---|---|---|---|---|
| `sdr` | 240 | 0, 9968, 10010 | 0, 0 | 0, 3003, 6006, 9009 | 0, 3, 6, 9 | 2 | 2000 | 1920x1080, 10000 |
| `hdr` | 144 | 0, 5964, 6006 | 0, 0 | 0, 3003 | 0, 3 | 1 | 2000 | 1920x1080, 10000 |
| `hlg` | 72 | 0, 2961, 3003 | 0, 0 | 0 | 0 | none | | 1280x720, 5000 |
| `far` | 336 | 0, 13972, 14014 | 0, 0 | 0, 3003, 6006, 9009, 12012 | 0, 3, 6, 9, 12 | 4 | 2000 | 1280x720, 5000 |
| `gaps` | 336 | 1483, 15456, 15497 | 1483, 1483 | 1502, 5005, 8008, 11011, 14014 | 2, 5, 8, 11, 14 | 3 | 6506 | 1280x720, 5000 |

**Twelve samples for the decoding tables**, `d-<id>.mkv`, `-f matroska`, SOURCE `testsrc2=size=640x360:rate=24:duration=2,noise=alls=12:allf=t:all_seed=1,format=FMT`; each is made in under a second:

| id | FMT | ENCODE |
|---|---|---|
| `h264-8`, `h264-10` | `yuv420p`, `yuv420p10le` | `-c:v libx264 -preset veryfast -b:v 1000k` |
| `h264-i` | SOURCE `testsrc2=size=640x360:rate=48:duration=2,noise=alls=12:allf=t:all_seed=1,interlace=scan=tff,format=yuv420p` | `-c:v libx264 -preset veryfast -b:v 1000k -flags +ilme+ildct -x264-params tff=1` |
| `hevc-8`, `hevc-10`, `hevc-12` | `yuv420p`, `yuv420p10le`, `yuv420p12le` | `-c:v libx265 -preset ultrafast -b:v 1000k -x265-params log-level=error` |
| `vp9-8`, `vp9-10` | `yuv420p`, `yuv420p10le` | `-c:v libvpx-vp9 -deadline realtime -cpu-used 8 -b:v 1000k` |
| `av1-8`, `av1-10` | `yuv420p`, `yuv420p10le` | `-c:v libsvtav1 -preset 12 -b:v 1000k` |
| `mpeg2` | `yuv420p` | `-c:v mpeg2video -b:v 2000k` |
| `mpeg4` | `yuv420p` | `-c:v mpeg4 -b:v 1000k` |

VC-1 cannot be made by any ffmpeg; the report says so.

### 3.4 The runs

`HEAD` = `-hide_banner -nostdin -nostats -loglevel LEVEL`. LEVEL is `level+warning`, and `level+verbose` for opening runs, decoding runs and the `whole` runs of card paths, where the drivers say what they really did. `ENDING` is the program's own:

```
-sn -dn -map_metadata -1 -map_chapters -1 -copyts -avoid_negative_ts disabled -output_ts_offset 1.000 -max_muxing_queue_size 2048
-f mp4 -movflags +frag_keyframe+delay_moov+default_base_moof+frag_discont pipe:1
```

so every time in an output is 1000 ms later than in the film.

- **whole**: `HEAD GLOBAL INPUT -reinit_filter:v 0 -i NAME -filter_complex [0:v:0]PICTURE[v] -map [v] ENCODER -force_key_frames T[1],T[2],… ENDING`; the key frames are left out when there are none.
- **jump** to chunk N: the same with `-ss JUMP -noaccurate_seek` after `INPUT`, `JUMP` = clock(Cuts[N] − lead − container start), `trim` in the picture, and the targets from T[N] on. The first fragment holds the three frames before the cut, which the program throws away.
- **speed**: `HEAD GLOBAL INPUT -reinit_filter:v 0 -stream_loop -1 -i NAME -filter_complex … -map [v] ENCODER -force_key_frames expr:gte(t,n_forced*3) -an -t 1800 -f framecrc pipe:1`. It writes one line for each frame: `0, dts, pts, duration, size, 0x…`, counted in 1001/24000 s; lines that begin with `#` are not frames. The window opens one second after the first of them and lasts 4 s (long runs: 25 s, with the first and the last 4 s also taken by themselves). Then the package ends the run, which counts as `ok`. Speed = film time between the first and the last line in the window, divided by the time between their arrivals. Several lines often come in together. Of those that open the window only the last counts, because the others were made before it. A run that stood still in its window, because something else had the card to itself, is slow and not unmeasured: then all that came of it counts. The time to the first line is kept too, and where the key frames were: the films of the other runs are short, so only here would it be seen that a card adds one of its own after a while. `software/sdr/full-speed` is the processor's run on `sdr` once more, on Windows, with the system asked not to hold ffmpeg back (`SetProcessInformation`, `ProcessPowerThrottling`: a *guess* that this is what it takes). If it is much faster than the run before it, the program has been converting on the processor's small cores all along.
- **open**: `HEAD GLOBAL -f lavfi -i testsrc2=size=1920x1080:rate=24000/1001:duration=2,format=FMT ENCODER -force_key_frames 1 -an -f framecrc pipe:1`, FMT `yuv420p` for NVIDIA and `nv12` for Intel. Right are 48 frames, key frames being the first and the 25th (a line of any other frame has a field `F=0x0`).
- **decode/<vendor>/<sample>**: both sides read the same sample, the first on the card. The card's filter is in the row on purpose: if ffmpeg decodes on the processor instead, the run fails.

  ```
  HEAD -copyts GLOBAL INPUT -i S -i S -lavfi [0:v:0]CARD[a];[1:v:0]scale=320:180:flags=bicubic,format=yuv420p[b];[a][b]psnr=stats_file=- -an -f null -
  CARD, NVIDIA  scale_cuda=w=320:h=180:interp_algo=bicubic:format=yuv420p,hwdownload,format=yuv420p
  CARD, Intel   hwmap=derive_device=qsv,vpp_qsv=w=320:h=180:format=nv12:passthrough=0,hwdownload,format=nv12,format=yuv420p
  ```

  "Decodes on the card" = exit 0, at least 40 frames compared, 25 dB or more on average.

Four of them in full, for the literal tests:

```
-hide_banner -nostdin -nostats -loglevel level+verbose -f lavfi -i testsrc2=size=1920x1080:rate=24000/1001:duration=2,format=yuv420p
-c:v h264_nvenc -preset p4 -tune hq -profile:v high -rc vbr -cq 23 -maxrate 10000k -bf 0 -g 10000000 -forced-idr 1
-rc-lookahead 0 -no-scenecut 1 -fps_mode vfr -force_key_frames 1 -an -f framecrc pipe:1

-hide_banner -nostdin -nostats -loglevel level+verbose -init_hw_device cuda=cu:0 -filter_hw_device cu -hwaccel cuda
-hwaccel_output_format cuda -noautorotate -threads 1 -reinit_filter:v 0 -i sdr.mkv -filter_complex
"[0:v:0]setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv,fps=24000/1001:start_time=0.000,scale_cuda=w=1920:h=1080:interp_algo=bicubic:format=yuv420p,sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL,setsar=1,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv[v]"
-map "[v]" -c:v h264_nvenc -preset p4 -tune hq -profile:v high -rc vbr -cq 23 -maxrate 10000k -bf 0 -g 10000000
-forced-idr 1 -rc-lookahead 0 -no-scenecut 1 -fps_mode vfr -force_key_frames 3,6,9 -sn -dn -map_metadata -1
-map_chapters -1 -copyts -avoid_negative_ts disabled -output_ts_offset 1.000 -max_muxing_queue_size 2048 -f mp4
-movflags +frag_keyframe+delay_moov+default_base_moof+frag_discont pipe:1

-hide_banner -nostdin -nostats -loglevel level+warning -init_hw_device cuda=cu:0 -filter_hw_device cu -hwaccel cuda
-hwaccel_output_format cuda -noautorotate -threads 1 -ss 1.003 -noaccurate_seek -reinit_filter:v 0 -i hdr.mkv
-filter_complex
"[0:v:0]setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv,fps=24000/1001:start_time=0.000,trim=start=2.878,scale_cuda=w=1920:h=1080:interp_algo=bicubic,tonemap_cuda=tonemap=mobius:desat=0:peak=1000:t=bt709:m=bt709:p=bt709:r=tv:apply_dovi=0:tonemap_mode=max:tradeoff=disabled:format=yuv420p,sidedata=mode=delete,setsar=1,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv[v]"
-map "[v]" -c:v h264_nvenc -preset p4 -tune hq -profile:v high -rc vbr -cq 23 -maxrate 10000k -bf 0 -g 10000000
-forced-idr 1 -rc-lookahead 0 -no-scenecut 1 -fps_mode vfr -force_key_frames 3 -sn -dn -map_metadata -1 -map_chapters
-1 -copyts -avoid_negative_ts disabled -output_ts_offset 1.000 -max_muxing_queue_size 2048 -f mp4 -movflags +frag_keyframe+delay_moov+default_base_moof+frag_discont pipe:1

-hide_banner -nostdin -nostats -loglevel level+warning -reinit_filter:v 0 -stream_loop -1 -i sdr.mkv -filter_complex
"[0:v:0]setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv,scale=1920:1080:flags=bicubic:interl=-1,bwdif=mode=send_frame:parity=auto:deint=interlaced,fps=24000/1001:start_time=0.000,scale=1920:1080:flags=bicubic,sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL,setsar=1,format=yuv420p,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv[v]"
-map "[v]" -c:v h264_nvenc -preset p4 -tune hq -profile:v high -rc vbr -cq 23 -maxrate 10000k -bf 0 -g 10000000
-forced-idr 1 -rc-lookahead 0 -no-scenecut 1 -fps_mode vfr -force_key_frames expr:gte(t,n_forced*3) -an -t 1800 -f framecrc pipe:1
```

**Reading an output that is a film:** go through the top-level boxes as they arrive (4 bytes size, 4 bytes type; a size of 1 means that 8 bytes of size follow, 0 means "to the end"). The *header* is everything before the first `moof`, a *fragment* is a `moof` with its `mdat`. The *first chunk* time is when the first fragment was complete, in a jump the second. The bytes are kept in `WorkDir` under the run's id with `-` for `/`, and `.mp4`.

**Packets:** `FFprobe -v error -select_streams v:0 -show_entries packet=pts_time,dts_time,size,flags -of csv=p=0 X.mp4`. Flags that begin with `K` mark a key frame. Film time = round(1000·pts) − 1000.

**What the film says of itself:** `FFprobe -v error -select_streams v:0 -read_intervals %+#1 -show_entries stream=profile,level,has_b_frames,LOOK:frame=LOOK -of json X.mp4`, LOOK being `pix_fmt,width,height,sample_aspect_ratio,color_range,color_space,color_transfer,color_primaries`. So it is asked twice, once for what the file says and once for what the first frame says: players differ in which of the two they go by.

**Comparisons** print a line for each frame with `psnr_avg:`, `psnr_y:`, `psnr_u:`, `psnr_v:` (`inf` counts as 100). All are `HEAD -copyts -i X -i Y -lavfi … -an -f null -`. Both sides are first told that they are ordinary BT.709 (`inBT709`), whatever they say of themselves. Left alone, ffmpeg changes the colours of one of them when they say different things, and the very same picture without its marks came out 27 dB away from itself (*ran*). What they say is judged by itself (3.7).

- *picture*, X against the processor's `whole`: `[0:v:0]inBT709[a];[1:v:0]inBT709[b];[a][b]psnr=stats_file=-`. For a jump the frames before the cut are left out.
- *join*, X being the path's header, its fragments 0 to N−1 from `whole` and those from the second on from `jump`, against the processor's `whole`: `[0:v:0]trim=start=S:end=E,inBT709[a];[1:v:0]trim=start=S:end=E,inBT709[b];[a][b]psnr=stats_file=-` with S = clock(Cuts[N]) and E = clock(Cuts[N]+2000). On the outputs' clock that is the second before the cut and the second after it: 47 frames.
- *source*, X against the film itself: `[0:v:0]inBT709[a];[1:v:0]PICTURE,settb=1/24000,setpts=PTS+24000[b];[a][b]psnr=stats_file=-` with the processor's `PICTURE` for a whole run.

**A small picture** is made where the pictures of a run are not "the same" (3.7): of the frame in which the two were furthest apart, the card's on the left and the processor's on the right, each 480x270. `-hide_banner -nostdin -loglevel error -copyts -i X -i Y -lavfi [0:v:0]ONE[a];[1:v:0]ONE[b];[a][b]hstack,scale=out_color_matrix=bt601:out_range=full,format=yuvj420p -frames:v 1 -an -c:v mjpeg -q:v 8 -f image2pipe pipe:1` with ONE = `trim=start=clock(t−20):end=clock(t+20),inBT709,scale=480:270:flags=area`. There is one for each path and film, of the run in which it was worse. It takes some 10 KB (*ran*); one of more than 64 KB, which is nothing but noise, is not kept.

On Windows ffprobe's lines and those of the comparisons end in `\r\n` (*source*), and older versions leave a comma at the end: drop both.

### 3.5 The order

The runs that decide come first, so that a test cut short is still worth reading. `Stage` is the word given to `Progress`; `Steps` counts only the steps that have something to do.

| step | Stage | what runs |
|---|---|---|
| 1 | `looking` | the converter's answers: `-hide_banner -version` of both programs, `-hide_banner -loglevel error` with `-hwaccels`, `-init_hw_device list`, `-encoders`, `-filters`. The look at the PC (3.9), which starts no process. `nvidia-encode/open`, at once `nvidia-encode/open-again`, `intel-encode/open`. Two seconds later the first `nvidia-smi`, which would have woken the card had it come earlier |
| 2 | `processor-ordinary` | film `sdr`; `software/sdr/whole`, `/jump`, join |
| 3 | `nvidia-ordinary` | `nvidia-encode/sdr/whole`, `/jump`, then `nvidia-full/sdr/whole`, `/jump`, each with its packets, pictures and join |
| 4 | `processor-hdr` | film `hdr`; `software/hdr/whole`, `/jump`, join |
| 5 | `nvidia-hdr` | `nvidia-full/hdr/whole`, `/jump`, with packets, pictures, join |
| 6 | `speeds` | `/speed` of `nvidia-full`, `software` and `nvidia-encode`, each on `sdr` and `hdr`; on Windows `software/sdr/full-speed` |
| 7 | `nvidia-closer` | `nvidia-encode/sdr/again` (is the header the same in a second run?), `nvidia-encode/sdr/count` (`-g 146`: a key frame at 6089 ms means that the count does not start again), `nvidia-full/hdr/pair-1` and `-2` (two speed runs at once); film `far` and `whole` and `/jump` of it on `software` and `nvidia-full`; film `gaps` and the same on `software` and `nvidia-encode`, with packets, pictures, joins |
| 8 | `intel` | `intel-encode/sdr`, `intel-full/sdr`, `intel-full/hdr`: `whole`, `/jump`, with packets, pictures, joins; `/speed` of both paths on `sdr` and `hdr` |
| 9 | `others` | `nvidia-full/hdr/download` (brought down to memory) and its speed; `nvidia-encode/sdr/fast` (`p1`) and its speed; the decoding tables; how many bits: without any ceiling `software/sdr/crf22`, `nvidia-encode/sdr/cq20`, `/cq23`, `/cq26` and `intel-encode/sdr/quality` (`-global_quality 23` alone); with it `nvidia-encode/sdr/target` (`-b:v M6k -maxrate Mk -bufsize 2Mk` in place of `-cq 23 -maxrate Mk`) and `intel-encode/sdr/quality-ceiling` (`-global_quality 23` after `-bufsize`); each compared with its *source*, as are the `whole` runs of `software`, `nvidia-encode` and `intel-encode` on `sdr` and of `software` and `nvidia-full` on `hdr`; film `hlg`, `software/hlg/whole`, `nvidia-full/hlg/whole`, picture |
| 10 | `warm` | `/long` of every path on `hdr` that has passed so far, `nvidia-full` first, `nvidia-smi` in the middle of `nvidia-full`'s and once at the end; the power source again |

- **What is most likely to be used is measured first,** while the PC is still cool, and is measured at all if somebody starts a film meanwhile.
- **Why the runs about quality have no ceiling:** the noise in the film is so costly that with one everything comes out at the ceiling, however good it was asked to be. The processor with it: 10,782 kbit/s and 42.1 dB at `-crf 19`, 10,796 and 42.1 at 22. Without: 18,146 and 45.0 at 19, 13,126 and 43.2 at 22, 6,086 at 28 (*ran*). So only without it can a number of NVIDIA's be found that stands for the same quality as the processor's 22.
- A path is tried when its encoder and filters are in the converter's lists (`-encoders`, `-filters`: `h264_nvenc`; `scale_cuda`, `tonemap_cuda`; `h264_qsv`; `hwmap`, `vpp_qsv`; for HDR on the processor `tonemapx`) and its vendor's opening run ended well. Intel is tried on Windows only. The list of adapters never decides it.
- If one of those lists cannot be read, everything is taken to be there, and the report says that the list is not known. What is missing then shows in the runs.
- `intel-full` is opened by `intel-encode/open`; its own Direct3D words are tried by its first run.
- **An opening that is refused gets a second chance,** because its words are partly guesses, and every test the owner has to repeat costs a new version. NVIDIA, when `open` ended as `settings-refused` or `unknown`: `nvidia-encode/open-500`, the same with `-g 500`, which is longer than every test film. If that ends well, every NVIDIA run of this test uses 500 where 10000000 stands. If not: `nvidia-encode/open-plain`, with `-c:v h264_nvenc` and no other word for the encoder. Intel, when `open` ended as `settings-refused`, `did-not-open` or `unknown`: `intel-encode/open-plain`, without GLOBAL and with `-c:v h264_qsv` alone. After `our-words` both get the plain opening at once. A plain opening is only for the report, which then shows whether the card or our words are to blame. No path is tried after it.
- If no vendor starts, only steps 1, 2, 4 and 6 are left, with the processor alone.
- **After trouble the card is asked whether it still answers.** Trouble is a run that ended as `bad-state`, as `unknown` or by a limit. (Not `unknown` in the decoding tables: a card that cannot decode a format is expected to say so, and not all its ways of saying it are known.) Then the vendor is opened once more: `…/open-check`, later `…/open-check-2` and so on. "Busy" is an answer too, and may be over in a moment, as when a game starts: then it is asked again after five seconds. If that does not end well either, the vendor is given up: the rest is "busy", or "the card stopped answering". If it does, the card is well, and the way it was used is in doubt: after the third trouble in one path no more of *that path* is tried ("this path kept failing"), and the vendor's other path goes on. The decoding runs of a vendor are counted by themselves.
- **`/long` is made for a path** with nothing against it (3.7) on `hdr` but perhaps what only needs a look (`picture-needs-a-look`, `rate`, `level`, `first-chunk`); for the processor when its own runs passed and a card started. For any other: "this path has not passed".
- `nvidia-smi` in the middle of a long run looks during `nvidia-full`'s, or during `nvidia-encode`'s when that is all there is. The look at the end is made also when the time is up. If it fails or hangs, it is entered among the runs as `nvidia-smi`, with what it said: why NVIDIA's own program cannot reach the card may explain everything else. If it cannot be ended, NVIDIA's card is not touched again. If the PC has an NVIDIA card and no such program, `notKnown` says so.
- A sample is made when it is first needed.
- **When the converter cannot be started any more** (a virus scanner has locked it away, or the work folder is gone), it is asked for its version once a second for ten seconds. If it starts again, what failed is done once more. If not, the test is over, `state` "could not start", and nothing of that is held against a card.
- `notTried` holds the id and one of these: `not in this converter`, `only on Windows`, `the card did not start`, `no film`, `out of time`, `cancelled`, `stuck`, `busy`, `the card stopped answering`, `this path kept failing`, `this path has not passed`, `could not write`, `could not start`.
- 232 processes when everything goes well, 84 of them runs and 43 comparisons (*ran*, pretended). *Guess* for the owner's PC: under seven minutes in all, and what decides about NVIDIA (steps 1 to 6) in the first two.

### 3.6 Limits, and how a run ends

| run | first output within | whole |
|---|---|---|
| anything at all: to be started by the system | | 90 s, and until then none of the other limits runs |
| the converter's version, the first thing it is asked | | 60 s |
| asking the converter anything else | | 10 s |
| open | 20 s | 30 s |
| whole, jump: `sdr`, `hlg`, `far`, `gaps` | 20 s | 45 s, on the processor 90 s |
| whole, jump: `hdr` | 20 s | 60 s, on the processor 120 s |
| speed, long | 20 s | 25 s, 46 s |
| ffprobe; comparison; small picture; decoding | | 15 s; 45 s; 20 s; 20 s |
| making `sdr`, `hdr`, `hlg`, `far`, `gaps`, a sample | | 45, 90, 30, 30, 30, 15 s |
| `nvidia-smi` | | 5 s |

"First output" is the first of the standard output. What a driver says meanwhile does not count.

The processor gets twice as long because no card hangs there, and everything a card makes is held against what it makes.

Every process goes through one function, which always comes back. `ended` is one of: `ok`, `failed` (any other exit code), `no output`, `time limit`, `too much` (over 128 MB of output; the largest here is 16, *ran*), `cancelled`, `stuck`, `not started` (the system would not, or not in time), and `went down`, which only `Recover` writes.

- `exec.Command`, not `CommandContext`: with that, `Wait` has no end when the process has none, and a driver can hold on to a process that was killed. Two pipes made with `os.Pipe`, each read by a goroutine of its own; `Wait` in another; one `select` over the first output, the two timers, the context and the exit.
- Starting a program is given up after 90 seconds as well, and at once when the test is stopped: a virus scanner can hold on to one that it has not seen before. If it does start after that, it is ended at once. This is no fault of a card's, so the run is `not started` and the test ends as "could not start", not as `stuck`.
- After the exit, the readers get 2 seconds for what is left. After a kill, the process gets 5 seconds. If it is still there, it is let go: nothing waits for it again, the run is `stuck`, its vendor is not touched again in this test, and the test goes on with the processor and the other vendor. (*ran* on Linux, with a process for every ending, the one that cannot be killed included.)
- Kept of the error output: the first and the last 128 KB. Standard input is empty.
- A ticker looks at the clock on the wall every second. If it has jumped by more than 10 seconds, the PC slept or stood still. That is asked around everything the test starts, the making of films, the lists and the comparisons too, and `slept` then stands at the top of the report. A run is marked `slept` and repeated once, under the same id, and the later one counts; anything else is done once more if it did not end well. One that is stuck is not repeated. The time that was slept does not count as time the test took. (On Windows Go's own timers go on while the PC sleeps: they count by a clock of Windows' that does, *source*. So after waking every limit is over at once, and without this a card or the test itself would be blamed for it.)
- On Windows every process is hidden as in `internal/hls/hide_windows.go`. Making films, listing and comparing run below normal priority (`BELOW_NORMAL_PRIORITY_CLASS`), so that the PC stays usable; what is measured runs at normal. What runs below normal and is not done in time gets **a second turn** at normal priority and with twice the time: on a PC that is busy with something else it may never have had one. Where that did not help twice, something hangs, and nothing gets a second turn any more in this test.
- After `Budget` no run is started any more. The checks of the last one are still made. A cancelled test kills what runs and comes back within seconds. The server does not wait for that: the film that cancelled it starts at once.

### 3.7 The checks

| check | right when |
|---|---|
| `keys` | every cut has a key frame within 2 ms, and there is no other key frame. In a jump the first packet is a key frame between 2 and 1000 ms before the cut, and the rest are judged from that cut on. In the speed runs, the long ones too, they are at the first frame of every third second and nowhere else (unless the processor's own are not either: then it is the counting that is wrong) |
| `order` | decode time equals show time in every packet |
| `times` | the show times are, text for text, those of the processor's run of the same kind. Otherwise the report says where they first part |
| `header` | the same bytes in `whole`, `jump` and `again` of one path and film |
| `marks` | the film says the same of itself as the processor's, in the file and in the first frame: profile, how a dot is stored, size, the shape of a dot, range and the three words for the colours. A phone goes by that: it may refuse the film, or show the right picture in the wrong colours. What the processor's says and the card's does not say, or what nobody could read, is no fault but *needs a look*, because players differ in what they make of it. A dot whose shape is not said is square |
| `level` | how much it asks of a device is no more than the processor's (4.0 for 1080p). The program asks a browser whether it plays *that* before it converts, and with NVIDIA the level is left to the driver (1.4). More is a matter for a person to look at |
| `picture` | judged by its worst part: the brightness and the two halves of the colour each have an average, and the lowest of the three counts (2.4). *Same*: 33 dB or more there, and 25 or more in the worst frame (that is of the mix). *Wrong*: under 20, or under 15 in the worst frame, or not as many frames as there should be. *Needs a look*: anything between, and a comparison that never came to its end |
| `join` | exit 0, 47 frames, the worst at 25 dB or more. Not made when `keys` failed in either of the two runs. One that never came to its end needs a look |
| `rate` | on average at most 1.25 times the ceiling, and 1.4 times after a jump. The processor's own `sdr` comes to 1.08 whole and to 1.19 after the jump (*ran*): a jump is short, and an encoder may begin with a full buffer. (The processor is not judged by it.) The highest second is noted, not judged |
| `first-chunk` | the first piece a viewer could be sent came within 5 seconds, or within three times what the processor took for it |
| `speed` | at least twice the speed a play needs, which is 1.5 times playing speed for `sdr` and 1.2 for `hdr`: so 3 and 2.4. The lowest speed measured counts, the warm one included |
| `not-faster` | no slower than the processor alone with that film |

All these numbers are *provisional*, and something small can stay below them: on the small films a picture that was 2 in 100 brighter, or had a green cast of 4 in 255, needed a look with `sdr` and passed with `hdr` (*ran*). What only *needs a look* or goes against a limit that is a guess (`picture-needs-a-look`, `rate`, `level`, `first-chunk`) never makes a card's film a wrong one. `join` and `picture` may not ask for a run without lines marked `[error]`: a jump in `gaps` prints some with the processor too.

### 3.8 Failure words

Looked for in everything the run said, before cleaning; the first match in this order is the run's `class`, and a failed run without a match is `unknown`. (A run that ran into a limit has a class only when a word explains it.) The words explain a failure, they never decide that there was one: that is for the exit code, the output and the checks. The one exception is `our-words`, which is a fault of the test even in a run that ended well.

| class | any of |
|---|---|
| `our-words` | `Unrecognized option`, `Option not found`, `Error setting option`, `Error applying encoder options`, `Error applying option`, `has not been used for any stream`, `Unable to parse` |
| `driver-too-old` | `does not support the required nvenc API version`, `minimum required Nvidia driver` |
| `busy` | `: out of memory (`, `: encoder busy (`, `: lock busy (`, `OpenEncodeSessionEx failed: incompatible client key`, `CUDA_ERROR_OUT_OF_MEMORY` |
| `bad-state` | `CUDA_ERROR_UNKNOWN`, `CUDA_ERROR_LAUNCH_`, `CUDA_ERROR_ILLEGAL_ADDRESS`, `CUDA_ERROR_SYSTEM_NOT_READY`, `CUDA_ERROR_CONTEXT_IS_DESTROYED`, `: device does not exist (`, `: invalid encoder device (`, `: generic error (`, `device lost (-13)`, `device failed (-17)`, `GPU Hang (-21)`, `Failed to execute: 0x`, `Failed to begin frame: 0x`, `Failed to end frame: 0x` |
| `this-kind-of-film` | `doesn't support hardware accelerated AV1 decoding`, `Hardware is lacking required capabilities`, `not within range from`, `exceeds maximum of`, `Unsupported bit depth`, `Unsupported chroma format`, `No decoder device for codec found`, `Failed setup for format`, `Impossible to convert between the formats`, `No decoder surfaces left`, `Static surface pool size exceeded`, `Mapping requires a hardware context` |
| `settings-refused` | `doesn't support required NVENC features`, `10 bit encode not supported`, `InitializeEncoder failed`, `OpenEncodeSessionEx failed`, `SetIOCudaStreams failed`, `Cannot get the preset configuration`, `Failed to create nvenc instance`, `Failed to query nvenc max version`, `: invalid param (`, `: unsupported param (`, `: invalid version (`, `: unimplemented (`, ` is unsupported`, `Error querying encoder params`, `Error querying (IOSurf) the encoding parameters`, `Error initializing the encoder`, `Error initializing an encoder` |
| `no-driver` | `Cannot load nvcuda.dll`, `Cannot load nvEncodeAPI64.dll`, `Cannot load nvcuvid.dll`, `Cannot load libcuda.so.1`, `Cannot load libnvidia-encode.so.1`, `Cannot load libnvcuvid.so.1`, `Could not dynamically load CUDA`, `Failed loading nvcuvid`, `CUDA_ERROR_SYSTEM_DRIVER_MISMATCH` |
| `no-card` | `CUDA_ERROR_NO_DEVICE`, `No CUDA capable devices found`, `No capable devices found`, `Failed to find d3d11va adapter by vendor id` |
| `did-not-open` | `Error creating a MFX session`, `Error initializing a MFX session`, `Error initializing an MFX session`, `Failed to create Direct3D device`, `Failed to load D3D11 library`, `CreateDXGIFactory returned error`, `Device creation failed` |
| `disk-full` | `No space left on device`. Only the runs that make the test films write to the disk themselves, so this ends the test as "could not write" and says nothing about a card |

NVIDIA's encoder says first what was to be done and then why it was not: `EncodePicture failed!: out of memory (10): …`. Any of its steps can fail for any of the reasons, so where the reason says enough, it alone is looked for. `unsupported device (2)` stays with `settings-refused` on purpose: "no graphics card was found" would be untrue of a card that is there and cannot encode.

The Linux words among them were seen here, the Windows ones read in the source. The driver version that is needed is read from ffmpeg's own line, `The minimum required Nvidia driver for nvenc is … or newer`, and the one found from the adapter (3.9).

### 3.9 Looking at the PC

Windows only; elsewhere the system's name, the number of processors and nothing more. A read that fails puts its name into `notKnown`, and the test goes on; so does one that falls over or does not come back within ten seconds. Calls that `golang.org/x/sys/windows` lacks go through `NewLazySystemDLL`, with `Find()` before `Call()`, which panics when the call does not exist. **None of this has run on a Windows machine yet.** The first will be GitHub's: a test there (`TestWhatWindowsSays`) logs all that comes back and reads every device the machine has in the way a graphics card is read, because it probably has no such card.

| what | from |
|---|---|
| Windows build | `RtlGetVersion` |
| processor, cores, memory | `HKLM\HARDWARE\DESCRIPTION\System\CentralProcessor\0`, `ProcessorNameString`; `runtime.NumCPU`; `GlobalMemoryStatusEx` |
| mains or battery, battery saver, at the start and at the end | `GetSystemPowerStatus`: `ACLineStatus` 1, 0, otherwise not known; `SystemStatusFlag` 1 |
| power mode | `HKLM\SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes`, `ActiveOverlayAcPowerScheme` or `…Dc…`: `961cc777-2547-4f9d-8174-7d86181b8a7a` best efficiency, all zeros balanced, `3af9b8d9-7c97-431d-ad78-34a8bfea439f` better performance, `ded574b5-45a0-4f42-8737-46345c09c238` best performance, anything else "other" (from memory: a *guess*) |
| started as a service, used over remote desktop | `ProcessIdToSessionId` is 0; `GetSystemMetrics(0x1000)` is not 0 |
| the adapters Windows has **now** | `SetupDiGetClassDevsEx(nil, "PCI", 0, DIGCF_PRESENT\|DIGCF_ALLCLASSES, 0, "")`, of these the devices whose hardware or compatible ids contain `CC_03` (display controllers). Not the class of display adapters, because a card without a driver has no class yet, and not the registry's list, which keeps cards that are gone |
| of each: vendor | from its hardware id: `VEN_10DE` NVIDIA, `VEN_8086` Intel, `VEN_1002` AMD, otherwise "other" |
| of each: name, driver version, date | `OpenDevRegKey(…, DIREG_DRV, …)`: `DriverDesc`, `DriverVersion`, `DriverDate`; the name only for the three vendors. NVIDIA's public number is the last five digits: 32.0.15.6094 is 560.94 |
| of each: whether it works | `CM_Get_DevNode_Status`. A problem number, or the service `BasicDisplay`, means "a card without a working driver" |
| `nvidia-smi` | only by its full path in the system folder (`GetSystemDirectory`): `--query-gpu=name,driver_version,memory.total,memory.used,utilization.gpu,pstate,temperature.gpu --format=csv,noheader,nounits`, one line of seven fields |

The names that can stand in `notKnown`: `pc` (nothing came back), `processor`, `memory`, `service`, `remote-desktop`, `power`, `power-mode`, `adapters`, `account-name`, `last-report`, `hwaccels`, `devices`, `encoders`, `filters`, `nvidia-smi`, `software/sdr/full-speed` (Windows would not do what that run asks for, so it shows nothing); and always `vc1` and `card-asleep-before-first-start`. Nothing that could find the last one out leaves the card asleep. What the report has instead is how long the first and the second opening took and how long ago the last test was.

### 3.10 Cleaning

**What is kept of what a run said:** every line that is not marked `[info]`, `[verbose]`, `[debug]` or `[trace]` (so also a line without any mark, which did not come from ffmpeg itself), and of the marked ones those with one of these telling words: `has Compute SM`, `supports NVENC`, `CUDA capable devices found`, `Loaded Nvenc version`, `Nvenc initialized`, `mode enabled`, `Lookahead enabled`, `NVDEC capabilities`, `format supported`, `Using device `, `MFX session`, `implementation version`, `profile:`, `GopPicSize`, `IdrInterval`, `TargetUsage`, `RateControlMethod`, `TargetKbps`, `VDENC`, `Using input frames context`, `partial HW acceleration`, `frames in, `, `frames decoded`, `Stream mapping`. Equal lines become one with "(3 times)" behind it. A failed run keeps its first and last 20 lines with "(12 lines left out)" between them, a good one its first 12.

**How a line is cleaned.** Only such free text is searched: lines from processes, names read from the PC, and the package's own Go errors, which may hold paths. Everything else in the report is a number or a fixed word. It takes out what it recognises; that this is all there is, nobody can promise, and the sentence beside the download says so. In this order (*ran*, as Go code, on every example below):

1. Valid UTF-8 stays as it is; in anything else every byte from 0x80 on becomes `?`. Control characters go, a tab becomes a space.
2. A web address (`https://…`, any other `word://…` but `file://…`, `www.…`) and a mail address become `[address]`.
3. ` @ ` with 8 to 16 hexadecimal digits after it, with or without `0x`, is removed: ffmpeg writes memory addresses this way, on Windows without `0x`.
4. `0x` with 9 to 16 digits becomes `[address]`. Hexadecimal digits and dashes, 24 or more in a row, become `[number]`. 12 to 16 hexadecimal digits with a letter among them become `[address]`. Error codes of eight digits (`887a0005`) stay.
5. A path becomes `[path]`. It begins with a drive (`X:\`, `X:/`, also right after `file:`), with two strokes and a name (`\\name`, `//name`, `\\?\`), with one stroke, a folder and another stroke (`\Device\…`, `/x/…`, not right after a letter or a digit), with `Users\` or with `~name/`. It ends with the first name of a file that says something, and only that name is kept: one that ends in `dll`, `exe` or `sys`, or one of the test's own films and reports by its fixed name. The name of any other film goes with the rest. Without such a name it ends at a quote, `<`, `>`, `|`, `*`, `?`, at `: ` or with the line, spaces included: rather too much than too little.
6. Network addresses of the newer kind (IPv6: what `net/netip` reads as one), numbers of network cards (six to eight pairs of hexadecimal digits with `:` or `-` between), and four numbers from 0 to 255 with dots between become `[address]`. Versions such as `9.18.13.697` and `32.0.15.6094` do not fit that and stay, and so do times.
7. **Private words:** each word of the account's name, of the name shown for it, of the name of its folder, of the PC's name, and of `Options.Private`. Only words with two letters or more in them, found anywhere in the text where no letter or digit stands right before or after them, without regard to capitals; also with a `?` for each letter outside ASCII, or for each byte of one; and without their accents (`Lukasz` for Łukasz, `Tangeras` for Tangerås), which is how Windows hands a name to a program that asks for nothing better. Numbers are not looked for: a PC may be called `OMEN-15` or `RTX-3060`, a number names nobody, and the driver's words and the card's own name would go. Not looked for are the report's own words: every word of any argument, the failure and telling words, and a list of words that name nobody (`everyday` in `clean.go`): user, users, home, temp, test, admin, guest, default, public, owner, windows, win, max, min, media, film; the makers' names and the words of their cards' names (geforce, rtx, laptop, desktop, graphics, …); and the small words of English (the, and, of, …), because a sign-in may be called "The Kids". `laptop` and `desktop` matter most: Windows itself calls a PC `LAPTOP-` or `DESKTOP-` and some letters, and "Laptop GPU" is part of the name of the very card this test is for. A line with a private word is **removed and counted** (`removed`). How many private words could not be looked for is counted too. Nothing else is emptied, ever.
8. Cut at 300 characters.

| line | becomes |
|---|---|
| `Could not create directory C:\Users\MARIEN~1` | `Could not create directory [path]` |
| `Cannot load C:\Program Files\Some Maker\nvapi64.dll while starting` | `Cannot load [path]nvapi64.dll while starting` |
| `Error opening input file file:C:/Users/Someone Else/Holiday in Rome.mkv.` | `Error opening input file file:[path]` |
| `connect to fe80::1c2b:3a4d:5e6f:7a8b%12 failed` | `connect to [address] failed` |
| `[h264_nvenc @ 000001f2a3b4c5d6] Loaded Nvenc version 13.0` | `[h264_nvenc] Loaded Nvenc version 13.0` |
| `hello Sam, resampling failed`, account Sam | removed, counted |
| `resampling failed, max 8, user data ok, test 3`, accounts Sam, Max, User, Test | stays as it is |
| `NVIDIA GeForce RTX 3060 Laptop GPU`, a PC called `LAPTOP-4F7K2Q` or `RTX-3060` | stays as it is |

Names read from the PC are printable ASCII, at most 80 characters, and cleaned too. A version or a date is digits, dots, dashes and slashes, or it is dropped.

### 3.11 The report file

`hardware-report.json` in `Dir` is the newest; `hardware-report-1.json` to `-3.json` are the three before it, moved along when a test starts. The newest is written again as soon as a run has ended and once more when its checks are made, and also **before every run that opens hardware**, then with `inFlight` naming that run. So whatever crashes, the disk holds a report that says what was being tried.

- **While a test runs, an empty file `hardware-report.running` lies beside its report,** and it is taken away when the test ends. It tells a test that went down from one that ended and could not write that any more: taking a file away needs no room, and writing a report does. Without it a disk that was full was taken for a PC that a card had brought down (*ran*: 28 times out of 28, on small disks made in memory).
- Written as `hardware-report.new`, `Sync`, then put in place of the old one: `MoveFileEx` with replace and write-through on Windows, `os.Rename` elsewhere; tried again for up to 2 seconds when something holds the file open.
- If the marker cannot be written, the run is not started and the test ends, `state` "could not write". The same when there is no room for a film or for what was converted. If a report after a run cannot be written, the disk has the one before, without that run. The next one holds everything again, if there is one that can be written; the last report of a test has none after it, and then the disk says "could not write" as well, by the file above.
- At most 512 KB: if it is larger, the `said` of runs that ended well goes first, then the middle of what the others said, then the small pictures, the last of them first.
- **The newest report of a test that went to its end is never pushed out by tests that were cut short.** Four films started at the wrong moment would otherwise leave nothing that says what the card can do. ("To its end" is `finished` or `out of time`.) It takes the last of the four places then, and `LastWhole` returns it.

`Recover` runs at every start of the program. If the newest report still says `running` and the empty file is there, the program or the PC went down in the middle: `state` becomes `went down`. (Without that file it becomes "could not write", and nobody is blamed.) With an `inFlight` run, that run becomes the last entry of `runs` (`ended`: `went down`), and its vendor counts as not trustworthy until the owner presses the button again. Without one, nobody is blamed.

```json
{ "version": 1, "app": "", "state": "running|finished|cancelled|out of time|could not write|could not start|went down",
  "cause": "film|owner|closing", "started": "2026-12-23T18:02:00Z", "tookMs": 0, "sinceLastTestSec": 0,
  "inFlight": { "id": "nvidia-full/hdr/whole", "vendor": "nvidia", "args": [], "started": "" }, "slept": false,
  "pc": { "system": "windows", "build": 0, "processor": "", "cores": 0, "memoryMB": 0, "service": false, "remoteDesktop": false,
    "powerAtStart": { "source": "mains|battery|unknown", "percent": 0, "saver": false, "mode": "" }, "powerAtEnd": {},
    "adapters": [ { "vendor": "", "name": "", "driver": "", "publicDriver": "", "driverDate": "", "problem": 0, "works": true } ] },
  "nvidiaSmi": [ { "when": "after opening|during the long run|at the end", "name": "", "driver": "", "memoryMB": 0, "usedMB": 0,
    "busyPercent": 0, "state": "P0", "celsius": 0 } ],
  "converter": { "ffmpeg": "", "ffprobe": "", "hwaccels": [], "devices": [], "encoders": [], "filters": [] },
  "films": [ { "id": "sdr", "made": true, "asExpected": true, "tookMs": 0, "bytes": 0, "ended": "", "class": "", "said": [], "removed": 0 } ],
  "runs": [ { "id": "nvidia-full/hdr/jump", "args": [], "started": "", "startMs": 0, "tookMs": 0, "ended": "ok", "exit": 0, "slept": false, "class": "",
    "said": [], "removed": 0, "firstOutputMs": 0, "firstChunkMs": 0, "bytes": 0, "frames": 0, "unread": "",
    "keysMs": [], "missingMs": [], "extraMs": [], "leadOk": true, "orderOk": true, "timesSame": true, "firstDifferenceMs": 0,
    "headerBytes": 0, "header": "the first 16 digits of its SHA-256",
    "marks": { "profile": "High", "level": 40, "reordered": 0, "file": { "format": "yuv420p", "width": 1920, "height": 1080, "shape": "1:1",
      "range": "tv", "space": "bt709", "transfer": "bt709", "primaries": "bt709" }, "frame": {} }, "averageKbit": 0, "highestKbit": 0,
    "speed": 0, "speedFirst4s": 0, "speedLast4s": 0, "firstFrameMs": 0 } ],
  "comparisons": [ { "id": "nvidia-full/hdr/jump:picture", "with": "software/hdr/whole", "frames": 0, "wanted": 0,
    "average": 0, "lowest": 0, "lowestFrame": 0, "y": 0, "u": 0, "v": 0, "ended": "ok", "class": "", "said": [], "removed": 0 } ],
  "decoding": { "nvidia": [ { "sample": "h264-10", "onCard": false, "frames": 0, "average": 0, "class": "" } ], "intel": [] },
  "notTried": [ { "id": "", "why": "" } ], "notKnown": [ "card-asleep-before-first-start" ], "privateWordsNotSearchable": 0,
  "stills": [ { "of": "nvidia-full/hdr", "run": "nvidia-full/hdr/jump", "atMs": 0, "like": 0, "jpeg": "" } ] }
```

What is not plain from the names:

- `ended` of a film stands there only when making it or looking at it did not end well.
- `exit` is left out when the package ended the run. On Windows ffmpeg's own numbers are seen as they are (-22), elsewhere only their last eight bits (234).
- `unread` says how ffprobe ended when it could not list what a run made. `leadOk`: a jump began with a key frame a little before its chunk. `lowestFrame`: which of the compared frames was the worst, counted from 0.
- Comparisons are called `<run>:picture`, `<run>:join`, `<run>:source`. One that was cancelled is not entered.
- `decoding` holds the samples a card was really asked about. One that is missing there is unknown, and not one that the card cannot decode.
- `percent` is left out when there is no battery.
- `startMs` is how long the system took over starting a run, which is part of `tookMs`: a virus scanner shows there.
- `marks` is what a converted film says of itself, in the file and in its first frame; `level` 40 is 4.0; `reordered` is how many frames a device may have to wait for, which ffprobe guesses when the film does not say, so it is only noted.
- `like` is how close the two halves of a small picture are, in dB. `jpeg` is the picture itself, in the letters JSON uses for such things.
- A whole report is about 120 KB (*ran*, pretended), and some 15 KB more for each small picture.

Encoders and filters are kept only when their name contains `264`, `265`, `nvenc`, `qsv`, `amf`, `cuda`, `d3d11`, `scale`, `tonemap`, `hwmap`, `hwdownload`, `vpp`, `bwdif`, `subtitles`, `overlay`. Fields that do not apply are left out. The names at the top level are held to a list by a test: whoever adds one has to look at the sentence beside the download (section 4), which says what the file holds.

### 3.12 `Judge`

Pure; it reads a report and gives the page its fixed words. It switches nothing on.

```go
type Verdict struct {
	State, Cause string            // as in the report: how the test ended
	DownWith     string            // "nvidia" or "intel" when the PC or the program went down with that card
	Vendors      map[string]Vendor // "nvidia" and "intel", always both
	Processor    Speeds
	AMD          bool     // Windows lists an adapter from AMD
	Notes        []string // fixed words, below
	Started      time.Time
}

type Vendor struct {
	Word                      string // fixed, below
	Listed                    bool   // Windows lists an adapter of this vendor
	Speeds                    Speeds
	DriverFound, DriverNeeded string                         // only with "driver-too-old", and only when known
	Against                   map[string]map[string][]string // path, film: the words that stand against it; empty means passed
}

type Speeds struct{ Ordinary, HDR *float64 } // times playing speed, rounded as below; nil when not measured
```

- **For each path and film** (`sdr`, `hdr`): passed, or why not, from: `reference` (the processor's own runs did not pass their checks), `ran`, `keys`, `order`, `times`, `header`, `marks`, `join`, `picture-wrong`, `picture-needs-a-look`, `rate`, `level`, `first-chunk`, `speed`, `not-faster`, `not-tried`. `nvidia-encode` and `intel-encode` have no picture runs of their own on `hdr`: there they pass with their `sdr` checks and their `hdr` speed. The last run of a name counts, but not one that nobody got to look at any more, because the program or the PC went down right after it: that is as good as not made. When `reference` stands against a path, nothing is said about its times, pictures and join, because there is nothing to hold them against. `ran` also means that ffprobe could not read what came out, and `picture-needs-a-look` also that a comparison never came to its end, or that something is not said of the picture (3.7). `not-tried` also stands for a run that the system did not start and for a film that could not be kept or not be listed in time: that is not the card's doing. `speed` and `keys` count `/long` too.
- **For each vendor one word**, the first of these that is true:
  1. `test-at-fault`: a run that decides (an opening, or `whole`, `jump`, `again`, `speed`, `long` on `sdr` or `hdr`) of one of its own paths or of the processor's was `our-words`; or the film `sdr` could not be made; or the processor's own `sdr` ran and did not pass its checks. (Only its own paths: Intel's words for Windows have never been tried, and a slip in them says nothing about NVIDIA. And not when the disk was full or nothing could be started: that is said of the whole test, below.)
  2. `stuck`; `went-down`.
  3. `not-tried`: its encoder is not in the converter's list, or this is Intel and not Windows. `nothing-yet`: the test ended before its opening.
  4. `did-not-answer`: the opening ended as `bad-state` or at a limit, or the vendor was given up later (3.5). `busy` if it was given up because it had no room.
  5. The opening (`open-500` if there was one) did not end well for another reason, by its class: `driver-too-old` (with the versions found and needed); `busy`; `no-driver` → `card-without-driver` if Windows lists an adapter of that vendor, otherwise `no-card`; `no-card`; `did-not-open` → `card-without-driver` if its adapter has no working driver, `no-card` if there is none, otherwise `failed`; anything else → `failed`. If Windows did not say which adapters there are, `none-found` stands in the place of `no-card`: nobody knows then whether there is one.
  6. `not-finished`: the checks that decide (steps 2 to 6, for Intel step 8) did not all run, because the test ended early.
  7. What its paths did, the best of them with each film by itself. A path *passed* with nothing against it; *needs a look* with only `picture-needs-a-look`, `rate`, `level` or `first-chunk`; is *too slow* with `speed` beside these; *no gain* with `not-faster` too; *untried* when it could not be tried for a reason that is not the card's (no such film, nothing of the processor's to hold it against, a part missing in the converter); and *bad* with anything else. "Works" below means passed, too slow or no gain.

     | with `sdr` | with `hdr` | word |
     |---|---|---|
     | passed | passed | `passed` |
     | passed | needs a look | `hdr-needs-a-look` |
     | needs a look | anything | `needs-a-look` |
     | too slow, no gain | needs a look | `needs-a-look` |
     | too slow, no gain | passed | `passed-hdr` |
     | works | untried, on any of its paths | `hdr-untried` |
     | passed | anything else | `passed-ordinary` |
     | works | one of the two is too slow | `not-fast-enough` |
     | works | anything else | `not-faster` |

     The first row that fits counts. HDR is asked for by itself because it is the heavier work, and where a strong processor needs help first.
  8. None of its paths works with `sdr`. `wrong-results` is only said when a film came out, could be read, and was wrong (`keys`, `order`, `times`, `header`, `marks`, `join`, `picture-wrong`). Otherwise it is said why none came out: `test-at-fault` when a run could not be started or its film not be kept; `did-not-answer` when any ended at a limit or as `bad-state`; `failed` for another reason; `busy` when that was all; and `test-at-fault` too when nothing went wrong with the card and still there is nothing to judge it by.
- **The speeds to quote**, for each film, of the processor and of each vendor's path that came to the most with it (in the order of rule 7; of two that came to the same, the first in the order of 1.1): the lowest measured, from 3 up as a whole number rounded down, below that rounded down to the half.
- **Notes,** in this order: `battery` (at the start or the end), `slept`, `busy` (30 % or more in the first `nvidia-smi`); then what went wrong beside the runs a path is judged by, which would otherwise stand in the report and nowhere else: `two-at-once` (the pair), `phone-hdr` (`hlg`), `far-jump` (`far` or `gaps`); and how a test ended that did not end by itself: `out-of-time`, `could-not-write`, `could-not-start`, `stopped`, `film-started`, `closed`.

### 3.13 Tests that need no graphics card

They run on every system (number 10 only on Windows, and the small disk of 6 only on Linux). In most, the test's own binary stands in for the converter.

1. **Words.** Every command (123) against a list, letter for letter: `testdata/commands.txt`. The list, as it was first, was held to a second set, written from this document without looking at the package. No argument holds a path, a backslash or a drive letter.
2. **The pin.** The stand-in writes down what it is asked for: `hls.New`, `Open` with the grid and the conversion that `hls.Lattice` makes of the constants of 3.3, `Segment` for the chunk of the jump. All words must equal `software/<film>/jump`, except those that say how a run is paced and followed (1.2); for `sdr`, `gaps` and `hdr`. (*ran*: on `prog/picture` at `8981f24` all three are equal, and on `prog/converter` at `3e722e6` the two it has. Where that branch has not landed, `sdr` and `gaps` are held to the older words, by leaving out the steps the program did not have, and `hdr` is passed over. This ends by itself when it lands.)
3. **A stand-in that pretends.** It answers every command of the test with the right bytes, but with numbers for pictures, and can be told to fail, hang, crawl, refuse to end or talk too much at any run. So the order, the second chances, trouble, `nvidia-smi`, the budget, the three ways of cancelling and the file are tested in seconds, and every class of 3.8 comes from the words that belong to it.
4. **The twin.** It takes a card's command, puts the processor's words in the place of the card's by the table of 1.3 read backwards (keeping `-bf`, `-g` and the ceiling, if there is one), and runs the real converter. So the whole judging runs on real bytes. The films are very small for it, 160x90 (`hdr` 320x180 before it is converted). Nothing else about them changes. Every path has to pass every check. Then it makes eighteen mistakes, one after the other. The checks named here have to notice each, and all others have to stay quiet; the speed is measured only for the mistake that is about it (*ran*; dB, average of the mix / worst frame; on so few dots another way of storing the same picture already falls below 33, so there the picture check may ask for a look too):

   | the mistake | noticed by |
   |---|---|
   | no key frames asked for | `keys`: 3003, 6006 and 9009 are missing |
   | the card counts for itself (`-g 146`, none asked for) | `keys`: an extra one at 6089 |
   | a key frame at every new scene | `keys`: seven extra |
   | frames stored out of order | `order`, `times` |
   | a clock of its own, 21 ms off | `keys`, `times`, `picture` |
   | the picture one frame late, every time and key frame right | only `picture` (22.7 / 5.9) and `join` |
   | the two colours changed over | `picture` (12.9), `join` |
   | another size after a jump | `header`, `marks`, `picture`, `join` |
   | far too many bits | `rate` |
   | far too slow | `speed`; `not-faster` may say so too |
   | the wide colours of HDR left as they are | `picture-needs-a-look` (27.5 / 26.7); `join` is close to its limit and may say so too |
   | HDR not made normal | `picture` (19.5 / 19.1), `join` |
   | HDR made normal with colours a tenth too pale | `picture-needs-a-look`, by the two halves of the colour alone (32.4 and 31.0; the mix says 35.2 and would let it pass); and the small picture shows the paler colours |
   | the picture right, but it calls itself HDR | `marks` |
   | the picture right, but it says nothing of its colours | `picture-needs-a-look` |
   | the picture right, but its dots are said not to be square | `marks` |
   | the picture right, but of a level that phones refuse | `level` |
   | ten bits for a dot where eight will do | `marks` |

   (With the four that are only about what a film says of itself, the pictures have to come out as the same: 60 dB and more.)

5. **`Judge`** as tables. Reports from the owner's PC join them later, with the owner's leave.
6. **The file.** Written after every run; with the marker before every run that opens hardware; the test process killed in the middle of one and `Recover` called; the name that cannot be written; four reports kept, the last complete one among them; the 512 KB. A disk that fills up, at seven places of the test: a real one, made in memory, which takes an administrator (elsewhere it is passed over).
7. **Processes:** a real one for every way a run can end, among them one that cannot be killed, one that ends while another program still has hold of its output, and one that the system takes for ever to start. **And what can go wrong on a PC around a test:** the converter or the work folder taken away, for good and for a moment, also in the middle of the decoding tables; the PC asleep while films are made, listed, compared; a film that is not done in time; a card that is busy for a moment, or stands still while it is measured; a converter that takes long to answer; something that hangs every time; too little room. The question is always the same: that the report says what it was, and nothing is said against a card.
8. **Cleaning:** the examples of 3.10, the accounts Max, Sam, User and Test, PCs with numbers in their names, planted names, paths and addresses, and the ordinary words that must stay.
9. **The real converter without a card,** with the small films: the processor's runs pass, NVIDIA's opening ends as `no-driver`, on Windows Intel's as `no-card`, `no-driver` or `did-not-open`. With an ffmpeg that lacks `tonemapx` the HDR steps are "not in this converter", and nothing fails (*ran* with 6.1.1).
10. **What Windows says** (`TestWhatWindowsSays`): the reads of 3.9 on GitHub's machine. It fails only when a read does not work at all, never because of what it says. And how Windows runs what it is given (`TestHowWindowsRunsIt`): that a quiet process gets the lower priority, and that Windows takes the wish of `full-speed`.
11. **By hand:** `LM_LIVE_HARDWARE=/some/folder go test ./internal/hwprobe -run TestLive -v -timeout 30m` runs the whole test at full size on the PC it is on and leaves the report in that folder. Here, with four busy processors and no card, it took two to three minutes and ended as it should (*ran*, before and after the repairs of 3.15). The 4K film alone took 76 seconds of that, and the processor's first piece of it came after 18.

What 9 and 10 log is the first sight of the Windows words, and Go shows what a passing test logs only when told to. So GitHub's Windows job needs a step `go test -v -run 'TestWhatWindowsSays|TestHowWindowsRunsIt|TestTheRealConverter' ./internal/hwprobe`. If 9 fails there, its log shows Windows' real words, and they belong into 3.8.

All of them together took four to ten minutes here, on four processors with more or less other work (*ran*). Two of those are work, and the rest is waiting. `go test` stops a package after ten minutes unless it is told otherwise, so a machine that is that busy, or slow, needs `-timeout 20m`.

### 3.14 What building it changed

| in the design before | now, and why |
|---|---|
| `FILM` after sizing; no `SAME`, no `-reinit_filter` | as in 1.2: the program's own words changed on the day this was built (1.3) |
| the third run in trouble gives the vendor up | it gives *the path* up. If `nvidia-full` hangs every time and `nvidia-encode` works, that is a good result, and the old rule would have hidden it. The vendor is given up when it no longer opens |
| an opening that ended as `our-words` got no second chance | it gets the plain opening at once: that shows whether the card works, which is worth knowing whoever is to blame |
| `/long` for every path "that has passed so far" | said exactly (3.5): 45 seconds for nothing on a path known to be wrong, but limits that are guesses do not count against it |
| speed counted from the first line of the window | from the last of those that arrive with it. Lines come many at a time, and the ones that came with the first had been made before it, so they would have counted as made in no time |
| nothing about a processor whose own runs fail | then only `reference` is said, not a list of faults that are not the card's |
| `wrong-results` for anything else | only when films came out. Of a card that was busy or silent the sentence "the test films did not come out right" would not be true |
| `nvidia-smi` that fails leaves nothing | it is entered as a run. Where there is no such program, nothing is started in its place |
| words of the PC's name are looked for in the report | not `laptop` and `desktop`, which stand in the names Windows gives, and in "GeForce RTX … Laptop GPU": the line with the card's name would have been removed on most laptops |
| films left behind are removed when the next test starts | also at every start of the program (`Sweep`), or a crash would leave up to 140 MB lying there |
| | one test at a time (`ErrRunning`); a look at the PC that does not come back is given up after ten seconds; lists of the converter that cannot be read do not end the test; fields `leadOk`, `unread`, `lowestFrame`, `removed` (3.11) |

### 3.15 What two checks changed

Two people who had not built it went through the package and this document, each alone, with stand-ins and small programs of their own. Each of these was seen to happen before it was repaired, and each has a test that fails without the repair.

| what was wrong | now |
|---|---|
| nobody looked at what a converted film says of itself: one that called itself HDR passed every check | `marks` and `level` (3.7) |
| colours were judged in the mix with the brightness, and pale ones passed | the worst of the three parts counts, and 33 dB in the place of 30 |
| "a person has to look at the result", and nothing in the report to look at | small pictures of both sides (3.4) |
| a card that was never tried with HDR, because that film was not made in time, "passed for ordinary films" | `hdr-untried`; and what is not done in time gets a second turn (3.6) |
| a comparison that never ran, or was not done in time, made a picture "wrong" | it needs a look |
| "the films did not come out right" was said when none came out at all: the converter locked away in the middle, or no room for a second film | `could not start`; rule 8 of 3.12 |
| "not faster than the processor" was said of a card that is faster but not by enough, and of one that is a gain with HDR only | `not-fast-enough`, `passed-hdr` |
| a full disk was taken for a PC that a card had brought down | the empty file beside the report (3.11), `disk-full` (3.8), and room is asked for first (3.2) |
| the same when the program was closed and did not wait for the test | what the server has to do: 3.2 and 5.6 |
| a PC that slept while a film was made, listed or compared blamed the test or the card | noticed around everything that is started (3.6) |
| starting a program had no limit | 90 seconds (3.6) |
| the runs about quality all came out at the ceiling and said nothing about quality | they have none (3.5) |
| whether Windows keeps ffmpeg on the slow cores could not be seen from the report | `software/sdr/full-speed` |
| key frames a card adds after a while were seen and dropped | judged (3.7) |
| nothing pointed at a first piece that took 19 seconds, at a second film that was turned away, at HLG that came out wrong | `first-chunk`, and the notes of 3.12 |
| a transport stream was tried on the path that never gets one | `far` for `nvidia-full`, `gaps` for `nvidia-encode` |
| the path that will be used most was measured last | first (3.5) |
| the limit for the bits left the processor's own jump 5 % | 1.4 times the ceiling after a jump |
| a card that was busy for a moment when it was asked again counted as dead | asked once more; `busy` |
| a converter that took more than ten seconds to say its version counted as missing | a minute, and `ErrSilent` |
| four tests that were cut short pushed the only complete report out | it stays (3.11) |
| "No NVIDIA graphics card was found" also where Windows had not said which cards there are | `none-found` |
| a PC called `OMEN-15` or `RTX-3060` lost the driver's lines with that number and the card's name | numbers are not looked for (3.10) |
| some ways of writing paths, addresses and names got through | 3.10, and the sentence beside the download promises less (4) |
| several of NVIDIA's words for "busy" and "refused" were not known | 3.8 |
| *(found on the way)* ffmpeg changed the colours of one side of a comparison when the two said different things of themselves, so a right picture came out at 27 dB | both are told the same first (3.4) |
| *(found on the way)* a card that stood still just while its speed was measured was "too slow", and no number said how slow | then all that came of the run counts (3.4) |
| *(found on the way)* a PC that went down right after one of the processor's own runs left the words "something went wrong in the test itself" | a film nobody got to look at is as good as not made (3.12) |
| *(found on the way)* where something hung every time, the second turns made the test three times as long | after two in vain there are none (3.6) |

## 4. What the owner reads

The page turns the fixed words of 3.5, 3.11 and 3.12 into these sentences. Numbers in them are examples. Words such as encoder, codec, session or hardware acceleration never appear, and "driver" is explained where it is needed. One form for speeds everywhere: "about 14 times playing speed".

**Before and during the test**

| when | sentence |
|---|---|
| heading in Settings | Graphics card |
| always | Some films cannot be shown by a phone or a browser as they are, so this PC converts them while you watch. That is heavy work for the processor. A graphics card can often do it much faster. This test finds out what the graphics card in this PC can do. |
| button | Test the graphics card |
| under it | The test takes about ten minutes, and you can keep using the PC. It makes its own short test films and never opens yours. It changes nothing about how films are played. If someone starts a film, the test stops by itself. |
| on battery (the button still works) | This PC is running on battery. Please plug it in first: on battery the graphics card may be held back, and the figures would be too low. |
| someone watched in the last five minutes | Someone watched a film in the last five minutes, and the test would slow their film down. Try again a little later. |
| pressed twice | The test is already running. |
| too little room (`ErrNoRoom`) | There is not enough room on the disk for the test. It needs 500 MB for its own short films, which it deletes again at the end. Make some room, then press the button again. |
| the converter does not answer (`ErrSilent`) | The converter that comes with this program did not answer. A virus scanner may be looking at it for the first time. Try once more in a few minutes. |
| step 1, when the number of steps is not known yet | Looking for a graphics card |
| after that | Step 3 of 9: Converting an ordinary test film with the NVIDIA graphics card |
| button | Stop the test |

The names of the steps, in the order of 3.5: Looking for a graphics card. Converting an ordinary test film with the processor, for comparison. Converting an ordinary test film with the NVIDIA graphics card. Converting a 4K test film with the processor, for comparison. Converting a 4K test film with the NVIDIA graphics card. Measuring the speeds. Checking the NVIDIA graphics card more closely. Trying the Intel graphics. Trying other kinds of film. Measuring whether the PC gets slower when it is warm.

**How it ended**, when not in the ordinary way

| when | sentence |
|---|---|
| stopped by the owner | The test was stopped. What it had found until then is kept. |
| stopped by a film | The test stopped because someone started a film. What it had found until then is kept. You can run it again later. |
| the program was closed | The test stopped because the program was closed. What it had found until then is kept. You can run it again at any time. |
| out of time | The test took longer than it should, so it ended before it was done. What it had found until then is kept. Close other programs and run it again for the whole result. |
| the program or the PC went down | The program or the PC stopped in the middle of the last test, while the NVIDIA graphics card was being tried. The card will not be tried again until you press the button. If you run the test again, save your other work first. *(Or: … while the Intel graphics were being tried. They will not be tried again until …)* |
| the same, with nothing on a card at that moment | The program or the PC stopped in the middle of the last test. What it had found until then is kept. |
| the disk is full (`could not write`) | The test could not go on, because nothing more could be saved on the disk. It may be full. Make some room and run the test again. |
| the converter cannot be started any more (`could not start`) | The test could not go on, because Windows would not start the converter that comes with this program any more. A virus scanner may have locked it away. What the test had found until then is kept. Look at what your virus scanner says, then run the test again. |
| no converter | The converter that comes with this program could not be found, so nothing could be tested. Installing the program again should fix this. |

When the newest test was cut short and `LastWhole` gives an older one, the page says underneath: "The last complete test was on 13 November at 19:02. It found:" and then what that report comes to.

**What it found.** In this order: NVIDIA, the processor, Intel, AMD, and always the last sentence. What was not measured is left out. Speeds are said in one way: "about 14 times playing speed"; for 2.5 and 1.5 "about two and a half times" and "about one and a half times playing speed", for 1 "about playing speed", for 0.5 "about half playing speed", for 0 "less than half playing speed".

| NVIDIA's word | sentence |
|---|---|
| `passed` | Your NVIDIA graphics card passed this test. It converts ordinary films at about 14 times playing speed, and 4K films in HDR (films with extra-bright colours, made for newer TVs) at about 6 times. |
| `passed-ordinary` | Your NVIDIA graphics card passed this test for ordinary films: it converts them at about 14 times playing speed. It did not pass with 4K films in HDR (films with extra-bright colours, made for newer TVs). Please send the test results, so that this can be looked at. |
| `hdr-needs-a-look` | Your NVIDIA graphics card passed this test for ordinary films: it converts them at about 14 times playing speed. With 4K films in HDR (films with extra-bright colours, made for newer TVs) a person has to look at the result first. Please send the test results. |
| `hdr-untried` | Your NVIDIA graphics card works with ordinary films: it converts them at about 14 times playing speed. With 4K films in HDR (films with extra-bright colours, made for newer TVs) it could not be tested this time, because the films it is compared with could not be made. Close other programs and run the test again. |
| `passed-hdr` | Your NVIDIA graphics card passed this test for 4K films in HDR (films with extra-bright colours, made for newer TVs): it converts them at about 5 times playing speed. With ordinary films it works as well, but there it is not enough of a gain to be used. |
| `needs-a-look` | Your NVIDIA graphics card converts films, but a person has to look at the result before it can be used. Please send the test results. |
| `wrong-results` | Your NVIDIA graphics card started, but the test films did not come out right. A newer driver may help. (The driver is the software that lets Windows use the card.) Please send the test results, so that this can be looked at. |
| `not-fast-enough` | Your NVIDIA graphics card works, but it is not fast enough to rely on: it converts ordinary films at about two and a half times playing speed, and 4K films in HDR (films with extra-bright colours, made for newer TVs) at about one and a half times. This program wants 3 times for the first and about two and a half times for the second, because the PC has other things to do as well. |
| `not-faster` | Your NVIDIA graphics card works, but on this PC it is no gain: the processor converts films as fast or faster. |
| `driver-too-old` | The driver of your NVIDIA graphics card is too old for this program. (The driver is the software that lets Windows use the card.) Yours is version 472.12; version 522.25 or newer is needed. Download the newest one from nvidia.com/drivers, install it, restart the PC, and run this test again. *(Without the numbers when they are not known.)* |
| `card-without-driver` | This PC has an NVIDIA graphics card, but its driver is missing or incomplete. (The driver is the software that lets Windows use the card.) Download it from nvidia.com/drivers, install it, restart the PC, and run this test again. |
| `no-card`, and Windows lists one | Windows shows an NVIDIA graphics card in this PC, but programs cannot use it at the moment. Restart the PC and run this test again. If this is a laptop, plug it in, and look in its own settings whether the card is switched off to save the battery. |
| `no-card`, and Windows lists none | No NVIDIA graphics card was found in this PC. If it has one, the card may be switched off: some laptops do that to save the battery. Switch it on in the laptop's own settings, restart the PC, and run this test again. |
| `none-found` (Windows did not say which cards there are) | No NVIDIA graphics card could be used in this PC. If it has one, install its driver (the software that lets Windows use the card) from nvidia.com/drivers, restart the PC, and run this test again. |
| `busy` | Your NVIDIA graphics card had no room for the test, because another program is using it, a game perhaps. Close it and run this test again. |
| `did-not-answer` | Your NVIDIA graphics card did not answer, or stopped answering in the middle of the test. Restart the PC and run this test again. If that does not help, please send the test results. |
| `stuck` | A part of the test with your NVIDIA graphics card could not be ended. Restart the PC before you run this test again. |
| `failed` | Your NVIDIA graphics card could not be used, and this program does not know why. Please send the test results, so that this can be looked at. |
| `not-finished` | Your NVIDIA graphics card started, but the test ended before it was done with it. Run it again for the whole result. |
| `not-tried` | The converter on this computer cannot use NVIDIA graphics cards. |
| `test-at-fault` | Something went wrong in the test itself, so it says nothing about the NVIDIA graphics card. Please send the test results, so that this can be looked at. |
| `nothing-yet`, `went-down` | *(nothing: how the test ended has said it)* |

| the others | sentence |
|---|---|
| the processor | The processor alone converts ordinary films at about 5 times playing speed, and 4K films in HDR at about 2 times. |
| the processor, slower than a play needs (3.7) | … and 4K films in HDR at about playing speed, which is too slow to watch one at its best while it is being converted. |
| Intel `passed`; NVIDIA `passed`, `passed-ordinary`, `passed-hdr` or `hdr-needs-a-look` | The Intel graphics in this PC passed as well: ordinary films at about 9 times playing speed, 4K films in HDR at about 3 times. They would be used when the NVIDIA graphics card cannot be. |
| Intel `passed`, NVIDIA not | The Intel graphics in this PC passed this test: ordinary films at about 9 times playing speed, 4K films in HDR at about 3 times. |
| Intel `passed-ordinary` | The Intel graphics in this PC passed this test for ordinary films, at about 9 times playing speed, but not for 4K films in HDR. |
| Intel `hdr-untried` | The Intel graphics in this PC work with ordinary films, at about 9 times playing speed. With 4K films in HDR they could not be tested this time. |
| Intel `passed-hdr` | The Intel graphics in this PC passed this test for 4K films in HDR, at about 3 times playing speed. With ordinary films they are not enough of a gain to be used. |
| Intel `needs-a-look`, `hdr-needs-a-look` | The Intel graphics in this PC convert films, but a person has to look at the result first. Please send the test results. |
| Intel `not-fast-enough` | The Intel graphics in this PC work, but they are not fast enough to rely on. |
| Intel `not-faster` | The Intel graphics in this PC work, but they are no gain: the processor converts films as fast or faster. |
| Intel `stuck` | A part of the test with the Intel graphics could not be ended. Restart the PC before you run this test again. |
| Intel `not-tried`, `nothing-yet`, `not-finished`, `went-down` | *(nothing)* |
| Intel, any word below, and Windows lists no Intel graphics | *(nothing)* |
| Intel `test-at-fault` | Something went wrong in the test itself, so it says nothing about the Intel graphics in this PC. Please send the test results. |
| Intel `busy` | The Intel graphics in this PC had no room for the test, because another program is using them. |
| Intel `did-not-answer` | The Intel graphics in this PC did not answer, or stopped answering in the middle of the test. |
| Intel `card-without-driver` | The Intel graphics in this PC could not be tested, because their driver is missing or incomplete. (The driver is the software that lets Windows use them.) |
| Intel `no-card`, `none-found` | Windows shows Intel graphics in this PC, but programs cannot use them at the moment. |
| Intel `wrong-results`, `failed` | The Intel graphics in this PC did not pass this test. |
| under any of the last six, when NVIDIA's card passed | That does no harm: they are only the second choice. |
| an AMD adapter is listed | This PC has AMD graphics. This version of the program cannot test them yet. |
| always, at the end | Nothing has been switched on: the processor still does all the converting. |

**Notes under it**

| note | sentence |
|---|---|
| `battery` | The PC was running on battery during the test, so the figures may be too low. Plug it in and run the test again for the real ones. |
| `busy` | The graphics card was already busy with something else, so the figures may be too low. |
| `slept` | The PC went to sleep during the test, so some figures may be missing. |
| `two-at-once` | Converting two films at the same time did not work with the NVIDIA graphics card. One at a time is not affected. |
| `phone-hdr` | With films in the kind of HDR that phones and television use, something was not right with what the NVIDIA graphics card made. Please send the test results. |
| `far-jump` | When a film was started far from its beginning, something was not right with what the NVIDIA graphics card made. Please send the test results. |
| the three above | *(only where NVIDIA's word begins with `passed` or `hdr-`; otherwise its own sentence says enough)* |
| date | Last tested on 13 November at 19:02. |

**The download.** Button: "Download the test results" (one file, `graphics-card-test.json`: the last four reports, newest first). Beside it: "Please send this file to whoever looks after the program for you. It holds: when the test ran and how it went; the versions of this program, its converter, Windows and the graphics drivers; what the converter can do; which processor and graphics card this PC has, and how much memory; whether it was plugged in, its power setting, how this program was started, and whether the PC was being used from another one; what the test measured; what the converter and the drivers said meanwhile; and, where something needs a look, small pictures out of the test's own films. It holds nothing about your films. Names of people and of this PC, and addresses, are taken out as far as the program recognises them."

The support file may hold the same file. Then its own README says so, because the support file does hold titles of films.

## 5. Stage two: films on the card

Built when a report from the owner's PC has been read. What stands here was decided by the lead; numbers are proposals until then.

### 5.1 The states of a path

A path is `absent` (not in the converter, or no such adapter), `off` with a reason, `paused` until a time, `on trial` for a kind of device, or `on` for a kind of device.

- **From off to on trial:** its part of the test passed (3.12), on mains, without a sleep and with a card that was not busy.
- **From on trial to on:** a film made by it was watched to the end on that kind of device. Until then only ffmpeg's own decoder has read what the card makes. Nobody has seen an iPhone play it.
- **States belong to** the converter's version, the driver's version, and a number that is raised when the card's words change. Not to the program's own version: otherwise every small update would switch the card off.
- The driver's version is read before each card run and after each gap in the clock (from the registry, which does not wake the card: *guess*). A new driver: `off` until the test has passed again.

### 5.2 Which path a film takes

The first path in the order of 1.1 that takes the film (1.5), is on or on trial for this kind of device, is fast enough (3.7) and is not at its cap; otherwise the processor. One path from the first chunk to the last.

- **What decodes on the processor counts as the processor's work.** `nvidia-encode` and `intel-encode` take a place under the processor's cap (`max(1, cores/4)`) and count when it is asked how busy the processor is. Only `nvidia-full` and `intel-full` count as card work: at most two at once until the report says more.
- **A path at its cap is not available**, and the planner goes on down to the processor before anyone is refused.
- The presets on the card are for quality and quiet, not for keeping up. Whether the card gets a shorter ladder of its own is open (section 7).

### 5.3 When a card's run fails, hangs or falls behind

The film goes on with the processor every time. **It is a new plan**, for the processor's own speeds, cap and sizes, not the card's plan on another encoder. If nothing had been served yet, the page gets the new plan in the same answer (or is told that this PC cannot convert the film fast enough). If chunks were served, the answer is 410 and the page starts again at the same place, as it does for any run that dies.

| what happened | the path afterwards |
|---|---|
| nothing after 20 s (later: three times the slowest first chunk seen here) | killed. Paused; the second time in a row off until tested again |
| does not end 5 s after it was killed | let go. The vendor is not touched until the program starts again |
| slower than playing speed over three chunks | "slow tonight": paused for 30 minutes. No entry in the speed table |
| `busy` | paused for 2, 10, then 30 minutes, and at most one card conversion. **Never off.** The owner is told that another program is using the card |
| `no-card` | asked again when the power source changes, after a gap in the clock, and at the next start |
| `no-driver`, `driver-too-old` | off until the driver changes |
| `bad-state`, or a run that dies within a minute of a gap | paused for 10 minutes, then tested again |
| `this-kind-of-film` | this file goes to the next path. Its kind (format, bits, chroma, size) only after a second, different file |
| `settings-refused`, or a key frame off the cut | off until the converter, the driver or the words change |
| `unknown` | paused, and tested again at a quiet moment. **Never off for good** |
| the picture is wrong, or the device cannot decode it | counts against the path for that kind of device, **never as a lesson about the device** |

- When the processor fails on the same film as well, the film is to blame and the card is acquitted.
- **"Tried again" always means that the path's part of the test runs and passes.** Never a guess on somebody's film. That is the one rule for all of the above, and it is also the only use of a test that nobody asked for: it only checks again a path that has passed on this PC before; on mains; nobody watching for 15 minutes; the processor idle; nothing in full screen; not between 22 and 8 o'clock; at most a few times a day. Tries that a film cut short do not count.
- Every viewer of a film made by a card can say "The picture looks wrong". That play goes on with the processor, and the owner gets a note.
- The owner's switch "off" ends card conversions that are running. Each goes on with the processor.
- Whether Dolby Vision 5 may use the card is asked of the owner only, never of another viewer.

### 5.4 What is kept for the designers

`paths.json`, in the support file and named in its README: each path's state, since when and why; the last 50 failures with their time, class, kind of film (never a title), driver, power source, seconds since the last gap, conversions running, whether chunks had been served, and the first and last lines, cleaned as in 3.10 with the library's folders among the private words; and for each card play how long the first chunk took and how long the card had been left alone, which is the real price of waking it. After a failure the path's opening run is made once at the talkative level, because a play's own run says too little.

### 5.5 Acceptance test 3 (replaces the one in `M4.md`)

**A failing graphics card never costs a play.**

1. On a machine without a card a film is planned for `nvidia-full`. The run ends without serving anything, whatever the exit code; the film plays with the processor; two runs were started; the path is off as `no-driver`.
2. A stand-in dies after two chunks: 410, and the new plan is the processor's. The words it died with decide about the path: `busy` pauses it, `settings-refused` switches it off, `unknown` pauses it.
3. A stand-in puts a key frame off the cut: the run ends and the path is off.
4. The hardware test notices each fault named in 2.4, by the check named there.
5. A damaged film still starts one run, not two.
6. No name and no folder that a stand-in prints reaches the report or `paths.json`.
7. A stand-in says nothing and never ends, and another cannot be killed: the film plays with the processor within the limits of 5.3.
8. A stand-in crawls: the film goes to the processor, and the speed table is unchanged.
9. A device reports that it cannot decode a card's picture: that play goes to the processor, the path loses its trial on that kind of device, and nothing is written about the device.
10. In Safari's engine at GitHub a stand-in dies after two chunks: the film goes on at the same place without a click, or the page says "Tap to go on".

### 5.6 The order of building (replaces slice 7)

- **S1** `internal/hwprobe` (section 3). **Built, checked by two others and repaired.** It carries the processor's newer picture words already; the pin holds it to the program's own as soon as the branch `prog/picture` has landed.
- **S2** The button: routes for the owner only, page, download, stopping for a film (at once, with `ErrFilmStarted`), `Recover` and `Sweep` when the program starts, the sign-ins' names as `Private`, staying awake during a test (6), and the updater waiting for a running test as it waits for a viewer. Then a release, and the owner presses it.
  - **Every way the program ends has to cancel the test with `ErrClosing` and wait until `Run` has come back** (3.2: 83 ms as a rule, some seconds at worst), before the process goes. Otherwise the next start says that the PC went down with the card.
  - One of those ways is Windows shutting down or somebody signing out. Windows then tells the tray icon's window and gives it a few seconds, and the tray icon's library then calls the function it was given for its end, and waits for it (*source*). Today that is `nil` (`systray.Run(…, nil)` in `cmd/localmedia/tray_windows.go`), so nobody hears of it. It has to be a function that does the same as closing the program: cancel, and wait for `Run`. (It is called at an ordinary end as well, so it must do no harm then.)
  - The page shows `LastWhole` under a newest report that was cut short (4).
- **S3** The card's rows in `internal/hls`, not yet reachable: rows exported (the copy in `hwprobe` goes), start limit, bounded stop, the first and the last lines of a run kept, the new plan after a failure, caps.
- **S4** The switch: 5.1 to 5.5.
- **S5** The owner's checklist: an ordinary and a 4K HDR film on the iPhone and in Chrome, a jump, two screens at once, a Dolby Vision film if there is one, and the switch turned off in the middle of a film on the iPhone in its own player.

## 6. Keeping the PC awake

**Built** since the draft (`cmd/localmedia/awake*.go`, on the line of v0.3.1): while a sign-in showed a sign of watching in the last five minutes, the program holds a Windows power request for system and execution, never for the screen. It looks every 20 seconds; after a gap of more than 90 seconds it writes into the log when the PC was asleep and takes the request afresh. The steps for the lid and for the battery are in `docs/checklists/M3.md`.

**For the test:** the server holds a request of its own while a test runs, with its own handle and its own reason ("Local Media: testing the graphics card"), so that a laptop left alone does not fall asleep in the middle.

**Not built:** the settings page says nothing about it yet. These sentences are true of what is built (the draft's were not in every case):

- "While someone is watching, this PC stays awake. About five minutes after a film is paused or has ended, Windows may put it to sleep again as usual."
- "The two most common things that can still stop a film: closing the lid, and running on battery, where Windows may put the laptop to sleep after a few minutes even in the middle of a film." (Not "two things": the power button, Sleep in the Start menu, an empty battery and a restart for updates do it too.)
- If the owner is told to set "Make my device sleep after" to "Never", then with: "The PC will then stay on whenever it is plugged in."
- On a Mac or Linux: "On this kind of computer the program does not keep the computer awake." Nothing is done there, because nobody runs the server there and it could not be tried on a machine that really sleeps.
- One more step for the checklist: lid shut and plugged in, pull the plug, and see whether the laptop sleeps within ten minutes.

No `power.json`: the times when a household watches do not belong in a file. The log says when the PC slept.

## 7. Still open

| question | how it is settled |
|---|---|
| Which commit carries stage one to the owner? The working branch has `packaging/NOT-FOR-RELEASE.txt`, and only the newest commit can be published | the lead decides |
| Does NVIDIA's driver accept `-g 10000000`, and does a key frame that was asked for start the count again? | the report: `whole` against `count`. If the large number is refused: the film's own number of frames and one chunk more; or 146 if the count does start again |
| Which of NVIDIA's numbers stands for the same quality as the processor's `-crf 22`, and which of Intel's? Now `-cq 23` stands there, a guess | the report's runs without a ceiling (`crf22`; `cq20`, `cq23`, `cq26`; `quality`), each against its *source*, with what it took |
| Intel's 0.6, and whether 1.25 times the ceiling (1.4 after a jump) is a fair limit | the report's rates, and `quality-ceiling` against `whole` |
| The numbers for "same" and "wrong", above all for HDR: a card's colours may be further from the processor's than 33 dB and still be right | the first report and its small pictures. Until then what lies between them needs a look |
| Which level does NVIDIA's driver write into a film, and does a phone mind? The page asks browsers about 4.0 (`web/src/caps.ts`) | the report's `marks`. If it is more, either the words get a level after all, or the page asks about the one the card writes |
| How HDR from the card looks to the eye, and its rougher shrinking to 720p and 480p | the owner looks, in S5 |
| NVIDIA first, or Intel when the NVIDIA card sleeps? Two at once, or more? A shorter ladder for the card? | the report: both openings, `pair`, the speeds |
| Is `intel-full` worth building? | only if the report shows the NVIDIA card unusable or seconds slow to wake |
| Dolby Vision 5 on the card. No such film can be made here | a real film and the owner's eyes. Until then `nvidia-encode` |
| Does Windows put a hidden ffmpeg on a newer Intel chip's slow cores? | the report: `software/sdr/speed` against `software/sdr/full-speed`. If the second is much faster, every ffmpeg the program starts gets what that run asks for (`fullSpeed` in `hide_windows.go`) |
| Does the request to stay awake also cover ffmpeg when the screen is off? | the owner's 30 minutes in `docs/checklists/M3.md`, with a film that is being converted |
| A run that takes the PC down every time hides everything after it | the report names it, and the next version moves it to the end |

Go's own timers go on while a Windows PC sleeps (*source*: they count by Windows' interrupt time, which does). So whatever has a limit is over it when the PC wakes, and the ticker of 3.6 is there so that nobody is blamed for that.

## 8. What cannot be tested here

- Everything that opens a card: that it starts at all on this laptop, that key frames land on the cuts and nowhere else, that two runs write the same header, that card frames really pass `fps`, `trim`, `setparams` and `sidedata` untouched, every picture and every speed.
- Everything about Intel on Windows, from the first word on (2.2), and which chip and runtime the laptop has.
- Which formats either card decodes. VC-1 and Dolby Vision cannot even be made.
- That an iPhone, or Chrome, plays what a card made.
- The Windows wording and exit codes of every failure but two (no NVIDIA driver, no Intel graphics), which GitHub's machine can show; and whether the reads of 3.9 say what they should on a PC that has the hardware. (None of the Windows parts of `internal/hwprobe` has run anywhere yet: they were built and vetted for Windows, not started there. That holds for how much is free on a disk, for what Windows calls a full one, and for the wish of `full-speed` too.)
- What waking the card costs, a game beside it, remote desktop, battery, heat and noise, a card after sleep.
- That the laptop stays awake. GitHub's machine shows only that the request is held and released.
- How long the test takes on the owner's PC.

## 9. Where the critic's 21 problems went

| | problem | answered in |
|---|---|---|
| 1 | a card run that hangs or is slow never hands over | 3.6 for the test, 5.3 for films, tests 5.5 (7, 8) |
| 2 | a device is taught a lesson for the card's picture | 5.1 (on trial), 5.3 (never a lesson), 5.5 (9) |
| 3 | a crash leaves no report | 3.11 (marker, `Recover`), 4 (the sentence) |
| 4 | the last check empties the driver's words | 3.10: only that line goes, whole words only, the report's own words left out |
| 5 | the support file holds titles, the sentence says it does not | 4: a download of its own; no `power.json` (6) |
| 6 | one odd film or one evening with a game switches the card off | 5.3 |
| 7 | `Watching()` means something else | the button asks `ActiveViewers` for the last five minutes (4); staying awake was built with the same short rule (6) |
| 8 | the quiet test | none in stage one; in stage two only to check a path again (5.3) |
| 9 | caps: `nvidia-encode` works the processor | 5.2 |
| 10 | after a failure the processor converts at the card's size | 5.3: a new plan |
| 11 | a driver changed while the program runs | 5.1 |
| 12 | failures in real plays do not reach the designers | 5.4 |
| 13 | the test's contents do not fit its time | one form of about ten minutes, what decides comes first (3.5) |
| 14 | `nvidia-smi` wakes the card before it is measured | it runs after the openings (3.5); what is not known is said (3.9); real plays measure it (5.4) |
| 15 | a card that dies on the iPhone in the middle of a film | 5.5 (10), 5.6 (S5) |
| 16 | sentences that are not always true | 4: one sentence for each case, "may", one form for speeds, only steps that run are counted, the driver's number from ffmpeg's own line; Dolby Vision asks the owner only (5.3) |
| 17 | staying awake: what the page does not say | 6; the page's part goes to whoever builds it |
| 18 | small leaks and losses in cleaning | 3.10; the films are checked by their relative names (3.3) |
| 19 | adapters that are gone, cards without a driver, foreign names | 3.9, 3.12, 4 |
| 20 | speeds from four seconds on a cool laptop | the long runs (3.4, step 10); power mode and processor in the report (3.9); slow cores (7) |
| 21 | speed runs without an end; two rules for trying again | 3.4 (`-f framecrc`, `-t 1800`); one rule (5.3); the updater waits (5.6, S2) |
