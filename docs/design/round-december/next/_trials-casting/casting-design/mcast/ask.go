package main

import (
	"fmt"
	"net"
	"net/netip"
	"time"
)

// The question (40 bytes): who offers _googlecast._tcp.local? Answer me directly.
var question = append([]byte{0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}, "\x0b_googlecast\x04_tcp\x05local\x00\x00\x0c\x80\x01"...)

// ask sends the question out by the network card that has the address own,
// whatever the PC's routes say, and no further than that network.
func ask(own netip.Addr) (*net.UDPConn, error) {
	c, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(own, 0)))
	if err != nil {
		return nil, err
	}
	raw, err := c.SyscallConn()
	if err == nil {
		var set error
		err = raw.Control(func(fd uintptr) { set = sendBy(fd, own.As4()) })
		if err == nil {
			err = set
		}
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	_, err = c.WriteToUDP(question, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
	return c, err
}

func main() {
	fmt.Println(len(question))
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		as, _ := i.Addrs()
		for _, a := range as {
			p, err := netip.ParsePrefix(a.String())
			if err != nil || !p.Addr().Is4() || p.Addr().IsLoopback() {
				continue
			}
			c, err := ask(p.Addr())
			fmt.Println(i.Name, p, err)
			if c != nil {
				c.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
				c.Close()
			}
		}
	}
}
