//go:build !windows

package hwprobe

import (
	"fmt"
	"os"
	"syscall"
)

// become turns this process into another program: with the same number, so that
// whoever ends this one ends that one.
func become(exe string, args []string) {
	err := syscall.Exec(exe, append([]string{exe}, args...), os.Environ())
	fmt.Fprintln(os.Stderr, err)
	os.Exit(96)
}
