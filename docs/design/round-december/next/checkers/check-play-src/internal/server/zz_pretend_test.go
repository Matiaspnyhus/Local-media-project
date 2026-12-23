package server

import "github.com/Matiaspnyhus/Local-media-project/internal/hls"

func zzPretend(e *env) {
	cv := e.s.helpers.convert
	cv.mu.Lock()
	cv.known, cv.can = true, hls.Abilities{X264: true, Basics: true}
	cv.mu.Unlock()
}
