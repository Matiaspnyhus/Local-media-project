"""Applies, to my scratch copy only, the least that lets a TV's player fetch our streams."""
import re
R='/tmp/claude-0/s/468649698126/scratchpad/casting-own-side/ours-patched/'
def edit(path, old, new, count=1):
    s=open(R+path).read(); assert s.count(old)>=1, (path, old[:60]); s=s.replace(old,new,count); open(R+path,'w').write(s)

# 1. the routes: HEAD and OPTIONS beside GET, and subtitles under a signed address
edit('internal/server/routes.go','''		{"GET", "/hls/{token}/seg-{n}.m4s", SignedLink, s.handleHLSSegment},
''','''		{"GET", "/hls/{token}/seg-{n}.m4s", SignedLink, s.handleHLSSegment},
		{"GET", "/stream/{fileID}/subtitles/{key}", SignedLink, s.handleSignedSubtitle},

		{"HEAD", "/stream/{fileID}", SignedLink, s.handleStream},
		{"HEAD", "/hls/{token}/index.m3u8", SignedLink, s.handleHLSList},
		{"HEAD", "/hls/{token}/init.mp4", SignedLink, s.handleHLSInit},
		{"HEAD", "/hls/{token}/seg-{n}.m4s", SignedLink, s.handleHLSSegment},
		{"HEAD", "/stream/{fileID}/subtitles/{key}", SignedLink, s.handleSignedSubtitle},
		{"OPTIONS", "/stream/{fileID}", SignedLink, s.handlePreflight},
		{"OPTIONS", "/hls/{token}/index.m3u8", SignedLink, s.handlePreflight},
		{"OPTIONS", "/hls/{token}/init.mp4", SignedLink, s.handlePreflight},
		{"OPTIONS", "/hls/{token}/seg-{n}.m4s", SignedLink, s.handlePreflight},
		{"OPTIONS", "/stream/{fileID}/subtitles/{key}", SignedLink, s.handlePreflight},
''')
# 2. the guard: another page may read what is behind a secret address, without cookies
edit('internal/server/server.go','''		if r.Method != http.MethodGet && r.Method != http.MethodHead {
''','''		if rt.Policy == SignedLink {
			// A TV's player is a page from elsewhere. It may read what a
			// secret address holds; "*" never sends or accepts a cookie.
			h.Set("Access-Control-Allow-Origin", "*")
			h.Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Content-Type, Accept-Encoding, Range")
			h.Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")
		}
		preflight := r.Method == http.MethodOptions && rt.Policy == SignedLink
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !preflight {
''')
# 3. chunks and the list with their length, in parts when asked
edit('internal/server/routes_play.go','''	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(list)
''','''	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(list))
''')
s=open(R+'internal/server/routes_play.go').read()
assert s.count('''	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
''')==2
s=s.replace('''	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
''','''	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
''')
if '"bytes"' not in s: s=s.replace('import (\n','import (\n\t"bytes"\n',1)
open(R+'internal/server/routes_play.go','w').write(s)
# 4. what network TVs ask of a file
edit('internal/server/routes.go','''	noStore(w)
	http.ServeContent(&watchedStream{''','''	noStore(w)
	dlnaHeaders(w, r)
	http.ServeContent(&watchedStream{''')
open(R+'internal/server/tvstream.go','w').write('''package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// handlePreflight answers a player that asks whether it may ask.
func (s *Server) handlePreflight(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// dlnaHeaders says about a file what TVs that speak DLNA ask to know. The
// names are written past http.Header.Set, which would change their letters.
func dlnaHeaders(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h["transferMode.dlna.org"] = []string{"Streaming"}
	if r.Header.Get("getcontentFeatures.dlna.org") == "1" {
		h["contentFeatures.dlna.org"] = []string{"DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000"}
	}
}

// handleSignedSubtitle sends a subtitle to a player that has no cookie. The
// signature covers the file, the subtitle, the moment it ends and the
// sign-in; it ends with the sign-in like every other link.
func (s *Server) handleSignedSubtitle(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fileID, key := chi.URLParam(r, "fileID"), chi.URLParam(r, "key")
	exp, err := strconv.ParseInt(q.Get("e"), 10, 64)
	if err != nil || !ids.Valid(fileID) || !subtitleKey.MatchString(key) || !ids.Valid(q.Get("s")) ||
		!auth.VerifyLink(s.linkKey, fileID+"/"+key, exp, q.Get("s"), q.Get("g")) || time.Now().Unix() > exp || !s.signInAlive(q.Get("s")) {
		writeErr(w, http.StatusForbidden, "This link is not valid any more.")
		return
	}
	s.handleSubtitle(w, r)
}
''')
# 5. for this trial only: the play answer carries the signed subtitle address too
edit('internal/server/routes_play.go','URL: "/api/files/" + fileID + "/subtitles/" + t.Key + shift})','URL: "/api/files/" + fileID + "/subtitles/" + t.Key + shift, TVURL: s.tvSubtitle(fileID, t.Key, u.SessionID, subtitleShift)})')
edit('internal/server/routes_play.go','	URL      string `json:"url"`\n}\n\n// fileTracks','	URL      string `json:"url"`\n	TVURL    string `json:"tvUrl"`\n}\n\n// fileTracks')
f=open(R+'internal/server/tvstream.go','a')
f.write('''
// tvSubtitle is the signed address of a subtitle.
func (s *Server) tvSubtitle(fileID, key, sessionID string, shift int64) string {
	exp := time.Now().Add(linkLife).Unix()
	return "/stream/" + fileID + "/subtitles/" + key + "?e=" + strconv.FormatInt(exp, 10) + "&s=" + sessionID +
		"&g=" + auth.SignLink(s.linkKey, fileID+"/"+key, exp, sessionID) + "&shift=" + strconv.FormatInt(shift, 10)
}
''')
f.close()
