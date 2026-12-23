package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
)

// tv is one TV found on a network this PC is on.
type tv struct {
	Kind    string // "cast" or "dlna"
	ID      string // the TV's own permanent id
	Name    string
	Addr    netip.AddrPort // where it answers
	Net     netip.Prefix   // the network it was found on
	Control map[string]string
}

type homeNet struct {
	ifi  net.Interface
	addr netip.Addr
	net  netip.Prefix
}

// homeNets lists the networks this PC may look for TVs on: directly
// attached, private, up, with room for more than two devices.
func homeNets() (out []homeNet) {
	all, _ := net.Interfaces()
	for _, i := range all {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagMulticast == 0 || i.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			p, err := netip.ParsePrefix(a.String())
			if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() > 30 {
				continue
			}
			out = append(out, homeNet{i, p.Addr(), p.Masked()})
		}
	}
	return
}

var errElsewhere = errors.New("names an address that is not its own")

// ownAddress lets a device speak only for itself: the address it names must
// be, as numbers, the one its answer came from, on the network it was asked
// on, and not this PC.
func ownAddress(raw string, from netip.Addr, n homeNet) (*url.URL, netip.AddrPort, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Opaque != "" {
		return nil, netip.AddrPort{}, fmt.Errorf("address %q cannot be used", raw)
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "80")
	}
	ap, err := netip.ParseAddrPort(host)
	if err != nil {
		return nil, netip.AddrPort{}, fmt.Errorf("address %q is not in numbers", raw)
	}
	if ap.Addr() != from || !n.net.Contains(ap.Addr()) || ap.Addr() == n.addr {
		return nil, netip.AddrPort{}, fmt.Errorf("%w: %s, answering from %s", errElsewhere, ap.Addr(), from)
	}
	return u, ap, nil
}

// client talks to one TV and to nothing else: whatever an address says, the
// connection goes to that TV, from the PC's address on that network.
func client(to netip.Addr, from netip.Addr) *http.Client {
	d := &net.Dialer{Timeout: 3 * time.Second, LocalAddr: &net.TCPAddr{IP: from.AsSlice()},
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || ap.Addr().Unmap() != to {
				return errElsewhere
			}
			return nil
		}}
	return &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: d.DialContext, Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("sends elsewhere") }}
}

type description struct {
	Device struct {
		Name     string `xml:"friendlyName"`
		UDN      string `xml:"UDN"`
		Services []struct {
			Type    string `xml:"serviceType"`
			Control string `xml:"controlURL"`
		} `xml:"serviceList>service"`
	} `xml:"device"`
}

func askDLNA(ctx context.Context, loc string, from netip.Addr, n homeNet) (*tv, error) {
	u, ap, err := ownAddress(loc, from, n)
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	resp, err := client(from, n.addr).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil || resp.StatusCode != 200 {
		return nil, fmt.Errorf("description: %s %v", resp.Status, err)
	}
	var d description
	if err := xml.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	t := &tv{Kind: "dlna", ID: d.Device.UDN, Name: d.Device.Name, Addr: ap, Net: n.net, Control: map[string]string{}}
	for _, s := range d.Device.Services {
		c, err := u.Parse(s.Control)
		if err != nil {
			continue
		}
		if _, _, err := ownAddress(c.String(), from, n); err != nil {
			return nil, fmt.Errorf("control %w", err)
		}
		if f := strings.Split(s.Type, ":"); len(f) == 5 {
			t.Control[f[3]] = c.String()
		}
	}
	if t.Control["AVTransport"] == "" || t.ID == "" {
		return nil, errors.New("cannot be told what to play")
	}
	return t, nil
}

// look asks every home network, by both ways, and gives what has answered
// after wait. Refusals are told too, for the log.
func look(ctx context.Context, wait time.Duration) (found []*tv, refused []string) {
	ctx, cancel := context.WithTimeout(ctx, wait+3*time.Second)
	defer cancel()
	var mu sync.Mutex
	var wg sync.WaitGroup
	seen := map[string]bool{}
	add := func(t *tv, err error, from netip.Addr) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			refused = append(refused, fmt.Sprintf("%s: %v", from, err))
		} else if !seen[t.ID] {
			seen[t.ID] = true
			found = append(found, t)
		}
	}
	for _, n := range homeNets() {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: n.addr.AsSlice()})
		if err != nil {
			refused = append(refused, fmt.Sprintf("%s: %v", n.addr, err))
			continue
		}
		// The questions leave by this network and no other, whatever the
		// PC's routes say, and go no further than it.
		out := ipv4.NewPacketConn(c)
		if err := errors.Join(out.SetMulticastInterface(&n.ifi), out.SetMulticastTTL(1)); err != nil {
			refused = append(refused, fmt.Sprintf("%s: %v", n.addr, err))
			c.Close()
			continue
		}
		q := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("_googlecast._tcp.local."), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET | 1<<15}}}
		mdns, _ := q.Pack()
		ssdp := []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n\r\n")
		for range 2 { // a question can be lost on Wi-Fi
			c.WriteToUDP(ssdp, &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900})
			c.WriteToUDP(mdns, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
		}
		c.SetReadDeadline(time.Now().Add(wait))
		wg.Go(func() {
			defer c.Close()
			asked := map[string]bool{}
			buf := make([]byte, 9000)
			for answers := 0; answers < 200; answers++ {
				k, who, err := c.ReadFromUDPAddrPort(buf)
				if err != nil {
					return
				}
				from := who.Addr().Unmap()
				if !n.net.Contains(from) || from == n.addr {
					continue
				}
				if bytes.HasPrefix(buf[:k], []byte("HTTP/1.1 200")) {
					loc := ""
					for _, l := range strings.Split(string(buf[:k]), "\r\n") {
						if h, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(h, "LOCATION") {
							loc = strings.TrimSpace(v)
						}
					}
					if key := from.String() + loc; loc != "" && !asked[key] && len(asked) < 32 {
						asked[key] = true
						wg.Go(func() { t, err := askDLNA(ctx, loc, from, n); add(t, err, from) })
					}
					continue
				}
				t, err := readCast(buf[:k], from, n)
				if t != nil || err != nil {
					add(t, err, from)
				}
			}
		})
	}
	wg.Wait()
	return
}

func readCast(b []byte, from netip.Addr, n homeNet) (*tv, error) {
	var m dnsmessage.Message
	if m.Unpack(b) != nil || !m.Response {
		return nil, nil
	}
	t := &tv{Kind: "cast", Net: n.net}
	var port uint16
	at := from
	for _, r := range append(m.Answers, m.Additionals...) {
		switch v := r.Body.(type) {
		case *dnsmessage.SRVResource:
			port = v.Port
		case *dnsmessage.AResource:
			at = netip.AddrFrom4(v.A)
		case *dnsmessage.TXTResource:
			for _, s := range v.TXT {
				if x, ok := strings.CutPrefix(s, "id="); ok {
					t.ID = x
				} else if x, ok := strings.CutPrefix(s, "fn="); ok {
					t.Name = x
				}
			}
		}
	}
	if port == 0 || t.ID == "" {
		return nil, nil
	}
	if at != from {
		return nil, fmt.Errorf("%w: %s, answering from %s", errElsewhere, at, from)
	}
	t.Addr = netip.AddrPortFrom(from, port)
	return t, nil
}
