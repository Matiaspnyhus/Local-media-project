package library

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/xml"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Local information: what the owner (or a tool such as Kodi, Radarr or
// Sonarr) has put beside the files. It always wins over online lookups.
//
//	Film:    "Film.nfo" or "movie.nfo" beside the video;
//	         "poster.jpg", "folder.jpg" or "Film-poster.jpg" for the picture.
//	Show:    "tvshow.nfo" and "poster.jpg" in the show's folder.
//	Episode: "Episode file name.nfo" beside the video.
//
// The info files are read before the database is held for writing, like
// everything else on the owner's drives. A slow drive with a few hundred of
// them used to keep everybody from saving their place for many seconds.

// nfo is the part of a Kodi-style info file that is used.
type nfo struct {
	Title     string `xml:"title"`
	Year      string `xml:"year"`
	Premiered string `xml:"premiered"`
	Plot      string `xml:"plot"`
	TMDBID    string `xml:"tmdbid"`
	UniqueIDs []struct {
		Type  string `xml:"type,attr"`
		Value string `xml:",chardata"`
	} `xml:"uniqueid"`
}

type localInfo struct {
	title, overview string
	year, tmdb      int
}

// readNFO reads an info file through the library's root, so a link cannot
// lead it elsewhere. Files that are not XML (some hold only a web address)
// hold nothing useful: ok is false. An error says that the file could not
// be read, which is another matter.
func readNFO(root *os.Root, rel string) (info localInfo, ok bool, err error) {
	if err := touch(filepath.Join(root.Name(), filepath.FromSlash(rel))); err != nil {
		return info, false, err
	}
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return info, false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return info, false, err
	}
	var n nfo
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	if err := dec.Decode(&n); err != nil {
		return info, false, nil
	}
	info = localInfo{title: strings.TrimSpace(n.Title), overview: strings.TrimSpace(n.Plot)}
	if info.title == "" {
		return localInfo{}, false, nil
	}
	year := strings.TrimSpace(n.Year)
	if year == "" && len(n.Premiered) >= 4 {
		year = n.Premiered[:4]
	}
	if y, err := strconv.Atoi(year); err == nil && y > 1870 && y < 2200 {
		info.year = y
	}
	id := strings.TrimSpace(n.TMDBID)
	for _, u := range n.UniqueIDs {
		if strings.EqualFold(u.Type, "tmdb") {
			id = strings.TrimSpace(u.Value)
		}
	}
	info.tmdb, _ = strconv.Atoi(id)
	return info, true, nil
}

func join(dir, name string) string {
	if dir == "." || dir == "" {
		return name
	}
	return dir + "/" + name
}

// findPoster returns the picture file for a folder, if there is one.
func findPoster(in names, base string) (string, bool) {
	if len(in) == 0 {
		return "", false
	}
	var candidates []string
	if base != "" {
		for _, ext := range []string{".jpg", ".jpeg", ".png"} {
			candidates = append(candidates, base+"-poster"+ext)
		}
	}
	for _, stem := range []string{"poster", "folder", "cover"} {
		for _, ext := range []string{".jpg", ".jpeg", ".png"} {
			candidates = append(candidates, stem+ext)
		}
	}
	for _, c := range candidates {
		if n, ok := in.find(c); ok {
			return n, true
		}
	}
	return "", false
}

const localPicture = "local:" // before the path of a picture that is kept beside the film

// about is what is known of an item that bears on its info file and
// picture.
type about struct {
	kind, source, poster           string
	showID, showSource, showPoster string
}

// aboutItems reads that for the films and episodes that are at home in a
// library folder: for all of them, or the given ones.
func aboutItems(q queryer, library string, only []string) (map[string]about, error) {
	out := map[string]about{}
	read := func(where string, args ...any) error {
		rows, err := q.Query(`SELECT i.id, i.kind, i.name_source, i.poster, COALESCE(sh.id,''), COALESCE(sh.name_source,''), COALESCE(sh.poster,'')
			FROM items i LEFT JOIN items sh ON sh.id=i.show_id AND i.kind='episode' WHERE `+where, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var a about
			if err := rows.Scan(&id, &a.kind, &a.source, &a.poster, &a.showID, &a.showSource, &a.showPoster); err != nil {
				return err
			}
			out[id] = a
		}
		return rows.Err()
	}
	if only == nil {
		return out, read(`i.library_id=? AND i.kind IN ('movie','episode')`, library)
	}
	for len(only) > 0 {
		n := min(400, len(only))
		// (With the plus signs SQLite starts from the ids. In a database it
		// had not measured yet it started from the library folder instead,
		// and read all of it for every 400 items.)
		if err := read(`i.id IN (`+marksFor(n)+`) AND +i.library_id=? AND +i.kind IN ('movie','episode')`, append(asArgs(only[:n]), library)...); err != nil {
			return nil, err
		}
		only = only[n:]
	}
	return out, nil
}

