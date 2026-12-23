package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
	"github.com/Matiaspnyhus/Local-media-project/internal/playback"
	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// textSubtitles are the subtitle formats made of text, which can be shown
// by any browser once converted. Picture subtitles (as on discs) cannot be
// shown yet.
var textSubtitles = map[string]bool{"subrip": true, "srt": true, "ass": true, "ssa": true, "webvtt": true, "vtt": true, "mov_text": true, "text": true}

type audioView struct {
	Index    int    `json:"index"`
	Label    string `json:"label"`
	Language string `json:"language"`
	Selected bool   `json:"selected"`
}

type subtitleView struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Language string `json:"language"`
	Forced   bool   `json:"forced"`
	Selected bool   `json:"selected"`
	URL      string `json:"url"`
}

// fileTracks is everything a file offers a viewer.
type fileTracks struct {
	media playback.Media
	// subs are the text subtitles, inside the file and beside it. Each has
	// a Key: "e2" is the third subtitle track inside the file, "x..." a
	// file beside it (see sidecarKey).
	subs     []playback.Subtitle
	pictures int // picture subtitles, which cannot be shown yet
	inside   int // subtitles of either kind inside the file, so far
}

// add puts in the next track of the file.
func (ft *fileTracks) add(st probe.Stream) {
	t := playback.Track{Codec: st.Codec, Tag: st.CodecTag, BitDepth: st.BitDepth, Channels: st.Channels, Language: st.Language, Title: st.Title,
		Default: st.Default, Forced: st.Forced, Commentary: st.Commentary, HearingImpaired: st.HearingImpaired}
	switch st.Kind {
	case "video":
		pictureOf(&t, st.Width, st.Height, st.FrameRate, st.ColorTransfer, st.SideData)
		ft.media.Video = append(ft.media.Video, t)
	case "audio":
		ft.media.Audio = append(ft.media.Audio, t)
	case "subtitle":
		if textSubtitles[t.Codec] {
			ft.subs = append(ft.subs, playback.Subtitle{Key: "e" + strconv.Itoa(ft.inside), Language: t.Language, Forced: t.Forced,
				HearingImpaired: t.HearingImpaired, Default: t.Default, Title: t.Title})
		} else {
			ft.pictures++
		}
		ft.inside++
	}
}

// loadTracks is what the library noted about a file.
func (s *Server) loadTracks(fileID string, probed bool, container string) (fileTracks, error) {
	ft := fileTracks{media: playback.Media{Probed: probed, Container: container}}
	// How many bits a second the file spends: only a lesson about a slow
	// connection asks, and a file that does not say is treated carefully.
	s.db.QueryRow(`SELECT bit_rate FROM files WHERE id=?`, fileID).Scan(&ft.media.BitRate)
	rows, err := s.db.Query(`SELECT kind, codec, codec_tag, bit_depth, channels, language, title, is_default, is_forced, is_commentary, is_hearing_impaired,
		width, height, frame_rate, color_transfer, side_data
		FROM streams WHERE file_id=? ORDER BY idx`, fileID)
	if err != nil {
		return ft, err
	}
	for rows.Next() {
		var st probe.Stream
		var def, forced, com, hi int
		if err := rows.Scan(&st.Kind, &st.Codec, &st.CodecTag, &st.BitDepth, &st.Channels, &st.Language, &st.Title, &def, &forced, &com, &hi,
			&st.Width, &st.Height, &st.FrameRate, &st.ColorTransfer, &st.SideData); err != nil {
			rows.Close()
			return ft, err
		}
		st.Default, st.Forced, st.Commentary, st.HearingImpaired = def != 0, forced != 0, com != 0, hi != 0
		ft.add(st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ft, err
	}
	return ft, s.addSidecars(&ft, fileID)
}

// tracksIn is the same for a file that has been inspected again, because it
// has changed since the library noted anything about it (see insideNow).
func (s *Server) tracksIn(fileID string, r probe.Result) (fileTracks, error) {
	ft := fileTracks{media: playback.Media{Probed: true, Container: r.Container, BitRate: int(r.BitRate)}}
	for _, st := range r.Streams {
		ft.add(st)
	}
	return ft, s.addSidecars(&ft, fileID)
}

// addSidecars puts in the subtitle files that lie beside a film.
func (s *Server) addSidecars(ft *fileTracks, fileID string) error {
	rows, err := s.db.Query(`SELECT rel_path, format, language, is_forced FROM sidecars WHERE file_id=? ORDER BY rel_path`, fileID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var rel, format, lang string
		var forced int
		if err := rows.Scan(&rel, &format, &lang, &forced); err != nil {
			return err
		}
		if textSubtitles[strings.ToLower(format)] {
			ft.subs = append(ft.subs, playback.Subtitle{Key: sidecarKey(rel), Language: lang, Forced: forced != 0})
		}
	}
	return rows.Err()
}

// sidecarKey names a subtitle file beside a film in addresses: "x" and a
// fingerprint of the file's path. It is not made from the file's row in the
// database, because every scan writes those rows afresh, and an address
// handed to a player must keep working after the next scan.
func sidecarKey(relPath string) string {
	sum := sha256.Sum256([]byte(relPath))
	return "x" + hex.EncodeToString(sum[:])[:32]
}

// sidecar finds the subtitle file beside a film that key names.
func (s *Server) sidecar(fileID, key string) (relPath, format string, ok bool) {
	rows, err := s.db.Query(`SELECT rel_path, format FROM sidecars WHERE file_id=?`, fileID)
	if err != nil {
		return "", "", false
	}
	defer rows.Close()
	for rows.Next() {
		if rows.Scan(&relPath, &format) == nil && sidecarKey(relPath) == key {
			return relPath, format, true
		}
	}
	return "", "", false
}

var languageNames = map[string]string{
	"en": "English", "no": "Norwegian", "nb": "Norwegian", "nn": "Norwegian (Nynorsk)", "sv": "Swedish", "da": "Danish", "fi": "Finnish",
	"is": "Icelandic", "de": "German", "fr": "French", "es": "Spanish", "it": "Italian", "pt": "Portuguese", "nl": "Dutch",
	"pl": "Polish", "ru": "Russian", "uk": "Ukrainian", "cs": "Czech", "hu": "Hungarian", "ro": "Romanian", "el": "Greek",
	"tr": "Turkish", "ar": "Arabic", "he": "Hebrew", "hi": "Hindi", "ja": "Japanese", "ko": "Korean", "zh": "Chinese",
	"th": "Thai", "vi": "Vietnamese", "id": "Indonesian",
}

func languageName(code string) string {
	l := playback.Lang(code)
	if n := languageNames[l]; n != "" {
		return n
	}
	if l == "" || l == "und" {
		return "Unknown language"
	}
	return strings.ToUpper(l)
}

func audioLabel(t playback.Track) string {
	label := languageName(t.Language) + " · " + playback.AudioName(t.Codec)
	switch t.Channels {
	case 1:
		label += " mono"
	case 2:
		label += " stereo"
	case 6:
		label += " 5.1"
	case 8:
		label += " 7.1"
	}
	if t.Commentary || strings.Contains(strings.ToLower(t.Title), "commentary") {
		label += " (commentary)"
	} else if t.Title != "" && len(t.Title) <= 40 {
		label += " (" + t.Title + ")"
	}
	return label
}

func subtitleLabel(t playback.Subtitle, beside bool) string {
	label := languageName(t.Language)
	switch {
	case t.Forced:
		label += " (only signs and foreign lines)"
	case t.HearingImpaired:
		label += " (with sounds described)"
	}
	if beside {
		label += " · separate file"
	}
	return label
}

func (s *Server) loadPrefs(userID string) playback.Prefs {
	p := playback.Prefs{Subs: "auto"}
	s.db.QueryRow(`SELECT audio_lang, sub_lang, subs FROM prefs WHERE user_id=?`, userID).Scan(&p.AudioLang, &p.SubLang, &p.Subs)
	return p
}

func (s *Server) handleGetPrefs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.loadPrefs(currentUser(r).ID))
}

