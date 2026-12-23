## 2026-12-23: HDR in normal colour, interlaced films, upright clips, true colours

What a converted picture looks like. Built in `internal/hls` (`plan.go`, `size.go`, `convert.go`), switched on in the server the same day. `docs/design/M4.md` section 3 has the order of the steps.

- **HDR becomes normal colour**: HDR10, HDR10+ (treated as HDR10), HLG, and Dolby Vision 7, 8.1 and 8.4 through either of ffmpeg's two ways (`tonemapx`, or `zscale` and `tonemap`); Dolby Vision 5 only through the first, which the converter we ship has. An ffmpeg that can do neither gives a refusal in plain words, never a grey picture. The notes about HDR alone make a 10- or 12-bit film HDR, because some files say it nowhere else.
- **The design's own numbers were wrong.** With them a lamp of 4,000 nits came out darker than one of 1,000. The curve is now `mobius` with a peak of 1,000, and `reinhard` for HLG. Greys come out within one step of 255, colours within three; with the shipped converter HLG is up to 13 steps lighter in dark greys, and strong colours of Dolby Vision 5 drift, the strongest by up to 78 of 255 (a pure blue comes out as a lighter one).
- **A film that does not say its colours** counts as BT.709 from 720 stored lines and as BT.601 below, as browsers do. The steep gamma that European DVDs claim is ignored, as browsers do too.
- **Half-pictures** (TV recordings, many DVDs) are made whole wherever a frame is marked as made of two. HEVC half-pictures and clips stored turned are left alone. Films marked as whole that do have comb lines are not found out.
- **Sizes**: an upright clip is fitted as if it lay down (1080x1920 stays as it is), and a picture up to an eightieth larger than its setting is left alone (1920x1088 and 1920x1090).
- **Recordings that change in the middle** (size, colours, half-pictures) keep the form of their beginning. Without that, a chunk played through to and the same chunk jumped to were one picture apart.
- An ffmpeg without `colorspace`, `setparams`, `sidedata` or `setpts` counts as one that cannot convert pictures. Both that we use have them.

Found by two checks the same day, and repaired:

- **Films stored in nothing but grey** had milky blacks and dull whites with the shipped converter, which takes every such picture for full range. They are told to it as full range now, and get their (empty) colours before anything is made smaller.
- **Cinema films on American DVDs**, kept in Matroska, lost up to one picture in ten. Eight places of six seconds are looked at. If all of them hold a film's pictures and are in step with each other, it is converted at 23.976 pictures a second; if only some do, or the turns of the pictures are broken somewhere (at a chapter, for example), it stays at 29.97 and is moved by a quarter of a tick, so that no two pictures share one.
- VP8's one word about its colours is ignored, as browsers do. The label "gbr" counts only where the pixel format is not known. Films with a palette, grey films of 9 to 14 bits and films of less than 16 lines are converted too.
- `hls.FactsVersion` is 2. Whoever stores the facts about a picture stores that number with them.

Known, and left: films stored whole but marked as half-pictures lose a little fine detail where things move; a DVD that is film in all eight places but has video between them loses a fifth of the pictures in the video parts; a TV recording that begins a few seconds before the channel's clock starts again loses those seconds.

Not tried: real recordings in Dolby Vision, HDR10+ or from an iPhone (the test films carry notes made by hand), and the converted colours on an iPhone or a TV. Not kept yet: what a look at a film found out is lost at a restart (`hls.FactsVersion` is there for when it is stored).
