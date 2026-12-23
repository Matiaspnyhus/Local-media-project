package main

import "syscall"

func sendBy(fd uintptr, own [4]byte) error {
	return syscall.SetsockoptInet4Addr(syscall.Handle(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, own)
}