var langCode = regexp.MustCompile(`^[a-z]{0,3}$`)

func (s *Server) handleSetPrefs(w http.ResponseWriter, r *http.Request) {
	var in playback.Prefs
	if !readJSON(w, r, &in) {
		return
	}
	if !langCode.MatchString(in.AudioLang) || !langCode.MatchString(in.SubLang) || (in.Subs != "auto" && in.Subs != "always" && in.Subs != "off") {
		writeErr(w, http.StatusBadRequest, "Those preferences could not be read.")
		return
	}
	_, err := s.db.Exec(`INSERT INTO prefs(user_id,audio_lang,sub_lang,subs) VALUES(?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET audio_lang=excluded.audio_lang, sub_lang=excluded.sub_lang, subs=excluded.subs`,
		currentUser(r).ID, in.AudioLang, in.SubLang, in.Subs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save.")
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// scopeOf is what a track choice is remembered for: the show an episode
// belongs to, or the film itself.
func (s *Server) scopeOf(itemID string) (string, error) {
	var showID sql.NullString
	if err := s.db.QueryRow(`SELECT show_id FROM items WHERE id=?`, itemID).Scan(&showID); err != nil {
		return "", err
	}
	if showID.Valid && showID.String != "" {
		return showID.String, nil
	}
	return itemID, nil
}

// playedFile is the tail of the query that finds a file of an item without
// regard to the device: the first copy the database gives. Only "open in
// another player" uses it, where no browser has to be able to play the
// file. The page's own player gets the copy its device plays best, and a
// pick of sound and subtitles is read against that copy (see
// playedVersion).
const playedFile = ` FROM items i JOIN versions v ON v.item_id=i.id JOIN files f ON f.version_id=v.id JOIN libraries l ON l.id=f.library_id
		WHERE i.id=? AND f.missing=0 ORDER BY f.away, f.part_index LIMIT 1`

// handleChoice remembers the sound and subtitles a viewer picked, so the
// same film, and the next episode of a show, start the same way.
//
// The page says which sound track is playing and which subtitle is showing
// (audioIndex and subKey), whichever of the two the viewer just changed.
// What is kept of them, their language and kind, is read from what Play has
// offered (see playOffers). A page loaded before those two were added sends
// only two languages and whether subtitles were on, which is kept as it
// comes.
//
// A film kept as several copies has one record for all of them. The pick
// is read against the copy it was made on. On a device that plays another
// copy, whose tracks may be different ones in a different order, it is used
// as a pick made in one episode is used in the next: the track of the same
// language and kind, and the same place only among several such (see
// playback.Choose).
func (s *Server) handleChoice(w http.ResponseWriter, r *http.Request) {
	itemID := chi.URLParam(r, "id")
	var in struct {
		AudioLang  string  `json:"audioLang"`
		SubLang    string  `json:"subLang"`
		SubsOn     bool    `json:"subsOn"`
		AudioIndex *int    `json:"audioIndex"` // counted from 0, -1 for none
		SubKey     *string `json:"subKey"`     // "" for off
	}
	if !readJSON(w, r, &in) {
		return
	}
	// A language is whatever the file, or a subtitle file's name, called
	// it: usually a short code, sometimes a word ("english"). It is only
	// ever compared, so only its length is checked.
	if !ids.Valid(itemID) || len(in.AudioLang) > 40 || len(in.SubLang) > 40 {
		writeErr(w, http.StatusBadRequest, "That choice could not be read.")
		return
	}
	scope, err := s.scopeOf(itemID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	mem := playback.Memory{AudioLang: playback.Lang(in.AudioLang), SubLang: playback.Lang(in.SubLang), SubsOn: in.SubsOn}
	if in.AudioIndex != nil && in.SubKey != nil {
		if ft, ok := s.offered(currentUser(r), itemID); ok {
			// A pick the file does not have (it changed meanwhile) is
			// not kept as one; the languages sent with it still are.
			if m, ok := playback.Remember(ft.media.Audio, ft.subs, *in.AudioIndex, *in.SubKey); ok {
				// A subtitle sent along with a change of sound is the one
				// the app itself had showing, not a pick (see AfterPick).
				u := currentUser(r).ID
				mem = playback.AfterPick(ft.media.Audio, ft.subs, s.loadPrefs(u), s.loadMemory(u, scope), m)
			}
		}
	}
	on, audioKind, audioIndex, subKey := 0, "", -1, ""
	if mem.SubsOn {
		on = 1
	}
	if mem.Commentary {
		audioKind = "commentary"
	}
	if mem.Pick != nil {
		audioIndex, subKey = mem.Pick.Audio, mem.Pick.Subtitle
	}
	_, err = s.db.Exec(`INSERT INTO track_memory(user_id,scope_id,audio_lang,sub_lang,subs_on,audio_index,audio_kind,sub_key,sub_kind,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id,scope_id) DO UPDATE SET audio_lang=excluded.audio_lang, sub_lang=excluded.sub_lang, subs_on=excluded.subs_on,
		audio_index=excluded.audio_index, audio_kind=excluded.audio_kind, sub_key=excluded.sub_key, sub_kind=excluded.sub_kind, updated_at=excluded.updated_at`,
		currentUser(r).ID, scope, mem.AudioLang, mem.SubLang, on, audioIndex, audioKind, subKey, mem.SubKind, time.Now().Unix())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// loadMemory reads what a viewer last picked for a show or a film, or nil
// if nothing was.
func (s *Server) loadMemory(userID, scope string) *playback.Memory {
	var m playback.Memory
	var on, audioIndex int
	var audioKind, subKey string
	if s.db.QueryRow(`SELECT audio_lang, sub_lang, subs_on, audio_index, audio_kind, sub_key, sub_kind FROM track_memory WHERE user_id=? AND scope_id=?`,
		userID, scope).Scan(&m.AudioLang, &m.SubLang, &on, &audioIndex, &audioKind, &subKey, &m.SubKind) != nil {
		return nil
	}
	m.SubsOn, m.Commentary = on != 0, audioKind == "commentary"
	// A record from an earlier version has neither a kind nor a track. One
	// with a track and no kind is such a record after a pick of sound alone.
	if m.SubKind != "" || audioIndex >= 0 {
		m.Pick = &playback.Pick{Audio: audioIndex, Subtitle: subKey}
	}
	return &m
}

// playerClocks is how the place a viewer stopped at stays the film's own
// time whichever way the film reaches the device.
//
// A repackaged film can play with its clock a little ahead of the film's
// own (see hls.Grid.LeadMs): every time its player reports, and every time
// it is given, is that much later than the same moment in the file played
// as it is. The page knows nothing of this, and does not need to. Play
// notes how far ahead the player it has just answered will run, and gives
// that player the place to carry on from on the player's clock, with the
// length of the player's timeline. What the player then reports is moved
// back by as much before it is saved (see handleProgress).
//
// A note is kept by sign-in and film, in memory, and only for a clock that
// does run ahead, which few do. It outlives the conversion it was made
// for: the last things a page does are to save the place and to stop the
// conversion, and the two can arrive in either order. It is lost when the
// program restarts. So are the chunk addresses the page holds, and the
// page then has to ask Play again, which makes the note afresh.
type playerClocks struct {
	mu    sync.Mutex
	ahead map[string]int64 // milliseconds, by sign-in and item
}

// maxClockNotes bounds the notes. Signing out does not remove a sign-in's
// notes, so they are all dropped when there are this many; a player still
// open then saves a few seconds late until its film is next started.
const maxClockNotes = 2000

// noteClock records that the player this sign-in has just been given for
// an item runs aheadMs ahead of the film: 0 for a file sent as it is and
// for nearly every repackaged one.
func (s *Server) noteClock(sessionID, itemID string, aheadMs int64) {
	c := &s.helpers.clocks
	key := sessionID + " " + itemID
	c.mu.Lock()
	defer c.mu.Unlock()
	if aheadMs <= 0 {
		delete(c.ahead, key)
		return
	}
	if c.ahead == nil || len(c.ahead) >= maxClockNotes {
		c.ahead = map[string]int64{}
	}
	c.ahead[key] = aheadMs
}

// clockAhead is how far ahead of the film the player runs that this
// sign-in was last given for an item, in milliseconds.
func (s *Server) clockAhead(sessionID, itemID string) int64 {
	c := &s.helpers.clocks
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ahead[sessionID+" "+itemID]
}

// playOffers is what Play has offered each viewer of a film: its sound tracks
// and its subtitles, in the order the page lists them. The page says which of
// them was picked by its place in those lists, so that is what a pick is read
// against.
//
// What the library knows about the film is not always the same. Its file may
// have been replaced since the library was looked over, and Play may then have
// offered what is in the new one. The fault: English was picked, the second
// track of the new file, and Norwegian was remembered, the second track of the
// old one, for an episode for the whole show. Nor will it do to look at what
// is in the file now: a film that is sent as it is, is still offered by what
// the library knows.
//
// An offer is kept by sign-in and film, in memory. After a restart, until Play
// is pressed again, a pick is read against what the library knows.
type playOffers struct {
	mu   sync.Mutex
	made map[string]fileTracks // by sign-in and item
}

// maxOffers bounds the offers that are kept. As with maxClockNotes, they are
// all dropped when there are this many.
const maxOffers = 1000

// noteOffer records what Play offers this sign-in of an item.
func (s *Server) noteOffer(sessionID, itemID string, ft fileTracks) {
	o := &s.helpers.offers
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.made == nil || len(o.made) >= maxOffers {
		o.made = map[string]fileTracks{}
	}
	o.made[sessionID+" "+itemID] = ft
}

// offered is what the viewer's page lists for an item: what Play last offered
// this sign-in or, where that is not known, what the library knows about the
// copy this device plays.
func (s *Server) offered(u *User, itemID string) (ft fileTracks, ok bool) {
	o := &s.helpers.offers
	o.mu.Lock()
	ft, ok = o.made[u.SessionID+" "+itemID]
	o.mu.Unlock()
	if ok {
		return ft, true
	}
	ver, err := s.playedVersion(u, itemID)
	if err != nil || ver == nil {
		return ft, false
	}
	ft, err = s.loadTracks(ver.fileID, ver.probed, ver.container)
	return ft, err == nil
}

// playCaps is what this device says it can play. What this PC can do for
// it (repackage, convert) is a separate matter: see limits.
func (s *Server) playCaps(u *User) *playback.Caps {
	return s.capsFor(u)
}

// byConverter says that a film reaches the device through the converter
// program, which repackages it at the least, and not as the file it is.
func byConverter(p playback.Plan) bool {
	return p.Method == playback.Remux || p.Method == playback.Audio || p.Method == playback.Convert
}

// playWish is what a page may say with a Play.
type playWish struct {
	Audio *int `json:"audio"`
	// Lower asks for a lighter picture: the number of the best setting
	// that may be used (see playback.Want.Lower).
	Lower int `json:"lower"`
}

func (s *Server) handlePlay(w http.ResponseWriter, r *http.Request) {
	itemID := chi.URLParam(r, "id")
	if !ids.Valid(itemID) {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	var in playWish
	if r.Body != nil {
		json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&in) // the body is optional
	}
	if in.Lower < 0 || in.Lower > playback.NumRungs+1 {
		in.Lower = 0 // nonsense is ignored, not obeyed
	}
	// How long this request waits for the helper programs, in all.
	patience, cancel := context.WithTimeout(r.Context(), playWait)
	defer cancel()
	s.play(patience, w, r, itemID, in, nil, 0)
}

// play answers a Play. passed are the copies of the film that it has looked at
// already, and that another one is better than; the best of them would take
// this much effort (0: none was passed). When the other one turns out to be no
// better, nothing is answered and the result is false: the one that was passed
// is played after all.
func (s *Server) play(patience context.Context, w http.ResponseWriter, r *http.Request, itemID string, in playWish, passed []string, effortPassed int) bool {
	u := currentUser(r)
	// Of several copies of the film, the one this device plays best: the
	// same one the lists judged it by.
	ver, err := s.playedVersion(u, itemID, passed...)
	if err == nil && ver != nil && ver.undecided && s.converterAnswers(patience) {
		ver, err = s.playedVersion(u, itemID, passed...) // now that it is known what the PC can do
	}
	if err != nil || ver == nil {
		writeErr(w, http.StatusNotFound, "That file is not available right now.")
		return true
	}
	fileID, rel, libPath, size, mtime, durationMs := ver.fileID, ver.rel, ver.libPath, ver.size, ver.mtime, ver.durationMs
	var title string
	s.db.QueryRow(`SELECT title FROM items WHERE id=?`, itemID).Scan(&title)
	var mark library.Mark
	s.db.QueryRow(`SELECT position_ms, duration_ms, played FROM progress WHERE user_id=? AND item_id=?`, u.ID, itemID).Scan(&mark.Place, &mark.Length, &mark.Watched)
	pos := mark.Resume()
	if views, _ := s.loadItems(u, `i.id = ?`, "", itemID); len(views) == 1 {
		title = views[0].Display()
	}
	container := ver.container
	ft, err := s.loadTracks(fileID, ver.probed, container)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the file's details.")
		return true
	}

	// Which sound and subtitles to start with.
	var mem *playback.Memory
	if scope, err := s.scopeOf(itemID); err == nil {
		mem = s.loadMemory(u.ID, scope)
	}
	prefs := s.loadPrefs(u.ID)
	caps, limits := s.playCaps(u), s.limits(u)
	var choice playback.Choice
	var want playback.Want
	var plan playback.Plan
	decide := func() {
		choice = playback.Choose(ft.media.Audio, ft.subs, prefs, mem)
		if in.Audio != nil && *in.Audio >= 0 && *in.Audio < len(ft.media.Audio) {
			choice.Audio = *in.Audio
		}
		// The viewer picked the sound for this play only if the request names
		// it; otherwise it comes from their settings or an earlier pick.
		want = playback.Want{Audio: choice.Audio, AudioAuto: in.Audio == nil, Subtitle: -1, Lower: in.Lower}
		plan = planOf(ft.media, durationMs, caps, want, limits)
		if plan.Playable == playback.No {
			// The preferred sound track may be what stands in the way (it takes
			// repackaging to switch, which a file that does not say how long it
			// is cannot have). The file's own main track is better than nothing.
			// This second plan is the one the copy was judged by (see judge),
			// with this viewer's wish for a lighter picture and the PC as busy
			// as it is now, so a copy the lists say plays is not refused here
			// for its sound.
			main := want
			main.Audio, main.AudioAuto = -1, false
			if alt := planOf(ft.media, durationMs, caps, main, limits); alt.Playable != playback.No {
				plan, want = alt, main
			}
		}
	}
	decide()

	path := filepath.Join(libPath, filepath.FromSlash(rel))
	now := fileNow{id: fileID, library: libPath, path: path, size: size, mtime: mtime}
	if byConverter(plan) {
		// Before any helper program is pointed at the file: it must be a
		// real file inside its library, and be there. (A drive that was
		// unplugged takes its films with it.)
		f, st, err := openMedia(libPath, rel)
		if err != nil {
			writeErr(w, http.StatusNotFound, "That file is not available right now.")
			return true
		}
		f.Close()
		// What is found out about the file from here on is kept for the
		// file as it is at this moment. The library may have noted its size
		// and date before it was replaced by another of the same name.
		now.size, now.mtime = st.Size(), st.ModTime().Unix()
	}
	if byConverter(plan) && s.changed(now) {
		// What the library knows is about the file as it was. Its length,
		// its tracks and even its format may be others now, so the decision
		// is made again with what is in it.
		inside, err := s.insideNow(patience, now)
		switch {
		case err == nil:
			if ft, err = s.tracksIn(fileID, inside); err != nil {
				writeErr(w, http.StatusInternalServerError, "Could not read the file's details.")
				return true
			}
			container, durationMs = inside.Container, inside.DurationMs
			decide()
			if effort := (&version{plan: plan}).effort(); effort > work(playback.Convert) {
				// This copy was picked for what its file was before, and what
				// is in it now may not play. Another copy that does is better.
				s.converterAnswers(patience) // whether one does may hang on it
				passed = append(passed, fileID)
				least := effort
				if effortPassed > 0 {
					least = min(effort, effortPassed)
				}
				if other, err := s.playedVersion(u, itemID, passed...); err == nil && other != nil && other.effort() < least && s.play(patience, w, r, itemID, in, passed, least) {
					return true
				}
				if effortPassed > 0 && effort >= effortPassed {
					return false
				}
			}
		case r.Context().Err() != nil || s.notInTime(w, now, err):
			return true // the viewer has gone, or has been told to try again
		default:
			// It is played by what was known before, which is all there is.
			s.log.Printf("%s has changed since the library was looked over, and what is in it now could not be read: %s", filepath.Base(path), s.pathless(strings.ReplaceAll(err.Error(), path, filepath.Base(path))))
		}
	}
	var grid hls.Grid
	var convert *hls.Convert
	if plan.Method == playback.Convert {
		// Converting starts from a few facts about the picture (where its
		// clock stands, how fast its frames come, what shape they are),
		// found by a short look at the file the first time.
		facts, err := s.pictureFacts(patience, now)
		if err == nil && facts.RateNum > 0 && facts.RateDen > 0 {
			// The decision went by the frame rate the library noted. The
			// converter goes by the one the look has found, which is the
			// truer of the two. The decision is made again with that one,
			// so that what it says is lost is what the converter leaves out.
			ft.media.Video[0].FrameRate = float64(facts.RateNum) / float64(facts.RateDen)
			// The same goes for HDR (see lightOf).
			ft.media.Video[0].Transfer, ft.media.Video[0].DoVi = lightOf(facts)
			plan = planOf(ft.media, durationMs, caps, want, limits)
		}
		if err == nil && plan.Method == playback.Convert {
			can, _ := s.abilities()
			grid, convert, err = convertSpec(facts, can, plan.Video)
		}
		if err != nil {
			if r.Context().Err() != nil || s.notInTime(w, now, err) {
				return true // the viewer has gone, or has been told to try again
			}
			s.log.Printf("%s cannot be converted: %s", filepath.Base(path), s.pathless(strings.ReplaceAll(err.Error(), path, filepath.Base(path))))
			plan = unplayable(plan, "This PC could not work out how to convert this film's picture.")
			plan.PCCannot = true
		}
	}

	var subtitleShift int64
	ext := strings.ToLower(filepath.Ext(rel))
	out := map[string]any{
		"title":      title,
		"positionMs": pos,
		"durationMs": durationMs,
		"container":  strings.TrimPrefix(ext, "."),
		"explain":    plan.Explain(),
	}
	if byConverter(plan) {
		if convert == nil {
			grid = s.grid(r.Context(), fileID, path, now.size, now.mtime, durationMs)
		}
		spec := hls.Spec{Path: path, Grid: grid, VideoCodec: ft.media.Video[0].Codec,
			AudioTrack: plan.AudioTrack, AudioCopy: plan.AudioCopy, Owner: u.SessionID, Convert: convert}
		if plan.AudioTrack >= 0 && plan.AudioTrack < len(ft.media.Audio) {
			// The converter treats some sound differently when it is passed
			// on untouched (AAC out of a TV recording needs rewrapping).
			spec.AudioCodec = ft.media.Audio[plan.AudioTrack].Codec
		}
		token := s.hls.Open(spec)
		s.noteConversion(token, path)
		// A clip cut out of a longer film without re-encoding plays with its
		// clock a little ahead (see hls.Grid.LeadMs); its subtitles are
		// moved by the same amount.
		subtitleShift = grid.LeadMs
		out["url"] = "/hls/" + token + "/index.m3u8"
		out["mimeType"] = "application/vnd.apple.mpegurl"
		out["hls"] = token
	} else {
		exp := time.Now().Add(linkLife).Unix()
		sig := auth.SignLink(s.linkKey, fileID, exp, u.SessionID)
		out["url"] = "/stream/" + fileID + "?e=" + strconv.FormatInt(exp, 10) + "&s=" + u.SessionID + "&g=" + sig
		out["mimeType"] = mediaType(rel, container)
	}
	// The place to carry on from is kept in the film's own time. The player
	// this answer is for gets it on its own clock, and what it reports from
	// now on is read on that clock (see playerClocks). A film that starts
	// from the beginning needs no place: its player starts where its list
	// of chunks tells it to.
	s.noteClock(u.SessionID, itemID, subtitleShift)
	if pos > 0 {
		out["positionMs"] = pos + subtitleShift
	}
	// The length goes with the place: it is the length of this player's
	// timeline, which is longer than the film by what its clock runs ahead.
	// The page compares the two, so as not to carry on within the last few
	// seconds of a film, and two times on different clocks made it start
	// such a clip from the beginning when it had been stopped a little
	// before that.
	out["durationMs"] = durationMs + subtitleShift
	// For the page, should it ever need the film's own time from its
	// player's clock: it is the player's time less this.
	out["clockAheadMs"] = subtitleShift
	out["plan"] = viewOf(plan, ft.media.Probed)

	audio := []audioView{}
	for i, t := range ft.media.Audio {
		audio = append(audio, audioView{Index: i, Label: audioLabel(t), Language: playback.Lang(t.Language), Selected: i == plan.AudioTrack})
	}
	subs := []subtitleView{}
	shift := ""
	if subtitleShift > 0 {
		shift = "?shift=" + strconv.FormatInt(subtitleShift, 10)
	}
	for i, t := range ft.subs {
		subs = append(subs, subtitleView{Key: t.Key, Label: subtitleLabel(t, strings.HasPrefix(t.Key, "x")), Language: playback.Lang(t.Language),
			Forced: t.Forced, Selected: i == choice.Subtitle, URL: "/api/files/" + fileID + "/subtitles/" + t.Key + shift})
	}
	out["audio"], out["subtitles"], out["pictureSubtitles"] = audio, subs, ft.pictures
	s.noteOffer(u.SessionID, itemID, ft)
	writeJSON(w, http.StatusOK, out)
	return true
}

// hlsOwner checks a chunk address: the token must be a live session's, and
// the sign-in it belongs to must still be signed in and not have run out
// (the same test as for the cookie, see signInAlive). When it is not,
// everything being converted for that sign-in is stopped.
func (s *Server) hlsOwner(w http.ResponseWriter, r *http.Request) (token string, ok bool) {
	token = chi.URLParam(r, "token")
	owner := ""
	if s.hls != nil && ids.Valid(token) {
		owner = s.hls.Owner(token)
	}
	if owner == "" {
		writeErr(w, http.StatusForbidden, "This link is not valid any more.")
		return "", false
	}
	if !s.signInAlive(owner) {
		s.hls.Drop(owner)
		writeErr(w, http.StatusForbidden, "This link is not valid any more.")
		return "", false
	}
	return token, true
}

func hlsError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, hls.ErrNoSession), errors.Is(err, hls.ErrPastEnd):
		writeErr(w, http.StatusNotFound, "Not found.")
	case errors.Is(err, hls.ErrSuperseded):
		// A newer request moved the converter while this one waited. Most
		// often this request's player has moved on too and is not even
		// listening. If it does still want the chunk, it must ask again:
		// the app's player (hls.js) does that after an answer in the 500s
		// and gives up for good after one in the 400s.
		w.Header().Set("Retry-After", "1")
		writeErr(w, http.StatusServiceUnavailable, "The film was moved to another place while this part was being prepared. Ask for it again.")
	case errors.Is(err, context.Canceled):
		writeErr(w, http.StatusConflict, "The player moved elsewhere in the film.")
	default:
		// What the converter itself has to say about it is for the viewer.
		say := "This part could not be prepared."
		var trouble *hls.Trouble
		if errors.As(err, &trouble) {
			say = trouble.Say
		}
		writeErr(w, http.StatusInternalServerError, say)
	}
}

