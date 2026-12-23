package hwprobe

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// This file is what the report says about the PC itself, as far as it is the
// same on every system. What is read from Windows is in pc_windows.go.

// lookAtPC reads what the test runs on. It starts no process and opens no card.
func (t *test) lookAtPC() {
	type answer struct {
		pc      PC
		missing []string
	}
	a := within(t.b.limits.pc, func() *answer {
		pc, missing := t.b.look()
		return &answer{pc, missing}
	})
	if a == nil {
		t.unknown("pc")
		return
	}
	t.unknown(a.missing...)
	a.pc.System = t.b.system
	a.pc.Processor = t.clean.name(a.pc.Processor)
	for i := range a.pc.Adapters {
		d := &a.pc.Adapters[i]
		if d.Name = t.clean.name(d.Name); d.Vendor == "other" {
			// One of a maker nobody here plans for, or one that is only pretended,
			// as in a PC inside a PC. That it is there may explain something; what
			// it is called is not worth the risk that it names somebody.
			d.Name = ""
		}
		d.Driver, d.DriverDate = number(d.Driver), number(d.DriverDate)
		if d.Vendor == nvidia {
			d.PublicDriver = publicDriver(d.Driver)
		}
	}
	t.r.PC = a.pc
}

// publicDriver turns Windows' number of an NVIDIA driver into NVIDIA's own,
// which is the one on their pages: the last five digits. 32.0.15.6094 is 560.94.
func publicDriver(version string) string {
	digits := strings.ReplaceAll(version, ".", "")
	if len(digits) < 5 || strings.Trim(digits, "0123456789") != "" {
		return ""
	}
	digits = digits[len(digits)-5:]
	return strings.TrimLeft(digits[:3], "0") + "." + digits[3:]
}

// What nvidia-smi is asked in this order (askNvidiaSmi).
const smiFields = 7

// lookAtCard asks NVIDIA's own small program how the card is. This touches the
// card, so the report says so first, as before any other run that does.
func (t *test) lookAtCard(when string) {
	if t.b.smi() == "" {
		// Its driver brings it along, so on a PC without the card nobody misses it.
		if there, _ := listed(t.r, nvidia); there || t.cards[nvidia].why == "" {
			t.unknown("nvidia-smi")
		}
		return
	}
	if t.cards[nvidia].why == cardStuck || t.ctx.Err() != nil || t.unwritten || t.lost {
		return
	}
	if !t.mark(&Marker{ID: "nvidia-smi", Vendor: nvidia, Args: askNvidiaSmi, Started: t.b.now().UTC().Truncate(time.Millisecond)}) {
		return
	}
	t.saw(t.nvidiaSmi(when))
	t.r.InFlight = nil
	t.save()
}

// cardLook is one look at the card with nvidia-smi.
type cardLook struct {
	began time.Time
	cards []NvidiaSmi
	ended outcome
}

// saw puts it into the report. When it told nothing, it is entered like a run:
// why NVIDIA's own program cannot reach the card may explain everything else.
func (t *test) saw(l cardLook) {
	t.r.NvidiaSmi = append(t.r.NvidiaSmi, l.cards...)
	if l.ended.how == wasCancelled || l.ended.how == endedOK && len(l.cards) > 0 {
		return
	}
	t.enter(run{id: "nvidia-smi"}, askNvidiaSmi, l.began, l.ended, false)
	t.unknown("nvidia-smi")
	if l.ended.how == wasStuck {
		t.cards[nvidia].why = cardStuck
	}
}

// nvidiaSmi asks it, and makes a record for every card it names. It may be
// called beside a run, so it changes nothing of the test.
func (t *test) nvidiaSmi(when string) cardLook {
	l := cardLook{began: t.b.now().UTC().Truncate(time.Millisecond)}
	var out []byte
	l.ended = t.b.process(t.ctx, t.o.WorkDir, proc{exe: t.b.smi(), args: askNvidiaSmi, whole: t.b.limits.smi, out: func(_ time.Duration, b []byte) bool {
		out = append(out, b...)
		return false
	}})
	if l.ended.how == endedOK {
		l.cards = t.readSmi(when, out)
	}
	if len(l.cards) == 0 {
		l.ended.said.add(out) // it does not always complain where others do
	}
	return l
}

// readSmi reads what it says: a line of seven fields for each card.
func (t *test) readSmi(when string, out []byte) (all []NvidiaSmi) {
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, ",")
		if len(f) != smiFields {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		n := func(i int) int { v, _ := strconv.Atoi(f[i]); return v } // "[N/A]" is 0
		one := NvidiaSmi{When: when, Name: t.clean.name(f[0]), Driver: number(f[1]), MemoryMB: n(2), UsedMB: n(3), Celsius: n(6)}
		if v, err := strconv.Atoi(f[4]); err == nil {
			one.BusyPercent = &v
		}
		if len(f[5]) <= 3 && strings.HasPrefix(f[5], "P") {
			one.State = f[5]
		}
		if all = append(all, one); len(all) == 4 {
			break
		}
	}
	return all
}

// listed says whether Windows has an adapter of a vendor, and whether one of
// them works.
func listed(r *Report, vendor string) (there, works bool) {
	for _, a := range r.PC.Adapters {
		if a.Vendor == vendor {
			there, works = true, works || a.Works
		}
	}
	return there, works
}

// powerMode puts one of Windows' own long names for its power modes into a word.
// They are from memory, and so a guess.
func powerMode(id string) string {
	id = strings.ToLower(strings.Trim(id, "{} "))
	switch id {
	case "":
		return ""
	case "961cc777-2547-4f9d-8174-7d86181b8a7a":
		return "best efficiency"
	case "00000000-0000-0000-0000-000000000000":
		return "balanced"
	case "3af9b8d9-7c97-431d-ad78-34a8bfea439f":
		return "better performance"
	case "ded574b5-45a0-4f42-8737-46345c09c238":
		return "best performance"
	}
	return "other"
}

// vendorOfID reads whose a device is from the number its maker gave it.
func vendorOfID(ids []string) string {
	all := strings.ToUpper(strings.Join(ids, " "))
	for _, v := range [...][2]string{{"VEN_10DE", nvidia}, {"VEN_8086", intel}, {"VEN_1002", "amd"}} {
		if strings.Contains(all, v[0]) {
			return v[1]
		}
	}
	return "other"
}

// showsPictures says whether a device is one that shows pictures, going by the
// numbers that say what kind of device it is: class 03, display controllers.
// Windows' own class of display adapters would not do: a card without a driver
// has no class yet.
func showsPictures(ids []string) bool {
	return slices.ContainsFunc(ids, func(id string) bool { return strings.Contains(strings.ToUpper(id), "CC_03") })
}
