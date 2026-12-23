// Package subs gets a film's subtitles ready to be used.
//
// A film can carry three kinds of subtitle track:
//
//   - text: words with times, which every device shows by itself;
//   - styled: words with their own fonts, colours, places and movement
//     (the ASS and SSA formats), which have to be drawn by a program that
//     knows the format, with the fonts the film brings along;
//   - picture: every caption is a small picture, as on discs and in TV
//     broadcasts, which can only be laid over the film's picture.
//
// Getting at any of them means reading the whole film once, so it is done
// once, for all of them: Extract has ffmpeg read the film through and copy
// every track and every font out of it, writes each track's file from its
// copy, and notes what it found in an index. Load reads that index back,
// and is asked first. (Only a film with a damaged track is read more than
// once, to find which it is.)
//
// # The folder
//
// All of it goes into one folder, which the caller chooses. For a film
// whose subtitle tracks are numbered 0, 1, 2 ... in the film's order, and
// whose attachments are numbered the same way, that folder holds
//
//	index.json   what the folder holds (see Result); written last
//	s<N>.ass     styled track N
//	t<N>.vtt     text track N, as WebVTT, ready to be sent to a browser
//	p<N>.sup     picture track N from a Blu-ray disc (PGS)
//	p<N>.mks     picture track N from a DVD (VobSub) or a broadcast (DVB)
//	fonts/f<K>   attachment K, if it is a font
//
// and, while a run is going, a folder "making", whose files count for
// nothing. Nothing in there says which film it is from. So every film needs
// a folder of its own, and another one when its file has changed: the name
// is best made from the file's size and the time of its last change.
//
// Track N is the one that ffmpeg calls "0:s:N" and the rest of the program
// "e<N>". Result.Track(N) has what is known of it: its kind, its file, and
// how it fared.
//
// Every time in those files is on the film's own clock, the one the
// converter in internal/hls cuts by, so that a track laid over the picture
// lines up with it. That clock need not begin at zero: Result.StartMs says
// where it does.
//
// # How far it is, and how it went
//
// Extract tells its caller how much of the film has been read, in whole per
// cent. All tracks come out of that one reading, so that is how far each of
// them is. 100 is said when everything is in place, and never before.
//
// If it returns an error there is no result, nothing was kept, and the next
// call starts from the beginning. What the error is says what to do:
//
//   - ErrNotReadThrough: the film's drive failed or does not answer, or its
//     file is only just arriving. Worth another try, but later: it can take
//     just as long to fail again.
//   - ErrBusy: another call is at work on this folder.
//   - The error of the caller's own context: it was stopped.
//   - Any other: something is wrong on this PC (a full disk, a converter
//     that is not there), or ffmpeg gives up on this film. The words of it
//     are fit for a log. They have the name of the film's file in them, but
//     no folder's.
//
// Without an error the result is as good as this film gives, and is kept.
// Each track says how it fared: Done, its file is there, with every caption
// but those counted as Lost; Damaged, nothing could be made of it, nor will
// be while the film stays as it is; neither of the two, it is of a kind
// that nothing can be done with (Other), or one track too many. One bad
// track costs the others nothing.
//
// Something can be wrong with the film's file itself, and then every track
// may lack captions that nobody can count. The result says that of the film
// as a whole. EndMissing: the file ends before the film does, and so do all
// its tracks. FileDamaged: something in it could not be made out, and was
// passed over; MissingMs is how much, if that is known. All three are kept
// like any other result, since the film can be watched, as far as it goes,
// and there is no more to be had from it. A copy or a download that is still
// arriving looks the same. It needs no care: when the rest is there the file
// has another size, or was changed at another time, and with that another
// folder.
//
// Nothing here waits for ever. When the converter hangs, or the drive the
// film is on, Extract gives up by itself after a few minutes in which
// nothing has moved.
//
// # Putting a track into the picture
//
// This is how the converter is told to, and burn_test.go does it just so.
// ffmpeg is started in the film's folder (exec.Cmd.Dir), so that the files
// in it go by their bare names: a path would not be safe in the text of a
// filter, where many characters mean something else. The film's own file is
// given in full. Times are left as they are ("-copyts"). PICTURE stands for
// the filters the film's picture goes through in any case, and W and H for
// the size it leaves them in.
//
// A styled track is drawn by one more filter, with the film's own fonts:
//
//	-vf "PICTURE,subtitles=f=s<N>.ass:fontsdir=fonts,format=yuv420p"
//
// A picture track is a second file to read, and is laid over the picture:
//
//	-canvas_size <Width>x<Height> -ss <BEGIN> -i <File>
//	-filter_complex "[0:v:0]PICTURE[v];[1:s:0]scale=<SIZE>[s];
//	    [v][s]overlay=(W-w)/2:(H-h)/2:eof_action=pass,format=yuv420p[o]"
//	-map "[o]"
//
// File, Width and Height are the track's. The size has to be given because
// some files do not say it, and ffmpeg then takes a guess that puts the
// captions in the wrong place.
//
// BEGIN is where to begin reading the track for a conversion that begins at
// a moment in the middle of the film. That is 120 seconds before the moment,
// so that a caption which is up already is there (one that has been up for
// longer is missed), and no more than that, since each caption that is read
// takes time to draw: all those of two hours took over a minute. And ffmpeg
// does not count it from the zero of the film's clock in each kind of file.
// What it does count from is Track.JumpBaseMs, so, in thousandths of a
// second,
//
//	BEGIN = moment on the film's clock - 120000 - JumpBaseMs()
//
// and where that is not above zero, "-ss" is left out.
//
// A track without a single caption (its FirstMs is -1) is left out of all
// this. There is nothing to lay over, and ffmpeg may refuse to open its file:
// it does for a ".mks", and then nothing of the film is played at all.
//
// SIZE depends on the kind of file. The captions of a Blu-ray disc (".sup")
// keep their shape: "W:H:force_original_aspect_ratio=decrease". Those of a
// DVD or a broadcast (".mks") lie on the picture as it is stored, which can
// be narrower than it is shown, and are stretched as it is: "W:H".
//
// (Laid over the picture this way, a caption comes and goes a picture later
// than its time says. No viewer sees that, but a test that looks at the very
// moment does.)
//
// # Plain words instead
//
// Plain makes a WebVTT file of a styled track, for a device that cannot be
// given the styled form and is not to have it in the picture. Flatten gives
// the same as a list, which says of each caption whether it is speech, a
// sign or a song. There is no such thing for a picture track.
//
// A script that lies in a file beside the film is not Extract's business.
// Plain and Flatten take it as it is; Script puts it into the form that the
// converter can draw.
//
// Like internal/hls, this package builds its ffmpeg command line from typed
// values only. What a film says about itself (titles, languages, the names
// of its fonts) is kept as text to show, and never becomes part of a
// command or of a file name.
package subs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Matiaspnyhus/Local-media-project/internal/onefile"
)

