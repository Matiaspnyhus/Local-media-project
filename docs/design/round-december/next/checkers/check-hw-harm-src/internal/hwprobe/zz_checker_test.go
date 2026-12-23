package hwprobe

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What the owner would read, from section 4 of the document, letter for letter
// as far as it matters here.
func num(v *float64) string {
	switch {
	case v == nil:
		return "(not measured)"
	case *v == 1:
		return "about playing speed"
	case *v == 0.5:
		return "about half playing speed"
	case *v == 0:
		return "less than half playing speed"
	}
	return fmt.Sprintf("about %v times playing speed", *v)
}

func sentences(v Verdict) (all []string) {
	say := func(s string, a ...any) { all = append(all, fmt.Sprintf(s, a...)) }
	n, i := v.Vendors[nvidia], v.Vendors[intel]
	switch n.Word {
	case wordPassed:
		say("Your NVIDIA graphics card passed this test. It converts ordinary films at %s, and 4K films in HDR at %s.", num(n.Speeds.Ordinary), num(n.Speeds.HDR))
	case wordOrdinary:
		say("Your NVIDIA graphics card passed this test for ordinary films: it converts them at %s. It did not pass with 4K films in HDR. Please send the test results, so that this can be looked at.", num(n.Speeds.Ordinary))
	case wordLook:
		say("Your NVIDIA graphics card converts films, but a person has to look at the result before it can be used. Please send the test results.")
	case wordWrong:
		say("Your NVIDIA graphics card started, but the test films did not come out right. A newer driver may help. Please send the test results, so that this can be looked at.")
	case wordNotFaster:
		say("Your NVIDIA graphics card works, but on this PC it is not fast enough to be worth using: it converts ordinary films at %s, the processor at %s.", num(n.Speeds.Ordinary), num(v.Processor.Ordinary))
	case wordTooOld:
		say("The driver of your NVIDIA graphics card is too old for this program. Yours is version %s; version %s or newer is needed.", n.DriverFound, n.DriverNeeded)
	case wordNoDriver:
		say("This PC has an NVIDIA graphics card, but its driver is missing or incomplete.")
	case wordNoCard:
		if n.Listed {
			say("Windows shows an NVIDIA graphics card in this PC, but programs cannot use it at the moment. Restart the PC and run this test again.")
		} else {
			say("No NVIDIA graphics card was found in this PC.")
		}
	case wordBusy:
		say("Your NVIDIA graphics card had no room for the test, because another program is using it, a game perhaps. Close it and run this test again.")
	case wordNoAnswer:
		say("Your NVIDIA graphics card did not answer, or stopped answering in the middle of the test. Restart the PC and run this test again.")
	case wordStuck:
		say("A part of the test with your NVIDIA graphics card could not be ended. Restart the PC before you run this test again.")
	case wordFailed:
		say("Your NVIDIA graphics card could not be used, and this program does not know why. Please send the test results, so that this can be looked at.")
	case wordNotFinished:
		say("Your NVIDIA graphics card started, but the test ended before it was done with it. Run it again for the whole result.")
	case wordNotTried:
		say("The converter on this computer cannot use NVIDIA graphics cards.")
	case wordTestAtFault:
		say("Something went wrong in the test itself, so it says nothing about the NVIDIA graphics card. Please send the test results, so that this can be looked at.")
	}
	say("The processor alone converts ordinary films at %s, and 4K films in HDR at %s.", num(v.Processor.Ordinary), num(v.Processor.HDR))
	say("[Intel: %s, listed %v]", i.Word, i.Listed)
	say("[state %s, cause %q, down with %q, notes %q]", v.State, v.Cause, v.DownWith, v.Notes)
	return all
}

func tell(t *testing.T, r *Report) {
	t.Helper()
	for _, s := range sentences(Judge(r)) {
		t.Log("   ", s)
	}
}

// copyOf puts a copy of this test program where it can be taken away.
func copyOf(t *testing.T) string {
	t.Helper()
	exe, _ := os.Executable()
	in, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	to := filepath.Join(t.TempDir(), "ffmpeg")
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	out.Close()
	return to
}

func outline(t *testing.T, r *Report) {
	t.Helper()
	for _, e := range r.Runs {
		t.Logf("  %-28s %-12s %-20s unread %q slept %v took %d ms %q", e.ID, e.Ended, e.Class, e.Unread, e.Slept, e.TookMs, e.Said)
	}
	for _, f := range r.Films {
		t.Logf("  film %-6s made %v as expected %v ended %q class %q %q", f.ID, f.Made, f.AsExpected, f.Ended, f.Class, f.Said)
	}
	for _, c := range r.Comparisons {
		if c.Ended != endedOK || c.Frames != c.Wanted {
			t.Logf("  comparison %+v", *c)
		}
	}
	t.Logf("  not tried: %v", whyNot(r))
}

// The converter is taken away in the middle: by the updater, by a virus scanner.
func TestZZConverterGone(t *testing.T) {
	for _, stage := range []string{stageProcessorOrdinary, stageNvidiaOrdinary, stageSpeeds} {
		t.Run(stage, func(t *testing.T) {
			exe := copyOf(t)
			self, _ := os.Executable()
			r, _ := tested(t, context.Background(), standIn{}, func(o *Options, b *bench) {
				o.FFmpeg, o.FFprobe = exe, self
				o.Progress = func(p Progress) {
					if p.Stage == stage {
						if err := os.Remove(exe); err != nil {
							t.Error(err)
						}
					}
				}
			})
			t.Logf("state %s", r.State)
			outline(t, r)
			tell(t, r)
		})
	}
}

// And the work folder.
func TestZZWorkFolderGone(t *testing.T) {
	for _, stage := range []string{stageProcessorOrdinary, stageNvidiaOrdinary} {
		t.Run(stage, func(t *testing.T) {
			exe, _ := os.Executable()
			o, b := options(t, exe, exe), quickBench()
			standIn{How: "pretend", Log: filepath.Join(t.TempDir(), "commands"), Reports: o.Dir}.use(t)
			o.Progress = func(p Progress) {
				if p.Stage == stage {
					if err := os.Rename(o.WorkDir, o.WorkDir+"-taken away"); err != nil {
						t.Error(err)
					}
				}
			}
			began := time.Now()
			r, err := runTest(context.Background(), o, b)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("state %s after %v", r.State, time.Since(began))
			outline(t, r)
			tell(t, r)
			left, _ := os.ReadDir(o.WorkDir + "-taken away")
			for _, f := range left {
				t.Logf("  left there: %s", f.Name())
			}
			disk, err := Latest(o.Dir)
			if err != nil || disk == nil || disk.State != r.State {
				t.Errorf("on the disk: %+v, %v", disk, err)
			}
		})
	}
}

var _ = strings.Contains
