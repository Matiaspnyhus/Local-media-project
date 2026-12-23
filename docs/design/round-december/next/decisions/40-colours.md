## 2026-12-23: HDR in normal colour, interlaced films, upright clips, true colours

What a converted picture looks like. Built in `internal/hls` (`plan.go`, `size.go`, `convert.go`), switched on in the server the same day. `docs/design/M4.md` section 3 has the order of the steps.

- **HDR becomes normal colour**: HDR10, HDR10+ (treated as HDR10), HLG, and Dolby Vision 7, 8.1 and 8.4 through either of ffmpeg's two ways (`tonemapx`, or `zscale` and `tonemap`); Dolby Vision 5 only through the first, which the converter we ship has. An ffmpeg that can do neither gives a refusal in plain words, never a grey picture. The notes about HDR alone make a 10- or 12-bit film HDR, because some files say it nowhere else.
- **The design's own numbers were wrong.** With them a lamp of 4,000 nits came out darker than one of 1,000. The curve is now `mobius` with a peak of 1,000, and `reinhard` for HLG. Greys come out within one step of 255, colours within three; with the shipped converter HLG is up to 13 steps lighter in dark greys, and strong colours of Dolby Vision 5 drift by up to 23.
- **A film that does not say its colours** counts as BT.709 from 720 stored lines and as BT.601 below, as browsers do. The steep gamma that European DVDs claim is ignored, as browsers do too.
- **Half-pictures** (TV recordings, many DVDs) are made whole wherever a frame is marked as made of two. HEVC half-pictures and clips stored turned are left alone. Films marked as whole that do have comb lines are not found out.
- **Sizes**: an upright clip is fitted as if it lay down (1080x1920 stays as it is), and a picture up to an eightieth larger than its setting is left alone (1920x1088 and 1920x1090).
- **Recordings that change in the middle** (size, colours, half-pictures) keep the form of their beginning. Without that, a chunk played through to and the same chunk jumped to were one picture apart.
- An ffmpeg without `colorspace`, `setparams` or `sidedata` counts as one that cannot convert pictures. Both that we use have them.

Not tried: real recordings in Dolby Vision, HDR10+ or from an iPhone (the test films carry notes made by hand), and the converted colours on an iPhone or a TV. Not kept yet: what a look at a film found out is lost at a restart (`hls.FactsVersion` is there for when it is stored).
