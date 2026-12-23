package server

import "testing"

func TestJudgeRedact(t *testing.T) {
	for _, l := range []string{"failed sign-in from 192.168.1.20", "failed sign-in from 2001:db8:bad:0::a1", "failed sign-in from fe80::1c2:3ff%wlan0"} {
		t.Logf("%s", redact([]byte(l)))
	}
}