// Kind says what a subtitle track is made of.
type Kind string

const (
	Text    Kind = "text"
	Styled  Kind = "styled"
	Picture Kind = "picture"
	// Other is a track this program can do nothing with (teletext, the
	// captions hidden in a TV picture, and a few rarer ones).
	Other Kind = ""
)

// form is how a track is written out, which follows from its codec.
type form int

const (
	formNone form = iota
	formASS       // a styled track, as a script
	formTXT       // a text track, in the form browsers show
	formMOV       // the text track of an MP4 file, in the same form
	formSUP       // disc pictures (PGS), in the file form made for them
	formMKS       // DVD and broadcast pictures, in a Matroska file
)

// formOf says how a track with this codec, as ffprobe names it, is written.
func formOf(codec string) form {
	switch codec {
	case "ass", "ssa":
		return formASS
	case "subrip", "srt", "text", "webvtt", "vtt":
		return formTXT
	case "mov_text":
		return formMOV
	case "hdmv_pgs_subtitle", "pgssub":
		return formSUP
	case "dvd_subtitle", "dvdsub", "dvb_subtitle", "dvbsub":
		return formMKS
	}
	return formNone
}

// KindOf says what kind of track a subtitle codec, as ffprobe names it,
// makes.
func KindOf(codec string) Kind { return formOf(codec).kind() }

func (f form) kind() Kind {
	switch f {
	case formASS:
		return Styled
	case formTXT, formMOV:
		return Text
	case formSUP, formMKS:
		return Picture
	}
	return Other
}

