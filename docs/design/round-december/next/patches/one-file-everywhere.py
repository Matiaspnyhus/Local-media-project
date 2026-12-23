#!/usr/bin/env python3
"""Has every place that starts ffmpeg or ffprobe on a file take its input
options from internal/onefile (branch prog/household), so that a film can
have the helpers open nothing but itself.

    python3 -I one-file-everywhere.py <root of the repository>

Works on any of the branches of 23 December and on their merge, as long as
internal/onefile is in the tree. Everything is looked up first: if one place
is not found, nothing is written and the place is named. Running it twice
does no harm (places already changed are left alone).
"""
import os, re, sys

root = sys.argv[1]
MOD = '"github.com/Matiaspnyhus/Local-media-project/internal/onefile"'
files, missing = {}, []


def read(name):
    if name not in files:
        with open(os.path.join(root, name), encoding='utf-8', newline='') as f:
            files[name] = f.read()
    return files[name]


def edit(name, what, pattern, put, count=1, done=None):
    s = read(name)
    if done and re.search(done, s):
        print(f'{name}: {what}: already so')
        return
    s, n = re.subn(pattern, put, s)
    if n != count:
        missing.append(f'{name}: {what}: found {n} times, want {count}')
        return
    files[name] = s
    print(f'{name}: {what}')


def need_import(name, path=MOD):
    s = read(name)
    if path in s:
        return
    m = re.search(r'import \((.*?)\n\)', s, re.S)
    lines = m.group(1).split('\n')
    if '/' in path.strip('"').split('/')[0] or '.' in path.split('/')[0]:  # one of the project's own
        own = [i for i, l in enumerate(lines) if 'Matiaspnyhus' in l]
        if own:
            at = next((i for i in own if lines[i].strip() > path), own[-1] + 1)
            lines.insert(at, '\t' + path)
        else:
            lines += ['', '\t' + path]
    else:  # the standard library's: in the first block, in order
        end = next((i for i, l in enumerate(lines) if i > 0 and not l.strip()), len(lines))
        at = next((i for i in range(1, end) if lines[i].strip() > path), end)
        lines.insert(at, '\t' + path)
    files[name] = s[:m.start(1)] + '\n'.join(lines) + s[m.end(1):]


# 1. The converter's two command lines. Whatever stands before "-i" in that
# line stays before it, whatever stands after it after it.
def film(m):
    before, after = (m.group(1) or '').rstrip(', '), (m.group(3) or '').strip()
    out = f'\n\ta = append(a, {before})' if before else ''
    return out + ('\n\ta = append(append(a, onefile.Film(spec.Path)...), ' + after + ')\n' if after else '\n\ta = append(a, onefile.Film(spec.Path)...)\n')


for name in ('internal/hls/hls.go', 'internal/hls/convert.go'):
    edit(name, 'the converter\'s input', r'\n\ta = append\(a, ((?:[^\n]*, )?)"-i", spec\.Path(, ([^\n]*))?\)\n', film, done=r'onefile\.Film\(spec\.Path\)')
    need_import(name)

# 2. Looking a film over.
edit('internal/hls/facts.go', 'look', r'append\(append\(\[\]string\{"-v", "error", "-select_streams", tracks\}, a\.\.\.\), "-of", "json", path\)\.\.\.\)',
     'slices.Concat([]string{"-v", "error", "-select_streams", tracks}, a, []string{"-of", "json"}, onefile.Film(path))...)', done=r'onefile\.Film\(path\)')
need_import('internal/hls/facts.go')
need_import('internal/hls/facts.go', '"slices"')
edit('internal/hls/grid.go', 'clockStart', r'exec\.CommandContext\(ctx, ffprobe, ("-v", "error", "-select_streams", "v:0", "-read_intervals", "%\+#1",\n[^\n]*?"default=noprint_wrappers=1"), path\)',
     r'exec.CommandContext(ctx, ffprobe, append([]string{\1}, onefile.Film(path)...)...)', done=r'wrappers=1"\}, onefile\.Film\(path\)')
edit('internal/hls/grid.go', 'keyFrames', r'\tcmd := exec\.CommandContext\(ctx, ffprobe, append\(a, ([^\n]*?"csv=p=0"), path\)\.\.\.\)',
     r'\ta = append(append(a, \1), onefile.Film(path)...)\n\tcmd := exec.CommandContext(ctx, ffprobe, a...)', done=r'"csv=p=0"\), onefile\.Film\(path\)')
need_import('internal/hls/grid.go')

# 3. Subtitles.
edit('internal/subs/extract.go', 'job.args', r'a = append\(a, "-copyts", "-i", film\)', 'a = append(append(a, "-copyts"), onefile.Film(film)...)', done=r'onefile\.Film\(film\)')
need_import('internal/subs/extract.go')
edit('internal/subs/subs.go', 'inspect', r'exec\.CommandContext\(ctx, ffprobe, ("-v", "error", "-print_format", "json",\n[^\n]*?), "-i", file\)',
     r'exec.CommandContext(ctx, ffprobe, append([]string{\1}, onefile.Film(file)...)...)', done=r'onefile\.Film\(file\)')
need_import('internal/subs/subs.go')
H = 'internal/server/helpers.go'
if 'onefile.' in read(H):
    print(f'{H}: runSubtitleJob: already so')
