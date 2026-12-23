package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
	"github.com/Matiaspnyhus/Local-media-project/internal/metadata"
	"github.com/Matiaspnyhus/Local-media-project/internal/playback"
)

// itemView is one playable thing, a film or an episode, as the page sees it.
type itemView struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Year       int      `json:"year,omitempty"`
	ShowID     string   `json:"showId,omitempty"`
	ShowTitle  string   `json:"showTitle,omitempty"`
	Season     int      `json:"season"`
	Episode    int      `json:"episode"`
	EpisodeEnd int      `json:"episodeEnd,omitempty"`
	Container  string   `json:"container"`
	DurationMs int64    `json:"durationMs"`
	PositionMs int64    `json:"positionMs"`
	Played     bool     `json:"played"`
	Playable   string   `json:"playable"` // yes, no, unknown
	Method     string   `json:"method"`   // direct, remux, audio, convert, none
	Reasons    []string `json:"reasons"`
	PCCannot   bool     `json:"pcCannot"` // a no that is this PC's doing, not the device's
	Overview   string   `json:"overview,omitempty"`
	Poster     bool     `json:"poster"`
	Away       bool     `json:"away"` // its file cannot be reached now: the drive it is on is not connected, for one

	updatedAt int64
}

// Display is the name shown above the player.
func (v itemView) Display() string {
	if v.Kind == "episode" {
		name := fmt.Sprintf("%s · S%d E%d", v.ShowTitle, v.Season, v.Episode)
		if !strings.HasPrefix(v.Title, "Episode") {
			name += " · " + v.Title
		}
		return name
	}
	if v.Year > 0 {
		return fmt.Sprintf("%s (%d)", v.Title, v.Year)
	}
	return v.Title
}

// capsFor is what this sign-in's device said it can play, or nil if it has
// not said. The report is kept in the database as well as in memory: the
// page sends it once per visit, and a page left open across a restart of
// the program (the PC restarting, an update installing itself) is still
// signed in and will not send it again.
func (s *Server) capsFor(u *User) *playback.Caps {
	s.capsMu.Lock()
	defer s.capsMu.Unlock()
	if c := s.caps[u.SessionID]; c != nil {
		return c
	}
	var raw, userAgent string
	if s.db.QueryRow(`SELECT caps, user_agent FROM device_reports WHERE session_id=?`, u.SessionID).Scan(&raw, &userAgent) != nil {
		return nil
	}
	var c playback.Caps
	if json.Unmarshal([]byte(raw), &c) != nil {
		return nil
	}
	applyOverrides(&c, userAgent)
	s.rememberCaps(u.SessionID, &c)
	return &c
}

// rememberCaps keeps a report in memory. The caller holds capsMu.
func (s *Server) rememberCaps(sessionID string, c *playback.Caps) {
	if len(s.caps) > 5000 {
		s.caps = map[string]*playback.Caps{} // each is read back from the database when next needed
	}
	s.caps[sessionID] = c
}