// file is the name a track is written under. n is the track's place among
// the film's subtitle tracks, counted from 0, which is also how ffmpeg is
// told which track to read ("0:s:n") and how the rest of the program
// numbers them.
//
// Text tracks are kept as WebVTT, not in the film's own text format.
// WebVTT is the one form browsers show, so the file can be sent as it is;
// one form covers every text format a film can hold; and it is what the
// program has served for these tracks since it first showed subtitles.
func (f form) file(n int) string {
	switch f {
	case formASS:
		return "s" + strconv.Itoa(n) + ".ass"
	case formTXT, formMOV:
		return "t" + strconv.Itoa(n) + ".vtt"
	case formSUP:
		return "p" + strconv.Itoa(n) + ".sup"
	case formMKS:
		return "p" + strconv.Itoa(n) + ".mks"
	}
	return ""
}

// made are the names of what ffmpeg writes for a track: a copy of its
// captions, from which the track's file is then written here (see
// copies.go). For DVD and broadcast pictures the copy is the file.
func (f form) made(n int) []string {
	switch f {
	case formASS:
		return []string{"s" + strconv.Itoa(n) + ".mks"}
	case formTXT:
		return []string{"t" + strconv.Itoa(n) + ".mks"}
	case formMOV:
		return []string{"t" + strconv.Itoa(n) + ".raw", "t" + strconv.Itoa(n) + ".txt"}
	case formSUP, formMKS:
		return []string{"p" + strconv.Itoa(n) + ".mks"}
	}
	return nil
}

// finish writes the file of track n in the working folder from what ffmpeg
// wrote there for it, which has to be there and whole (errNotWhole). It
// returns what the file says about the track. The file is on the disk by
// then and not just on its way there, so that a full disk is found out now.
func (f form) finish(work string, n int) (made facts, err error) {
	path := func(name string) string { return filepath.Join(work, name) }
	from, to := f.made(n), path(f.file(n))
	switch f {
	case formASS:
		made, err = writeStyled(path(from[0]), to)
	case formTXT:
		made, err = writeText(path(from[0]), to)
	case formMOV:
		made, err = writeMovText(path(from[0]), path(from[1]), to)
	case formSUP:
		made, err = writeDisc(path(from[0]), to)
	case formMKS:
		return keepMKS(to)
	}
	if err == nil {
		// The copies are done with. Those of a disc's tracks are as large as
		// the files made from them.
		for _, name := range from {
			os.Remove(path(name))
		}
	}
	return made, err
}

// fontFile is where attachment k of the film is written. Fonts go in a
// folder of their own, so that the program that draws styled subtitles can
// be pointed at it and finds fonts there and nothing else.
func fontFile(k int) string { return "fonts/f" + strconv.Itoa(k) }

// Track is one subtitle track of a film, and what became of it.
type Track struct {
	// N is its place among the film's subtitle tracks, counted from 0.
	N int `json:"n"`
	// Kind is what it is made of, and Codec the format's name as ffprobe
	// gives it.
	Kind  Kind   `json:"kind"`
	Codec string `json:"codec"`
	// Language, Title and the marks are what the film says about the
	// track. They are for showing and choosing, nothing else. The title is
	// any words on one line. The language is in small letters and has the
	// shape of a language's code ("eng", "pt-br"), or is empty: what a film
	// gives as a language is not kept if it is anything else.
	Language        string `json:"language,omitempty"`
	Title           string `json:"title,omitempty"`
	Default         bool   `json:"default,omitempty"`
	Forced          bool   `json:"forced,omitempty"`
	HearingImpaired bool   `json:"hearingImpaired,omitempty"`
	Commentary      bool   `json:"commentary,omitempty"`
	// File is the track's file in the folder ("s0.ass", "t1.vtt",
	// "p2.sup", "p3.mks"), and Size its length in bytes. Both are empty for
	// a track that was not taken out.
	File string `json:"file,omitempty"`
	Size int64  `json:"size,omitempty"`
	// FirstMs is when the track's first caption is shown, or -1 if it has
	// none. Like every time in the files, it is on the film's own clock:
	// the one the converter cuts by, which need not start at zero (see
	// Result.StartMs).
	FirstMs int64 `json:"firstMs"`
	// Width and Height are the size of picture a picture track was made
	// for: its captions are placed, and sized, for a picture that big. For
	// a track that does not say (see PictureFacts) they are worked out from
	// the film's own picture. Both are 0 for the other kinds, and if the
	// film has no picture to go by.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// Done says the whole track was written. It is false for a kind that
	// cannot be taken out, for the tracks beyond the most this package
	// takes from one film, and for a track that is damaged.
	Done bool `json:"done"`
	// Damaged says nothing could be made of the track because of what is in
	// it: ffmpeg could not copy it out, in a reading of the film that was
	// for this track alone, while the film itself could be read to its end;
	// or it is not of the kind it says it is. Such a track has no file.
	// Trying again gives the same unless the film's file changes.
	Damaged bool `json:"damaged,omitempty"`
	// Lost is how many captions of a track that is done are missing from
	// its file, or there only in part, because what the film has of them is
	// not whole. (The captions of DVDs and broadcasts are not looked into.
	// Of those only the ones are counted that have no time, and so are never
	// shown: from the last minute before a TV channel's clock starts over.)
	Lost int `json:"lost,omitempty"`
}

