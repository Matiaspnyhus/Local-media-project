package library

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
	"github.com/Matiaspnyhus/Local-media-project/internal/naming"
)

// label is what a file's name says it is, in a form that can be compared:
// two files with the same label are the same film, or the same episode.
// (Except films without a year. Too many different videos are called
// "holiday", so those need more than a name to be taken for one; see
// tellsEnough.)
func label(i info) string {
	if i.Kind == naming.Episode {
		return fmt.Sprintf("episode/%s/%d/%d", naming.Fold(i.Title), i.Season, i.Episode)
	}
	return "movie/" + matchKey(i)
}

func matchKey(i info) string { return fmt.Sprintf("%s/%d", naming.Fold(i.Title), i.Year) }

func tellsEnough(i info) bool { return i.Kind == naming.Episode || i.Year != 0 }

// forest is the films and shows of the library folders while a look is
// being stored.
type forest struct {
	tx    *sql.Tx
	trees map[string]*tree // by library
	// leaving holds the items that are about to get another name, because
	// their files have. (Twenty episodes renamed to the number after their
	// own: episode 2 must not be taken for the one that is there already,
	// as that is on its way to being episode 3.)
	leaving map[string]bool
	// touched holds the items whose files have changed in any way.
	touched map[string]bool
	search  search
}

func newForest(tx *sql.Tx) *forest {
	return &forest{tx: tx, trees: map[string]*tree{}, leaving: map[string]bool{}, touched: map[string]bool{}, search: search{names: map[string]*searchNames{}}}
}

func (f *forest) in(library string) (*tree, error) {
	if t := f.trees[library]; t != nil {
		return t, nil
	}
	t := &tree{forest: f, lib: library, shows: map[string]string{}, seasons: map[string]string{}, movies: map[string]string{}}
	if err := t.load(); err != nil {
		return nil, err
	}
	f.trees[library] = t
	return t, nil
}

// tree keeps the films, shows and seasons of one library in memory, so each
// lookup is not a database query.
type tree struct {
	*forest
	lib     string
	shows   map[string]string // folded title -> show item
	seasons map[string]string // show id + "/" + number -> season item
	movies  map[string]string // folded title + "/" + year -> film item
}

func (t *tree) load() error {
	// (Of two items with one name, the one that has a file comes last and
	// so is the one that is found.)
	rows, err := t.tx.Query(`SELECT id, kind, CASE WHEN match_key<>'' THEN match_key ELSE title END, year, COALESCE(parent_id,''), COALESCE(season_number,0)
		FROM items WHERE library_id=? AND kind IN ('show','season','movie') ORDER BY presence>0`, t.lib)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, kind, title, parent string
		var year, season int
		rows.Scan(&id, &kind, &title, &year, &parent, &season)
		switch kind {
		case "show":
			t.shows[naming.Fold(title)] = id
		case "season":
			t.seasons[fmt.Sprintf("%s/%d", parent, season)] = id
		case "movie":
			// match_key already carries the year; an older row does not.
			if strings.Contains(title, "/") {
				t.movies[title] = id
			} else {
				t.movies[fmt.Sprintf("%s/%d", naming.Fold(title), year)] = id
			}
		}
	}
	return rows.Err()
}

// search holds what is to change in the list the search looks through. It
// is stored in one go at the end: that list can only be read from front to
// back, which for each of many thousand films would take minutes.
type search struct {
	names map[string]*searchNames // by item
}

type searchNames struct {
	names []string
	all   bool // these are all its names; otherwise they are added to those it has
	fresh bool // the item is new, so there is nothing about it in the list yet
}

func (s *search) of(itemID string) *searchNames {
	n := s.names[itemID]
	if n == nil {
		n = &searchNames{}
		s.names[itemID] = n
	}
	return n
}

// is lets an item be found under this name and no other.
func (s *search) is(itemID, name string) {
	n := s.of(itemID)
	n.names, n.all = []string{name}, true
}

// also lets it be found under this name as well.
func (s *search) also(itemID, name string) {
	n := s.of(itemID)
	n.names = append(n.names, name)
}

// forget takes an item out of the list.
func (s *search) forget(itemID string) {
	n := s.of(itemID)
	n.names, n.all = nil, true
}

