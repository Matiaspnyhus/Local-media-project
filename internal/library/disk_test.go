package library

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFingerprints(t *testing.T) {
	dir := t.TempDir()
	long := time.Now().Add(-time.Hour)
	file := func(name string, content []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, long, long)
		return p
	}
	noise := make([]byte, 300<<10)
	for i := range noise {
		noise[i] = byte(i*i>>3 ^ i>>5)
	}
	print := func(p string) string {
		s, at, err := Fingerprint(p)
		if err != nil || at.mtime != long.Unix() {
			t.Errorf("%s: %+v %v", p, at, err)
		}
		return s
	}
	a := print(file("a", noise))
	if len(a) != 32 {
		t.Fatalf("a fingerprint is %q", a)
	}
	if b := print(file("another name", noise)); b != a {
		t.Error("the same content has two fingerprints")
	}
	seen := map[string]string{a: "a"}
	other := bytes.Clone(noise)
	other[0]++
	last := bytes.Clone(noise)
	last[len(last)-1]++
	for name, content := range map[string][]byte{"the first byte": other, "the last byte": last, "the length": noise[:len(noise)-1], "a short one": noise[:5000], "a shorter one": noise[:smallest]} {
		p := print(file("b", content))
		if p == "" || seen[p] != "" {
			t.Errorf("%s: %q is also the fingerprint of %q", name, p, seen[p])
		}
		seen[p] = name
	}
	// These say nothing about what film it is.
	for name, content := range map[string][]byte{"nothing": nil, "a few bytes": noise[:smallest-1], "room for a film": make([]byte, 400<<10), "0xFF": bytes.Repeat([]byte{0xFF}, 2000)} {
		if p := print(file("c", content)); p != "" {
			t.Errorf("%s has the fingerprint %s", name, p)
		}
	}
	// What the fingerprint was when the file was shorter.
	for _, n := range []int{smallest, 5000, 100 << 10, 200 << 10} {
		short := print(file("d", noise[:n]))
		if got, _, err := printAs(filepath.Join(dir, "a"), int64(n)); err != nil || got != short {
			t.Errorf("the first %d bytes: %q %v, want %q", n, got, err, short)
		}
	}
	if got, _, _ := printAs(filepath.Join(dir, "a"), 301<<10); got != "" {
		t.Error("a file has a fingerprint for more than it holds")
	}
	if _, _, err := Fingerprint(filepath.Join(dir, "none")); err == nil {
		t.Error("a file that is not there has a fingerprint")
	}
	// A file that was written to a moment ago may be again before its date
	// is another.
	p := file("e", noise)
	if !printOne(p).settled {
		t.Error("a file from an hour ago is not settled")
	}
	now := time.Now()
	os.Chtimes(p, now, now)
	if printOne(p).settled {
		t.Error("a file from just now is settled")
	}
}