// JumpBaseMs is the moment ffmpeg counts from when it is told where to
// start reading ("-ss") in this track's file. It is not the same for the
// two kinds of file a picture track is kept in: in a ".sup" file ffmpeg
// counts from the first caption, in a ".mks" file from zero. To start
// reading at a moment of the film, give it that moment less this.
func (t Track) JumpBaseMs() int64 {
	if strings.HasSuffix(t.File, ".sup") && t.FirstMs > 0 {
		return t.FirstMs
	}
	return 0
}

// Font is one of the fonts a film brings along for its styled subtitles.
//
// An attachment is kept as a font if its file begins the way the common
// kinds of font file do, or if the film says it is a font, by its name or
// its stated type: there are more kinds of font file than this package
// knows the beginning of, and a file that is no font after all is of no
// use to anyone but does no harm.
type Font struct {
	// K is its place among the film's attachments, counted from 0, as
	// ffmpeg counts them: a cover picture is not one of them to ffmpeg,
	// which shows it as a still picture instead.
	K int `json:"k"`
	// File is where it was written ("fonts/f0"), and Size its length.
	File string `json:"file"`
	Size int64  `json:"size"`
	// Name and Mime are what the film calls it and says it is. The name is
	// for showing only: it is text from the film, and never a file name
	// here.
	Name string `json:"name,omitempty"`
	Mime string `json:"mime,omitempty"`
}

// Result is what one film's folder holds.
type Result struct {
	// DurationMs is how long the film says it is, and StartMs where its own
	// clock starts. Every time in the files is on that clock; a player that
	// counts from the film's start has to take StartMs off.
	DurationMs int64 `json:"durationMs"`
	StartMs    int64 `json:"startMs"`
	// EndMissing says that the film's file ends before the film does, as
	// after a download or a copy that was broken off: it says of itself that
	// it is longer, or its last part has never been filled. (It is the end
	// that is missing nearly always. A file that is too short because bytes
	// are missing from its middle cannot be told from that.) Every track is
	// there as far as the file goes, and one caption may be there in part.
	//
	// It cannot be known of every film. A TV recording (".ts", ".m2ts") or a
	// DVD's file (".vob") that is cut short looks like a shorter one.
	EndMissing bool `json:"endMissing,omitempty"`
	// FileDamaged says that something in the film's file could not be made
	// out when it was read. ffmpeg says so and reads on behind it, and
	// captions that were there may be missing from any of the tracks, or
	// may not: nobody can say. (ffmpeg does not mention everything. Of an MP4
	// it says next to nothing, but there a caption that is not whole is
	// counted as Lost. In a TV recording that lacks some of what was sent it
	// finds nothing odd, nor in a DVD's file with a hole in it, as after
	// copying a scratched disc.)
	FileDamaged bool `json:"fileDamaged,omitempty"`
	// MissingMs is how much of the film is not in its file, or not in a form
	// that can be made out: all the stretches together in which the track
	// that the reading was followed by has nothing, in a film that is
	// FileDamaged. An MKV with a hole in it has that, from a download that
	// never got one of its pieces, or a disk that failed. It is 0 where ffmpeg
	// finds nothing odd (see there), hole or not. It is 0 as well for a film
	// in good order, whatever pauses its sound or its picture make, and for
	// every MP4, which has the times of what is in a hole in another place.
	// (What is missing behind the end of the file is not in this.)
	MissingMs int64 `json:"missingMs,omitempty"`
	// Tracks has every subtitle track of the film, in the film's order,
	// taken out or not.
	Tracks []Track `json:"tracks"`
	// Fonts has every font that was written.
	Fonts []Font `json:"fonts"`
	// FontsLeftOut is how many attachments that may be fonts are not among
	// them, because the film has more of them, or larger ones, than this
	// package takes from one film. (Or one could not be written whole.) It
	// is 0 for every film anyone has made in earnest. With a font missing,
	// styled subtitles are drawn with another in its place.
	FontsLeftOut int `json:"fontsLeftOut,omitempty"`
}

