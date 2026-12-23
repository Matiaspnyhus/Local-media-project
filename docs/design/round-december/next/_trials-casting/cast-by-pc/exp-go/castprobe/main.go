package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

func main() {
	t0 := time.Now()
	say := func(f string, a ...any) { fmt.Printf("%6.2f %s\n", time.Since(t0).Seconds(), fmt.Sprintf(f, a...)) }
	if len(os.Args) > 1 && os.Args[1] == "bytes" {
		fmt.Println(hex.EncodeToString(message{me, "receiver-0", nsConn, `{"type":"CONNECT"}`}.encode()))
		return
	}
	ds := find(1500 * time.Millisecond)
	for _, d := range ds {
		ca, _ := strconv.Atoi(d.Caps)
		say("found %q model %q at %s, shows pictures: %v, group: %v", d.Name, d.Model, d.Addr, ca&1 != 0, ca&32 != 0)
	}
	if len(ds) == 0 {
		say("nothing found")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	k, err := dial(ctx, ds[0].Addr.String())
	if err != nil {
		say("no connection: %v", err)
		os.Exit(1)
	}
	own := k.c.LocalAddr()
	say("connected; the TV can reach this PC at %s", own)
	go func() {
		for e := range k.events {
			say("   event %s", e)
		}
	}()
	fail := func(what string, err error) { say("%s: %v", what, err); time.Sleep(100 * time.Millisecond); os.Exit(2) }
	_, err = k.ask(ctx, "receiver-0", nsRecv, map[string]any{"type": "GET_STATUS"})
	if err != nil {
		fail("status", err)
	}
	a, err := k.ask(ctx, "receiver-0", nsRecv, map[string]any{"type": "LAUNCH", "appId": appID})
	if err != nil {
		fail("launch", err)
	}
	var rs struct {
		Applications []struct{ AppID, SessionID, TransportID string }
	}
	json.Unmarshal(a.Status, &rs)
	if len(rs.Applications) == 0 {
		fail("launch", fmt.Errorf("no app in the answer"))
	}
	app := rs.Applications[0]
	k.send(app.TransportID, nsConn, map[string]any{"type": "CONNECT"})
	base := "http://" + own.String()
	load := func(kind string) (reply, error) {
		return k.ask(ctx, app.TransportID, nsMedia, map[string]any{"type": "LOAD", "sessionId": app.SessionID, "autoplay": true, "currentTime": 25.5, "activeTrackIds": []int{1},
			"media": map[string]any{"contentId": base + "/hls/TOKEN/master.m3u8", "contentType": kind, "streamType": "BUFFERED", "duration": 60, "hlsSegmentFormat": "fmp4", "hlsVideoSegmentFormat": "fmp4",
				"metadata":       map[string]any{"metadataType": 1, "title": "Test film", "images": []any{map[string]any{"url": base + "/art/TOKEN.jpg"}}},
				"textTrackStyle": map[string]any{"backgroundColor": "#00000000", "foregroundColor": "#FFFFFFFF", "edgeType": "OUTLINE", "edgeColor": "#000000FF"},
				"tracks":         []any{map[string]any{"trackId": 1, "type": "TEXT", "subtype": "SUBTITLES", "trackContentId": base + "/subs/TOKEN.vtt", "trackContentType": "text/vtt", "language": "en", "name": "English"}}}})
	}
	if a, err = load("application/x-mpegURL"); err != nil {
		fail("load", err)
	}
	var ms []struct{ MediaSessionID int }
	json.Unmarshal(a.Status, &ms)
	id := ms[0].MediaSessionID
	say("playing, session %d", id)
	if len(os.Args) > 1 && os.Args[1] == "watch" {
		<-k.dead
		say("the TV is gone: %v", k.why)
		return
	}
	for _, c := range []map[string]any{{"type": "PAUSE"}, {"type": "SEEK", "currentTime": 40.0, "resumeState": "PLAYBACK_START"}, {"type": "EDIT_TRACKS_INFO", "activeTrackIds": []int{}}, {"type": "GET_STATUS"}, {"type": "STOP"}} {
		time.Sleep(300 * time.Millisecond)
		c["mediaSessionId"] = id
		if _, err := k.ask(ctx, app.TransportID, nsMedia, c); err != nil {
			fail(c["type"].(string), err)
		}
	}
	if _, err := k.ask(ctx, "receiver-0", nsRecv, map[string]any{"type": "SET_VOLUME", "volume": map[string]any{"level": 0.3}}); err != nil {
		fail("volume", err)
	}
	if _, err := k.ask(ctx, "receiver-0", nsRecv, map[string]any{"type": "STOP", "sessionId": app.SessionID}); err != nil {
		fail("stop", err)
	}
	time.Sleep(200 * time.Millisecond)
	say("done")
}