// The three chunk routes have the SignedLink policy: no cookie is needed,
// because phones and TVs fetch media with players that do not send one.

func (s *Server) handleHLSList(w http.ResponseWriter, r *http.Request) {
	token, ok := s.hlsOwner(w, r)
	if !ok {
		return
	}
	list, err := s.hls.Playlist(token)
	if err != nil {
		hlsError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(list)
}

func (s *Server) handleHLSInit(w http.ResponseWriter, r *http.Request) {
	token, ok := s.hlsOwner(w, r)
	if !ok {
		return
	}
	b, err := s.hls.Init(r.Context(), token)
	if err != nil {
		s.hlsFailed(w, "header", err)
		return
	}
	s.lastStream.Store(time.Now().Unix())
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func (s *Server) handleHLSSegment(w http.ResponseWriter, r *http.Request) {
	token, ok := s.hlsOwner(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil || n < 0 || n > 1<<20 {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	b, err := s.hls.Segment(r.Context(), token, n)
	if err != nil {
		s.hlsFailed(w, "chunk "+strconv.Itoa(n), err)
		return
	}
	s.lastStream.Store(time.Now().Unix())
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func (s *Server) hlsFailed(w http.ResponseWriter, what string, err error) {
	if !errors.Is(err, hls.ErrNoSession) && !errors.Is(err, hls.ErrPastEnd) && !errors.Is(err, hls.ErrSuperseded) && !errors.Is(err, context.Canceled) {
		// The error quotes ffmpeg, which names files by their full path.
		why := s.pathless(err.Error())
		if trouble := (*hls.Trouble)(nil); !errors.As(err, &trouble) { // one of those has the converter's own line in the log
			s.log.Printf("converting: %s failed: %s", what, why)
		}
		s.events.add(clientEvent{Time: time.Now().UTC().Format(time.RFC3339), Kind: "convert-failed", Detail: what + ": " + why})
	}
	hlsError(w, err)
}

// noteConversion remembers which file an open conversion reads (see
// pathless), and forgets the ones whose conversion is over.
func (s *Server) noteConversion(token, path string) {
	s.convMu.Lock()
	var known []string
	for t := range s.converting {
		known = append(known, t)
	}
	s.convMu.Unlock()
	var over []string
	for _, t := range known {
		if s.hls.Owner(t) == "" { // asked without convMu held: the converter has a lock of its own
			over = append(over, t)
		}
	}
	s.convMu.Lock()
	defer s.convMu.Unlock()
	for _, t := range over {
		delete(s.converting, t)
	}
	if s.converting == nil {
		s.converting = map[string]string{}
	}
	s.converting[token] = path
}

// pathless takes folder names out of text that quotes the converter or the
// operating system, before the text is logged or kept for the support
// bundle. ffmpeg names a file it cannot open by its full path, and on the
// owner's PC that path holds their account name, or the name or address of
// their network drive. The file's own name stays, because it says which
// film had the problem. The data folder and the folder the program was
// installed in, with ffmpeg and ffprobe beside it, are under the account's
// name too, and each becomes a placeholder.
func (s *Server) pathless(text string) string {
	s.convMu.Lock()
	for _, p := range s.converting {
		text = strings.ReplaceAll(text, p, filepath.Base(p))
	}
	s.convMu.Unlock()
	if s.dataDir != "" {
		if dir, err := filepath.Abs(s.dataDir); err == nil {
			text = hideFolder(text, dir, "[data folder]")
		}
	}
	for _, program := range []string{s.ffmpeg, s.ffprobe} {
		if program != "" {
			text = hideFolder(text, filepath.Dir(program), "[program folder]")
		}
	}
	return text
}

// hideFolder puts a placeholder wherever text names a folder by its full
// path. The path is looked for as it is and as Go writes it inside quotes
// ("C:\\Users\\..."), which some errors do with the name of a program they
// could not find. Anything but a full path is left alone: a folder given
// as "data" is also an ordinary word.
func hideFolder(text, dir, placeholder string) string {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || filepath.Dir(dir) == dir {
		return text
	}
	text = strings.ReplaceAll(text, dir, placeholder)
	if quoted := strconv.Quote(dir); quoted != `"`+dir+`"` {
		text = strings.ReplaceAll(text, quoted[1:len(quoted)-1], placeholder)
	}
	return text
}

// handleHLSStop ends a conversion at once when its viewer closes the player.
func (s *Server) handleHLSStop(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if !ids.Valid(token) {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	if s.hls != nil && s.hls.Owner(token) == currentUser(r).SessionID {
		s.hls.Stop(token)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

var subtitleKey = regexp.MustCompile(`^(e[0-9]{1,3}|x[0-9a-f]{32})$`)

// handleSubtitle serves one subtitle as WebVTT, the text format browsers
// show. Files beside the video in the common formats are converted here;
// tracks inside the video are taken out by ffmpeg, sent as they come, and
// kept for next time.
func (s *Server) handleSubtitle(w http.ResponseWriter, r *http.Request) {
	fileID, key := chi.URLParam(r, "fileID"), chi.URLParam(r, "key")
	if !ids.Valid(fileID) || !subtitleKey.MatchString(key) {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	var libPath, rel string
	if err := s.db.QueryRow(`SELECT l.path, f.rel_path FROM files f JOIN libraries l ON l.id=f.library_id WHERE f.id=? AND f.missing=0`,
		fileID).Scan(&libPath, &rel); err != nil {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if ms, err := strconv.ParseInt(r.URL.Query().Get("shift"), 10, 64); err == nil && ms > 0 && ms <= maxSubtitleShiftMs {
		later := &laterVTT{ResponseWriter: w, ms: ms}
		defer later.finish()
		w = later
	}
	if key[0] == 'x' {
		subRel, format, ok := s.sidecar(fileID, key)
		if !ok {
			writeErr(w, http.StatusNotFound, "Not found.")
			return
		}
		f, st, err := openMedia(libPath, subRel)
		if err != nil || st.Size() > 20<<20 {
			writeErr(w, http.StatusNotFound, "That subtitle file is not available.")
			return
		}
		format = strings.ToLower(format)
		if format != "srt" && format != "subrip" && format != "vtt" && format != "webvtt" {
			// Every other format goes through ffmpeg, which reads the file
			// itself (but for a file saved two bytes a letter, which is read
			// for it: see runSubtitleJob).
			f.Close()
			s.subtitleByFFmpeg(w, r, filepath.Join(libPath, filepath.FromSlash(subRel)), 0, true, keptName(fileID, key, st.Size(), st.ModTime().Unix()))
			return
		}
		raw, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			writeErr(w, http.StatusNotFound, "That subtitle file is not available.")
			return
		}
		if format == "srt" || format == "subrip" {
			w.Write(srtToVTT(raw))
		} else {
			w.Write(decodeText(raw))
		}
		return
	}
	f, st, err := openMedia(libPath, rel)
	if err != nil {
		writeErr(w, http.StatusNotFound, "That file is not available right now.")
		return
	}
	f.Close()
	// Of the file as it is now: of one that has been replaced, the kept copy
	// is the old film's.
	now := fileNow{id: fileID, library: libPath, path: filepath.Join(libPath, filepath.FromSlash(rel)), size: st.Size(), mtime: st.ModTime().Unix()}
	n, _ := strconv.Atoi(key[1:])
	if !textSubtitles[s.subtitleCodec(r.Context(), now, n)] {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	s.subtitleByFFmpeg(w, r, now.path, n, false, keptName(fileID, key, now.size, now.mtime))
}

// subtitleCodec is the format of a subtitle track inside a file, counted from
// 0, and "" where there is none.
func (s *Server) subtitleCodec(ctx context.Context, f fileNow, n int) string {
	if s.changed(f) {
		// Play has offered what is in the file now, and so must this.
		ctx, cancel := context.WithTimeout(ctx, playWait)
		defer cancel()
		if inside, err := s.insideNow(ctx, f); err == nil {
			for _, st := range inside.Streams {
				if st.Kind == "subtitle" {
					if n == 0 {
						return st.Codec
					}
					n--
				}
			}
			return ""
		}
	}
	var codec string
	s.db.QueryRow(`SELECT codec FROM streams WHERE file_id=? AND kind='subtitle' ORDER BY idx LIMIT 1 OFFSET ?`, f.id, n).Scan(&codec)
	return codec
}

// convertsPictures says whether this PC converts the picture of films a
// device cannot show, for the settings page: yes, no, or unknown while its
// converter has not said what it can do.
func (s *Server) convertsPictures() playback.Answer {
	switch l := s.limits(nil); {
	case l.Convert:
		return playback.Yes
	case l.Converter == playback.ConverterAsked, l.Converter == playback.ConverterSilent:
		return playback.Unknown
	}
	return playback.No
}

// handleDiagnostics says what this device reported it can play and what the
// PC has to convert with: the facts behind every "why is this converting?".
func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	out := map[string]any{
		"device":    s.capsFor(u),
		"inspector": s.ffprobe != "",
		"converter": s.hls != nil,
		// Whether it converts pictures as well as sound: yes, no, unknown.
		"convertsPictures": s.convertsPictures(),
		"running":          0, // conversions at work this moment
		"open":             0, // films open for conversion, working or not
		"userAgent":        r.UserAgent(),
	}
	if s.hls != nil {
		out["running"], out["open"] = s.hls.Running(), s.hls.Sessions()
	}
	writeJSON(w, http.StatusOK, out)
}
