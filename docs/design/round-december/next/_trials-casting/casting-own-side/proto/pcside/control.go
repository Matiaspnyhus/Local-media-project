package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"proto/castwire"
)

// film is what a TV is told to play.
type film struct {
	URL, Type, Title, Subtitle string
	Seconds, From              float64
	Chunks                     bool
}

// place is what a TV says it is doing.
type place struct {
	State   string // playing, paused, waiting, stopped
	Seconds float64
}

// remote is the same few buttons for every kind of TV.
type remote interface {
	Local() netip.Addr // the PC's address as this TV sees it
	Start(context.Context, film) error
	Pause(context.Context) error
	Resume(context.Context) error
	Jump(context.Context, float64) error
	Stop(context.Context) error
	Where(context.Context) (place, error)
	Close()
}

// connect opens the way to a TV. The address the TV is given for the film
// is the local end of a connection the PC really made to it.
func connect(ctx context.Context, t *tv) (remote, error) {
	c, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", t.Addr.String())
	if err != nil {
		return nil, err
	}
	local := c.LocalAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
	if t.Kind == "dlna" {
		c.Close()
		return &dlna{t: t, local: local, http: client(t.Addr.Addr(), local)}, nil
	}
	tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true}) // the device makes its own certificate
	if err := tc.HandshakeContext(ctx); err != nil {
		c.Close()
		return nil, err
	}
	k := &cast{c: tc, local: local, waiting: map[int]chan map[string]any{}}
	go k.listen()
	castwire.Send(tc, "sender-0", "receiver-0", nsConn, map[string]string{"type": "CONNECT"})
	return k, nil
}

// --- TVs that speak DLNA ---------------------------------------------------

type dlna struct {
	t     *tv
	local netip.Addr
	http  *http.Client
}

func (d *dlna) Local() netip.Addr { return d.local }
func (d *dlna) Close()            {}

func (d *dlna) call(ctx context.Context, service, action string, args ...string) (map[string]string, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:%s xmlns:u="urn:schemas-upnp-org:service:%s:1">`, action, service)
	for i := 0; i+1 < len(args); i += 2 {
		b.WriteString("<" + args[i] + ">")
		xml.EscapeText(&b, []byte(args[i+1]))
		b.WriteString("</" + args[i] + ">")
	}
	fmt.Fprintf(&b, `</u:%s></s:Body></s:Envelope>`, action)
	req, err := http.NewRequestWithContext(ctx, "POST", d.t.Control[service], &b)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header["SOAPACTION"] = []string{`"urn:schemas-upnp-org:service:` + service + `:1#` + action + `"`}
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	name := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch e := tok.(type) {
		case xml.StartElement:
			name = e.Name.Local
		case xml.CharData:
			out[name] += string(e)
		case xml.EndElement:
			name = ""
		}
	}
	if resp.StatusCode != 200 {
		return out, fmt.Errorf("the TV refused %s: %s %s", action, out["errorCode"], out["errorDescription"])
	}
	return out, nil
}

func clock(s float64) string {
	n := int(s)
	return fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60)
}

func seconds(s string) float64 {
	var h, m int
	var sec float64
	fmt.Sscanf(s, "%d:%d:%f", &h, &m, &sec)
	return float64(h*3600+m*60) + sec
}

func (d *dlna) Start(ctx context.Context, f film) error {
	esc := func(s string) string { var b strings.Builder; xml.EscapeText(&b, []byte(s)); return b.String() }
	meta := `<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/"><item id="1" parentID="0" restricted="1"><dc:title>` + esc(f.Title) +
		`</dc:title><upnp:class>object.item.videoItem.movie</upnp:class><res duration="` + clock(f.Seconds) + `.000" protocolInfo="http-get:*:` + f.Type + `:DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000">` + esc(f.URL) + `</res></item></DIDL-Lite>`
	if _, err := d.call(ctx, "AVTransport", "SetAVTransportURI", "InstanceID", "0", "CurrentURI", f.URL, "CurrentURIMetaData", meta); err != nil {
		return err
	}
	if _, err := d.call(ctx, "AVTransport", "Play", "InstanceID", "0", "Speed", "1"); err != nil {
		return err
	}
	if *hasty {
		return d.Jump(ctx, f.From)
	}
	// A TV that says it plays may not be showing anything yet. It plays when
	// its place moves; only then can it be told where to go on.
	if err := d.until(ctx, 15*time.Second, func(p place) bool { return p.State == "playing" && p.Seconds > 0 }); err != nil {
		return fmt.Errorf("the TV took the film but does not play it: %w", err)
	}
	if f.From <= 0 {
		return nil
	}
	if err := d.Jump(ctx, f.From); err != nil {
		return err
	}
	return d.until(ctx, 10*time.Second, func(p place) bool { return p.Seconds >= f.From-2 && p.Seconds < f.From+30 })
}