func (s *search) store(tx *sql.Tx) error {
	var change []string // the items that are, or may be, in the list
	for id, n := range s.names {
		if !n.fresh {
			change = append(change, id)
		}
	}
	for len(change) > 0 {
		k := min(400, len(change))
		in, args := `(`+marksFor(k)+`)`, asArgs(change[:k])
		change = change[k:]
		rows, err := tx.Query(`SELECT item_id, title FROM item_fts WHERE item_id IN `+in, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, title string
			if err := rows.Scan(&id, &title); err != nil {
				rows.Close()
				return err
			}
			if n := s.names[id]; !n.all {
				n.names = append([]string{title}, n.names...)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM item_fts WHERE item_id IN `+in, args...); err != nil {
			return err
		}
	}
	for id, n := range s.names {
		text := ""
		for _, name := range n.names {
			if !strings.Contains(naming.Fold(text), naming.Fold(name)) {
				text = strings.TrimSpace(text + " " + name)
			}
		}
		if text == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO item_fts(item_id,title) VALUES(?,?)`, id, text); err != nil {
			return err
		}
	}
	return nil
}

func (t *tree) show(title string, year int) (string, error) {
	key := naming.Fold(title)
	if id, ok := t.shows[key]; ok {
		if year != 0 {
			t.tx.Exec(`UPDATE items SET year=? WHERE id=? AND year=0`, year, id)
		}
		return id, nil
	}
	id := ids.New()
	if _, err := t.tx.Exec(`INSERT INTO items(id,library_id,kind,title,sort_title,year,name_source,match_key,presence,created_at) VALUES(?,?,?,?,?,?,?,?,1,?)`,
		id, t.lib, "show", title, sortTitle(title), year, "file", key, time.Now().Unix()); err != nil {
		return "", err
	}
	t.shows[key] = id
	t.search.is(id, title)
	t.search.of(id).fresh = true
	return id, nil
}

func (t *tree) season(showID string, number int) (string, error) {
	key := fmt.Sprintf("%s/%d", showID, number)
	if id, ok := t.seasons[key]; ok {
		return id, nil
	}
	id := ids.New()
	title := fmt.Sprintf("Season %d", number)
	if number == 0 {
		title = "Specials"
	}
	if _, err := t.tx.Exec(`INSERT INTO items(id,library_id,parent_id,kind,title,sort_title,season_number,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		id, t.lib, showID, "season", title, fmt.Sprintf("%04d", number), number, time.Now().Unix()); err != nil {
		return "", err
	}
	t.seasons[key] = id
	return id, nil
}

// find returns the item that a file with this name belongs to by its name
// alone, or "": the film of that title and year, or the episode of that
// number.
func (t *tree) find(i info) (string, error) {
	if !tellsEnough(i) {
		return "", nil
	}
	if i.Kind != naming.Episode {
		if id := t.movies[matchKey(i)]; id != "" && !t.leaving[id] {
			return id, nil
		}
		return "", nil
	}
	seasonID := t.seasons[fmt.Sprintf("%s/%d", t.shows[naming.Fold(i.Title)], i.Season)]
	if seasonID == "" {
		return "", nil
	}
	rows, err := t.tx.Query(`SELECT id FROM items WHERE parent_id=? AND kind='episode' AND episode_number=? ORDER BY presence>0 DESC`, seasonID, i.Episode)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		if !t.leaving[id] {
			return id, nil
		}
	}
	return "", rows.Err()
}

// episode is what an episode is called and sorted by until its own title is
// known.
func episode(i info) (title, sortKey string, end any) {
	if i.EpisodeEnd > 0 {
		return fmt.Sprintf("Episodes %d-%d", i.Episode, i.EpisodeEnd), fmt.Sprintf("%04d", i.Episode), i.EpisodeEnd
	}
	return fmt.Sprintf("Episode %d", i.Episode), fmt.Sprintf("%04d", i.Episode), nil
}

// create makes a new item for a file with this name.
func (t *tree) create(i info) (string, error) {
	id, now := ids.New(), time.Now().Unix()
	if i.Kind == naming.Episode {
		showID, err := t.show(i.Title, i.Year)
		if err != nil {
			return "", err
		}
		seasonID, err := t.season(showID, i.Season)
		if err != nil {
			return "", err
		}
		title, sortKey, end := episode(i)
		_, err = t.tx.Exec(`INSERT INTO items(id,library_id,parent_id,show_id,kind,title,sort_title,season_number,episode_number,episode_end,name_source,presence,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,1,?)`,
			id, t.lib, seasonID, showID, "episode", title, sortKey, i.Season, i.Episode, end, "file", now)
		return id, err
	}
	key := matchKey(i)
	if _, err := t.tx.Exec(`INSERT INTO items(id,library_id,kind,title,sort_title,year,name_source,match_key,presence,created_at) VALUES(?,?,?,?,?,?,?,?,1,?)`,
		id, t.lib, "movie", i.Title, sortTitle(i.Title), i.Year, "file", key, now); err != nil {
		return "", err
	}
	t.movies[key] = id
	t.search.is(id, i.Title)
	t.search.of(id).fresh = true
	return id, nil
}

// known is what an item is at the moment.
type known struct {
	lib, kind, label, title, source, showID string
}

func (f *forest) item(id string) (known, error) {
	var k known
	var key, showKey string
	var year, season, number int
	err := f.tx.QueryRow(`SELECT i.library_id, i.kind, i.title, i.name_source, i.match_key, i.year, COALESCE(i.season_number,0), COALESCE(i.episode_number,0),
		COALESCE(sh.id,''), COALESCE(CASE WHEN sh.match_key<>'' THEN sh.match_key ELSE sh.title END,'')
		FROM items i LEFT JOIN items sh ON sh.id=i.show_id WHERE i.id=?`, id).
		Scan(&k.lib, &k.kind, &k.title, &k.source, &key, &year, &season, &number, &k.showID, &showKey)
	switch {
	case k.kind == "episode":
		k.label = fmt.Sprintf("episode/%s/%d/%d", naming.Fold(showKey), season, number)
	case k.kind == "movie" && key != "":
		k.label = "movie/" + key
	case k.kind == "movie":
		k.label = fmt.Sprintf("movie/%s/%d", naming.Fold(k.title), year)
	}
	return k, err
}

// become gives an item the name its file has now, and a home in this
// library folder. What was watched of it stays with it.
func (t *tree) become(itemID string, i info) error {
	was, err := t.item(itemID)
	if err != nil {
		return err
	}
	same := was.label == label(i)
	t.unlist(itemID, was)
	if i.Kind == naming.Episode {
		showID, err := t.show(i.Title, i.Year)
		if err != nil {
			return err
		}
		seasonID, err := t.season(showID, i.Season)
		if err != nil {
			return err
		}
		if was.showID != "" && was.showID != showID {
			if err := t.remember(was.showID, showID, ""); err != nil {
				return err
			}
			// Under another name it is not a new show.
			if _, err := t.tx.Exec(`UPDATE items SET created_at=min(created_at, (SELECT created_at FROM items WHERE id=?)) WHERE id=?`, was.showID, showID); err != nil {
				return err
			}
		}
		if same {
			// Only its show has moved. What is known of it still holds.
			_, err = t.tx.Exec(`UPDATE items SET library_id=?, parent_id=?, show_id=? WHERE id=?`, t.lib, seasonID, showID, itemID)
			return err
		}
		title, sortKey, end := episode(i)
		if _, err = t.tx.Exec(`UPDATE items SET library_id=?, parent_id=?, show_id=?, kind='episode', title=?, sort_title=?, year=0, season_number=?, episode_number=?, episode_end=?,
			name_source='file', match_key='', tmdb_id=0, lookup_state=0, overview='', poster='' WHERE id=?`,
			t.lib, seasonID, showID, title, sortKey, i.Season, i.Episode, end, itemID); err != nil {
			return err
		}
		if was.kind != "episode" {
			t.search.forget(itemID) // episodes are found by their show
		}
		return nil
	}
	key := matchKey(i)
	t.movies[key] = itemID
	if same {
		_, err := t.tx.Exec(`UPDATE items SET library_id=? WHERE id=?`, t.lib, itemID)
		return err
	}
	if _, err := t.tx.Exec(`UPDATE items SET library_id=?, parent_id=NULL, show_id=NULL, kind='movie', title=?, sort_title=?, year=?, season_number=NULL, episode_number=NULL, episode_end=NULL,
		name_source='file', match_key=?, tmdb_id=0, lookup_state=0, overview='', poster='' WHERE id=?`,
		t.lib, i.Title, sortTitle(i.Title), i.Year, key, itemID); err != nil {
		return err
	}
	t.search.is(itemID, i.Title)
	return nil
}

// respell takes over how a file's new name writes the title: "some movie"
// becomes "Some Movie" when its file does. A title from elsewhere stays.
func (t *tree) respell(itemID string, i info) error {
	was, err := t.item(itemID)
	if err != nil {
		return err
	}
	if was.kind == "episode" {
		itemID = was.showID
		if was, err = t.item(itemID); err != nil {
			return err
		}
	}
	if was.source != "file" || was.title == i.Title {
		return nil
	}
	if _, err := t.tx.Exec(`UPDATE items SET title=?, sort_title=? WHERE id=?`, i.Title, sortTitle(i.Title), itemID); err != nil {
		return err
	}
	t.search.is(itemID, i.Title)
	return nil
}

// carry gives what every viewer has watched of one item to another that
// holds the same film, with the sound and subtitles they picked for it.
func (f *forest) carry(from, to string) error {
	marks, err := marksOf(f.tx, from)
	if err != nil {
		return err
	}
	for user, m := range marks {
		if err := f.addMark(user, to, m); err != nil {
			return err
		}
	}
	return f.remember(from, to, "")
}

// marksOf is what every viewer has watched of an item, by viewer.
func marksOf(q queryer, item string) (map[string]Mark, error) {
	rows, err := q.Query(`SELECT user_id, position_ms, duration_ms, played, updated_at FROM progress WHERE item_id=?`, item)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	marks := map[string]Mark{}
	for rows.Next() {
		var user string
		var m Mark
		if err := rows.Scan(&user, &m.Place, &m.Length, &m.Watched, &m.At); err != nil {
			return nil, err
		}
		marks[user] = m
	}
	return marks, rows.Err()
}

func (f *forest) addMark(user, itemID string, m Mark) error {
	there, err := markOf(f.tx, user, itemID)
	if err != nil {
		return err
	}
	return setMark(f.tx, user, itemID, there.With(m))
}

// remember lets the sound and subtitles picked for one film or show count
// for another, where nothing has been picked for that one: those that this
// viewer picked, or with "" everybody.
func (f *forest) remember(from, to, user string) error {
	if from == "" || from == to {
		return nil
	}
	_, err := f.tx.Exec(`INSERT OR IGNORE INTO track_memory(user_id,scope_id,audio_lang,sub_lang,subs_on,updated_at,audio_index,audio_kind,sub_key,sub_kind)
		SELECT user_id,?,audio_lang,sub_lang,subs_on,updated_at,audio_index,audio_kind,sub_key,sub_kind FROM track_memory WHERE scope_id=? AND (?='' OR user_id=?)`, to, from, user, user)
	return err
}

// drop removes an item that has no file left to its name, not even one
// that is missing. was is what it was called.
func (f *forest) drop(itemID string, was known) error {
	res, err := f.tx.Exec(`DELETE FROM items WHERE id=? AND NOT EXISTS (SELECT 1 FROM versions v WHERE v.item_id=items.id)`, itemID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	delete(f.touched, itemID)
	f.unlist(itemID, was)
	f.search.forget(itemID)
	return nil
}

// unlist forgets that a film is the one to be found by its name.
func (f *forest) unlist(itemID string, was known) {
	if t := f.trees[was.lib]; t != nil && was.kind == "movie" {
		if key := strings.TrimPrefix(was.label, "movie/"); t.movies[key] == itemID {
			delete(t.movies, key)
		}
	}
}

// presence is what items.presence should be for a film or an episode: 0
// when none of its files is there, 2 when its files are out of reach (see
// files.away), 1 when at least one can be played.
const presence = `(CASE WHEN EXISTS (SELECT 1 FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=items.id AND f.missing=0 AND f.away=0) THEN 1
	WHEN EXISTS (SELECT 1 FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=items.id AND f.missing=0) THEN 2 ELSE 0 END)`

// showPresence is the same for a show, from its episodes.
const showPresence = `(CASE WHEN EXISTS (SELECT 1 FROM items e WHERE e.show_id=items.id AND e.kind='episode' AND e.presence=1) THEN 1
	WHEN EXISTS (SELECT 1 FROM items e WHERE e.show_id=items.id AND e.kind='episode' AND e.presence=2) THEN 2 ELSE 0 END)`

// settlePresence brings items.presence up to date for the given items, and
// for the shows.
func settlePresence(tx *sql.Tx, items []string) error {
	for len(items) > 0 {
		n := min(400, len(items))
		if _, err := tx.Exec(`UPDATE items SET presence=`+presence+` WHERE id IN (`+marksFor(n)+`) AND presence<>`+presence, asArgs(items[:n])...); err != nil {
			return err
		}
		items = items[n:]
	}
	_, err := tx.Exec(`UPDATE items SET presence=` + showPresence + ` WHERE kind='show' AND presence<>` + showPresence)
	return err
}

// marksFor is "?,?,?" for a list of n.
func marksFor(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

func asArgs(list []string) []any {
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = v
	}
	return out
}

// prune removes seasons and shows that no longer hold anything, in every
// library folder: an episode may have moved from one to another.
func (f *forest) prune() error {
	const empty = `NOT EXISTS (SELECT 1 FROM items c WHERE c.parent_id=items.id)`
	if _, err := f.tx.Exec(`DELETE FROM items WHERE kind='season' AND ` + empty); err != nil {
		return err
	}
	rows, err := f.tx.Query(`SELECT id FROM items WHERE kind='show' AND ` + empty)
	if err != nil {
		return err
	}
	var shows []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		shows = append(shows, id)
	}
	rows.Close()
	for _, id := range shows {
		if _, err := f.tx.Exec(`DELETE FROM items WHERE id=?`, id); err != nil {
			return err
		}
		f.search.forget(id)
	}
	return rows.Err()
}
