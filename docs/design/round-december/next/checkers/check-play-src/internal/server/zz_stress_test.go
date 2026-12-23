package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestZZStress(t *testing.T) {
	for round := 0; round < 6; round++ {
		p := newHeldProgram(t, realFFmpeg(t))
		if round%2 == 0 {
			p.begin("fail")
		} else {
			p.begin("hold")
		}
		takes(t, &abilityWait, 30*time.Millisecond)
		takes(t, &playWait, 300*time.Millisecond)
		e, c, film := oldFilmOn(t, p)
		stop := make(chan struct{})
		var wg sync.WaitGroup
		var lists, plays, odd atomic.Int64
		codes := sync.Map{}
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-stop:
						return
					default:
					}
					if i%3 == 0 {
						r := httptest.NewRequest("GET", "/api/movies", nil)
						r.RemoteAddr = remote
						r.Host = "192.168.1.10:8177"
						r.AddCookie(c)
						w := httptest.NewRecorder()
						e.s.ServeHTTP(w, r)
						lists.Add(1)
						if w.Code != 200 {
							odd.Add(1)
							codes.Store(w.Body.String(), true)
						}
						continue
					}
					ctx, cancel := context.WithTimeout(context.Background(), time.Duration(20+i*40)*time.Millisecond)
					r := httptest.NewRequest("POST", "/api/items/"+film+"/play", strings.NewReader("{}")).WithContext(ctx)
					r.RemoteAddr = remote
					r.Host = "192.168.1.10:8177"
					r.Header.Set("X-Requested-With", "localmedia")
					r.Header.Set("Content-Type", "application/json")
					r.AddCookie(c)
					w := httptest.NewRecorder()
					e.s.ServeHTTP(w, r)
					cancel()
					plays.Add(1)
					if w.Code != 200 && w.Code != http.StatusServiceUnavailable {
						odd.Add(1)
						codes.Store(w.Body.String(), true)
					}
				}
			}()
		}
		time.Sleep(300 * time.Millisecond)
		if round%2 == 0 {
			p.end("fail")
			cv := e.s.helpers.convert
			cv.mu.Lock()
			cv.retryAt = time.Now()
			cv.mu.Unlock()
		} else {
			p.end("hold")
		}
		time.Sleep(700 * time.Millisecond)
		if round >= 4 { // close while everyone is still asking
			at := time.Now()
			done := make(chan struct{})
			go func() { e.s.Close(); close(done) }()
			select {
			case <-done:
				t.Logf("   closed in %v while requests went on", time.Since(at).Round(time.Millisecond))
			case <-time.After(20 * time.Second):
				t.Error("closing did not end")
			}
		}
		close(stop)
		wg.Wait()
		if round < 4 {
			if it := listed(t, e, c, film); it.Playable != "yes" {
				t.Errorf("in the end: %s/%s %q", it.Playable, it.Method, it.Reasons)
			}
		}
		var said []string
		codes.Range(func(k, _ any) bool { said = append(said, k.(string)); return true })
		t.Logf("round %d: %d lists, %d plays, %d answered oddly %q", round, lists.Load(), plays.Load(), odd.Load(), said)
	}
}