// handleCapabilities stores what this device says it can play. The page
// measures it once per visit; nothing is guessed from the browser's name
// except the corrections below. What is kept is the report as it came: the
// corrections are applied each time it is read, so a later version of the
// program can correct differently. A report that cannot be written to the
// database is still kept in memory.
func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	var c playback.Caps
	if !readJSON(w, r, &c) {
		return
	}
	if len(c.Containers) > 40 || len(c.Video) > 40 || len(c.Audio) > 40 || len(c.Tall) > 40 {
		writeErr(w, http.StatusBadRequest, "That report is too large.")
		return
	}
	u := currentUser(r)
	userAgent := clip(r.UserAgent(), 300)
	raw, err := json.Marshal(c) // as it came, before the corrections
	applyOverrides(&c, userAgent)
	s.capsMu.Lock()
	s.rememberCaps(u.SessionID, &c)
	s.capsMu.Unlock()
	// The report is in use from here on, whatever becomes of the write
	// below, which may have to wait its turn or may fail (a full disk).
	if err == nil {
		_, err = s.db.Exec(`INSERT INTO device_reports(session_id,caps,user_agent,updated_at) VALUES(?,?,?,?)
			ON CONFLICT(session_id) DO UPDATE SET caps=excluded.caps, user_agent=excluded.user_agent, updated_at=excluded.updated_at`,
			u.SessionID, string(raw), userAgent, time.Now().Unix())
	}
	if err != nil {
		// The page could do nothing about an error, so it is not sent one.
		s.log.Printf("what a device can play could not be stored, so it is kept only until the program next starts: %s", s.pathless(err.Error()))
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// forgetCaps drops a sign-in's report when it signs out.
func (s *Server) forgetCaps(sessionID string) {
	s.capsMu.Lock()
	delete(s.caps, sessionID)
	s.capsMu.Unlock()
	s.db.Exec(`DELETE FROM device_reports WHERE session_id=?`, sessionID)
}

// deviceReports lists, for the support bundle, what each signed-in device
// said it can play, with the browser's own description of itself. No
// names, addresses or sign-in details.
func (s *Server) deviceReports() []map[string]any {
	out := []map[string]any{}
	rows, err := s.db.Query(`SELECT d.caps, d.user_agent FROM device_reports d JOIN sessions s ON s.id = d.session_id
		WHERE s.revoked_at IS NULL ORDER BY d.updated_at DESC LIMIT 200`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var raw, userAgent string
		var c playback.Caps
		if rows.Scan(&raw, &userAgent) != nil || json.Unmarshal([]byte(raw), &c) != nil {
			continue
		}
		applyOverrides(&c, userAgent)
		out = append(out, map[string]any{"browser": userAgent, "canPlay": c})
	}
	return out
}

// applyOverrides corrects the cases where a browser is known to claim more
// than it delivers.
func applyOverrides(c *playback.Caps, userAgent string) {
	if c.Containers == nil {
		return
	}
	// Firefox says it opens MKV but reads the whole file before playing.
	if strings.Contains(userAgent, "Firefox/") {
		c.Containers["matroska"] = false
	}
	// A report without a word about pictures larger than 1080p comes from
	// a page of the version before such pictures could be converted. It
	// is read as that version read it: what the device plays, it plays at
	// any size. (A page that asks the device sends a list, even an empty
	// one.)
	if c.Tall == nil {
		c.Tall = maps.Clone(c.Video)
	}
	// That page did not ask about Dolby Vision profile 5 either (one that
	// asks sends the answer, yes or no), and such a film was sent to any
	// device that plays its HEVC. It is not refused now on the strength of
	// a question nobody put: the device answers for itself once its page
	// has been loaded again.
	if _, asked := c.Video["dovi5"]; !asked && c.Video != nil {
		c.Video["dovi5"] = true
	}
}

// version is one copy of a film or an episode. Most have one; a film kept
// as a 1080p file and as a 2160p file has two, and which of them a device
// gets is settled by preferred.
type version struct {
	fileID, rel, libPath, container string
	size, mtime, durationMs         int64
	probed                          bool
	away                            bool // out of reach when it was last looked for

	// What judge adds.
	plan   playback.Plan // how this device would get this copy, with the file's own main sound
	pixels int           // how large its picture is; 0 until the file has been inspected
	frame  int           // where it is converted, the size it is shown at (see shownAs)
	shown  int           // and how many pixels that is
	// undecided says that the plan is only for now. The program has just
	// started, ffmpeg has not said yet whether it can convert pictures, and
	// if it can, this copy is converted. Of the copy to play it also says
	// that the pick between the copies is only for now (see preferred).
	undecided bool
}

// before reports whether a device should be given v rather than o: the copy
// it plays most cheaply, and of two that cost the same the better picture.
// The rest only makes the answer the same every time.
//
// Where the picture is converted, the better picture is the one that comes
// out, not the one in the file. A 1080p copy converted at its full size is
// better than a 4K copy shown at 720p. Of two shown at the same size, it is
// the one converted at the better setting, and at the same setting the one
// with more picture in it; the smaller file picture is then less work.
//
// Of two that are doubtful (see effort), the one with the smaller picture is
// the likelier to play.
func (v *version) before(o *version) bool {
	if a, b := v.effort(), o.effort(); a != b {
		return a < b
	}
	if v.plan.Doubtful { // and so is o's
		if v.pixels != o.pixels {
			return v.pixels < o.pixels
		}
		if a, b := work(v.plan.Method), work(o.plan.Method); a != b {
			return a < b
		}
	}
	if v.plan.Method == playback.Convert { // and so is o's
		if v.frame != o.frame {
			return v.frame > o.frame
		}
		if a, b := v.plan.Video.Rung, o.plan.Video.Rung; a != b {
			return a < b
		}
		if v.shown != o.shown {
			return v.shown > o.shown
		}
		if v.pixels != o.pixels {
			return v.pixels < o.pixels
		}
	}
	if v.pixels != o.pixels {
		return v.pixels > o.pixels
	}
	if v.size != o.size {
		return v.size > o.size // the same picture size with more spent on it
	}
	return v.rel < o.rel
}

// effort ranks what a copy costs a device and this PC, cheapest first. A
// copy that plays with nothing against it is ranked by the work it takes to
// send.
//
// A doubtful one (see playback.Plan.Doubtful: its picture is larger than the
// device says it plays smoothly, say, and this PC cannot make it smaller)
// comes after all of those, however little work it is. It may stutter or not
// play at all, and nothing on the screen would say that a better copy lies
// beside it. A copy that may or may not play (it has not been inspected, or
// the device has not said what it plays) comes after every copy known to
// play and before one known not to.
func (v *version) effort() int {
	switch {
	case v.plan.Playable == playback.No:
		return 6
	case v.plan.Playable == playback.Unknown:
		return 5
	case v.plan.Doubtful:
		return 4
	}
	return work(v.plan.Method)
}

// work ranks the ways a copy can be sent by the work each is: as it is,
// repackaged, with its sound converted, with its picture converted.
func work(m playback.Method) int {
	switch m {
	case playback.Direct:
		return 0
	case playback.Remux:
		return 1
	case playback.Audio:
		return 2
	}
	return 3
}

// preferred is the copy to play, of the copies of one film or episode. The
// lists and Play both ask here, so what a list says about a film is about
// the very file Play then opens.
//
// While ffmpeg has not said what it can do, the pick may be only for now. A
// copy that is converted a moment later is better than one that is doubtful,
// that may not play or that does not. So where the pick is such a copy, and
// another waits for ffmpeg's answer, the pick waits for it too.
func preferred(copies []*version) *version {
	best, waiting := copies[0], false
	for _, v := range copies {
		if v.before(best) {
			best = v
		}
		waiting = waiting || v.undecided
	}
	if waiting && best.effort() > work(playback.Convert) {
		best.undecided = true
	}
	return best
}

// withLength finishes the plan for a copy by asking whether the copy says
// how long it is. One that does not can only be sent as it is: the list of
// chunks a player is given covers the whole film, so its length has to be
// known. The lists and Play both ask here (through planOf), as they both
// ask preferred, so that such a copy is not chosen while another plays, and
// a list does not say "plays" of a film that Play then refuses.
func withLength(p playback.Plan, durationMs int64) playback.Plan {
	if durationMs > 0 || p.Playable == playback.No || p.Method == playback.Direct {
		return p
	}
	done := "repackaged"
	if p.Method == playback.Convert {
		done = "converted"
	}
	return unplayable(p, "The file does not say how long it is, so it cannot be "+done+" for this device.")
}

// judge works out how this device would get each copy (see version.plan).
func (s *Server) judge(u *User, copies []*version) error {
	byFile := make(map[string]*version, len(copies))
	media := make(map[string]*playback.Media, len(copies))
	fileIDs := make([]any, 0, len(copies))
	for _, v := range copies {
		byFile[v.fileID] = v
		media[v.fileID] = &playback.Media{Probed: v.probed, Container: v.container}
		fileIDs = append(fileIDs, v.fileID)
	}
	for start := 0; start < len(fileIDs); start += 400 {
		end := min(start+400, len(fileIDs))
		q := `SELECT file_id, kind, codec, codec_tag, bit_depth, is_default, is_commentary, language, width, height,
			frame_rate, color_transfer, side_data FROM streams
			WHERE kind IN ('video','audio') AND file_id IN (?` + strings.Repeat(",?", end-start-1) + `) ORDER BY file_id, idx`
		rows, err := s.db.Query(q, fileIDs[start:end]...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var fileID, kind, frameRate, transfer, sideData string
			var t playback.Track
			var def, com, width, height int
			if err := rows.Scan(&fileID, &kind, &t.Codec, &t.Tag, &t.BitDepth, &def, &com, &t.Language, &width, &height,
				&frameRate, &transfer, &sideData); err != nil {
				rows.Close()
				return err
			}
			t.Default, t.Commentary = def != 0, com != 0
			m := media[fileID]
			if kind == "video" {
				// The picture's size also ranks the copies of a film.
				if len(m.Video) == 0 {
					byFile[fileID].pixels = width * height
				}
				pictureOf(&t, width, height, frameRate, transfer, sideData)
				m.Video = append(m.Video, t)
			} else {
				m.Audio = append(m.Audio, t)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	// What a film would need on this device with the PC otherwise idle: a
	// list must not call a film unplayable because the PC happens to be
	// converting for someone else at this moment.
	caps, limits, want := s.playCaps(u), s.limits(nil), playback.Want{Audio: -1, Subtitle: -1}
	hoped := withConverter(limits, ableConverter, "")
	for _, v := range copies {
		m := media[v.fileID]
		v.plan = planOf(*m, v.durationMs, caps, want, limits)
		if v.plan.Method == playback.Convert {
			v.frame, v.shown = shownAs(m.Video[0], v.plan.Video)
		}
		if limits.Converter == playback.ConverterAsked {
			// A film that plays as it is, and one that no converter would
			// help, do not wait for ffmpeg's answer: it changes nothing.
			v.undecided = planOf(*m, v.durationMs, caps, want, hoped).Method == playback.Convert
		}
	}
	return nil
}

// copiesOf lists the copies of one film or episode that are there to play.
func (s *Server) copiesOf(itemID string) ([]*version, error) {
	rows, err := s.db.Query(`SELECT f.id, f.rel_path, l.path, f.size, f.mtime, f.probed, f.container, f.duration_ms, f.away
		FROM versions v JOIN files f ON f.version_id=v.id JOIN libraries l ON l.id=f.library_id
		WHERE v.item_id=? AND f.missing=0 AND f.part_index=0`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var copies []*version
	for rows.Next() {
		v := &version{}
		var probed int
		if err := rows.Scan(&v.fileID, &v.rel, &v.libPath, &v.size, &v.mtime, &probed, &v.container, &v.durationMs, &v.away); err != nil {
			return nil, err
		}
		v.probed = probed == 1
		copies = append(copies, v)
	}
	return copies, rows.Err()
}

// playedVersion is the copy of a film or episode that this device plays,
// or nil if no copy is there. The files named in without are left out (see
// play).
//
// Unlike the lists, it looks at the disk when there are several copies (see
// onDisk). So until the library is next looked over, a list may still speak
// of a copy that has just been deleted while Play opens another.
func (s *Server) playedVersion(u *User, itemID string, without ...string) (*version, error) {
	copies, err := s.copiesOf(itemID)
	if err != nil {
		return nil, err
	}
	if len(copies) > 1 {
		copies = onDisk(s.ctx, copies) // before any is left out: the only other one may be gone
	}
	copies = slices.DeleteFunc(copies, func(v *version) bool { return slices.Contains(without, v.fileID) })
	if len(copies) == 0 {
		return nil, nil
	}
	if err := s.judge(u, copies); err != nil {
		return nil, err
	}
	return preferred(copies), nil
}

// onDisk leaves out the copies whose file cannot be opened at this moment:
// deleted or moved since the library was last looked over, which is done
// every quarter of an hour. Such a copy is still listed, and handed out it
// could not be fetched, while another copy of the film is there to play.
// When none can be opened (a drive that is switched off) all are kept, and
// the answer is what it is for any film whose file is away.
//
// All are asked at once, so that one on a drive that does not answer costs
// the viewer no more than a moment when another is there.
func onDisk(ctx context.Context, copies []*version) []*version {
	type answer struct {
		v     *version
		there bool
	}
	answers := make(chan answer, len(copies))
	for _, v := range copies {
		go func() { answers <- answer{v, library.Reach(ctx, v.libPath, v.rel, reachWait) == ""} }()
	}
	var there []*version
	enough := time.NewTimer(time.Hour)
	defer enough.Stop()
	for range copies {
		select {
		case a := <-answers:
			if a.there {
				there = append(there, a.v)
				enough.Reset(2 * time.Second)
			}
			continue
		case <-enough.C:
		}
		break
	}
	if len(there) == 0 {
		return copies
	}
	return there
}

// reachable leaves out the copies that were out of reach when they were
// last looked for, unless all of them were.
func reachable(copies []*version) []*version {
	here := slices.DeleteFunc(slices.Clone(copies), func(v *version) bool { return v.away })
	if len(here) == 0 {
		return copies
	}
	return here
}

// loadItems reads films and episodes matching where, with this user's
// progress and whether this device can play each one. For an item with
// several copies the answer is about the copy this device would be given
// (see preferred).
func (s *Server) loadItems(u *User, where, order string, args ...any) ([]itemView, error) {
	if order == "" {
		order = "i.sort_title"
	}
	q := `SELECT i.id, i.kind, i.title, i.year, COALESCE(i.season_number,0), COALESCE(i.episode_number,0), COALESCE(i.episode_end,0),
		COALESCE(sh.id,''), COALESCE(sh.title,''), f.id, f.rel_path, f.probed, f.container, f.duration_ms, f.size, f.away,
		COALESCE(p.position_ms,0), COALESCE(p.duration_ms,0), COALESCE(p.played,0), COALESCE(p.updated_at,0), i.overview, i.poster <> ''
		FROM items i
		LEFT JOIN items sh ON sh.id = i.show_id
		JOIN versions v ON v.item_id = i.id
		JOIN files f ON f.version_id = v.id AND f.missing = 0 AND f.part_index = 0
		LEFT JOIN progress p ON p.item_id = i.id AND p.user_id = ?
		WHERE i.kind IN ('movie','episode','video') AND (` + where + `)
		ORDER BY ` + order + `, f.size DESC`
	rows, err := s.db.Query(q, append([]any{u.ID}, args...)...)
	if err != nil {
		return nil, err
	}
	var out []itemView
	var progDurs []int64    // beside out: the length a player last reported for the item
	var copies [][]*version // beside out: the item's copies
	var all []*version      // every copy of every item
	at := map[string]int{}  // where each item is in out
	for rows.Next() {
		var v itemView
		c := &version{}
		var probed, played int
		var progDur int64
		if err := rows.Scan(&v.ID, &v.Kind, &v.Title, &v.Year, &v.Season, &v.Episode, &v.EpisodeEnd, &v.ShowID, &v.ShowTitle,
			&c.fileID, &c.rel, &probed, &c.container, &c.durationMs, &c.size, &c.away, &v.PositionMs, &progDur, &played, &v.updatedAt, &v.Overview, &v.Poster); err != nil {
			rows.Close()
			return nil, err
		}
		c.probed = probed == 1
		all = append(all, c)
		i, seen := at[v.ID]
		if !seen { // a row for every copy of an item: the item is listed once
			i = len(out)
			at[v.ID] = i
			v.Played = played != 0
			v.PositionMs = library.Mark{Place: v.PositionMs, Length: progDur}.Resume()
			v.Reasons = []string{}
			out = append(out, v)
			progDurs = append(progDurs, progDur)
			copies = append(copies, nil)
		}
		copies[i] = append(copies[i], c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.judge(u, all); err != nil {
		return nil, err
	}
	for i := range out {
		c := preferred(reachable(copies[i]))
		v := &out[i]
		v.Away = c.away
		v.DurationMs = c.durationMs
		if v.DurationMs == 0 {
			v.DurationMs = progDurs[i]
		}
		v.Container = c.container
		if v.Container == "" {
			v.Container = strings.TrimPrefix(strings.ToLower(filepath.Ext(c.rel)), ".")
		}
		v.Playable, v.Method, v.PCCannot = string(c.plan.Playable), string(c.plan.Method), c.plan.PCCannot
		if c.undecided && c.plan.Playable == playback.No {
			// The page keeps a list for a while. It must not go on calling
			// a film unplayable that plays a moment from now.
			v.Playable, v.PCCannot = string(playback.Unknown), false
		}
		if c.plan.Reasons != nil {
			v.Reasons = c.plan.Reasons
		}
	}
	return out, nil
}

type showView struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Year     int    `json:"year,omitempty"`
	Episodes int    `json:"episodes"`
	Watched  int    `json:"watched"`
	Overview string `json:"overview,omitempty"`
	Poster   bool   `json:"poster"`
	Away     bool   `json:"away"` // none of its episodes can be reached now
}

// loadShows lists shows with how many episodes each has and how many of
// them this user has watched. What counts are the episodes that have a
// file, whether it can be reached now or not. A show without any is not
// listed: what was watched of it is still known should they come back.
// The counts come from two grouped queries over indexes, so the list stays
// quick with tens of thousands of episodes.
func (s *Server) loadShows(u *User, where string, args ...any) ([]showView, error) {
	rows, err := s.db.Query(`SELECT sh.id, sh.title, sh.year, sh.overview, sh.poster <> '', sh.presence = 2 FROM items sh
		WHERE sh.kind = 'show' AND sh.presence > 0 AND (`+where+`) ORDER BY sh.sort_title`, args...)
	if err != nil {
		return nil, err
	}
	out := []showView{}
	index := map[string]int{}
	for rows.Next() {
		var v showView
		if err := rows.Scan(&v.ID, &v.Title, &v.Year, &v.Overview, &v.Poster, &v.Away); err != nil {
			rows.Close()
			return nil, err
		}
		index[v.ID] = len(out)
		out = append(out, v)
	}
	rows.Close()
	if len(out) == 0 {
		return out, nil
	}
	fill := func(q string, set func(v *showView, n int), qargs ...any) error {
		rows, err := s.db.Query(q, qargs...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var n int
			rows.Scan(&id, &n)
			if i, ok := index[id]; ok {
				set(&out[i], n)
			}
		}
		return rows.Err()
	}
	if len(out) <= 60 { // one show, or those that a search has found
		var listed []any
		for _, v := range out {
			listed = append(listed, v.ID)
		}
		if err := fill(`SELECT show_id, count(*) FROM items WHERE show_id IN (?`+strings.Repeat(",?", len(out)-1)+`) AND kind = 'episode' AND presence > 0 GROUP BY show_id`,
			func(v *showView, n int) { v.Episodes = n }, listed...); err != nil {
			return nil, err
		}
	} else if err := fill(`SELECT show_id, count(*) FROM items WHERE show_id IS NOT NULL AND kind = 'episode' AND presence > 0 GROUP BY show_id`, func(v *showView, n int) { v.Episodes = n }); err != nil {
		return nil, err
	}
	err = fill(`SELECT e.show_id, count(*) FROM progress p JOIN items e ON e.id = p.item_id WHERE p.user_id = ? AND p.played = 1 AND e.show_id IS NOT NULL AND e.presence > 0 GROUP BY e.show_id`,
		func(v *showView, n int) { v.Watched = n }, u.ID)
	return out, err
}

func orEmpty(v []itemView) []itemView {
	if v == nil {
		return []itemView{}
	}
	return v
}

// handleHome is the first screen: what to carry on with, what comes next,
// and how big the library is.
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	cont, err := s.loadItems(u, library.InProgress("p"), `p.updated_at DESC`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the library.")
		return
	}
	if len(cont) > 24 {
		cont = cont[:24]
	}
	next, err := s.nextUp(u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the library.")
		return
	}
	var movies, shows, lookupsPending int
	s.db.QueryRow(`SELECT count(*) FROM items WHERE kind IN ('movie','show') AND lookup_state=0`).Scan(&lookupsPending)
	s.db.QueryRow(`SELECT count(*) FROM items WHERE kind IN ('movie','video') AND presence>0`).Scan(&movies)
	s.db.QueryRow(`SELECT count(*) FROM items WHERE kind='show' AND presence>0`).Scan(&shows)
	pending, unreadable, _ := library.Pending(s.db)
	out := map[string]any{
		"continue": orEmpty(cont), "nextUp": orEmpty(next),
		"counts":     map[string]int{"movies": movies, "shows": shows},
		"lookups":    map[string]any{"on": s.lookupsOn(), "pending": lookupsPending, "running": s.enriching.Load()},
		"inspection": map[string]any{"available": s.ffprobe != "", "pending": pending, "unreadable": unreadable, "running": s.inspecting.Load()},
		// The library folders that cannot be reached now, or not in full.
		"away": s.foldersAway(),
	}
	if u.Role == "owner" {
		out["notices"] = s.notices()
	}
	writeJSON(w, http.StatusOK, out)
}

// nextUp finds, for every show the user is part-way through, the episode
// that follows the one they watched most recently.
func (s *Server) nextUp(u *User) ([]itemView, error) {
	// Step one: the shows this user has watched anything of (a short list),
	// the 300 they watched last.
	srows, err := s.db.Query(`SELECT e.show_id FROM progress p JOIN items e ON e.id = p.item_id WHERE p.user_id = ? AND e.show_id IS NOT NULL
		GROUP BY e.show_id ORDER BY max(p.updated_at) DESC LIMIT 300`, u.ID)
	if err != nil {
		return nil, err
	}
	var showIDs []any
	for srows.Next() {
		var id string
		srows.Scan(&id)
		showIDs = append(showIDs, id)
	}
	srows.Close()
	if len(showIDs) == 0 {
		return nil, nil
	}
	// Step two: those shows' episodes in order, through the show index.
	rows, err := s.db.Query(`SELECT e.show_id, e.id, e.season_number, e.episode_number, e.presence=0, COALESCE(p.played,0), COALESCE(p.position_ms,0), COALESCE(p.duration_ms,0), COALESCE(p.updated_at,0)
		FROM items e LEFT JOIN progress p ON p.item_id = e.id AND p.user_id = ?
		WHERE e.kind = 'episode' AND e.show_id IN (?`+strings.Repeat(",?", len(showIDs)-1)+`)
		ORDER BY e.show_id, e.season_number, e.episode_number`, append([]any{u.ID}, showIDs...)...)
	if err != nil {
		return nil, err
	}
	byShow := map[string][]episodeMark{}
	var order []string
	for rows.Next() {
		var show string
		var e episodeMark
		rows.Scan(&show, &e.id, &e.season, &e.episode, &e.gone, &e.Watched, &e.Place, &e.Length, &e.At)
		if _, ok := byShow[show]; !ok {
			order = append(order, show)
		}
		byShow[show] = append(byShow[show], e)
	}
	rows.Close()
	type pick struct {
		id   string
		when int64
	}
	var picks []pick
	for _, show := range order {
		if id, when := nextEpisode(byShow[show]); id != "" {
			picks = append(picks, pick{id, when})
		}
	}
	if len(picks) == 0 {
		return nil, nil
	}
	sort.Slice(picks, func(i, j int) bool { return picks[i].when > picks[j].when })
	idList := make([]any, len(picks))
	rank := map[string]int{}
	for i, p := range picks {
		idList[i] = p.id
		rank[p.id] = i
	}
	items, err := s.loadItems(u, `i.id IN (?`+strings.Repeat(",?", len(idList)-1)+`)`, "", idList...)
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool { return rank[items[i].ID] < rank[items[j].ID] })
	return items, nil
}

// episodeMark is an episode with what one viewer has watched of it.
type episodeMark struct {
	id              string
	season, episode int
	gone            bool // it has no file any more
	library.Mark
}

// nextEpisode is the episode of a show that comes next for a viewer, with
// the time they last watched something of it, or "" when there is none. It
// is the first one they have not watched after the one they watched last.
// Whoever is in the middle of an episode finds that one under "Continue
// watching", so nothing is next then. The episodes come in their order.
//
// An episode whose file is gone is not offered. But having watched it still
// says how far the viewer is: many people delete what they have seen.
func nextEpisode(eps []episodeMark) (id string, when int64) {
	last := -1
	for i, e := range eps {
		// A mark that says neither is one an earlier version left when an
		// episode was only opened.
		if e.Watched || e.Resume() > 0 {
			// Of several marked in the same moment (a whole season at
			// once), the latest episode counts.
			if last < 0 || e.At >= eps[last].At {
				last = i
			}
		}
	}
	if last < 0 || eps[last].Resume() > 0 && !eps[last].gone {
		return "", 0
	}
	for _, e := range eps[last+1:] {
		if e.season == 0 || e.gone || e.Watched && e.Resume() == 0 {
			continue // specials are never "next"
		}
		if e.Resume() > 0 {
			return "", 0
		}
		return e.id, eps[last].At
	}
	return "", 0
}

func (s *Server) handleMovies(w http.ResponseWriter, r *http.Request) {
	items, err := s.loadItems(currentUser(r), `i.kind IN ('movie','video')`, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the library.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": orEmpty(items)})
}

func (s *Server) handleShows(w http.ResponseWriter, r *http.Request) {
	shows, err := s.loadShows(currentUser(r), `1=1`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the library.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shows": shows})
}

func (s *Server) handleShow(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := chi.URLParam(r, "id")
	if !ids.Valid(id) {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	shows, err := s.loadShows(u, `sh.id = ?`, id)
	if err != nil || len(shows) != 1 {
		writeErr(w, http.StatusNotFound, "That show is not in the library.")
		return
	}
	eps, err := s.loadItems(u, `i.show_id = ?`, `i.season_number, i.episode_number`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the library.")
		return
	}
	type season struct {
		ID       string     `json:"id"`
		Number   int        `json:"number"`
		Title    string     `json:"title"`
		Episodes []itemView `json:"episodes"`
	}
	seasonIDs := map[int]string{}
	rows, err := s.db.Query(`SELECT season_number, id FROM items WHERE parent_id=? AND kind='season'`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the library.")
		return
	}
	for rows.Next() {
		var number int
		var seasonID string
		rows.Scan(&number, &seasonID)
		seasonIDs[number] = seasonID
	}
	rows.Close()
	seasons := []season{} // an empty list is sent as one, never as null
	for _, e := range eps {
		if len(seasons) == 0 || seasons[len(seasons)-1].Number != e.Season {
			title := fmt.Sprintf("Season %d", e.Season)
			if e.Season == 0 {
				title = "Specials"
			}
			seasons = append(seasons, season{ID: seasonIDs[e.Season], Number: e.Season, Title: title})
		}
		seasons[len(seasons)-1].Episodes = append(seasons[len(seasons)-1].Episodes, e)
	}
	// Specials go last.
	sort.SliceStable(seasons, func(i, j int) bool { return seasons[i].Number != 0 && seasons[j].Number == 0 })
	writeJSON(w, http.StatusOK, map[string]any{"show": shows[0], "seasons": seasons})
}

// ftsQuery turns what someone typed into a safe full-text query: each word
// is quoted and matched as a prefix, so no search syntax can be injected.
func ftsQuery(q string) string {
	var parts []string
	for _, word := range strings.Fields(q) {
		word = strings.Map(func(r rune) rune {
			if r == '"' || r < 32 {
				return -1
			}
			return r
		}, word)
		if word != "" && len(parts) < 8 {
			parts = append(parts, `"`+word+`"*`)
		}
	}
	return strings.Join(parts, " ")
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	q := ftsQuery(r.URL.Query().Get("q"))
	if q == "" || len(q) > 400 {
		writeJSON(w, http.StatusOK, map[string]any{"items": []itemView{}, "shows": []showView{}})
		return
	}
	rows, err := s.db.Query(`SELECT item_id FROM item_fts WHERE item_fts MATCH ? ORDER BY rank LIMIT 60`, q)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "That search could not be run.")
		return
	}
	var found []any
	for rows.Next() {
		var id string
		rows.Scan(&id)
		found = append(found, id)
	}
	rows.Close()
	items, shows := []itemView{}, []showView{}
	if len(found) > 0 {
		in := `(?` + strings.Repeat(",?", len(found)-1) + `)`
		if items, err = s.loadItems(u, `i.id IN `+in, "", found...); err != nil {
			writeErr(w, http.StatusInternalServerError, "Could not read the library.")
			return
		}
		if shows, err = s.loadShows(u, `sh.id IN `+in, found...); err != nil {
			writeErr(w, http.StatusInternalServerError, "Could not read the library.")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": orEmpty(items), "shows": shows})
}

var _ = sql.ErrNoRows

// handlePoster serves a poster from the artwork folder. The file name comes
// from the database, never from the request.
func (s *Server) handlePoster(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var name string
	if !ids.Valid(id) || s.db.QueryRow(`SELECT poster FROM items WHERE id=?`, id).Scan(&name) != nil || name == "" {
		writeErr(w, http.StatusNotFound, "No poster.")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if rel, ok := strings.CutPrefix(name, "local:"); ok {
		// A picture the owner keeps beside the film.
		var folder string
		var away int64
		err := s.db.QueryRow(`SELECT l.path, l.away_since FROM libraries l JOIN items i ON i.library_id=l.id WHERE i.id=?`, id).Scan(&folder, &away)
		if err != nil || away > 0 {
			writeErr(w, http.StatusNotFound, "No poster.")
			return
		}
		picture, at, err := library.Picture(r.Context(), folder, rel)
		if err != nil {
			writeErr(w, http.StatusNotFound, "No poster.")
			return
		}
		http.ServeContent(w, r, rel, at, bytes.NewReader(picture))
		return
	}
	f, st, err := openMedia(s.artworkDir(), name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "No poster.")
		return
	}
	defer f.Close()
	http.ServeContent(w, r, name, st.ModTime(), f)
}

// handleSettings reports the owner's settings. The key itself is never
// sent back, only whether one is saved.
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var pending, notFound, found int
	s.db.QueryRow(`SELECT count(*) FROM items WHERE kind IN ('movie','show') AND lookup_state=0`).Scan(&pending)
	s.db.QueryRow(`SELECT count(*) FROM items WHERE kind IN ('movie','show') AND lookup_state=2`).Scan(&notFound)
	s.db.QueryRow(`SELECT count(*) FROM items WHERE kind IN ('movie','show') AND lookup_state=1`).Scan(&found)
	writeJSON(w, http.StatusOK, map[string]any{
		"tmdbKeySaved": s.setting("tmdb_key") != "",
		"online":       s.setting("online_lookups") != "off",
		"lookups":      map[string]any{"pending": pending, "found": found, "notFound": notFound, "running": s.enriching.Load(), "problem": s.lookupErr.Load()},
	})
}

func (s *Server) handleSetTMDB(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		s.setSetting("tmdb_key", "")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if len(key) > 600 || strings.ContainsAny(key, " \t\r\n") {
		writeErr(w, http.StatusBadRequest, "That does not look like a TMDB key.")
		return
	}
	if err := s.newTMDB(key).Check(r.Context()); err != nil {
		msg := "TMDB could not be reached, so the key was not saved. Check the PC's internet connection and try again."
		if errors.Is(err, metadata.ErrBadKey) {
			msg = "TMDB did not accept that key. Copy it again from TMDB's API settings page."
		}
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.setSetting("tmdb_key", key); err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save the key.")
		return
	}
	s.log.Printf("a TMDB key was saved")
	s.enrichSoon()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSetOnline(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	v := "off"
	if in.On {
		v = "on"
	}
	if err := s.setSetting("online_lookups", v); err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save the setting.")
		return
	}
	s.enrichSoon()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