// Track returns subtitle track n of the film.
func (r Result) Track(n int) (Track, bool) {
	if n < 0 || n >= len(r.Tracks) {
		return Track{}, false
	}
	return r.Tracks[n], true
}

// The most that is taken from one film. Real films stay far below all of
// these: a disc copy with every language has some thirty tracks, and a
// heavily styled show some dozens of fonts. The numbers of both are limited
// so that the command line stays within what Windows accepts whatever a file
// claims to hold.
//
// The size of the fonts is limited because the program that draws styled
// subtitles reads every font in the folder, whole, each time it is started,
// and that is at every jump in the film. The largest fonts there are, with
// all the characters of Chinese, Japanese and Korean in all their
// thicknesses, take some 150 MB; one thickness of one language takes 10 to
// 20.
const (
	maxTracks    = 100
	maxFonts     = 300
	maxFontBytes = 200 << 20 // one font
	maxFontsSum  = 600 << 20 // all of them together
)

// fontFits says whether a font of this size is taken, beside others that are
// this large together.
func fontFits(size, together int64) bool {
	return size <= maxFontBytes && together+size <= maxFontsSum
}

// attachment is something a film carries that is neither picture, sound
// nor subtitle. Fonts are the ones that matter; cover pictures are common.
type attachment struct {
	name, mime string
	size       int64 // 0 if it is not known
}

// claimsFont says the film calls this attachment a font, by its name or by
// its stated type.
func (a attachment) claimsFont() bool {
	switch strings.ToLower(path.Ext(a.name)) {
	case ".ttf", ".otf", ".ttc", ".otc", ".woff", ".woff2", ".pfb", ".pfa":
		return true
	}
	m := strings.ToLower(a.mime)
	return strings.Contains(m, "font") || strings.Contains(m, "truetype") || strings.Contains(m, "opentype")
}

// mayBeFont says the attachment is worth writing out to look at: it claims
// to be a font, or does not say what it is.
func (a attachment) mayBeFont() bool {
	if a.claimsFont() {
		return true
	}
	m := strings.ToLower(strings.TrimSpace(a.mime))
	return m == "" || m == "application/octet-stream" || m == "binary/octet-stream"
}

