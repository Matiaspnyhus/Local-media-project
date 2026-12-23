// faketv is a stand-in for a TV that speaks DLNA/UPnP. It answers when the
// PC looks for TVs, takes a film by its address, really fetches it, checks
// what it was given and says so, one line of JSON per check.
package main

import (
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var (
	ip       = flag.String("ip", "127.0.0.1", "own address")
	port     = flag.Int("port", 49152, "own port")
	name     = flag.String("name", "Stand-in TV", "name")
	udn      = flag.String("udn", "uuid:11111111-2222-3333-4444-555555555555", "permanent id")
	location = flag.String("location", "", "say this address instead of the own one (a hostile device)")
	redirect = flag.String("redirect", "", "send whoever asks for the description on to this address")
	plays    = flag.String("plays", "http-get:*:video/mp4:*,http-get:*:video/x-matroska:*", "formats this TV says it plays")
	speed    = flag.Float64("speed", 1, "how much faster than a real clock films run")
	control  = flag.String("control", "/ctl/avt", "control address in the description")
)

var logMu sync.Mutex

func say(check string, ok bool, detail any) {
	logMu.Lock()
	defer logMu.Unlock()
	json.NewEncoder(os.Stdout).Encode(map[string]any{"tv": *name, "check": check, "ok": ok, "detail": detail})
}

type tv struct {
	mu    sync.Mutex
	state string
	uri   string
	meta  string
	pos   float64 // seconds, at since
	since time.Time
	dur   float64
	vol   int
}

func (t *tv) place() float64 {
	if t.state != "PLAYING" {
		return t.pos
	}
	p := t.pos + time.Since(t.since).Seconds()**speed
	if t.dur > 0 && p >= t.dur {
		t.state, t.pos = "STOPPED", 0 // what TVs do at the end
		say("film ended by itself", true, nil)
		return 0
	}
	return p
}

func clock(s float64) string {
	n := int(s)
	return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
}

func main() {
	flag.Parse()
	t := &tv{state: "NO_MEDIA_PRESENT", vol: 20}
	go ssdp()
	mux := http.NewServeMux()
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		if *redirect != "" {
			http.Redirect(w, r, *redirect, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
		fmt.Fprintf(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion><device><deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType><friendlyName>%s</friendlyName><manufacturer>Stand-in</manufacturer><modelName>None</modelName><UDN>%s</UDN><serviceList><service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><serviceId>urn:upnp-org:serviceId:AVTransport</serviceId><SCPDURL>/avt.xml</SCPDURL><controlURL>%s</controlURL><eventSubURL>/ev/avt</eventSubURL></service><service><serviceType>urn:schemas-upnp-org:service:RenderingControl:1</serviceType><serviceId>urn:upnp-org:serviceId:RenderingControl</serviceId><SCPDURL>/rc.xml</SCPDURL><controlURL>/ctl/rc</controlURL><eventSubURL>/ev/rc</eventSubURL></service><service><serviceType>urn:schemas-upnp-org:service:ConnectionManager:1</serviceType><serviceId>urn:upnp-org:serviceId:ConnectionManager</serviceId><SCPDURL>/cm.xml</SCPDURL><controlURL>/ctl/cm</controlURL><eventSubURL>/ev/cm</eventSubURL></service></serviceList></device></root>`,
			*name, *udn, *control)
	})
	mux.HandleFunc("POST /ctl/", t.soap)
	say("stand-in TV is up", true, *ip)
	if err := http.ListenAndServe(fmt.Sprintf("%s:%d", *ip, *port), mux); err != nil {
		say("cannot listen", false, err.Error())
	}
}

func (t *tv) soap(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_, action, _ := strings.Cut(strings.Trim(r.Header.Get("SOAPACTION"), `"`), "#")
	args := map[string]string{}
	d := xml.NewDecoder(strings.NewReader(string(body)))
	var in string
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch e := tok.(type) {
		case xml.StartElement:
			in = e.Name.Local
		case xml.CharData:
			args[in] += string(e)
		case xml.EndElement:
			in = ""
		}
	}
	out := func(vals ...string) {
		var b strings.Builder
		for i := 0; i+1 < len(vals); i += 2 {
			b.WriteString("<" + vals[i] + ">")
			xml.EscapeText(&b, []byte(vals[i+1]))
			b.WriteString("</" + vals[i] + ">")
		}
		w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
		fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:%sResponse xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">%s</u:%sResponse></s:Body></s:Envelope>`, action, b.String(), action)
	}
	fault := func(code int, why string) {
		w.WriteHeader(500)
		fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><faultcode>s:Client</faultcode><faultstring>UPnPError</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>%d</errorCode><errorDescription>%s</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, code, why)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	switch action {
	case "GetProtocolInfo":
		out("Source", "", "Sink", *plays)
	case "SetAVTransportURI":
		t.uri, t.meta, t.pos, t.state = args["CurrentURI"], args["CurrentURIMetaData"], 0, "STOPPED"
		if !t.looksRight() {
			t.state = "NO_MEDIA_PRESENT"
			fault(716, "Resource not found")
			return
		}
		out()
	case "Play":
		if t.uri == "" || t.state == "NO_MEDIA_PRESENT" {
			fault(701, "Transition not available")
			return
		}
		if t.state != "PAUSED_PLAYBACK" && !t.shows(t.pos) {
			fault(704, "Format not supported")
			return
		}
		t.state, t.since = "PLAYING", time.Now()
		out()
	case "Pause":
		t.pos = t.place()
		t.state = "PAUSED_PLAYBACK"
		out()
	case "Stop":
		t.pos, t.state = 0, "STOPPED"
		say("told to stop", true, nil)
		out()
	case "Seek":
		var h, m, s int
		fmt.Sscanf(args["Target"], "%d:%d:%d", &h, &m, &s)
		at := float64(h*3600 + m*60 + s)
		if args["Unit"] != "REL_TIME" || !t.shows(at) {
			fault(711, "Illegal seek target")
			return
		}
		t.pos, t.since = at, time.Now()
		out()
	case "GetTransportInfo":
		t.place()
		out("CurrentTransportState", t.state, "CurrentTransportStatus", "OK", "CurrentSpeed", "1")
	case "GetPositionInfo":
		p := t.place()
		out("Track", "1", "TrackDuration", clock(t.dur), "TrackMetaData", t.meta, "TrackURI", t.uri, "RelTime", clock(p), "AbsTime", "NOT_IMPLEMENTED", "RelCount", "2147483647", "AbsCount", "2147483647")
	case "GetVolume":
		out("CurrentVolume", fmt.Sprint(t.vol))
	case "SetVolume":
		fmt.Sscan(args["DesiredVolume"], &t.vol)
		out()
	default:
		fault(401, "Invalid Action")
	}
}

// looksRight asks about the film the way TVs do before they play it: HEAD,
// then a first piece, with the questions DLNA defines.
func (t *tv) looksRight() bool {
	req, err := http.NewRequest("HEAD", t.uri, nil)
	if err != nil {
		say("address", false, err.Error())
		return false
	}
	req.Header["getcontentFeatures.dlna.org"] = []string{"1"}
	req.Header["transferMode.dlna.org"] = []string{"Streaming"}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		say("HEAD", false, err.Error())
		return false
	}
	resp.Body.Close()
	ok := resp.StatusCode == 200 && resp.ContentLength > 0
	say("HEAD tells type and length", ok, map[string]any{"status": resp.StatusCode, "type": resp.Header.Get("Content-Type"), "length": resp.ContentLength})
	if !ok {
		return false
	}
	want := ""
	for _, p := range strings.Split(*plays, ",") {
		if f := strings.Split(p, ":"); len(f) > 2 && f[2] == resp.Header.Get("Content-Type") {
			want = f[2]
		}
	}
	say("type is one this TV plays", want != "", resp.Header.Get("Content-Type"))
	say("DLNA answers", resp.Header.Get("transferMode.dlna.org") == "Streaming" && strings.Contains(resp.Header.Get("contentFeatures.dlna.org"), "DLNA.ORG_OP=01"),
		resp.Header.Get("contentFeatures.dlna.org"))
	req.Method = "GET"
	req.Header.Set("Range", "bytes=0-1023")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		say("first piece", false, err.Error())
		return false
	}
	n, _ := io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	say("a piece from the middle can be asked for", resp.StatusCode == 206 && n == 1024, resp.Status)
	say("the film is described", strings.Contains(t.meta, "<res") && strings.Contains(t.meta, "protocolInfo"), t.meta)
	return want != ""
}

// shows decodes two seconds of picture and sound at a place in the film,
// fetched from the PC, as a TV would show them.
func (t *tv) shows(at float64) bool {
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration:stream=codec_name", "-of", "json", t.uri).Output()
	var p struct {
		Streams []struct {
			Codec string `json:"codec_name"`
		}
		Format struct{ Duration string }
	}
	json.Unmarshal(out, &p)
	fmt.Sscan(p.Format.Duration, &t.dur)
	if err != nil || len(p.Streams) == 0 {
		say("film can be read", false, fmt.Sprint(err))
		return false
	}
	var codecs []string
	for _, s := range p.Streams {
		codecs = append(codecs, s.Codec)
	}
	msg, err := exec.Command("ffmpeg", "-v", "error", "-ss", fmt.Sprint(at), "-i", t.uri, "-t", "2", "-f", "null", "-").CombinedOutput()
	ok := err == nil && len(msg) == 0
	say(fmt.Sprintf("shows picture and sound from %s", clock(at)), ok, map[string]any{"codecs": codecs, "seconds": t.dur, "said": string(msg)})
	return ok
}

// ssdp answers whoever looks for TVs.
func ssdp() {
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
	c, err := net.ListenMulticastUDP("udp4", ifi, &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900})
	if err != nil {
		say("cannot hear searches", false, err.Error())
		return
	}
	loc := *location
	if loc == "" {
		loc = fmt.Sprintf("http://%s:%d/desc.xml", *ip, *port)
	}
	from, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(*ip)})
	if err != nil {
		say("cannot answer", false, err.Error())
		return
	}
	buf := make([]byte, 2048)
	for {
		n, who, err := c.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if q := string(buf[:n]); strings.HasPrefix(q, "M-SEARCH") && (strings.Contains(q, "MediaRenderer") || strings.Contains(q, "ssdp:all")) {
			from.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nEXT:\r\nLOCATION: "+loc+"\r\nSERVER: Linux/4 UPnP/1.0 Stand-in/1\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\nUSN: "+*udn+"::urn:schemas-upnp-org:device:MediaRenderer:1\r\n\r\n"), who)
			say("somebody looks for TVs", true, who.String())
		}
	}
}