// infoBeside is the info file that belongs to a video, or "".
func (f *found) infoBeside(rel, kind string) string {
	dir := path.Dir(rel)
	beside := f.aux[dir]
	if len(beside) == 0 {
		return ""
	}
	name, ok := beside.find(strings.TrimSuffix(path.Base(rel), path.Ext(rel)) + ".nfo")
	if !ok && kind == "movie" {
		name, ok = beside.find("movie.nfo")
	}
	if !ok {
		return ""
	}
	return join(dir, name)
}

// aroundShow walks from an episode to its show's folder: the episode's own
// folder or one of the two above it ("Show/Season 1/episode.mkv"). At each
// step it hands over the show's info file, if that is where it is, and the
// picture that may be the show's.
func (f *found) aroundShow(rel string, visit func(info, picture string)) {
	for d, up := path.Dir(rel), 0; up < 3 && d != "." && d != "/"; d, up = path.Dir(d), up+1 {
		info, picture := "", ""
		if name, ok := f.aux[d].find("tvshow.nfo"); ok {
			info = join(d, name)
		}
		if info != "" || up == 1 {
			if name, ok := findPoster(f.aux[d], ""); ok {
				picture = join(d, name)
			}
		}
		visit(info, picture)
		if info != "" {
			return
		}
	}
}

// has reports whether a picture kept beside a film is still there, as far
// as can be told.
func (f *found) has(rel string) bool {
	name, _ := f.aux[path.Dir(rel)].find(path.Base(rel))
	return name == path.Base(rel) || f.unknown(rel)
}

// aside is something that is taken over from beside the files: an info
// file, or a picture.
type aside struct {
	item    string
	info    *localInfo
	called  string // with info: the title by the file's own name, for the search
	episode bool   // with info: only its title and text are used, not its number
	poster  string // without: what to store as the picture, "" to forget the one there was
}

// asides works out what the info files and pictures say about the given
// videos and their shows. infos holds the info files that have been read;
// want, if not nil, is told of all that would be of use.
func (f *found) asides(videos []*entry, items map[string]about, infos map[string]localInfo, want func(rel string)) []aside {
	var out []aside
	info := func(item, rel, called string, episode bool) (used bool) {
		if want != nil {
			want(rel)
		}
		i, ok := infos[rel]
		if ok {
			out = append(out, aside{item: item, info: &i, called: called, episode: episode})
		}
		return ok
	}
	type picture struct {
		now   string // what is stored
		gone  bool   // it is a file beside the film, and no longer there
		found string // what there is instead
	}
	pictures := map[string]*picture{}
	pictureOf := func(item, now string) *picture {
		p := pictures[item]
		if p == nil {
			rel, ok := strings.CutPrefix(now, localPicture)
			p = &picture{now: now, gone: ok && !f.has(rel)}
			pictures[item] = p
		}
		return p
	}
	// lacking says that a picture beside the film would be taken: there is
	// none yet, or the one there was is gone (its folder has another name
	// now, say).
	lacking := func(p *picture) bool {
		return p.found == "" && (p.gone || !strings.HasPrefix(p.now, localPicture))
	}
	named := map[string]bool{}   // items and shows whose info file has been used
	visited := map[string]bool{} // show and folder
	for _, e := range videos {
		it, ok := items[e.item]
		if !ok {
			continue
		}
		dir := path.Dir(e.rel)
		if it.source != "nfo" && !named[e.item] {
			if rel := f.infoBeside(e.rel, it.kind); rel != "" {
				named[e.item] = info(e.item, rel, e.name().Title, it.kind == "episode")
			}
		}
		if it.kind == "movie" {
			if p := pictureOf(e.item, it.poster); lacking(p) && dir != "." {
				if name, ok := findPoster(f.aux[dir], strings.TrimSuffix(path.Base(e.rel), path.Ext(e.rel))); ok {
					p.found = join(dir, name)
				}
			}
			continue
		}
		if it.showID == "" || visited[it.showID+dir] {
			continue
		}
		visited[it.showID+dir] = true
		p := pictureOf(it.showID, it.showPoster)
		f.aroundShow(e.rel, func(rel, pic string) {
			if rel != "" && it.showSource != "nfo" && !named[it.showID] {
				named[it.showID] = info(it.showID, rel, e.name().Title, false)
			}
			if pic != "" && lacking(p) {
				p.found = pic
			}
		})
	}
	for item, p := range pictures {
		if p.found != "" {
			out = append(out, aside{item: item, poster: localPicture + p.found})
		} else if p.gone {
			out = append(out, aside{item: item})
		}
	}
	return out
}