func (d *dlna) until(ctx context.Context, long time.Duration, ok func(place) bool) error {
	var p place
	var err error
	for end := time.Now().Add(long); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
		if p, err = d.Where(ctx); err == nil && ok(p) {
			return nil
		}
	}
	return fmt.Errorf("it is %s at %.0f s (%v)", p.State, p.Seconds, err)
}

func (d *dlna) Pause(ctx context.Context) error {
	_, err := d.call(ctx, "AVTransport", "Pause", "InstanceID", "0")
	return err
}

func (d *dlna) Resume(ctx context.Context) error {
	_, err := d.call(ctx, "AVTransport", "Play", "InstanceID", "0", "Speed", "1")
	return err
}

func (d *dlna) Jump(ctx context.Context, to float64) error {
	_, err := d.call(ctx, "AVTransport", "Seek", "InstanceID", "0", "Unit", "REL_TIME", "Target", clock(to))
	return err
}

func (d *dlna) Stop(ctx context.Context) error {
	_, err := d.call(ctx, "AVTransport", "Stop", "InstanceID", "0")
	return err
}

func (d *dlna) Where(ctx context.Context) (p place, err error) {
	a, err := d.call(ctx, "AVTransport", "GetTransportInfo", "InstanceID", "0")
	if err != nil {
		return p, err
	}
	b, err := d.call(ctx, "AVTransport", "GetPositionInfo", "InstanceID", "0")
	if err != nil {
		return p, err
	}
	p.State = map[string]string{"PLAYING": "playing", "PAUSED_PLAYBACK": "paused", "TRANSITIONING": "waiting"}[a["CurrentTransportState"]]
	if p.State == "" {
		p.State = "stopped"
	}
	p.Seconds = seconds(b["RelTime"])
	return p, nil
}

// --- Google Cast -------------------------------------------------------------

const (
	nsConn  = "urn:x-cast:com.google.cast.tp.connection"
	nsBeat  = "urn:x-cast:com.google.cast.tp.heartbeat"
	nsRecv  = "urn:x-cast:com.google.cast.receiver"
	nsMedia = "urn:x-cast:com.google.cast.media"
)

type cast struct {
	c       net.Conn
	local   netip.Addr
	app     string // where the player listens
	session int

	mu      sync.Mutex
	next    int
	waiting map[int]chan map[string]any
}

func (k *cast) Local() netip.Addr { return k.local }
func (k *cast) Close()            { k.c.Close() }

func (k *cast) listen() {
	for {
		m, err := castwire.Read(k.c)
		if err != nil {
			return
		}
		var v map[string]any
		if json.Unmarshal([]byte(m.Text), &v) != nil {
			continue
		}
		if v["type"] == "PING" {
			castwire.Send(k.c, m.Dest, m.Source, nsBeat, map[string]string{"type": "PONG"})
			continue
		}
		id, _ := v["requestId"].(float64)
		k.mu.Lock()
		ch := k.waiting[int(id)]
		delete(k.waiting, int(id))
		k.mu.Unlock()
		if ch != nil {
			ch <- v
		}
	}
}

