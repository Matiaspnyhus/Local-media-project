package main

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"strings"
	"time"
)

// Finding TVs: one question ("who offers _googlecast._tcp?") is sent to the
// group address every device listens on, from an ordinary port of ours, once on
// every network card. RFC 6762 6.7 makes the devices answer such a question
// straight to that port, so nothing has to listen on port 5353.
type device struct {
	Instance, ID, Name, Model, Caps, Running string
	Addr                                     netip.AddrPort
}

const service = "_googlecast._tcp.local"

func question() []byte {
	b := []byte{0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0} // id 1, one question
	for _, l := range strings.Split(service, ".") {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return append(b, 0, 0, 12, 0x80, 1) // PTR, class IN, "answer me directly"
}

var errDNS = errors.New("mdns: malformed answer")

// name reads a DNS name, following its shorthand pointers at most 16 times.
func name(p []byte, i int) (string, int, error) {
	var out []string
	end := -1
	for hops := 0; ; {
		if i >= len(p) {
			return "", 0, errDNS
		}
		n := int(p[i])
		switch {
		case n == 0:
			if end < 0 {
				end = i + 1
			}
			return strings.Join(out, "."), end, nil
		case n&0xC0 == 0xC0:
			if i+1 >= len(p) || hops == 16 {
				return "", 0, errDNS
			}
			if end < 0 {
				end = i + 2
			}
			i, hops = (n&0x3F)<<8|int(p[i+1]), hops+1
		case n < 64 && i+1+n <= len(p):
			out = append(out, string(p[i+1:i+1+n]))
			i += 1 + n
		default:
			return "", 0, errDNS
		}
	}
}

type answers struct {
	inst map[string]bool
	srv  map[string]struct {
		host string
		port uint16
	}
	txt  map[string]map[string]string
	addr map[string]netip.Addr
}

func (a *answers) read(p []byte) error {
	if len(p) < 12 || p[2]&0x80 == 0 {
		return errDNS
	}
	u16 := binary.BigEndian.Uint16
	i := 12
	for range u16(p[4:]) {
		_, j, err := name(p, i)
		if err != nil {
			return err
		}
		i = j + 4
	}
	for range int(u16(p[6:])) + int(u16(p[8:])) + int(u16(p[10:])) {
		who, j, err := name(p, i)
		if err != nil || j+10 > len(p) {
			return errDNS
		}
		kind, n := u16(p[j:]), int(u16(p[j+8:]))
		i = j + 10
		if i+n > len(p) {
			return errDNS
		}
		key, d := strings.ToLower(who), p[i:i+n]
		switch kind {
		case 12: // PTR: a device that offers the service
			if to, _, err := name(p, i); err == nil && key == service {
				a.inst[to] = true
			}
		case 33: // SRV: its host name and port
			if n > 6 {
				if h, _, err := name(p, i+6); err == nil {
					a.srv[key] = struct {
						host string
						port uint16
					}{strings.ToLower(h), u16(d[4:])}
				}
			}
		case 16: // TXT: what it says about itself
			m := map[string]string{}
			for k := 0; k < n; {
				l := int(d[k])
				if k+1+l > n {
					break
				}
				if f, v, ok := strings.Cut(string(d[k+1:k+1+l]), "="); ok {
					m[strings.ToLower(f)] = v
				}
				k += 1 + l
			}
			a.txt[key] = m
		case 1: // A: the address of a host name
			if ip, ok := netip.AddrFromSlice(d); ok && ip.Is4() {
				a.addr[key] = ip
			}
		}
		i += n
	}
	return nil
}

func find(wait time.Duration) []device {
	a := &answers{map[string]bool{}, map[string]struct {
		host string
		port uint16
	}{}, map[string]map[string]string{}, map[string]netip.Addr{}}
	type pkt []byte
	in := make(chan pkt, 64)
	ifs, _ := net.Interfaces()
	for _, f := range ifs {
		if f.Flags&(net.FlagUp|net.FlagMulticast) != net.FlagUp|net.FlagMulticast || f.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := f.Addrs()
		for _, x := range as {
			ip, ok := x.(*net.IPNet)
			if !ok || ip.IP.To4() == nil {
				continue
			}
			c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip.IP})
			if err != nil {
				continue
			}
			defer c.Close()
			c.WriteToUDP(question(), &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
			go func() {
				b := make([]byte, 9000)
				for {
					n, _, err := c.ReadFromUDP(b)
					if err != nil {
						return
					}
					in <- append(pkt(nil), b[:n]...)
				}
			}()
		}
	}
	for t := time.After(wait); ; {
		select {
		case p := <-in:
			a.read(p)
			continue
		case <-t:
		}
		break
	}
	var out []device
	for n := range a.inst {
		k := strings.ToLower(n)
		s, t := a.srv[k], a.txt[k]
		if ip, ok := a.addr[s.host]; ok && t["id"] != "" {
			out = append(out, device{n, t["id"], t["fn"], t["md"], t["ca"], t["rs"], netip.AddrPortFrom(ip, s.port)})
		}
	}
	return out
}
