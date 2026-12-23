// Package onefile says how ffmpeg and ffprobe are told to read a file, so
// that they open that one file and nothing else.
//
// Films come from anywhere, and the two helpers go by what is in a file, not
// by what it is called. Several kinds of file are nothing but a list of other
// files to read: a playlist, the description of a stream, a list of parts. So
// a few lines of text called "Some Film (2015).mp4" had ffprobe open whatever
// they named, another file on this PC or an address on the network, and the
// program showed that as the film. The same went for a few lines called
// "Some Film (2015).srt", whose words were then shown as the subtitles.
//
// The helpers are therefore told two things before the name of any file:
//
//   - The kinds of file they may take it for. Every kind on the lists below
//     holds all it has inside itself. A file of any other kind is refused
//     before anything it names is opened.
//   - The one way they may open anything: as a file. Not as an address.
//
// What to know before adding a kind to a list: does ffmpeg, when it reads
// that kind, ever open a file that the first one names? If so it must not be
// there. One kind that is there can name others: a QuickTime film may say
// that its picture is kept in another file. ffmpeg leaves that alone unless
// it is asked not to ("-enable_drefs"), which nothing here does; the test
// watches that it stays so.
//
// This is not for a film's name alone. Whatever starts a helper on a file
// takes its options from here, and the test looks through the program's code
// for a place that does not.
package onefile

import (
	"path/filepath"
	"strings"
)

// films are the kinds a film may be, by ffmpeg's names for them: what is
// found under the endings that the library takes. Plenty of files carry the
// ending of another kind, so each is taken under every ending.
var films = []string{
	"mov",        // .mp4, .m4v and .mov: all three are one kind to ffmpeg
	"matroska",   // .mkv and .webm
	"avi",        // .avi
	"srt", "ass", // no films: subtitles inside an .avi, which ffmpeg opens as a file within the file
	"mpegts",    // .ts and .m2ts
	"asf",       // .wmv
	"mpeg",      // .mpg and .mpeg
	"mpegvideo", // the same two endings, on a picture without sound that nothing is wrapped around
	"m4v",       // the like of it under .m4v
	"flv",       // Flash video, which has no ending here, but was handed out as .mp4 for years
}

// captions are the kinds a file of subtitles beside a film may be: what is
// found under .srt, .vtt, .ass, .ssa and .sub. The last of these endings is
// shared by five kinds.
var captions = []string{"srt", "webvtt", "ass", "microdvd", "subviewer", "subviewer1", "mpsub", "mpl2", "vplayer"}

// drawn are the kinds this program keeps a film's drawn subtitles as, once
// it has copied them out of the film (see package subs).
var drawn = []string{"sup", "matroska"}

// Film is what ffmpeg and ffprobe are told in order to read the film at
// path: the options that go before the name, "-i", and the name. Options of
// one's own that are about this input go before them.
func Film(path string) []string { return only(films, "file", named(path)) }

// Captions is the same for a file of subtitles that lies beside a film.
func Captions(path string) []string { return only(captions, "file", named(path)) }

// CaptionText is the same for the text of such a file, when the program has
// read the file itself and hands the text over on the helper's standard
// input.
func CaptionText() []string { return only(captions, "pipe", "pipe:0") }

// Drawn is the same for a track of drawn subtitles that this program has
// copied out of a film.
func Drawn(path string) []string { return only(drawn, "file", named(path)) }

func only(kinds []string, way, name string) []string {
	return []string{"-protocol_whitelist", way, "-format_whitelist", strings.Join(kinds, ","), "-i", name}
}

// named gives a file's name in a form that can only be a file's name. ffmpeg
// takes what comes before a colon for a way of opening things, as in
// "http:". A full path never begins like that; any other is told to be a
// file's. It then still counts from the folder the helper is started in.
func named(path string) string {
	// A path with a drive's letter is a full one, and left as it is on every
	// system, so that what Windows is told can be tested anywhere.
	drive := len(path) > 2 && path[1] == ':' && (path[2] == '\\' || path[2] == '/')
	if drive || filepath.IsAbs(path) {
		return path
	}
	return "file:" + path
}