else:
    edit(H, 'runSubtitleJob: the film', r'\n\tfrom := path\n', '\n\tfrom := onefile.Film(path)\n')
    edit(H, 'runSubtitleJob: a file beside it', r'\n\tif beside \{\n\t\tif text = twoByteText\(path\); text != nil \{\n\t\t\tfrom = "pipe:0"\n',
         '\n\tif beside {\n\t\tfrom = onefile.Captions(path)\n\t\tif text = twoByteText(path); text != nil {\n\t\t\tfrom = onefile.CaptionText()\n')
    edit(H, 'runSubtitleJob: the command', r'\tcmd := exec\.CommandContext\(ctx, s\.ffmpeg, ("-hide_banner", "-nostdin", "-loglevel", "error", "-sub_charenc_mode", "ignore"), "-i", from,\n\t\t("-map", [^\n]*"pipe:1")\)\n',
         r'\ta := append([]string{\1}, from...)' + '\n' + r'\tcmd := exec.CommandContext(ctx, s.ffmpeg, append(a, \2)...)' + '\n')
    need_import(H)

# 4. The tests that hold a whole command line.
T = 'internal/hls/convert_test.go'
s, n = re.subn(r'-i film\.mkv"', '" + strings.Join(onefile.Film("film.mkv"), " ")', read(T))
s, m = re.subn(r'-i film\.mkv ', '" + strings.Join(onefile.Film("film.mkv"), " ") + " ', s)
if n + m == 2:
    files[T] = s
    need_import(T)
    print(f'{T}: the two command lines')
elif 'onefile.Film("film.mkv")' in s:
    print(f'{T}: already so')
else:
    missing.append(f'{T}: the two command lines: found {n + m} times, want 2')
T = 'internal/subs/extract_test.go'
edit(T, 'a comma is plain too', re.escape('regexp.MustCompile(`^[A-Za-z0-9_.:/-]+$`)'), lambda m: 'regexp.MustCompile(`^[A-Za-z0-9_.,:/-]+$`)', done=re.escape('[A-Za-z0-9_.,:/-]'))
edit(T, 'what comes before the film', re.escape(r'"\x00-copyts\x00-i\x00"'), lambda m: r'"\x00-copyts\x00-protocol_whitelist\x00file\x00-format_whitelist\x00"', done=re.escape(r'\x00-copyts\x00-protocol_whitelist'))
edit(T, 'drawn subtitles alone come in a film\'s file', r'\n\tdir, res, percents := extracted\(t, tl, written\(t, "alone\.sup", whole\)\)\n',
     lambda m: '\n\tfilm := filepath.Join(t.TempDir(), "alone.mkv")\n\tmade(t, tl, "-copyts", "-i", written(t, "alone.sup", whole), "-map", "0", "-c", "copy", film)\n\tdir, res, percents := extracted(t, tl, film)\n', done=r'"alone\.mkv"')

# 5. The places that waited go off the list in the test that looks for them.
T = 'internal/onefile/onefile_test.go'
s = read(T)
if '"to be changed"' in s:
    s = re.sub(r'\n\t\t// These wait until [^\n]*', '', s)
    s, n = re.subn(r'\n\t\t"internal/[a-z/]+\.go": +"to be changed",', '', s)
    files[T] = s
    print(f'{T}: {n} places go off the list')

# 6. The same trick with a file of subtitles beside a film, asked for the way
# a page asks for it.
T = 'internal/server/one_file_test.go'
if not os.path.exists(os.path.join(root, T)):
    files[T] = '''package server

import (
	"strings"
	"testing"
)

// A file of subtitles that is only a list of other files shows nothing of
// them: it is a file that could not be read (see package onefile).
func TestSubtitlesBesideAFilmCannotPointElsewhere(t *testing.T) {
	ffmpeg := needFFmpeg(t)
	e := filmWith(t, []string{`0,'video','h264',1,0,0,0,'',''`, `1,'audio','aac',1,0,0,0,'eng',''`}, map[string]string{
		"Track Film (2019).no.ass": "ffconcat version 1.0\\nfile Other.srt\\n",
		"Track Film (2019).en.ass": styled(readCaptions),
		"Other.srt":                "1\\n00:00:01,000 --> 00:00:02,000\\nWords of another file\\n\\n",
	})
	e.s.ffmpeg = ffmpeg
	asked := 0
	for _, s := range e.play(t).Subtitles {
		w := e.do("GET", s.URL, remote, e.c, nil)
		switch s.Language {
		case "no":
			if asked++; w.Code == 200 || strings.Contains(w.Body.String(), "another file") {
				t.Errorf("the list of other files: answered %d with\\n%s", w.Code, w.Body)
			}
		case "en": // a real one, to see that this is the way they are asked for
			if asked++; w.Code != 200 || len(lacking(w.Body.String(), readCaptions)) > 0 {
				t.Errorf("the real one: answered %d with\\n%s", w.Code, w.Body)
			}
		}
	}
	if asked != 2 {
		t.Errorf("%d of the two files were offered", asked)
	}
}
'''
    print(f'{T}: new')

if missing:
    sys.exit('Nothing was written. Not found:\n  ' + '\n  '.join(missing))
for name, s in files.items():
    with open(os.path.join(root, name), 'w', encoding='utf-8', newline='') as f:
        f.write(s)
print('Now: gofmt -l internal; go vet ./...; go test ./internal/onefile ./internal/hls ./internal/subs ./internal/server')