func (k *cast) ask(ctx context.Context, dest, ns string, v map[string]any) (map[string]any, error) {
	ch := make(chan map[string]any, 1)
	k.mu.Lock()
	k.next++
	v["requestId"] = k.next
	k.waiting[k.next] = ch
	err := castwire.Send(k.c, "sender-0", dest, ns, v)
	k.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case a := <-ch:
		return a, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (k *cast) media(ctx context.Context, v map[string]any) (map[string]any, error) {
	a, err := k.ask(ctx, k.app, nsMedia, v)
	if err != nil {
		return nil, err
	}
	if a["type"] != "MEDIA_STATUS" {
		return nil, fmt.Errorf("the TV answered %v", a["type"])
	}
	list, _ := a["status"].([]any)
	if len(list) == 0 {
		return nil, errors.New("the TV plays nothing")
	}
	st, _ := list[0].(map[string]any)
	return st, nil
}

func (k *cast) Start(ctx context.Context, f film) error {
	a, err := k.ask(ctx, "receiver-0", nsRecv, map[string]any{"type": "LAUNCH", "appId": "CC1AD845"})
	if err != nil {
		return err
	}
	st, _ := a["status"].(map[string]any)
	apps, _ := st["applications"].([]any)
	if len(apps) == 0 {
		return errors.New("the player did not start")
	}
	k.app, _ = apps[0].(map[string]any)["transportId"].(string)
	castwire.Send(k.c, "sender-0", k.app, nsConn, map[string]string{"type": "CONNECT"})
	m := map[string]any{"contentId": f.URL, "contentType": f.Type, "streamType": "BUFFERED", "duration": f.Seconds, "metadata": map[string]any{"metadataType": 1, "title": f.Title}}
	if f.Chunks {
		m["hlsSegmentFormat"], m["hlsVideoSegmentFormat"] = "fmp4", "fmp4"
	}
	v := map[string]any{"type": "LOAD", "media": m, "autoplay": true, "currentTime": f.From}
	if f.Subtitle != "" {
		m["tracks"] = []any{map[string]any{"trackId": 1, "type": "TEXT", "subtype": "SUBTITLES", "trackContentId": f.Subtitle, "trackContentType": "text/vtt", "name": "Subtitles", "language": "en"}}
		v["activeTrackIds"] = []int{1}
	}
	s, err := k.media(ctx, v)
	if err != nil {
		return err
	}
	n, _ := s["mediaSessionId"].(float64)
	k.session = int(n)
	return nil
}

func (k *cast) do(ctx context.Context, what string, more map[string]any) (map[string]any, error) {
	v := map[string]any{"type": what, "mediaSessionId": k.session}
	for a, b := range more {
		v[a] = b
	}
	return k.media(ctx, v)
}

func (k *cast) Pause(ctx context.Context) error  { _, err := k.do(ctx, "PAUSE", nil); return err }
func (k *cast) Resume(ctx context.Context) error { _, err := k.do(ctx, "PLAY", nil); return err }
func (k *cast) Jump(ctx context.Context, to float64) error {
	_, err := k.do(ctx, "SEEK", map[string]any{"currentTime": to, "resumeState": "PLAYBACK_START"})
	return err
}

func (k *cast) Stop(ctx context.Context) error {
	k.do(ctx, "STOP", nil)
	_, err := k.ask(ctx, "receiver-0", nsRecv, map[string]any{"type": "STOP", "sessionId": "sess-1"})
	return err
}

func (k *cast) Where(ctx context.Context) (p place, err error) {
	s, err := k.do(ctx, "GET_STATUS", nil)
	if err != nil {
		return p, err
	}
	state, _ := s["playerState"].(string)
	p.State = map[string]string{"PLAYING": "playing", "PAUSED": "paused", "BUFFERING": "waiting", "LOADING": "waiting"}[state]
	if p.State == "" {
		p.State = "stopped"
	}
	p.Seconds, _ = s["currentTime"].(float64)
	return p, nil
}
