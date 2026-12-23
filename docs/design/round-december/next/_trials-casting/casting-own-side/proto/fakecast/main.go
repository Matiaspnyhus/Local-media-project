// fakecast is a stand-in for a Google Cast device. It keeps the rules the
// real one is documented to keep: a page from elsewhere may only read what
// says it may (CORS), chunks are taken for MPEG-TS unless the sender says
// they are fragmented MP4, and it answers in the real one's messages. It
// really fetches and decodes what it is given.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"proto/castwire"
)

var (
	ip   = flag.String("ip", "127.0.0.1", "own address")
	name = flag.String("name", "Stand-in stick", "name")
	id   = flag.String("id", "0123456789abcdef0123456789abcdef", "permanent id")
)

const (
	origin  = "https://www.gstatic.com"
	nsConn  = "urn:x-cast:com.google.cast.tp.connection"
	nsBeat  = "urn:x-cast:com.google.cast.tp.heartbeat"
	nsRecv  = "urn:x-cast:com.google.cast.receiver"
	nsMedia = "urn:x-cast:com.google.cast.media"
)

var logMu sync.Mutex

func say(check string, ok bool, detail any) {
	logMu.Lock()
	defer logMu.Unlock()
	json.NewEncoder(os.Stdout).Encode(map[string]any{"tv": *name, "check": check, "ok": ok, "detail": detail})
}

// fetch reads an address the way a page on another site would.
func fetch(u string, preflight bool) ([]byte, http.Header, error) {
	if preflight {
		req, _ := http.NewRequest("OPTIONS", u, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "GET")
		req.Header.Set("Access-Control-Request-Headers", "range")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, nil, err
		}
		resp.Body.Close()
		if resp.StatusCode/100 != 2 || !strings.Contains(strings.ToLower(resp.Header.Get("Access-Control-Allow-Headers")), "range") {
			return nil, nil, fmt.Errorf("the PC does not let a page elsewhere ask for a part (OPTIONS answered %s)", resp.Status)
		}
	}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Origin", origin)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode != 200 {
		return nil, nil, fmt.Errorf("%s", resp.Status)
	}
	if a := resp.Header.Get("Access-Control-Allow-Origin"); a != "*" && a != origin {
		return nil, nil, fmt.Errorf("blocked: the PC does not say that a page elsewhere may read this (no Access-Control-Allow-Origin)")
	}
	return b, resp.Header, nil
}

type media struct {
	ContentID   string `json:"contentId"`
	ContentType string `json:"contentType"`
	StreamType  string `json:"streamType"`
	Segment     string `json:"hlsSegmentFormat"`
	VideoSeg    string `json:"hlsVideoSegmentFormat"`
	Tracks      []struct {
		ID      int    `json:"trackId"`
		Type    string `json:"type"`
		Content string `json:"trackContentId"`
	} `json:"tracks,omitempty"`
}

type stick struct {
	mu      sync.Mutex
	app     string
	session int
	m       media
	state   string
	reason  string
	pos     float64
	since   time.Time
	dur     float64
	tracks  []int
	vol     float64
}

func (s *stick) place() float64 {
	if s.state != "PLAYING" {
		return s.pos
	}
	return s.pos + time.Since(s.since).Seconds()
}

