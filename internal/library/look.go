package library

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A look goes through one library folder and brings the database in line
// with it.
//
//   - A new file becomes a film or an episode, recognised from its path.
//   - A file that has disappeared is marked missing, not forgotten, so what
//     was watched of it is still known should it come back.
//   - A file that was renamed or moved, also from one library folder to
//     another, keeps its item, and so stays watched. A file is known by its
//     content (see Fingerprint), not only by its name.
//   - A second file with the same content is another copy of that film.
//   - What could not be read is left as it was: a drive that is away or
//     drops out in the middle says nothing about the films on it.
//
// It has two halves. First everything on the drive is read, which takes as
// long as the drive takes (this file). Only then is the database held for
// writing (store.go), and from then on nothing is read from a drive any
// more: while the database is held, nobody can sign in or save their place.

// ScanResult summarises one look.
type ScanResult struct {
	Added   int `json:"added"`
	Moved   int `json:"moved"`
	Missing int `json:"missing"` // files that were there at the last look
	Total   int `json:"total"`

	// LeftOut names the files whose name could not be read by the program
	// (a fault of the program's, not of the file's). They are for the log.
	LeftOut []string `json:"-"`
	// Away says why the folder could not be looked through (see Folder),
	// and is "" when it could.
	Away string `json:"-"`
	// Unread is how many known files are in folders below it that could
	// not be read.
	Unread int `json:"-"`
	// Unsettled says that a file was still being written, or had been a
	// moment ago.
	Unsettled bool `json:"-"`

	lost, taken []string // files newly missing, and files that were moved here from another library folder
}

// Add puts the result for another library folder to this one. A film that
// was moved from the one to the other is not also missing.
func (r *ScanResult) Add(o ScanResult) {
	r.Added += o.Added
	r.Moved += o.Moved
	r.Total += o.Total
	r.LeftOut = append(r.LeftOut, o.LeftOut...)
	r.Unread += o.Unread
	r.Unsettled = r.Unsettled || o.Unsettled
	r.lost, r.taken = append(r.lost, o.lost...), append(r.taken, o.taken...)
	taken := map[string]bool{}
	for _, id := range r.taken {
		taken[id] = true
	}
	r.Missing = 0
	for _, id := range r.lost {
		if !taken[id] {
			r.Missing++
		}
	}
}

// entry is a file as the database knows it, with what a look makes of it.
type entry struct {
	id, version, item, lib, rel string
	at                          stamp  // the size and date it was last seen with
	print                       string // its fingerprint, "" if it has none
	printed                     bool   // that is the fingerprint of the file as it was last seen
	missing, away               bool

	seen    bool     // there is a file under its path
	now     stamp    // with this size and date (also for one that is replaced, see below)
	reprint *printed // and this fingerprint, if it was taken in this look
	unknown bool     // whether there is one could not be found out (nor for one whose folder is away)
	gone    bool     // there is none any more (for another library folder: known only where it was asked)
	moving  bool     // its file has turned up elsewhere
	// (For another library folder:) there is another file in its place,
	// which will be looked at when that folder is.
	replaced bool
	named    *info // what its name says

	// What it has become when all of the drive has been read.
	changed bool // its path or its content is another than before
	renewed bool // its content is: it was not known before
	fresh   bool // it is new
	back    bool // it was missing before
	dropped bool // its place has been taken by another
	was     info // what the name said that it had before it was moved
}

func (e *entry) name() info {
	if e.named == nil {
		i, _ := recognise(e.rel)
		e.named = &i
	}
	return *e.named
}

// there reports whether the entry can be counted on: its file is where it
// should be, as far as is known. One whose drive is away counts.
func (e *entry) there() bool {
	return !e.dropped && !e.moving && !e.gone && (e.seen || !e.missing)
}

// left reports whether the file of an entry is known to be no longer where
// it was, so that it may be what has turned up elsewhere.
func (e *entry) left() bool {
	switch {
	case e.moving || e.dropped:
		return false
	case e.unknown: // now; but it may have been gone before
		return e.missing
	case e.seen: // there is a file, but is it still the same one?
		return e.now.size != e.at.size || e.reprint != nil && e.reprint.err == nil && e.reprint.print != e.print
	}
	return e.missing || e.gone
}

