package library

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOnlyADriveIsAPlaceOnAWindowsPC(t *testing.T) {
	for path, want := range map[string]string{
		`C:\`:                `C:\`,
		`C:`:                 `C:\`,
		`d:\Films`:           `d:\Films`,
		`D:/Films/Old ones`:  `D:\Films\Old ones`,
		`Z:\`:                `Z:\`, // a network folder that was given a letter
		`C:\\computer\share`: `C:\\computer\share`,
		`C:\Films\Møte`:      `C:\Films\Møte`,

		`\\computer\share`:          "",
		`//computer/share`:          "",
		`\/computer/share`:          "",
		`/\computer\share`:          "",
		`\\computer@SSL\share`:      "",
		`\\203.0.113.9\share\Films`: "",
		`\\?\C:\Films`:              "",
		`\\?\UNC\computer\share`:    "",
		`\\.\C:\Films`:              "",
		`\\.\PhysicalDrive0`:        "",
		`\??\C:\Films`:              "",
		`\??\UNC\computer\share`:    "",
		`\Films`:                    "",
		`/`:                         "",
		`C:Films`:                   "",
		`Films`:                     "",
		`..\Films`:                  "",
		`C:\Films:more`:             "",
		`C:\Films::$DATA`:           "",
		`CC:\Films`:                 "",
		`1:\Films`:                  "",
		`:\Films`:                   "",
		`é:\Films`:                  "",
		`file:///C:/Films`:          "",
		`smb://computer/share`:      "",
		` C:\Films`:                 "",
		``:                          "",
		`C`:                         "",
	} {
		got, ok := onADrive(path)
		if ok != (want != "") || (ok && got != want) {
			t.Errorf("%s: %q %v, want %q", path, got, ok, want)
		}
	}
}

func TestThePickerOpensNothingButFoldersOfThisPC(t *testing.T) {
	bad := []string{`\\computer.example\share`, "Films", ".", "..", " "}
	if runtime.GOOS == "windows" {
		here, _ := os.Getwd()
		letter := here[:2]
		// The PC's own share is there on most PCs: refused all the same.
		bad = append(bad, `//computer.example/share`, `\\localhost\`+letter[:1]+`$`, `\\127.0.0.1\`+letter[:1]+`$\Windows`, `\\?\`+here, `\\.\`+letter+`\`, letter+`Windows`,
			letter+`\CON`, letter+`\Windows\NUL`, letter+`\Windows\com1`, letter+`\Windows\aux\x`, letter+`\Windows:x`)
	} else {
		bad = append(bad, "/net/computer.example", "/net/computer.example/share", "/home/../net/computer.example", `C:\Films`)
	}
	for _, path := range bad {
		if l, err := ListDirs(path); err != errElsewhere || len(l.Dirs) != 0 || l.Path != "" {
			t.Errorf("%q: %+v %v, want the answer that it is not on this PC", path, l, err)
		}
	}

	// A real one, however it is spelled.
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "Films", "Old"), 0o755)
	for _, path := range []string{root, filepath.ToSlash(root), root + string(filepath.Separator), filepath.Join(root, "Films") + "/..", filepath.Join(root, "Films", "Old") + "/../.."} {
		l, err := ListDirs(path)
		if err != nil || l.Path != filepath.Clean(root) || len(l.Dirs) != 1 || l.Dirs[0].Path != filepath.Join(root, "Films") || l.Parent != filepath.Dir(root) {
			t.Errorf("%q: %+v %v", path, l, err)
		}
	}
}

// A link can lead to another computer as well as an address can. It is
// judged by where it leads, before it is followed.
func TestThePickerFollowsLinksOnlyOnThisPC(t *testing.T) {
	root, elsewhere := t.TempDir(), t.TempDir()
	at := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	os.MkdirAll(filepath.Join(elsewhere, "Films", "Old"), 0o755)
	os.MkdirAll(at("folder"), 0o755)
	os.WriteFile(filepath.Join(elsewhere, "file"), nil, 0o644)
	away := "/net/computer.example/share"
	if runtime.GOOS == "windows" {
		away = `\\127.0.0.1\no-such-share` // the PC itself, but by a network address
	}
	// In this order: Windows wants to know what kind of thing a link leads
	// to when it is made.
	for _, link := range [][2]string{
		{"good", filepath.Join(elsewhere, "Films")},
		{"good beside", "folder"},
		{"good by another", at("good")},
		{"through a link", at("good", "Old")},
		{"to a file", filepath.Join(elsewhere, "file")},
		{"to nothing", at("nowhere")},
		{"round", at("round and round")},
		{"round and round", at("round")},
		{"away", away},
		{"away by another", at("away")},
		{"away and on", filepath.Join(at("away"), "Films")},
	} {
		if err := os.Symlink(link[1], at(link[0])); err != nil {
			t.Skipf("no links can be made here: %v", err) // on Windows it takes a permission
		}
	}
	l, err := ListDirs(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range l.Dirs {
		names = append(names, d.Name)
	}
	want := []string{"folder", "good", "good beside", "good by another", "through a link"}
	if len(names) != len(want) {
		t.Fatalf("listed %q, want %q", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("listed %q, want %q", names, want)
			break
		}
	}
	for path, good := range map[string]bool{
		at("good"): true, at("good", "Old"): true, at("good by another", "Old"): true, at("through a link"): true,
		at("away"): false, at("away", "Films"): false, at("away by another"): false, at("away and on"): false, at("away and on", "x"): false,
		at("round"): false,
	} {
		l, err := ListDirs(path)
		if good != (err == nil) || !good && err != errElsewhere || good && l.Path != path {
			t.Errorf("%s: %+v %v", path, l, err)
		}
	}
}