// load does what the receiver's player does with a new film.
func (s *stick) load(m media, at float64, tracks []int) error {
	for _, t := range m.Tracks {
		b, h, err := fetch(t.Content, false)
		if err != nil {
			return fmt.Errorf("subtitle: %w", err)
		}
		if !bytes.HasPrefix(b, []byte("WEBVTT")) || !strings.HasPrefix(h.Get("Content-Type"), "text/vtt") {
			return fmt.Errorf("subtitle is not WebVTT")
		}
		say("subtitle fetched", true, len(b))
	}
	if !strings.Contains(strings.ToLower(m.ContentType), "mpegurl") {
		if len(m.Tracks) > 0 { // a film with subtitles is itself under the same rule
			req, _ := http.NewRequest("GET", m.ContentID, nil)
			req.Header.Set("Origin", origin)
			req.Header.Set("Range", "bytes=0-0")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			resp.Body.Close()
			if resp.Header.Get("Access-Control-Allow-Origin") == "" {
				return fmt.Errorf("blocked: a film with subtitles must itself say that a page elsewhere may read it")
			}
		}
		return s.decode("from "+fmt.Sprint(at), "-ss", fmt.Sprint(at), "-i", m.ContentID)
	}
	list, h, err := fetch(m.ContentID, true)
	if err != nil {
		return fmt.Errorf("list of chunks: %w", err)
	}
	say("list of chunks fetched", true, h.Get("Content-Type"))
	base, _ := url.Parse(m.ContentID)
	var head []byte
	var t float64
	var length float64
	var parts []string
	var starts []float64
	for _, l := range strings.Split(string(list), "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "#EXT-X-MAP:"):
			if m.VideoSeg != "fmp4" || m.Segment != "fmp4" {
				return fmt.Errorf("chunks are taken for MPEG-TS: the sender did not say hlsSegmentFormat and hlsVideoSegmentFormat fmp4")
			}
			u, _ := base.Parse(strings.Split(l, `"`)[1])
			if head, _, err = fetch(u.String(), false); err != nil {
				return fmt.Errorf("head: %w", err)
			}
		case strings.HasPrefix(l, "#EXTINF:"):
			fmt.Sscanf(l, "#EXTINF:%f,", &length)
		case l != "" && l[0] != '#':
			u, _ := base.Parse(l)
			parts, starts = append(parts, u.String()), append(starts, t)
			t += length
		}
	}
	s.dur = t
	for i := range parts {
		if i+1 < len(parts) && starts[i+1] <= at {
			continue
		}
		b, h, err := fetch(parts[i], false)
		if err != nil {
			return fmt.Errorf("chunk %d: %w", i, err)
		}
		say("chunk fetched", h.Get("Content-Type") == "video/mp4", map[string]any{"chunk": i, "bytes": len(b), "length said": h.Get("Content-Length") != ""})
		f, _ := os.CreateTemp("", "chunk*.mp4")
		f.Write(append(append([]byte{}, head...), b...))
		f.Close()
		defer os.Remove(f.Name())
		return s.decode(fmt.Sprintf("chunk %d of %d", i, len(parts)), "-i", f.Name())
	}
	return fmt.Errorf("no chunks")
}

func (s *stick) decode(what string, args ...string) error {
	out, err := exec.Command("ffmpeg", append(append([]string{"-v", "info", "-hide_banner", "-nostats"}, args...), "-t", "2", "-f", "null", "-")...).CombinedOutput()
	var streams []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "Stream #0:") && !strings.Contains(l, "wrapped_avframe") && !strings.Contains(l, "pcm_s16le") {
			streams = append(streams, l)
		}
	}
	say("shows picture and sound, "+what, err == nil && len(streams) > 1, streams)
	if err != nil {
		return fmt.Errorf("cannot be decoded")
	}
	return nil
}

func (s *stick) receiverStatus() map[string]any {
	st := map[string]any{"volume": map[string]any{"level": s.vol, "muted": false}}
	if s.app != "" {
		st["applications"] = []any{map[string]any{"appId": s.app, "displayName": "Default Media Receiver", "sessionId": "sess-1", "transportId": "web-1", "isIdleScreen": false,
			"namespaces": []any{map[string]string{"name": nsMedia}}}}
	}
	return st
}

func (s *stick) mediaStatus() []any {
	if s.session == 0 {
		return []any{}
	}
	m := map[string]any{"mediaSessionId": s.session, "playerState": s.state, "currentTime": s.place(), "playbackRate": 1, "supportedMediaCommands": 274447,
		"volume": map[string]any{"level": s.vol}, "activeTrackIds": s.tracks, "media": map[string]any{"contentId": s.m.ContentID, "duration": s.dur}}
	if s.reason != "" {
		m["idleReason"] = s.reason
	}
	return []any{m}
}