// looksLikeFont says whether a file begins the way font files do.
func looksLikeFont(head []byte) bool {
	if len(head) < 4 {
		return false
	}
	switch string(head[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "ttcf", "true", "typ1", "wOFF", "wOF2":
		return true
	}
	return false
}

// clock is the track whose times say how far through the film ffmpeg has
// read: one of its sound tracks, or its picture. The zero value is none.
type clock struct {
	kind  clockKind
	track int // its place among the film's tracks of that kind
	// lengthMs is how long it is, or 0 if the film does not say.
	lengthMs int64
}

type clockKind int

const (
	clockNone clockKind = iota
	clockSound
	clockPicture
)

// gapMs is how far apart two pieces of the track can be without anything
// being missing between them. Sound does not pause: silence is sound too. A
// picture may stand still for a while, in a film that was put together from
// photographs or off a PC's screen, and then has no pieces either.
func (c clock) gapMs() int64 {
	if c.kind == clockSound {
		return 2000
	}
	return 15000
}

// maxHoleMs is the longest stretch that is taken for film that is missing.
// What is longer than an hour is a clock that was set anew: where two TV
// recordings were put one behind the other in one file, the clock jumps from
// the one evening to the other, and nothing is missing.
const maxHoleMs = 3600 * 1000

// clocksOf puts the tracks that a film can be followed by in order, the
// best first.
//
// The sound is preferred. In an MP4 file ffmpeg passes over the tracks it
// is not asked for where it can, and the sound is a small part of the file
// where the picture is nearly all of it: of an MP4 at 30 Mbit/s it read a
// quarter when following the sound and all of it when following the
// picture. (At 4 Mbit/s it read all of it either way, as it does of an MKV
// file or a TV recording.)
//
// But the sound has to be of a sort that comes in a hundred pieces a
// second or fewer, as most do. ffmpeg spends a little time on every piece
// it passes on, and the lossless sound of Blu-ray discs (TrueHD) comes in
// 1,200 a second: twenty minutes of film took ten to thirty seconds to
// follow by such sound and a third of a second by the picture. With sound
// like that, or of a sort not listed here, the picture is used if there is
// one.
//
// And it has to last as long as the film, as near as the film says: a
// second sound track can be a few minutes of something else. Of several the
// longest is taken. lengthMs is how long the film is (see lengthOfFilm).
//
// A track that ffprobe could find out nothing about is no use at all:
// ffmpeg refuses to copy it. A recording can announce a sound track that is
// then never sent.
func clocksOf(streams []stream, lengthMs int64) (list []clock) {
	var sound, steady, picture []clock
	sounds, pictures := 0, 0
	for _, s := range streams {
		c := clock{lengthMs: s.lengthMs()}
		switch {
		case s.CodecType == "audio":
			c.kind, c.track = clockSound, sounds
			sounds++
			if s.SampleRate == "0" || s.CodecName == "" {
				continue
			}
			if steadySound[s.CodecName] && (c.lengthMs <= 0 || c.lengthMs >= lengthMs/10*9) {
				steady = append(steady, c)
			} else {
				sound = append(sound, c)
			}
		// A cover picture is kept as a "video" of one frame; it has no times
		// to go by.
		case s.CodecType == "video" && s.Disposition["attached_pic"] != 1:
			c.kind, c.track = clockPicture, pictures
			pictures++
			if s.Width != nil && *s.Width == 0 || s.CodecName == "" {
				continue
			}
			picture = append(picture, c)
		}
	}
	longestFirst := func(list []clock) {
		sort.SliceStable(list, func(i, j int) bool { return list[i].lengthMs > list[j].lengthMs })
	}
	longestFirst(steady)
	longestFirst(sound)
	return append(append(steady, picture...), sound...)
}

// steadySound lists the sound codecs, as ffprobe names them, that come in
// a hundred pieces a second or fewer.
var steadySound = map[string]bool{"ac3": true, "eac3": true, "aac": true, "mp3": true, "mp2": true, "opus": true,
	"vorbis": true, "flac": true, "dts": true, "alac": true}

// lengthOfFilm is how long there is something to see or to hear in a film
// that says it is saidMs long.
//
// What a film says is the length of its longest track of whatever kind. One
// stray caption far past the end makes that hours too long, and one that
// does not say when it goes makes it weeks. So the longest of its pictures
// and its sounds is gone by, if each of them says how long it is. (That is
// never taken to be more than what the film says. Such notes can be left
// over from a longer film that this one was cut out of.)
func lengthOfFilm(streams []stream, saidMs int64) int64 {
	var longest int64
	for _, s := range streams {
		if s.CodecType != "audio" && s.CodecType != "video" || s.Disposition["attached_pic"] == 1 {
			continue
		}
		ms := s.lengthMs()
		if ms <= 0 {
			return saidMs
		}
		longest = max(longest, ms)
	}
	if longest == 0 || saidMs > 0 && saidMs < longest {
		return saidMs
	}
	return longest
}

// inventory is what is known about a file before it is read through.
type inventory struct {
	// format is what kind of file it is, as ffmpeg names it. One name can
	// stand for several kinds ("mov,mp4,m4a,3gp,3g2,mj2", "matroska,webm").
	format string
	// durationMs is how long the film says it is, and lengthMs how long it is
	// taken to be, for everything that goes by that (see lengthOfFilm).
	durationMs, lengthMs int64
	startMs              int64
	width, height        int     // of its picture, as it is stored; 0 if it has none
	clocks               []clock // what the reading can be followed by, the best first
	tracks               []Track
	attachments          []attachment
}

// isMP4 says whether the file is of the MP4 and QuickTime kind.
func (f inventory) isMP4() bool { return slices.Contains(strings.Split(f.format, ","), "mp4") }

// inspect asks ffprobe what subtitle tracks and attachments a file has.
// The path is one argument, after fixed options.
func inspect(ctx context.Context, wait patience, ffprobe, file string) (inventory, error) {
	if ffprobe == "" {
		return inventory{}, errors.New("ffprobe is not available")
	}
	out, err := inTime(ctx, wait.look, func(ctx context.Context) ([]byte, error) {
		cmd := exec.CommandContext(ctx, ffprobe, append([]string{"-v", "error", "-print_format", "json",
			"-show_entries", "format=format_name,start_time,duration:stream=codec_type,codec_name,sample_rate,width,height,duration,extradata_size:stream_tags:stream_disposition"}, onefile.Film(file)...)...)
		hideWindow(cmd)
		cmd.WaitDelay = wait.stop
		out, err := cmd.Output()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return out, err
	})
	switch {
	case ctx.Err() != nil:
		return inventory{}, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return inventory{}, fmt.Errorf("%w: ffprobe could not say what is in it within %v", ErrNotReadThrough, wait.look)
	case err != nil:
		var exit *exec.ExitError
		words := ""
		if errors.As(err, &exit) {
			words = " " + strings.TrimSpace(pathless(string(exit.Stderr), file))
		}
		return inventory{}, fmt.Errorf("the film could not be inspected: %w%s", err, words)
	}
	return parseInspection(out)
}

// stream is what ffprobe says about one track of a film. What it does not
// say is empty.
type stream struct {
	CodecType     string            `json:"codec_type"`
	CodecName     string            `json:"codec_name"`
	SampleRate    string            `json:"sample_rate"`
	Width         *int              `json:"width"`
	Height        *int              `json:"height"`
	Duration      string            `json:"duration"`
	ExtradataSize int64             `json:"extradata_size"` // for an attachment, its size
	Tags          map[string]string `json:"tags"`
	Disposition   map[string]int    `json:"disposition"`
}

// lengthMs is how long the track is, or 0 if the film does not say. An MKV
// file says it in a note beside the track ("DURATION": "01:30:00.500000000")
// and not where other files do.
func (s stream) lengthMs() int64 {
	if ms := seconds(s.Duration); ms > 0 {
		return ms
	}
	parts := strings.Split(tag(s.Tags, "duration"), ":")
	if len(parts) != 3 {
		return 0
	}
	h, err1 := strconv.ParseInt(parts[0], 10, 32)
	m, err2 := strconv.ParseInt(parts[1], 10, 32)
	if err1 != nil || err2 != nil || h < 0 || m < 0 {
		return 0
	}
	return (h*60+m)*60000 + seconds(parts[2])
}

// parseInspection reads ffprobe's answer.
func parseInspection(out []byte) (inventory, error) {
	var raw struct {
		Format struct {
			Name      string `json:"format_name"`
			StartTime string `json:"start_time"`
			Duration  string `json:"duration"`
		} `json:"format"`
		Streams []stream `json:"streams"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return inventory{}, fmt.Errorf("the film could not be inspected: %w", err)
	}
	f := inventory{format: raw.Format.Name, durationMs: seconds(raw.Format.Duration), startMs: seconds(raw.Format.StartTime)}
	f.lengthMs = lengthOfFilm(raw.Streams, f.durationMs)
	f.clocks = clocksOf(raw.Streams, f.lengthMs)
	for _, s := range raw.Streams {
		switch s.CodecType {
		case "video":
			if f.width == 0 && s.Disposition["attached_pic"] != 1 && s.Width != nil && s.Height != nil && *s.Width > 0 && *s.Height > 0 {
				f.width, f.height = *s.Width, *s.Height
			}
		case "subtitle":
			title := tag(s.Tags, "title")
			f.tracks = append(f.tracks, Track{
				N: len(f.tracks), Kind: KindOf(s.CodecName), Codec: s.CodecName,
				Language: language(tag(s.Tags, "language")), Title: clip(title),
				Default: s.Disposition["default"] == 1, Forced: s.Disposition["forced"] == 1,
				HearingImpaired: s.Disposition["hearing_impaired"] == 1,
				Commentary:      s.Disposition["comment"] == 1 || strings.Contains(strings.ToLower(title), "commentary"),
				FirstMs:         -1,
			})
		case "attachment":
			f.attachments = append(f.attachments, attachment{name: tag(s.Tags, "filename"), mime: tag(s.Tags, "mimetype"), size: s.ExtradataSize})
		}
	}
	return f, nil
}

// seconds reads a time as ffprobe prints it ("6.023000") as milliseconds.
func seconds(s string) int64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v != v || v > 1e12 || v < -1e12 {
		return 0
	}
	if v < 0 {
		return int64(v*1000 - 0.5)
	}
	return int64(v*1000 + 0.5)
}

func tag(tags map[string]string, key string) string {
	for k, v := range tags {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}