// spot is a path whose content is new there: a file that was not known, or
// one whose size or date has changed.
type spot struct {
	rel   string
	at    stamp
	name  info
	own   *entry   // the entry that has this path; nil for a file that was not known
	print *printed // nil when it was not taken
	from  *entry   // the entry whose file this is: it was moved here
	over  *entry   // the entry that had this path until now, and has no other
	entry *entry   // the one for this path after the look
	other bool     // the entry stays, but its content is certainly not what it was
	old   printed  // and this is what it was
	left  string   // the library folder (its path) that it was moved from, if there may be more to find there: another file in its place, or the one that was there after all
	at0   string   // where it was there
	swap  bool     // and what is there now is the one that was here: the two have changed places
}

func (s *spot) fingerprint() string {
	if s.print == nil || s.print.err != nil {
		return ""
	}
	return s.print.print
}

// takes notes that the file of an entry has moved to this path.
func (s *spot) takes(e *entry) { s.from, e.moving = e, true }

// closer reports whether e is more likely than o to be what was moved here,
// if both had the same content: from this library folder rather than
// another, there until just now, and with the same name.
func (s *spot) closer(e, o *entry, lib string) bool {
	points := func(e *entry) (n int) {
		if e.lib == lib {
			n += 4
		}
		if !e.missing {
			n += 2
		}
		if path.Base(e.rel) == path.Base(s.rel) {
			n++
		}
		return n
	}
	if a, b := points(e), points(o); a != b {
		return a > b
	}
	return e.rel < o.rel
}

type look struct {
	ctx     context.Context
	d       *sql.DB
	folder  *Folder
	folders map[string]*Folder
	found   *found
	entries map[string]*entry // this library folder's, by path
	others  []*entry          // those of the other library folders, read only when something has changed
	spots   []*spot
	lost    []*entry // no longer there, including those that were missing before
	kept    []kept   // what was watched of files that have left the library
	res     ScanResult

	keptFor map[string][]kept // the same by fingerprint, and by where the file was
}

// Scan looks through one library folder. See Look.
func Scan(d *sql.DB, libraryID string) (ScanResult, error) {
	return Look(context.Background(), d, libraryID)
}

// ErrTakenOut is what Look says of a library folder that is one no longer.
var ErrTakenOut = fmt.Errorf("that library folder has been taken out: %w", sql.ErrNoRows)

// Look looks through one library folder. A folder that cannot be reached is
// not an error: the result says so, and everything stays as it was, apart
// from the note that it cannot be reached now.
func Look(ctx context.Context, d *sql.DB, libraryID string) (ScanResult, error) {
	folders, err := folderRows(d)
	if err != nil {
		return ScanResult{}, err
	}
	l := &look{ctx: ctx, d: d, folders: folders, folder: folders[libraryID]}
	if l.folder == nil {
		return ScanResult{}, ErrTakenOut
	}
	list, err := entriesWhere(d, `f.library_id=?`, libraryID)
	if err != nil {
		return ScanResult{}, err
	}
	l.entries = make(map[string]*entry, len(list))
	filled := false
	for _, e := range list {
		l.entries[e.rel] = e
		filled = filled || !e.missing
	}

	why, err := l.folder.locate(ctx, d, folders, true, func() ([]*entry, error) { return list, nil })
	if err != nil {
		return ScanResult{}, err
	}
	if why == "" {
		root, own := l.folder.Path, ownFolder(d)
		l.found, err = patiently(ctx, root, drivePatience, func(ctx context.Context, beat func()) (*found, error) {
			return walk(ctx, beat, root, own)
		})
		if ctx.Err() != nil {
			return ScanResult{}, ctx.Err()
		}
		why = whyAway(err)
		if why == "" && !l.found.anything && filled {
			// A folder that had films in it and now holds nothing at all is
			// far more often one whose drive is not connected (what is left
			// is the empty folder the drive appears in) than one that
			// somebody has emptied by hand. Unless all of them have turned
			// up in the other library folders.
			moved, err := allElsewhere(d, libraryID, list)
			if err != nil {
				return ScanResult{}, err
			}
			if !moved {
				why = Emptied
			}
		}
	}
	if why == "" {
		for _, step := range []func() error{l.compare, l.match, l.store} {
			if err = step(); err != nil {
				break
			}
		}
		if err == nil {
			return l.res, nil
		}
		if why = lostDrive(err); why == "" {
			return ScanResult{}, err
		}
	}
	return ScanResult{Away: why}, l.folder.setAway(d, why)
}

// errDrive wraps the error of a drive that could be read when the look
// began and drops out before its end.
type errDrive struct{ error }

func lostDrive(err error) string {
	var drive errDrive
	if errors.As(err, &drive) {
		return whyAway(drive.error)
	}
	if errors.Is(err, ErrSilent) {
		return Silent
	}
	return ""
}

