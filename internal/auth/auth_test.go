package auth

import (
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(h, "correct horse") {
		t.Fatal("right password rejected")
	}
	if VerifyPassword(h, "wrong horse") || VerifyPassword("garbage", "x") || VerifyPassword("", "") {
		t.Fatal("wrong password accepted")
	}
	h2, _ := HashPassword("correct horse")
	if h == h2 {
		t.Fatal("two hashes of one password are identical (no salt?)")
	}
}

func TestTokens(t *testing.T) {
	s, h := NewToken()
	if HashToken(s) != h || s == h || len(s) < 40 {
		t.Fatal("bad token")
	}
}

func TestLinkSignature(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	sig := SignLink(key, "file1", 1000, "sess1")
	if !VerifyLink(key, "file1", 1000, "sess1", sig) {
		t.Fatal("good link rejected")
	}
	for _, bad := range []bool{
		VerifyLink(key, "file2", 1000, "sess1", sig),
		VerifyLink(key, "file1", 1001, "sess1", sig),
		VerifyLink(key, "file1", 1000, "sess2", sig),
		VerifyLink([]byte("another key another key another k"), "file1", 1000, "sess1", sig),
		VerifyLink(key, "file1", 1000, "sess1", sig+"A"),
		VerifyLink(key, "file1", 1000, "sess1", ""),
	} {
		if bad {
			t.Fatal("altered link accepted")
		}
	}
}

// Eight letters are asked for, whichever letters they are.
func TestAPasswordIsCountedInLetters(t *testing.T) {
	for _, short := range []string{"", "1234567", "æøåæ", "æøåæøåæ", "密码密码"} {
		if ValidatePassword(short) == nil {
			t.Errorf("%q was taken, with fewer than eight letters", short)
		}
	}
	for _, good := range []string{"12345678", "æøåæøåæø", "密码密码密码密码", strings.Repeat("a", 256)} {
		if err := ValidatePassword(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	if ValidatePassword(strings.Repeat("a", 257)) == nil {
		t.Error("a password without end was taken")
	}
}