func (s *stick) serve(c net.Conn) {
	defer c.Close()
	say("a sender connected", true, c.RemoteAddr().String())
	for {
		m, err := castwire.Read(c)
		if err != nil {
			return
		}
		var in struct {
			Type      string  `json:"type"`
			RequestID int     `json:"requestId"`
			AppID     string  `json:"appId"`
			Media     media   `json:"media"`
			At        float64 `json:"currentTime"`
			Tracks    []int   `json:"activeTrackIds"`
			Volume    struct{ Level *float64 }
		}
		json.Unmarshal([]byte(m.Text), &in)
		s.mu.Lock()
		reply := func(ns string, v map[string]any) {
			v["requestId"] = in.RequestID
			castwire.Send(c, m.Dest, m.Source, ns, v)
		}
		switch m.Namespace {
		case nsBeat:
			if in.Type == "PING" {
				castwire.Send(c, m.Dest, m.Source, nsBeat, map[string]string{"type": "PONG"})
			}
		case nsRecv:
			switch in.Type {
			case "LAUNCH":
				s.app = in.AppID
				say("app started", in.AppID == "CC1AD845", in.AppID)
			case "STOP":
				s.app, s.session = "", 0
				say("app stopped", true, nil)
			case "SET_VOLUME":
				if in.Volume.Level != nil {
					s.vol = *in.Volume.Level
				}
			}
			reply(nsRecv, map[string]any{"type": "RECEIVER_STATUS", "status": s.receiverStatus()})
		case nsMedia:
			switch in.Type {
			case "LOAD":
				if err := s.load(in.Media, in.At, in.Tracks); err != nil {
					say("LOAD", false, err.Error())
					s.state, s.reason = "IDLE", "ERROR"
					reply(nsMedia, map[string]any{"type": "LOAD_FAILED"})
					s.mu.Unlock()
					continue
				}
				say("LOAD", true, nil)
				s.session++
				s.m, s.state, s.reason, s.pos, s.since, s.tracks = in.Media, "PLAYING", "", in.At, time.Now(), in.Tracks
			case "PAUSE":
				s.pos, s.state = s.place(), "PAUSED"
			case "PLAY":
				s.since, s.state = time.Now(), "PLAYING"
			case "SEEK":
				if err := s.load(s.m, in.At, s.tracks); err != nil {
					say("SEEK", false, err.Error())
				}
				s.pos, s.since = in.At, time.Now()
			case "EDIT_TRACKS_INFO":
				s.tracks = in.Tracks
			case "STOP":
				s.pos, s.state, s.reason = s.place(), "IDLE", "CANCELLED"
			}
			reply(nsMedia, map[string]any{"type": "MEDIA_STATUS", "status": s.mediaStatus()})
		}
		s.mu.Unlock()
	}
}

func main() {
	flag.Parse()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	t := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(48 * time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	l, err := tls.Listen("tcp", *ip+":8009", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if err != nil {
		say("cannot listen", false, err.Error())
		os.Exit(1)
	}
	go mdns()
	say("stand-in stick is up", true, *ip)
	s := &stick{state: "IDLE", vol: 0.5}
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go s.serve(c)
	}
}

// mdns answers whoever looks for Cast devices.
func mdns() {
	var ifi *net.Interface
	all, _ := net.Interfaces()
	for i := range all {
		addrs, _ := all[i].Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.String() == *ip {
				ifi = &all[i]
			}
		}
	}
	c, err := net.ListenMulticastUDP("udp4", ifi, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
	if err != nil {
		say("cannot hear searches", false, err.Error())
		return
	}
	svc := dnsmessage.MustNewName("_googlecast._tcp.local.")
	inst := dnsmessage.MustNewName("Stand-in-" + *id + "._googlecast._tcp.local.")
	host := dnsmessage.MustNewName(*id + ".local.")
	buf := make([]byte, 4096)
	for {
		n, who, err := c.ReadFromUDP(buf)
		if err != nil {
			return
		}
		var q dnsmessage.Message
		if q.Unpack(buf[:n]) != nil || q.Response || len(q.Questions) == 0 || !strings.EqualFold(q.Questions[0].Name.String(), svc.String()) {
			continue
		}
		h := func(n dnsmessage.Name) dnsmessage.ResourceHeader {
			return dnsmessage.ResourceHeader{Name: n, Class: dnsmessage.ClassINET, TTL: 120}
		}
		a := dnsmessage.Message{Header: dnsmessage.Header{ID: q.ID, Response: true, Authoritative: true},
			Answers: []dnsmessage.Resource{{Header: h(svc), Body: &dnsmessage.PTRResource{PTR: inst}}},
			Additionals: []dnsmessage.Resource{
				{Header: h(inst), Body: &dnsmessage.SRVResource{Port: 8009, Target: host}},
				{Header: h(inst), Body: &dnsmessage.TXTResource{TXT: []string{"id=" + *id, "fn=" + *name, "md=Stand-in", "ca=4101", "ve=05"}}},
				{Header: h(host), Body: &dnsmessage.AResource{A: [4]byte(net.ParseIP(*ip).To4())}},
			}}
		b, err := a.Pack()
		if err == nil {
			c.WriteToUDP(b, who) // straight back to who asked from another port than 5353
			say("somebody looks for sticks", true, who.String())
		}
	}
}
