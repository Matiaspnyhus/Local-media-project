package hls

import "os/exec"

// outOfReach sees to it that a program is not ended along with the one that
// starts it. On Windows it never is.
func outOfReach(cmd *exec.Cmd) {}
