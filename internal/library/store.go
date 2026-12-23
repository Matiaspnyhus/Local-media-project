package library

import (
	"cmp"
	"context"
	"maps"
	"path"
	"slices"
	"strconv"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
	"github.com/Matiaspnyhus/Local-media-project/internal/naming"
)

// store writes down what was found. What is still needed from the drive for
// that is read first; then the database is held for writing.
func (l *look) store() error {
	l.settlePaths()
	var videos []*entry // those that are there
	var plain []*entry  // those that are what they were, except that they are there again, or not
	back := l.folder.AwaySince != 0
	for _, e := range l.entries {
		if e.seen {
			videos = append(videos, e)
		}
		if back {
			e.away = false // for all at once, see folderIsHere
		}
		switch {
		case e.changed:
		case e.seen && (e.missing || e.away || e.reprint != nil && e.reprint.err == nil),
			e.unknown && !e.missing && !e.away,
			e.gone && !e.missing:
			plain = append(plain, e)
		}
	}
	for _, list := range [][]*entry{videos, plain} {
		slices.SortFunc(list, func(a, b *entry) int { return cmp.Compare(a.rel, b.rel) })
	}
	subs, err := l.compareSubtitles(videos)
	if err != nil {
		return err
	}
	notes, err := l.readNotes(videos)
	if err != nil {
		return err
	}
	// Items made by the first version, before names were recognised.
	old, err := entriesWhere(l.d, `f.library_id=? AND v.item_id IN (SELECT id FROM items WHERE kind='video')`, l.folder.ID)
	if err != nil {
		return err
	}
	if len(l.spots)+len(plain)+len(old) == 0 && subs.none() && notes.none() && l.folder.settled() {
		return nil
	}
	if err := l.ctx.Err(); err != nil {
		return err
	}

	tx, err := l.d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	s := &storing{look: l, forest: newForest(tx), files: map[string][]*entry{}, prints: l.byPrint(), unread: map[stamp][]*entry{}, shrunk: map[string]bool{},
		had: map[string]*had{}, first: map[*entry]string{}, more: map[*entry]map[string]Mark{}}
	l.each(func(e *entry) {
		if !e.fresh {
			s.files[e.item] = append(s.files[e.item], e)
		}
		if !e.printed && !e.changed && (e.unknown || e.lib != l.folder.ID) {
			s.unread[e.at] = append(s.unread[e.at], e)
		}
	})
	for _, sp := range l.spots {
		if o := sp.over; o != nil { // no longer among the entries, but still in the database
			s.files[o.item] = append(s.files[o.item], o)
		}
	}
	for _, step := range []func() error{
		s.folderIsHere,
		func() error { return s.storePlain(plain) },
		s.keepReplaced,
		s.storePaths,
		s.placeAll,
		func() error { return s.placeReturned(plain) },
		s.crossOff,
		func() error { return s.placeOld(old) },
		s.afterLosses,
		func() error { return s.takeNotes(videos, notes) },
		func() error { return s.storeSubtitles(subs) },
		s.prune,
		s.settle,
		func() error { return s.search.store(tx) },
		tx.Commit,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	if changes := l.res.Added + l.res.Moved; changes*20 > l.res.Total {
		// Let SQLite re-measure the tables it now holds, so that queries
		// keep choosing their indexes as the library grows.
		l.d.Exec(`ANALYZE`)
	}
	return nil
}

// settlePaths makes of the entries what they are after the look: moved ones
// have their new paths, and new files have entries.
func (l *look) settlePaths() {
	for _, s := range l.spots {
		if e := s.from; e != nil {
			e.was = e.name()
			if l.entries[e.rel] == e {
				delete(l.entries, e.rel)
			}
		}
	}
	for _, s := range l.spots {
		e, renewed := s.own, true
		switch {
		case s.from != nil:
			e, renewed = s.from, false
			if s.own != nil && !s.own.moving {
				// Another film that is known has taken the place of the one
				// that was here, and that one is nowhere to be found.
				s.over = s.own
				s.over.dropped = true
			}
			if e.lib != l.folder.ID {
				l.res.taken = append(l.res.taken, e.id)
				if e.replaced || l.wasHere(s) {
					s.left, s.at0 = l.folders[e.lib].Path, e.rel
					s.swap = e.replaced && s.over != nil && s.over.at == e.now && e.now.size >= smallest
				}
			}
			e.lib, e.rel = l.folder.ID, s.rel
			l.res.Moved++
		case e == nil || e.moving:
			// (A file that was here is elsewhere now, and there is another
			// in its place that was not known before.)
			e = &entry{id: ids.New(), lib: l.folder.ID, rel: s.rel, fresh: true}
			l.res.Added++
		}
		if renewed && !e.fresh {
			s.other = e.at.size != s.at.size || s.fingerprint() != "" && s.fingerprint() != e.print
			s.old = printed{print: e.print, at: e.at}
			// Often only its date is another.
			renewed = s.other || s.fingerprint() == ""
		}
		if s.print != nil && s.print.err == nil {
			e.print, e.printed = s.print.print, s.print.settled
		} else if e.at != s.at {
			e.print, e.printed = "", false // that was the old content's
		}
		e.named, e.at, e.now, e.changed, e.renewed = &s.name, s.at, s.at, true, renewed
		e.back = e.missing
		e.seen, e.missing, e.away, e.gone, e.unknown = true, false, false, false, false
		s.entry = e
		l.entries[s.rel] = e
	}
	// Those that came from another library folder are in this one now.
	l.others = slices.DeleteFunc(l.others, func(e *entry) bool { return e.lib == l.folder.ID })
	for _, s := range l.spots {
		s.entry.moving = false
	}
	for _, e := range l.lost {
		if !e.missing && !e.changed && !e.dropped {
			l.res.Missing++
			l.res.lost = append(l.res.lost, e.id)
		}
	}
}

// wasHere reports whether a file was in this place already when its folder
// was taken out of the library. Then there were two of them, and the one
// that is no longer in the other folder may only have another name now.
func (l *look) wasHere(s *spot) bool {
	return slices.ContainsFunc(l.kept, func(k kept) bool {
		return k.folder == l.folder.Path && k.rel == s.rel && k.size == s.at.size
	})
}

// storing is the half of a look during which the database is held.
type storing struct {
	*look
	*forest
	files  map[string][]*entry // of each item, wherever they are, and also when they are gone
	prints map[string][]*entry // by fingerprint
	// unread are files that could not be read now to take the fingerprint
	// they lack. The same size, and the same date to the second, has to do.
	unread   map[stamp][]*entry
	shrunk   map[string]bool // the items that have lost a file
	returned []int64         // the kept marks that have been given back

	had   map[string]*had            // by item, see before
	first map[*entry]string          // the item a file belonged to before this look gave it to another
	named map[season]bool            // the seasons that new, moved and changed files are of, by their names
	more  map[*entry]map[string]Mark // what this look has found out about a file itself, by viewer
}

// folderIsHere notes that the folder could be read.
func (s *storing) folderIsHere() error {
	f := s.folder
	if f.AwaySince != 0 {
		if _, err := s.tx.Exec(`UPDATE libraries SET away_since=0, away_why='' WHERE id=?`, f.ID); err != nil {
			return err
		}
		if _, err := s.tx.Exec(`UPDATE files SET away=0 WHERE library_id=? AND away=1`, f.ID); err != nil {
			return err
		}
	}
	if f.serialNow != "" && f.serialNow != f.serial {
		if _, err := s.tx.Exec(`UPDATE libraries SET drive_serial=? WHERE id=?`, f.serialNow, f.ID); err != nil {
			return err
		}
	}
	return nil
}

func (f *Folder) settled() bool {
	return f.AwaySince == 0 && (f.serialNow == "" || f.serialNow == f.serial)
}

func (s *storing) storePlain(list []*entry) error {
	for _, e := range list {
		var err error
		switch {
		case e.gone:
			_, err = s.tx.Exec(`UPDATE files SET missing=1, away=0 WHERE id=?`, e.id)
			s.touched[e.item], s.shrunk[e.item] = true, true
		case e.unknown:
			_, err = s.tx.Exec(`UPDATE files SET away=1 WHERE id=?`, e.id)
			s.touched[e.item] = true
		default:
			if e.missing || e.away {
				_, err = s.tx.Exec(`UPDATE files SET missing=0, away=0 WHERE id=?`, e.id)
				s.touched[e.item] = true
			}
			if p := e.reprint; err == nil && p != nil && p.err == nil && p.settled {
				_, err = s.tx.Exec(`UPDATE files SET fingerprint=?, print_size=?, print_mtime=? WHERE id=? AND size=? AND mtime=?`,
					p.print, p.at.size, p.at.mtime, e.id, p.at.size, p.at.mtime)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// keepReplaced puts aside what was watched of files in whose place there is
// another one now. That is mostly a better copy, and then the film stays
// watched as well. But the old file may have been moved to another library
// folder, where it is only found by the next look. Or that other folder was
// looked through first: then the better copy is yet to be found, in the
// place of a file that is in this folder now. (It is done before anything
// is changed, so that what is put aside is what was watched of that file.)
func (s *storing) keepReplaced() error {
	for _, sp := range s.spots {
		var err error
		if o := sp.over; o != nil && !sp.swap {
			// The film that was here may be back one day, whatever takes
			// its place now.
			if err := keepMarks(s.tx, s.folder.Path, nil, `f.id=?`, o.id); err != nil {
				return err
			}
		}
		if sp.other {
			err = keepMarks(s.tx, s.folder.Path, nil, `f.fingerprint<>'' AND f.id=?`, sp.entry.id)
		} else if sp.swap {
			// Two films in two library folders have changed places. The one
			// that was here is found by the look at the other folder, and
			// if it has no fingerprint yet, it is known by where it is.
			err = keepMarks(s.tx, sp.left, sp.at0, `f.id=?`, sp.over.id)
		} else if sp.left != "" {
			err = keepMarks(s.tx, sp.left, sp.at0, `f.id=?`, sp.entry.id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// storePaths writes where each moved or changed file is now. Two entries
// cannot have the same path, not even for a moment, and in a season whose
// episodes were renumbered each has the path that the next one had. So all
// of them give up their old paths first.
func (s *storing) storePaths() error {
	for _, sp := range s.spots {
		for _, e := range []*entry{sp.from, sp.over} {
			if e != nil {
				if _, err := s.tx.Exec(`UPDATE files SET rel_path='moving/'||id WHERE id=?`, e.id); err != nil {
					return err
				}
			}
		}
	}
	for _, sp := range s.spots {
		e := sp.entry
		if e.fresh {
			continue
		}
		at := e.printStamp()
		if _, err := s.tx.Exec(`UPDATE files SET library_id=?, rel_path=?, missing=0, away=0, fingerprint=?, print_size=?, print_mtime=?,
			tries=CASE WHEN size=? AND mtime=? THEN tries ELSE 0 END, retry_at=CASE WHEN size=? AND mtime=? THEN retry_at ELSE 0 END, size=?, mtime=? WHERE id=?`,
			e.lib, e.rel, e.print, at.size, at.mtime, e.at.size, e.at.mtime, e.at.size, e.at.mtime, e.at.size, e.at.mtime, e.id); err != nil {
			return err
		}
	}
	return nil
}

// printStamp is what to store as the size and date the fingerprint is for.
func (e *entry) printStamp() stamp {
	if e.printed {
		return e.at
	}
	return stamp{-1, -1}
}

// others are the files of an item that can be counted on, except the given
// one.
func (s *storing) others(item string, except *entry) []*entry {
	var out []*entry
	for _, e := range s.files[item] {
		if e != except && e.there() {
			out = append(out, e)
		}
	}
	return out
}

// What was watched is stored with the item, but while a look puts files to
// other items it goes with the file. A file takes along what its item had
// when the look began, and what the look has found out about the file
// itself. It does not take along what other files have brought to that item
// in the meantime. (A season is there in two qualities, and only the better
// copies get the next number. Each of them comes to an item that the one
// before it has just come to as well. If it took along everything it found
// there, whoever has watched the first episode would have watched them all.)

// had is what was known of an item before this look changed it.
type had struct {
	marks map[string]Mark // by viewer
	picks []string        // the viewers who had picked sound or subtitles for it
}

// before reads that when it is first asked for. Nothing is added to an item
// without asking for it first (see addMark).
func (s *storing) before(item string) (*had, error) {
	if h := s.had[item]; h != nil {
		return h, nil
	}
	h := &had{}
	var err error
	if h.marks, err = marksOf(s.tx, item); err != nil {
		return nil, err
	}
	picks, err := idPairs(s.tx, `SELECT user_id, '' FROM track_memory WHERE scope_id=?`, item)
	if err != nil {
		return nil, err
	}
	for _, p := range picks {
		h.picks = append(h.picks, p[0])
	}
	s.had[item] = h
	return h, nil
}

func (s *storing) firstItem(e *entry) string {
	if item, ok := s.first[e]; ok {
		return item
	}
	return e.item
}

func (s *storing) addMark(user, item string, m Mark) error {
	if _, err := s.before(item); err != nil {
		return err
	}
	return s.forest.addMark(user, item, m)
}

// learn is addMark for a mark that is known to be this file's own.
func (s *storing) learn(e *entry, user string, m Mark) error {
	if s.more[e] == nil {
		s.more[e] = map[string]Mark{}
	}
	if known, ok := s.more[e][user]; ok {
		m = known.With(m)
	}
	s.more[e][user] = m
	return s.addMark(user, e.item, m)
}

// carry gives an item what everybody has watched of a file, with the sound
// and subtitles they picked for it.
func (s *storing) carry(e *entry, item string) error {
	return s.pass(s.firstItem(e), s.more[e], item, func(user string, m Mark) error { return s.addMark(user, item, m) })
}

// carryTo does the same for another file that is the same film.
func (s *storing) carryTo(o, e *entry) error {
	return s.pass(s.firstItem(o), s.more[o], e.item, func(user string, m Mark) error { return s.learn(e, user, m) })
}

func (s *storing) pass(from string, more map[string]Mark, item string, add func(user string, m Mark) error) error {
	h, err := s.before(from)
	if err != nil {
		return err
	}
	if _, err := s.before(item); err != nil {
		return err
	}
	for _, marks := range []map[string]Mark{h.marks, more} {
		for user, m := range marks {
			if err := add(user, m); err != nil {
				return err
			}
		}
	}
	for _, user := range h.picks {
		if err := s.remember(from, item, user); err != nil {
			return err
		}
	}
	return nil
}

// give puts a file to another item.
func (s *storing) give(e *entry, item string) error {
	if _, err := s.tx.Exec(`UPDATE versions SET item_id=? WHERE id=?`, item, e.version); err != nil {
		return err
	}
	if _, ok := s.first[e]; !ok {
		s.first[e] = e.item
	}
	s.files[e.item] = slices.DeleteFunc(s.files[e.item], func(o *entry) bool { return o == e })
	s.files[item] = append(s.files[item], e)
	s.touched[e.item], s.touched[item], s.shrunk[e.item] = true, true, true
	e.item = item
	return nil
}

// merge puts a file to another item that is the same film, together with
// what everybody has watched of it. An item that has no file any more, not
// even a missing one, has no use.
func (s *storing) merge(e *entry, item string) error {
	from := e.item
	if from == item {
		return nil
	}
	was, err := s.item(from)
	if err != nil {
		return err
	}
	if err := s.carry(e, item); err != nil {
		return err
	}
	if err := s.give(e, item); err != nil {
		return err
	}
	return s.dropEmpty(from, was)
}

// giveAs puts a file to another item because it is not the film it was with,
// so that what was watched of that says nothing about it. It is the same as
// twin, or something not known before (nil).
func (s *storing) giveAs(e, twin *entry, item string) error {
	from := e.item
	was, err := s.item(from)
	if err != nil {
		return err
	}
	if s.first[e], s.more[e] = "", nil; twin != nil {
		s.first[e], s.more[e] = s.firstItem(twin), maps.Clone(s.more[twin])
	}
	if err := s.give(e, item); err != nil {
		return err
	}
	return s.dropEmpty(from, was)
}

func (s *storing) dropEmpty(item string, was known) error {
	if len(s.files[item]) > 0 {
		return nil
	}
	delete(s.shrunk, item)
	return s.drop(item, was)
}

// forgetFile removes the entry of a file whose place has been taken.
func (s *storing) forgetFile(e *entry) error {
	was, err := s.item(e.item)
	if err != nil {
		return err
	}
	if _, err := s.tx.Exec(`DELETE FROM versions WHERE id=?`, e.version); err != nil {
		return err
	}
	s.files[e.item] = slices.DeleteFunc(s.files[e.item], func(o *entry) bool { return o == e })
	s.touched[e.item], s.shrunk[e.item] = true, true
	return s.dropEmpty(e.item, was)
}

// placeAll finds the item for every file that is new, moved or changed.
func (s *storing) placeAll() error {
	if len(s.spots) == 0 {
		return nil
	}
	t, err := s.in(s.folder.ID)
	if err != nil {
		return err
	}
	s.named = map[season]bool{}
	for _, sp := range s.spots {
		if sp.name.Kind == naming.Episode {
			s.named[seasonOf(sp.name)] = true
		}
	}
	for _, sp := range s.spots {
		// A film was set aside, and a better copy put in its place: that is
		// the film now, and the other one is a copy with another name. Not
		// so with an episode that has another number now. It is known for
		// what it is, and what has the old number is not that. (Nor if what
		// is in its place is another film that is known.)
		if o := sp.own; o != nil && sp.entry.fresh && !nowAnother(o) && s.twin(sp.entry) == nil {
			if err := s.insert(sp.entry, o.item); err != nil {
				return err
			}
		}
	}
	for _, sp := range s.spots {
		if sp.from == nil || s.leaving[sp.from.item] {
			continue
		}
		was, err := s.item(sp.from.item)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(s.others(sp.from.item, nil), func(e *entry) bool { return label(e.name()) == was.label }) {
			s.leaving[sp.from.item] = true
		}
	}
	for _, sp := range s.spots {
		switch {
		case sp.from != nil:
			err = s.placeMoved(t, sp)
		case !sp.entry.fresh:
			err = s.placeChanged(t, sp)
		case sp.entry.item == "":
			err = s.placeNew(t, sp)
		}
		if err == nil {
			err = s.fromElsewhere(sp.entry)
		}
		if err == nil {
			err = s.restore(sp.entry)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *storing) placeMoved(t *tree, sp *spot) error {
	e := sp.from
	s.touched[e.item] = true
	if o := sp.over; o != nil && slices.Contains(s.files[o.item], o) { // (it may have made room already: see retire)
		was := printed{print: o.print, at: o.at}
		elsewhere := sp.swap || s.twin(o) != nil || slices.ContainsFunc(s.others(o.item, o), func(e *entry) bool { return e.is(was) })
		renamed, err := s.goesByAnotherName(o)
		if err != nil {
			return err
		}
		switch {
		case o.item == e.item:
			// It was another copy of the same film.
		case s.renumbered(e) && len(s.others(o.item, o)) == 0:
			// Episodes have been renumbered after one of them was deleted.
			// This one is known for what it is. What was watched of the one
			// that had its number before says nothing about it.
		case len(s.files[e.item]) == 1 && len(s.files[o.item]) == 1 && s.older(e.item, o.item):
			// It was the beginnings of this one: the last look came while
			// the film was being copied.
			if err := s.carryTo(o, e); err != nil {
				return err
			}
		case elsewhere:
			// It has not been replaced by this one: the same film is still
			// there, somewhere else. Which of them is which, the names say.
			// (So it must not go on by the name that is this one's now.)
			if err := s.forgetFile(o); err != nil {
				return err
			}
			if len(s.files[o.item]) > 0 {
				if err := s.fitName(o.item); err != nil {
					return err
				}
			}
			return s.placeBack(t, sp)
		case s.leaving[o.item]:
			// The episode that was here gets another number itself: the
			// whole season moves on, and this was an old copy that had been
			// deleted. So what is here now goes by its own name.
		case renamed:
			// It had been deleted long ago, and the better copy that its
			// film had besides turned out to be another film and was given
			// its right name. So the film this one is a copy of is not that
			// one: it goes by its own name.
		default:
			// A better copy has taken the place of the old one.
			if err := s.merge(e, o.item); err != nil {
				return err
			}
			return s.forgetFile(o)
		}
		if err := s.forgetFile(o); err != nil {
			return err
		}
	}
	return s.placeBack(t, sp)
}

// goesByAnotherName reports whether the film that a file belongs to is not
// called what the name of the file says. Then the name of the file is the
// one to go by when there is something else under it now.
func (s *storing) goesByAnotherName(e *entry) (bool, error) {
	was, err := s.item(e.item)
	return was.label != "" && tellsEnough(e.name()) && was.label != label(e.name()), err
}

// placeReturned looks at files that had been gone and are there again. While
// one of them was away, the film it belonged to may have been given another
// name (see goesByAnotherName).
func (s *storing) placeReturned(plain []*entry) error {
	for _, e := range plain {
		if !e.seen || !e.missing {
			continue
		}
		if other, err := s.goesByAnotherName(e); err != nil {
			return err
		} else if !other {
			continue
		}
		t, err := s.in(s.folder.ID)
		if err != nil {
			return err
		}
		if err := s.call(t, e, e.name()); err != nil {
			return err
		}
	}
	return nil
}

// placeBack is the rest of it, once the place is free.
func (s *storing) placeBack(t *tree, sp *spot) error {
	e := sp.from
	if e.back {
		// The film had been gone for a while. If in the meantime it is there
		// a second time, as an item of its own, this is one more copy of it.
		item, err := t.find(sp.name)
		if err != nil {
			return err
		}
		if twin := s.twin(e); item == "" && s.joins(e, twin) && twin.item != e.item {
			if err := s.joinName(twin.item, sp.name); err != nil {
				return err
			}
			return s.merge(e, twin.item)
		}
	}
	return s.call(t, e, sp.name)
}

// A season is one of a show, by what files are called.
type season struct {
	title  string
	number int
}

func seasonOf(name info) season { return season{naming.Fold(name.Title), name.Season} }

// nowAnother reports whether a file that was moved was an episode, and is
// another one by its new name, or something else altogether.
func nowAnother(e *entry) bool {
	return e.was.Kind == naming.Episode && label(e.was) != label(e.name())
}

// renumbered reports whether a file that was moved was an episode, and has got
// the number of another one because the show has been put in order: within its
// season, or with whole seasons moving on, when others come into the season it
// leaves. (If the show is another, or nothing comes in its place, a wrong name
// has been put right: then it is a better copy of the episode whose name it
// has now.)
func (s *storing) renumbered(e *entry) bool {
	was, is := seasonOf(e.was), seasonOf(e.name())
	return nowAnother(e) && e.name().Kind == naming.Episode && was.title == is.title && (was == is || s.named[was])
}

func (s *storing) older(a, b string) bool {
	var older bool
	s.tx.QueryRow(`SELECT (SELECT created_at FROM items WHERE id=?) < (SELECT created_at FROM items WHERE id=?)`, a, b).Scan(&older)
	return older
}

// call is what happens to the item of a file that has this name now.
func (s *storing) call(t *tree, e *entry, name info) error {
	defer delete(s.leaving, e.item)
	was, err := s.item(e.item)
	if err != nil {
		return err
	}
	if was.label == label(name) && was.lib == t.lib {
		return t.respell(e.item, name) // the title may be written differently
	}
	there, err := t.find(name)
	if err != nil {
		return err
	}
	if there != "" && there != e.item {
		if s.renumbered(e) {
			// If all there is of the episode of that number are files that
			// are gone, what was watched of it says nothing about this one.
			if gone, err := s.retire(there); err != nil {
				return err
			} else if gone {
				return s.call(t, e, name)
			}
		}
		// (Also if only the library folder is another. The films of two
		// drives are put together, and each is there in two qualities.)
		return s.merge(e, there)
	}
	if was.label == label(name) {
		if !slices.ContainsFunc(s.others(e.item, e), func(o *entry) bool { return o.lib == was.lib }) {
			if err := t.become(e.item, name); err != nil {
				return err
			}
		}
		return t.respell(e.item, name)
	}
	others := s.others(e.item, e)
	if slices.ContainsFunc(others, func(o *entry) bool { return e.same(o) }) {
		// The very same film is there under another name as well. They stay
		// together.
		return s.fitName(e.item)
	}
	if slices.ContainsFunc(others, func(o *entry) bool { return label(o.name()) != label(name) }) {
		// Other copies go by the old name: this one is now a film of its own.
		own, err := t.create(name)
		if err != nil {
			return err
		}
		return s.merge(e, own)
	}
	return t.become(e.item, name)
}

// retire makes the name of an item free, if all its files are gone. What was
// watched of them is put aside, should one of them come back. For that it
// has to be known by its fingerprint; without one they stay what they are.
func (s *storing) retire(item string) (bool, error) {
	files := slices.Clone(s.files[item])
	if slices.ContainsFunc(files, func(o *entry) bool { return o.there() || o.print == "" }) {
		return false, nil
	}
	for _, o := range files {
		if err := keepMarks(s.tx, s.folders[o.lib].Path, o.rel, `f.id=?`, o.id); err != nil {
			return false, err
		}
		if err := s.forgetFile(o); err != nil {
			return false, err
		}
	}
	return len(files) > 0, nil
}

// same reports whether two files are known to have the same content.
func (e *entry) same(o *entry) bool {
	return e.print != "" && e.print == o.print && e.at.size == o.at.size
}

// is reports whether a file is what was somewhere else before. If that had
// no fingerprint yet, the same size and date have to do.
func (e *entry) is(was printed) bool {
	if was.print == "" {
		return was.at.size >= smallest && e.at == was.at
	}
	return e.print == was.print && e.at.size == was.at.size
}

// twins are the other files with the same content that are there too, as
// far as is known.
func (s *storing) twins(e *entry) []*entry {
	among := func(list []*entry) (out []*entry) {
		for _, o := range list {
			if o != e && o.at.size == e.at.size && o.there() && o.item != "" {
				out = append(out, o)
			}
		}
		return out
	}
	var out []*entry
	if e.print != "" {
		out = among(s.prints[e.print])
	}
	if len(out) == 0 && e.at.size >= smallest {
		out = among(s.unread[e.at])
	}
	return out
}

// twin returns the one of them whose name agrees most. One that can be
// reached now comes before one on a drive that is away: that is the one it
// can have been copied from.
func (s *storing) twin(e *entry) *entry {
	var best *entry
	points := func(o *entry) (n int) {
		if label(o.name()) == label(e.name()) {
			n += 4
		}
		if !o.away && !o.unknown {
			n += 2
		}
		if !o.renewed {
			n++
		}
		return n
	}
	for _, o := range s.twins(e) {
		if best == nil || points(o) > points(best) || points(o) == points(best) && o.rel < best.rel {
			best = o
		}
	}
	return best
}

// joins reports whether a file is one more copy of the film that its twin
// belongs to. The name of an episode says where it belongs, and is
// believed. A film's name is not worth much beside the same content (the
// copy may be called "backup"), as long as there is no other film of that
// name. Two files that were both not known before are only taken for one
// film if their names agree as well.
func (s *storing) joins(e, twin *entry) bool {
	if twin == nil {
		return false
	}
	return label(e.name()) == label(twin.name()) || e.name().Kind == naming.Movie && !twin.renewed
}

// joinName makes the film findable by the name of its new copy, and takes
// over that name if it says more than the film's own.
func (s *storing) joinName(item string, name info) error {
	var kind, source string
	var year, found int
	var lib string
	if err := s.tx.QueryRow(`SELECT kind, name_source, year, lookup_state, library_id FROM items WHERE id=?`, item).Scan(&kind, &source, &year, &found, &lib); err != nil {
		return err
	}
	if kind != "movie" {
		return nil // an episode is found by its show
	}
	if source == "file" && year == 0 && name.Year != 0 && found != 1 && lib == s.folder.ID {
		t, err := s.in(lib)
		if err != nil {
			return err
		}
		return t.become(item, name)
	}
	s.search.also(item, name.Title)
	return nil
}

func (s *storing) placeNew(t *tree, sp *spot) error {
	e := sp.entry
	item, err := t.find(sp.name)
	if err != nil {
		return err
	}
	twin := s.twin(e)
	if item == "" && s.joins(e, twin) {
		item = twin.item
		err = s.joinName(item, sp.name)
	} else if item == "" {
		if item, err = t.create(sp.name); err == nil {
			if err = s.insert(e, item); err == nil {
				err = s.fromNamesakes(e)
			}
		}
		return err
	}
	if err != nil {
		return err
	}
	return s.insert(e, item)
}

// fromNamesakes gives a new film what everybody has watched of the one with
// the same title and year in another library folder, and a new episode what
// they have watched of the one with its number. It is a better copy on the
// new drive, and next the old one is deleted to make room for others.
// (Until then both are listed, each with its own folder.) Two shows of one name
// that began in different years have nothing to do with each other.
func (s *storing) fromNamesakes(e *entry) error {
	for _, lib := range slices.Sorted(maps.Keys(s.folders)) {
		if lib == s.folder.ID {
			continue
		}
		t, err := s.in(lib)
		if err != nil {
			return err
		}
		there, err := t.find(e.name())
		if err != nil {
			return err
		}
		if there == "" {
			continue
		}
		if name := e.name(); name.Kind == naming.Episode && name.Year != 0 {
			var began int
			if err := s.tx.QueryRow(`SELECT COALESCE((SELECT year FROM items show WHERE show.id=items.show_id), 0) FROM items WHERE id=?`, there).Scan(&began); err != nil {
				return err
			}
			if began != 0 && max(began, name.Year)-min(began, name.Year) > 1 { // (a year more or less is a matter of opinion)
				continue
			}
		}
		if err := s.pass(there, nil, e.item, func(user string, m Mark) error { return s.learn(e, user, m) }); err != nil {
			return err
		}
	}
	return nil
}

// insert stores a new file of an item.
func (s *storing) insert(e *entry, item string) error {
	e.item, e.version = item, ids.New()
	if _, err := s.tx.Exec(`INSERT INTO versions(id,item_id,label) VALUES(?,?,'')`, e.version, item); err != nil {
		return err
	}
	at := e.printStamp()
	if _, err := s.tx.Exec(`INSERT INTO files(id,version_id,library_id,rel_path,size,mtime,fingerprint,print_size,print_mtime) VALUES(?,?,?,?,?,?,?,?,?)`,
		e.id, e.version, e.lib, e.rel, e.at.size, e.at.mtime, e.print, at.size, at.mtime); err != nil {
		return err
	}
	s.files[item] = append(s.files[item], e)
	s.touched[item] = true
	return nil
}

// placeChanged is for a path that has other content than before. That is
// usually a better copy of the same film, and what was watched of it still
// holds.
func (s *storing) placeChanged(t *tree, sp *spot) error {
	e := sp.entry
	s.touched[e.item] = true
	twin := s.twin(e)
	if twin == nil || twin.item == e.item || !s.joins(e, twin) {
		twin = nil
	}
	if twin != nil && sp.other && slices.ContainsFunc(s.others(e.item, e), func(o *entry) bool { return o.is(sp.old) }) {
		// Two films have changed names, and the last look could see only one
		// end of that. What was here is somewhere else now, and still the
		// film of this item. What is here now is the other one.
		if err := s.joinName(twin.item, sp.name); err != nil {
			return err
		}
		return s.giveAs(e, twin, twin.item)
	}
	if e.back {
		renamed, err := s.goesByAnotherName(e)
		if err != nil {
			return err
		}
		if renamed {
			return s.placeAfresh(t, sp, twin)
		}
	}
	if twin != nil && len(s.files[e.item]) == 1 {
		// It turns out to be a copy of a film that is there: the last look
		// came while it was being copied, and took it for a new film.
		var used bool
		if err := s.tx.QueryRow(`SELECT created_at < ? AND EXISTS (SELECT 1 FROM progress WHERE item_id=items.id) FROM items WHERE id=?`,
			time.Now().Add(-24*time.Hour).Unix(), e.item).Scan(&used); err != nil {
			return err
		}
		if !used {
			if err := s.joinName(twin.item, sp.name); err != nil {
				return err
			}
			return s.merge(e, twin.item)
		}
		return nil
	}
	// It may have been with a film of another name because it was a copy of
	// it. Now that it is not, it goes by its own name.
	if others := s.others(e.item, e); len(others) > 0 && !slices.ContainsFunc(others, func(o *entry) bool { return e.same(o) }) {
		was, err := s.item(e.item)
		if err != nil {
			return err
		}
		if was.label != label(sp.name) {
			own, err := t.find(sp.name)
			if own == "" && err == nil {
				own, err = t.create(sp.name)
			}
			if err != nil {
				return err
			}
			return s.merge(e, own)
		}
	}
	return nil
}

// placeAfresh is for a path whose file had been gone for a while, when its
// film got another name in the meantime. If it is that file again, it goes
// by its own name now. If it is something else, it has nothing to do with
// that film, nor with what was watched of it.
func (s *storing) placeAfresh(t *tree, sp *spot, twin *entry) error {
	e := sp.entry
	if !sp.other {
		return s.call(t, e, sp.name)
	}
	if twin != nil {
		if err := s.joinName(twin.item, sp.name); err != nil {
			return err
		}
		return s.giveAs(e, twin, twin.item)
	}
	own, err := t.find(sp.name)
	if own == "" && err == nil {
		own, err = t.create(sp.name)
	}
	if err != nil {
		return err
	}
	return s.giveAs(e, nil, own)
}

// fromElsewhere gives a file what was watched of the same film under other
// items, if their files are not there any more. Or if nobody can see now
// whether they are: a file that turns up while a drive with the same file
// is away was more likely than not moved from there.
func (s *storing) fromElsewhere(e *entry) error {
	list := s.twins(e)
	if e.print != "" {
		for _, o := range s.prints[e.print] {
			if o != e && o.at.size == e.at.size && o.item != "" && !o.there() && len(s.others(o.item, nil)) == 0 {
				list = append(list, o)
			}
		}
	}
	for _, o := range list {
		if o.item != e.item && (o.away || o.unknown || !o.there()) {
			if err := s.carryTo(o, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// restore gives back what had been watched of a film that was out of the
// library and has come back. The marks are kept until the very file is back
// that they were put aside for: it may have a copy that turns up first, or
// another film may be in its place while it is elsewhere.
func (s *storing) restore(e *entry) error {
	if s.keptFor == nil {
		s.keptFor = map[string][]kept{}
		for _, k := range s.kept {
			if k.print != "" {
				s.keptFor[k.print] = append(s.keptFor[k.print], k)
			}
			if k.folder == s.folder.Path {
				s.keptFor["at "+k.rel] = append(s.keptFor["at "+k.rel], k)
			} else if k.print == "" && k.size >= smallest {
				// It had no fingerprint yet. In a folder that has another
				// name now, or is on another drive, a file in the same
				// place in it and of the same size is that file.
				like := likeKey(k.rel, k.size)
				s.keptFor[like] = append(s.keptFor[like], k)
			}
		}
	}
	list := s.keptFor[e.print]
	if len(list) == 0 && e.fresh {
		list = s.keptFor[likeKey(e.rel, e.at.size)]
	}
	if len(list) == 0 && e.fresh {
		// Or it is where the film was. (It may be a better copy of it. But
		// not if it is an episode, and the one that was here has another
		// number now: then it is still in this folder. In another one there
		// may be an old copy of it.)
		list = s.keptFor["at "+e.rel]
		if e.name().Kind == naming.Episode {
			list = slices.DeleteFunc(slices.Clone(list), func(k kept) bool {
				return k.print != "" && slices.ContainsFunc(s.prints[k.print], func(o *entry) bool {
					return o != e && o.lib == s.folder.ID && o.there() && o.at.size == k.size && label(o.name()) != label(e.name()) && !s.wasThere(o)
				})
			})
		}
	}
	for _, k := range list {
		if err := s.learn(e, k.user, k.mark); err != nil {
			return err
		}
		if k.folder == s.folder.Path && k.rel == e.rel && (k.print == e.print || k.print == "") {
			s.returned = append(s.returned, k.id)
		}
	}
	return nil
}

func likeKey(rel string, size int64) string {
	return "like " + strconv.FormatInt(size, 10) + " " + rel
}

// wasThere reports whether a file was in its place already when what had
// been watched of it was put aside.
func (s *storing) wasThere(e *entry) bool {
	return slices.ContainsFunc(s.keptFor["at "+e.rel], func(k kept) bool { return k.print == e.print })
}

// crossOff removes the kept marks that have been given back.
func (s *storing) crossOff() error {
	for _, id := range s.returned {
		if _, err := s.tx.Exec(`DELETE FROM kept_marks WHERE id=?`, id); err != nil {
			return err
		}
	}
	return nil
}

// placeOld gives the items of the first version, which are all just
// "video", the name of their file.
func (s *storing) placeOld(old []*entry) error {
	t, err := s.in(s.folder.ID)
	if err != nil {
		return err
	}
	for _, o := range old {
		for _, e := range s.files[o.item] {
			if e.id != o.id {
				continue
			}
			if _, ok := recognise(e.rel); ok {
				s.touched[e.item] = true
				if err := s.call(t, e, e.name()); err != nil {
					return err
				}
			}
			break
		}
	}
	return nil
}

// afterLosses looks after the items that have lost a file.
func (s *storing) afterLosses() error {
	for _, item := range slices.Sorted(maps.Keys(s.shrunk)) {
		if len(s.files[item]) == 0 {
			continue // it is no more
		}
		if len(s.others(item, nil)) == 0 {
			// The last file is gone. If the same film is there under
			// another item, what was watched counts for that one now.
			for _, e := range s.files[item] {
				if twin := s.twin(e); e.gone && !e.missing && twin != nil && twin.item != item {
					if err := s.carryTo(e, twin); err != nil {
						return err
					}
				}
			}
		}
		if err := s.fitName(item); err != nil {
			return err
		}
	}
	return nil
}

// stored are the files of an item that the database has as being there:
// those that can be counted on, or else those in another library folder.
// Of these it may be known by now that they are gone, but that is for the
// look at that folder to say.
func (s *storing) stored(item string) []*entry {
	there := s.others(item, nil)
	if len(there) == 0 {
		for _, e := range s.files[item] {
			if e.lib != s.folder.ID && !e.missing && !e.dropped {
				there = append(there, e)
			}
		}
	}
	return there
}

// fitName sees to it that an item goes by the name of a file it still has,
// and is at home where that is. (A misspelt film was copied to its right
// name, and then the misspelt one was deleted.)
func (s *storing) fitName(item string) error {
	for {
		there := s.stored(item)
		if len(there) == 0 {
			return nil
		}
		was, err := s.item(item)
		if err != nil {
			return err
		}
		points := func(e *entry) (n int) {
			if label(e.name()) == was.label {
				n += 4
			}
			if e.lib == was.lib {
				n += 2
			}
			if tellsEnough(e.name()) {
				n++
			}
			return n
		}
		best := there[0]
		for _, e := range there[1:] {
			if points(e) > points(best) {
				best = e
			}
		}
		if points(best) >= 6 {
			return nil
		}
		t, err := s.in(best.lib)
		if err != nil {
			return err
		}
		other, err := t.find(best.name())
		if err != nil {
			return err
		}
		if other == "" || other == item {
			return t.become(item, best.name())
		}
		if err := s.merge(best, other); err != nil {
			return err
		}
	}
}

// settle brings the lists up to date: what can be played, and what cannot.
func (s *storing) settle() error {
	if s.folder.AwaySince != 0 {
		if err := settleFolder(s.tx, s.folder.ID); err != nil {
			return err
		}
	}
	return settlePresence(s.tx, slices.Sorted(maps.Keys(s.touched)))
}

// subtitleChange is what has to be written about subtitle files.
type subtitleChange struct {
	add    []sidecar
	remove []string // ids
}

type sidecar struct {
	id, file, rel string
	beside
}

func (c subtitleChange) none() bool { return len(c.add)+len(c.remove) == 0 }

// compareSubtitles works out what has changed among the subtitle files next
// to the videos.
func (l *look) compareSubtitles(videos []*entry) (c subtitleChange, err error) {
	have := map[string]map[string]sidecar{} // file -> path
	read := func(where string, arg any) error {
		rows, err := l.d.Query(`SELECT s.id, s.file_id, s.rel_path, s.format, s.language, s.is_forced FROM sidecars s JOIN files f ON f.id=s.file_id WHERE `+where, arg)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s sidecar
			if err := rows.Scan(&s.id, &s.file, &s.rel, &s.format, &s.language, &s.forced); err != nil {
				return err
			}
			if have[s.file] == nil {
				have[s.file] = map[string]sidecar{}
			}
			have[s.file][s.rel] = s
		}
		return rows.Err()
	}
	if err := read(`f.library_id=?`, l.folder.ID); err != nil {
		return c, err
	}
	for _, id := range l.res.taken {
		if err := read(`f.id=?`, id); err != nil {
			return c, err
		}
	}
	byFolder := map[string][]*entry{}
	for _, e := range videos {
		if dir := path.Dir(e.rel); len(l.found.subs[dir]) > 0 {
			byFolder[dir] = append(byFolder[dir], e)
		}
	}
	for dir, there := range byFolder {
		var names []string
		byName := map[string]*entry{}
		for _, e := range there {
			names = append(names, path.Base(e.rel))
			byName[path.Base(e.rel)] = e
		}
		for name, list := range subtitlesBeside(names, l.found.subs[dir]) {
			file := byName[name].id
			for _, b := range list {
				rel := join(dir, b.name)
				b.name = ""
				if old, ok := have[file][rel]; ok && old.beside == b {
					delete(have[file], rel)
				} else {
					c.add = append(c.add, sidecar{ids.New(), file, rel, b})
				}
			}
		}
	}
	// What is left over is not there any more, or says something else now.
	for _, e := range videos {
		for _, s := range have[e.id] {
			c.remove = append(c.remove, s.id)
		}
	}
	return c, nil
}

func (s *storing) storeSubtitles(c subtitleChange) error {
	for _, id := range c.remove {
		if _, err := s.tx.Exec(`DELETE FROM sidecars WHERE id=?`, id); err != nil {
			return err
		}
	}
	for _, a := range c.add {
		if _, err := s.tx.Exec(`INSERT OR IGNORE INTO sidecars(id,file_id,rel_path,format,language,is_forced) VALUES(?,?,?,?,?,?)`,
			a.id, a.file, a.rel, a.format, a.language, b(a.forced)); err != nil {
			return err
		}
	}
	return nil
}

// notes is what the info files said that were read in this look.
type notes struct {
	infos  map[string]localInfo
	asides []aside          // what that and the pictures change for items whose files are as before
	dull   map[string]stamp // the info files that held nothing useful
	undull []string         // those on the list of dull ones that are gone, or useful by now
}

func (n notes) none() bool { return len(n.asides)+len(n.dull)+len(n.undull) == 0 }

// readNotes reads the info files that are of use.
func (l *look) readNotes(videos []*entry) (n notes, err error) {
	dull, err := dullInfos(l.d, l.folder.ID)
	if err != nil {
		return n, err
	}
	for rel := range dull {
		if _, there := l.found.infos[rel]; !there && !l.found.unknown(rel) {
			n.undull = append(n.undull, rel)
		}
	}
	items, err := aboutItems(l.d, l.folder.ID, nil)
	if err != nil {
		return n, err
	}
	var same, news []*entry
	guess := map[string]about{}
	for _, e := range videos {
		if !e.changed {
			same = append(same, e)
			continue
		}
		// Which film it will belong to is not known before the database is
		// held. Its info file may be needed, so it is read.
		g := *e
		g.item = e.id
		news = append(news, &g)
		guess[e.id] = about{kind: string(e.name().Kind), showID: "show of " + e.id}
	}
	want := map[string]bool{}
	wanted := func(rel string) {
		if at, ok := dull[rel]; !ok || at != l.found.infos[rel] {
			want[rel] = true
		}
	}
	l.found.asides(same, items, nil, wanted)
	l.found.asides(news, guess, nil, wanted)
	if len(want) > 0 {
		read, root := slices.Sorted(maps.Keys(want)), l.folder.Path
		var failed map[string]bool
		type answer struct {
			infos  map[string]localInfo
			failed map[string]bool
		}
		a, err := patiently(l.ctx, root, drivePatience, func(ctx context.Context, beat func()) (a answer, err error) {
			a.infos, a.failed, err = readInfos(ctx, beat, root, read)
			return a, err
		})
		if err != nil {
			return n, err
		}
		n.infos, failed, n.dull = a.infos, a.failed, map[string]stamp{}
		for _, rel := range read {
			_, useful := n.infos[rel]
			if _, was := dull[rel]; was && useful {
				n.undull = append(n.undull, rel)
			} else if !useful && !failed[rel] {
				n.dull[rel] = l.found.infos[rel]
			}
		}
	}
	n.asides = l.found.asides(same, items, n.infos, nil)
	return n, nil
}

func (s *storing) takeNotes(videos []*entry, n notes) error {
	var list []aside
	for _, a := range n.asides {
		if !s.touched[a.item] {
			list = append(list, a)
		}
	}
	if len(s.touched) > 0 {
		items, err := aboutItems(s.tx, s.folder.ID, slices.Sorted(maps.Keys(s.touched)))
		if err != nil {
			return err
		}
		var about []*entry
		for _, e := range videos {
			if s.touched[e.item] {
				about = append(about, e)
			}
		}
		list = append(list, s.found.asides(about, items, n.infos, nil)...)
	}
	if err := s.takeOver(list); err != nil {
		return err
	}
	return storeDull(s.tx, s.folder.ID, n.dull, n.undull)
}