// readInfos reads the info files on the list. Those that hold nothing
// useful are not in the answer; those that could not be read are named in
// failed, to be tried again.
func readInfos(ctx context.Context, beat func(), rootPath string, rels []string) (infos map[string]localInfo, failed map[string]bool, err error) {
	infos, failed = map[string]localInfo{}, map[string]bool{}
	if len(rels) == 0 {
		return infos, failed, nil
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	var mu sync.Mutex
	each(4, rels, func(rel string) {
		if ctx.Err() != nil {
			return
		}
		var info localInfo
		ok, err := false, errCrashed
		safely(func() struct{} {
			info, ok, err = readNFO(root, rel)
			return struct{}{}
		})
		beat()
		mu.Lock()
		defer mu.Unlock()
		if err != nil && err != errCrashed {
			failed[rel] = true
		} else if ok {
			infos[rel] = info
		}
	})
	return infos, failed, ctx.Err()
}

// takeOver stores what was found beside the files.
func (f *forest) takeOver(list []aside) error {
	for _, a := range list {
		if a.info == nil {
			// Without a picture of its own any more, a film that was found
			// online may have one there: it is looked up again.
			if _, err := f.tx.Exec(`UPDATE items SET poster=?, lookup_state=CASE WHEN ?='' AND lookup_state=1 THEN 0 ELSE lookup_state END WHERE id=?`, a.poster, a.poster, a.item); err != nil {
				return err
			}
			continue
		}
		year := a.info.year
		if a.episode {
			year = 0
		}
		if _, err := f.tx.Exec(`UPDATE items SET title=?, sort_title=CASE WHEN ? THEN sort_title ELSE ? END, year=CASE WHEN ?>0 THEN ? ELSE year END,
			overview=?, tmdb_id=CASE WHEN ?>0 THEN ? ELSE tmdb_id END, name_source='nfo' WHERE id=?`,
			a.info.title, a.episode, sortTitle(a.info.title), year, year, a.info.overview, a.info.tmdb, a.info.tmdb, a.item); err != nil {
			return err
		}
		if !a.episode {
			// Search finds it under both the proper title and the file's.
			f.search.is(a.item, a.info.title)
			f.search.also(a.item, a.called)
		}
	}
	return nil
}

// dullInfos are the info files that were read before and held nothing
// useful, with the size and date they had. Downloads often come with one
// that is not an info file at all, and each was read again at every look.
func dullInfos(q queryer, library string) (map[string]stamp, error) {
	rows, err := q.Query(`SELECT rel_path, size, mtime FROM dull_infos WHERE library_id=?`, library)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]stamp{}
	for rows.Next() {
		var rel string
		var at stamp
		if err := rows.Scan(&rel, &at.size, &at.mtime); err != nil {
			return nil, err
		}
		out[rel] = at
	}
	return out, rows.Err()
}

func storeDull(tx *sql.Tx, library string, add map[string]stamp, remove []string) error {
	for _, rel := range remove {
		if _, err := tx.Exec(`DELETE FROM dull_infos WHERE library_id=? AND rel_path=?`, library, rel); err != nil {
			return err
		}
	}
	for rel, at := range add {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO dull_infos(library_id,rel_path,size,mtime) VALUES(?,?,?,?)`, library, rel, at.size, at.mtime); err != nil {
			return err
		}
	}
	return nil
}