// allElsewhere reports whether all files of a library folder are to be
// found in the others.
func allElsewhere(d *sql.DB, libraryID string, list []*entry) (bool, error) {
	others, err := entriesWhere(d, `f.library_id<>? AND f.missing=0 AND f.away=0`, libraryID)
	if err != nil {
		return false, err
	}
	type content struct {
		print string
		at    stamp // without a fingerprint
	}
	is := func(e *entry, byDate bool) content {
		if e.print == "" || byDate {
			return content{at: e.at}
		}
		return content{print: e.print}
	}
	have := map[content]bool{}
	for _, e := range others {
		have[is(e, false)], have[is(e, true)] = true, true
	}
	for _, e := range list {
		if !e.missing && !have[is(e, false)] {
			return false, nil
		}
	}
	return true, nil
}

func entriesWhere(q queryer, where string, args ...any) ([]*entry, error) {
	rows, err := q.Query(`SELECT f.id, f.version_id, v.item_id, f.library_id, f.rel_path, f.size, f.mtime, f.fingerprint,
		f.print_size=f.size AND f.print_mtime=f.mtime, f.missing, f.away FROM files f JOIN versions v ON v.id=f.version_id WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*entry
	for rows.Next() {
		e := &entry{}
		if err := rows.Scan(&e.id, &e.version, &e.item, &e.lib, &e.rel, &e.at.size, &e.at.mtime, &e.print, &e.printed, &e.missing, &e.away); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// compare holds what was found on the disk against what is known.
func (l *look) compare() error {
	for rel, at := range l.found.files {
		e := l.entries[rel]
		if e == nil {
			i, ok := recognise(rel)
			if !ok {
				l.res.LeftOut = append(l.res.LeftOut, path.Base(rel))
				continue
			}
			l.spots = append(l.spots, &spot{rel: rel, at: at, name: i})
		} else if e.seen, e.now = true, at; e.now != e.at {
			l.spots = append(l.spots, &spot{rel: rel, at: at, name: e.name(), own: e})
		}
	}
	slices.SortFunc(l.spots, func(a, b *spot) int { return cmp.Compare(a.rel, b.rel) })
	slices.Sort(l.res.LeftOut)
	l.res.Total = len(l.found.files) - len(l.res.LeftOut)
	for _, s := range l.spots {
		l.res.Unsettled = l.res.Unsettled || s.at.within(60)
	}
	news := len(l.spots) > 0
	for rel, e := range l.entries {
		if e.seen {
			continue
		}
		if l.found.unknown(rel) {
			e.unknown = true
			if !e.missing {
				l.res.Unread++
			}
			continue
		}
		e.gone = true
		l.lost = append(l.lost, e)
		news = news || !e.missing
	}
	slices.SortFunc(l.lost, func(a, b *entry) int { return cmp.Compare(a.rel, b.rel) })
	if !news {
		return nil
	}
	var err error
	if l.others, err = entriesWhere(l.d, `f.library_id<>?`, l.folder.ID); err != nil {
		return err
	}
	l.kept, err = keptMarks(l.d, ``)
	return err
}

// each goes through all entries, of this library folder and the others.
func (l *look) each(do func(*entry)) {
	for _, e := range l.entries {
		do(e)
	}
	for _, e := range l.others {
		do(e)
	}
}

// match finds out which of the new files are known already, from another
// path. Fingerprints take time on a slow drive, so they are taken only
// where they can tell something. All the others are taken later, beside
// everything else (see PrintPending).
func (l *look) match() error {
	if len(l.spots) == 0 {
		return nil
	}
	// First the sure thing: the same name, size and date, and the old path
	// is empty. A folder was renamed, or moved with everything in it.
	type face struct {
		name string
		at   stamp
	}
	known := map[face][]*entry{}
	l.each(func(e *entry) {
		if e.at.size >= smallest {
			f := face{path.Base(e.rel), e.at}
			known[f] = append(known[f], e)
		}
	})
	spots := map[face][]*spot{}
	var ask []*entry
	for _, s := range l.spots {
		f := face{path.Base(s.rel), s.at}
		if len(known[f]) > 0 {
			spots[f] = append(spots[f], s)
			ask = append(ask, known[f]...)
		}
	}
	l.ask(ask)
	for f, s := range spots {
		if left := slices.DeleteFunc(known[f], func(e *entry) bool { return !e.left() }); len(s) == 1 && len(left) == 1 {
			s[0].takes(left[0])
		}
	}

	// Then the same content.
	if err := l.takePrints(); err != nil {
		return err
	}
	byPrint := l.byPrint()
	ask = nil
	for _, s := range l.spots {
		if p := s.fingerprint(); p != "" && s.from == nil {
			ask = append(ask, byPrint[p]...)
		}
	}
	l.ask(ask)
	for _, s := range l.spots {
		p := s.fingerprint()
		if p == "" || s.from != nil || s.own != nil && s.own.print == p {
			continue
		}
		var best *entry
		for _, e := range byPrint[p] {
			// (Earlier versions kept the fingerprint of a file that has
			// changed since. Its size, which is part of what a fingerprint
			// is made from, gives that away.)
			if e.at.size == s.at.size && e.left() && (best == nil || s.closer(e, best, l.folder.ID)) {
				best = e
			}
		}
		if best != nil {
			s.takes(best)
		}
	}

	// Then files that have no fingerprint to compare: the first builds took
	// none, and a file can be renamed before it has one. The same size and
	// date have to do, if there is only one such file. (One in another
	// library folder has to be asked after here too. Taken for one that is
	// still there, a film that was moved here would count as new, and what
	// was watched of it would stay behind.)
	open := map[stamp]bool{}
	for _, s := range l.spots {
		if s.from == nil {
			open[s.at] = true
		}
	}
	ask = nil
	l.each(func(e *entry) {
		if !e.printed && e.at.size >= smallest && open[e.at] {
			ask = append(ask, e)
		}
	})
	l.ask(ask)
	bare := map[stamp][]*entry{}
	l.each(func(e *entry) {
		if !e.printed && e.at.size >= smallest && e.left() {
			bare[e.at] = append(bare[e.at], e)
		}
	})
	rivals := map[stamp][]*spot{}
	for _, s := range l.spots {
		if s.from == nil {
			rivals[s.at] = append(rivals[s.at], s)
		}
	}
	for at, list := range rivals {
		// (Or several, if all are new and copies of each other: it was
		// renamed, and copied as well. Then it does not matter which of
		// them it is.)
		p := list[0].fingerprint()
		if len(bare[at]) == 1 && (len(list) == 1 || p != "" && !slices.ContainsFunc(list, func(s *spot) bool { return s.own != nil || s.fingerprint() != p })) {
			list[0].takes(bare[at][0])
		}
	}
	return l.matchGrown()
}

// byPrint sorts all entries by their fingerprints.
func (l *look) byPrint() map[string][]*entry {
	out := map[string][]*entry{}
	l.each(func(e *entry) {
		if e.print != "" {
			out[e.print] = append(out[e.print], e)
		}
	})
	return out
}

// takePrints takes the fingerprints that are needed now: those of new and
// changed files as long as another file, known or new, that they might be
// the same as.
func (l *look) takePrints() error {
	sizes := map[int64]int{}
	l.each(func(e *entry) { sizes[e.at.size]++ })
	for _, k := range l.kept {
		sizes[k.size]++
	}
	for _, s := range l.spots {
		if s.from == nil {
			sizes[s.at.size]++
		}
	}
	var rels []string
	needed := map[int64]bool{}
	for _, s := range l.spots {
		if s.from != nil || s.at.size < smallest {
			continue
		}
		others := sizes[s.at.size] - 1
		if s.own != nil && s.own.at.size == s.at.size {
			others--
		}
		if others > 0 {
			rels = append(rels, s.rel)
			needed[s.at.size] = true
		}
	}
	for _, e := range l.entries {
		if e.seen && e.now == e.at && !e.printed && needed[e.at.size] {
			rels = append(rels, e.rel)
		}
	}
	if len(needed) == 0 {
		return nil
	}
	root := l.folder.Path
	prints, err := patiently(l.ctx, root, drivePatience, func(ctx context.Context, beat func()) (map[string]printed, error) {
		prints := printAll(ctx, beat, 4, root, rels)
		for _, p := range prints {
			if p.err == nil {
				continue
			}
			// One file that another program has open, or has the drive gone?
			if _, err := readFolder(root); err != nil {
				return nil, errDrive{err}
			}
			break
		}
		return prints, ctx.Err()
	})
	if err != nil {
		return err
	}
	for _, s := range l.spots {
		p, ok := prints[s.rel]
		if !ok {
			continue
		}
		s.print = &p
		if p.err == nil {
			s.at = p.at // it may have grown since the walk
			l.res.Unsettled = l.res.Unsettled || !p.settled
		}
		if s.own != nil {
			s.own.reprint, s.own.now = &p, s.at
		}
		delete(prints, s.rel)
	}
	for rel, p := range prints {
		if p.err == nil {
			e := l.entries[rel]
			e.reprint, e.print, e.printed = &p, p.print, true
		}
	}

	// The same for what they are compared with in the other library folders.
	// (These are stored in their own time.)
	elsewhere := map[string][]*entry{}
	for _, e := range l.others {
		if needed[e.at.size] && !e.printed && !e.missing && !e.away && !e.gone && l.folders[e.lib].AwaySince == 0 {
			elsewhere[e.lib] = append(elsewhere[e.lib], e)
		}
	}
	for lib, list := range elsewhere {
		root, rels := l.folders[lib].Path, []string{}
		for _, e := range list {
			rels = append(rels, e.rel)
		}
		prints, err := patiently(l.ctx, root, drivePatience, func(ctx context.Context, beat func()) (map[string]printed, error) {
			return printAll(ctx, beat, 4, root, rels), ctx.Err()
		})
		for _, e := range list {
			if p, ok := prints[e.rel]; err == nil && ok && p.err == nil && p.at == e.at {
				e.print, e.printed = p.print, true
			}
		}
	}
	return l.ctx.Err()
}

// ask finds out for entries of other library folders whether their files
// are still where they were.
func (l *look) ask(entries []*entry) {
	byFolder := map[string][]*entry{}
	for _, e := range entries {
		if e.lib != l.folder.ID && !e.missing && !e.gone && l.folders[e.lib].AwaySince == 0 {
			byFolder[e.lib] = append(byFolder[e.lib], e)
		}
	}
	for id, list := range byFolder {
		root := l.folders[id].Path
		var rels []string
		for _, e := range list {
			rels = append(rels, e.rel)
		}
		type answer struct {
			at  stamp
			err error
		}
		answers, err := patiently(l.ctx, root, drivePatience, func(ctx context.Context, beat func()) (map[string]answer, error) {
			// Only a drive that is there can say that a file is not.
			top, err := readFolder(root)
			beat()
			if err != nil || !holdsAnything(top) {
				return nil, err
			}
			answers := map[string]answer{}
			for _, rel := range rels {
				p := filepath.Join(root, filepath.FromSlash(rel))
				a := answer{err: touch(p)}
				if a.err == nil {
					var st os.FileInfo
					if st, a.err = os.Lstat(p); a.err == nil {
						a.at = stampOf(st)
					}
				}
				answers[rel] = a
				beat()
			}
			return answers, ctx.Err()
		})
		for _, e := range list {
			a, asked := answers[e.rel]
			switch {
			case err != nil || !asked:
				e.unknown = true
			case a.err != nil:
				e.gone = errors.Is(a.err, fs.ErrNotExist)
				e.unknown = !e.gone
			case a.at.size != e.at.size:
				e.gone, e.replaced, e.now = true, true, a.at
			}
		}
	}
}

// matchGrown recognises a film that was still being written, under another
// name, at the last look: some programs write a file under a name for the
// time being and give it its own when it is complete. What there was of it
// then is how the finished file begins.
func (l *look) matchGrown() error {
	var parts []*entry
	for _, e := range l.lost {
		if !e.moving && !e.missing && e.print != "" && time.Now().Unix()-e.at.mtime < 24*60*60 {
			parts = append(parts, e)
		}
	}
	type pair struct {
		s *spot
		e *entry
	}
	var pairs []pair
	for _, s := range l.spots {
		for _, e := range parts {
			if s.from == nil && s.own == nil && e.at.size < s.at.size && len(pairs) < 200 &&
				strings.EqualFold(path.Ext(e.rel), path.Ext(s.rel)) {
				pairs = append(pairs, pair{s, e})
			}
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	root := l.folder.Path
	same, err := patiently(l.ctx, root, drivePatience, func(ctx context.Context, beat func()) ([]bool, error) {
		same := make([]bool, len(pairs))
		for i, p := range pairs {
			print, _, err := printAs(filepath.Join(root, filepath.FromSlash(p.s.rel)), p.e.at.size)
			beat()
			same[i] = err == nil && print == p.e.print
		}
		return same, ctx.Err()
	})
	if err != nil {
		return err
	}
	for i, p := range pairs {
		if same[i] && p.s.from == nil && !p.e.moving {
			p.s.takes(p.e)
		}
	}
	return nil
}
