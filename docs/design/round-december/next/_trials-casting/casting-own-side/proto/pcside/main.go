// pcside is a trial of the PC's part: look for TVs, start a film on one,
// be its remote, keep the place, stop. The film comes from a running copy
// of the program, asked over its ordinary addresses.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"time"
)

var (
	base   = flag.String("server", "http://127.0.0.1:18392", "the program, as this PC reaches it")
	port   = flag.Int("port", 18392, "its port, for the address the TV is given")
	folder = flag.String("folder", "", "set the program up with this folder first")
	only   = flag.Bool("look", false, "only look for TVs")
	hasty  = flag.Bool("hasty", false, "send the jump right after Play")
	longer = flag.Bool("longer", false, "watch it a little longer")
	out    = flag.String("signout", "", "sign the TV's viewer out while this TV plays")
)

type viewer struct{ c *http.Client }

func newViewer(caps string) *viewer {
	jar, _ := cookiejar.New(nil)
	v := &viewer{&http.Client{Jar: jar, Timeout: 60 * time.Second}}
	if *folder != "" {
		b, _ := json.Marshal(map[string]string{"name": "tester", "password": "a long test password", "folder": *folder})
		v.ask("POST", "/api/setup", string(b), nil)
	}
	if err := v.ask("POST", "/api/login", `{"name":"tester","password":"a long test password"}`, nil); err != nil {
		fmt.Println("sign in:", err)
		os.Exit(1)
	}
	v.ask("POST", "/api/capabilities", caps, nil)
	return v
}

func (v *viewer) ask(method, path, body string, into any) error {
	req, _ := http.NewRequest(method, *base+path, bytes.NewReader([]byte(body)))
	req.Header.Set("X-Requested-With", "localmedia")
	req.Header.Set("Content-Type", "application/json")
	resp, err := v.c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s %s: %s %s", method, path, resp.Status, b)
	}
	if into != nil {
		return json.Unmarshal(b, into)
	}
	return nil
}

func main() {
	flag.Parse()
	ctx := context.Background()
	for _, n := range homeNets() {
		fmt.Printf("network %-8s this PC is %s in %s\n", n.ifi.Name, n.addr, n.net)
	}
	began := time.Now()
	found, refused := look(ctx, 3*time.Second)
	fmt.Printf("looked for %.1f s\n", time.Since(began).Seconds())
	for _, t := range found {
		fmt.Printf("found   %-5s %-22q at %s on %s\n", t.Kind, t.Name, t.Addr, t.Net)
	}
	for _, r := range refused {
		fmt.Println("refused", r)
	}
	if *only {
		return
	}
	for _, t := range found {
		play(ctx, t)
	}
}

func play(ctx context.Context, t *tv) {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	// What this kind of TV can take is decided by the planner that decides
	// for phones, from what the TV is known to play.
	caps := `{"hls":false,"containers":{"mp4":true,"matroska":true},"video":{"h264":true},"audio":{"aac":true,"ac3":true}}`
	films := []string{"Direct Film", "Repackaged Film"}
	if t.Kind == "cast" {
		caps = `{"hls":true,"containers":{"mp4":true},"video":{"h264":true},"audio":{"aac":true,"mp3":true}}`
		films = append(films, "Old Film")
	}
	v := newViewer(caps)
	var movies struct {
		Items []struct{ ID, Title string }
	}
	if err := v.ask("GET", "/api/movies", "", &movies); err != nil {
		fmt.Println(err)
		return
	}
	r, err := connect(ctx, t)
	if err != nil {
		fmt.Println("no way to", t.Name, err)
		return
	}
	defer r.Close()
	fmt.Printf("%s sees this PC as %s\n", t.Name, r.Local())
	for _, title := range films {
		for _, m := range movies.Items {
			if m.Title != title {
				continue
			}
			var p struct {
				URL, MimeType, HLS string
				DurationMs         int64
				Plan               struct{ Method string }
				Subtitles          []struct{ TvUrl string }
			}
			if err := v.ask("POST", "/api/items/"+m.ID+"/play", "{}", &p); err != nil {
				fmt.Println(err)
				continue
			}
			here := fmt.Sprintf("http://%s:%d", r.Local(), *port)
			f := film{URL: here + p.URL, Type: p.MimeType, Title: title, Seconds: float64(p.DurationMs) / 1000, From: 20, Chunks: p.HLS != ""}
			if t.Kind == "cast" && len(p.Subtitles) > 0 && p.Subtitles[0].TvUrl != "" {
				f.Subtitle = here + p.Subtitles[0].TvUrl
			}
			fmt.Printf("  %s (%s, %s)\n", title, p.Plan.Method, p.MimeType)
			if err := r.Start(ctx, f); err != nil {
				fmt.Println("    start:", err)
				continue
			}
			show := func(what string, err error) {
				w, werr := r.Where(ctx)
				if werr != nil {
					err = werr
				}
				fmt.Printf("    %-22s %-8s at %5.1f s  %v\n", what, w.State, w.Seconds, or(err))
			}
			show("started", nil)
			time.Sleep(2100 * time.Millisecond)
			show("two seconds later", nil)
			if *longer {
				time.Sleep(5 * time.Second)
				show("five seconds later", nil)
			}
			show("paused", r.Pause(ctx))
			show("jumped to 60 s", r.Jump(ctx, 50))
			show("goes on", r.Resume(ctx))
			w, _ := r.Where(ctx)
			err := v.ask("PUT", "/api/items/"+m.ID+"/progress", fmt.Sprintf(`{"positionMs":%d,"durationMs":%d}`, int(w.Seconds*1000), p.DurationMs), nil)
			fmt.Printf("    place saved %.0f s %s\n", w.Seconds, or(err))
			if *out != "" && strings.Contains(t.Name, *out) {
				fmt.Println("    the viewer signs out:", or(v.ask("POST", "/api/logout", "", nil)))
				show("jumped after that", r.Jump(ctx, 30))
			}
			show("stopped", r.Stop(ctx))
		}
	}
}

func or(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}
