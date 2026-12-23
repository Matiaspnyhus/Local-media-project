//go:build windows

package hwprobe

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// What is read from Windows. Nobody who wrote this could run it on a PC with a
// graphics card. GitHub's Windows machine runs it, and a test there logs what
// comes back; what it says on the owner's PC the report will show. So every read
// stands by itself: one that fails leaves its name behind and the others go on.

// Calls that the Go library for Windows does not have. Each is looked for before
// it is made, because calling one that is not there would end the program.
var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
	procGetSystemMetrics     = windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics")
)

func lookAtPC() (pc PC, missing []string) {
	pc.Cores = runtime.NumCPU()
	pc.Build = int(windows.RtlGetVersion().BuildNumber)
	read := func(name string, err error) {
		if err != nil {
			missing = append(missing, name)
		}
	}
	var err error
	pc.Processor, err = registryText(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
	read("processor", err)
	pc.MemoryMB, err = memoryMB()
	read("memory", err)
	pc.Service, err = startedAsService()
	read("service", err)
	pc.RemoteDesktop, err = remoteDesktop()
	read("remote-desktop", err)
	if pc.PowerAtStart = powerNow(); pc.PowerAtStart.Source == "unknown" {
		read("power", errors.New("Windows does not say"))
	}
	if pc.PowerAtStart.Mode == "" {
		read("power-mode", errors.New("not in the registry"))
	}
	pc.Adapters, err = adapters()
	read("adapters", err)
	return pc, missing
}

func registryText(key, name string) (string, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	s, _, err := k.GetStringValue(name)
	return s, err
}

func memoryMB() (int64, error) {
	// MEMORYSTATUSEX, 64 bytes. It has to be told its own length.
	status := struct {
		length, load                                                                     uint32
		total, free, totalPage, freePage, totalVirtual, freeVirtual, freeExtendedVirtual uint64
	}{}
	status.length = uint32(unsafe.Sizeof(status))
	if err := procGlobalMemoryStatusEx.Find(); err != nil {
		return 0, err
	}
	if ok, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return 0, err
	}
	return int64(status.total >> 20), nil
}

// powerNow says where the PC gets its power from and how it is set to use it.
func powerNow() *Power {
	p := &Power{Source: "unknown"}
	// SYSTEM_POWER_STATUS, 12 bytes.
	var status struct {
		mains, battery, percent, saver byte
		left, full                     uint32
	}
	if procGetSystemPowerStatus.Find() == nil {
		if ok, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&status))); ok != 0 {
			switch status.mains {
			case 0:
				p.Source = "battery"
			case 1:
				p.Source = "mains"
			}
			if n := int(status.percent); n <= 100 { // 255 when there is no battery
				p.Percent = &n
			}
			p.Saver = status.saver == 1
		}
	}
	name := "ActiveOverlayAcPowerScheme"
	if p.Source == "battery" {
		name = "ActiveOverlayDcPowerScheme"
	}
	if id, err := registryText(`SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes`, name); err == nil {
		p.Mode = powerMode(id)
	}
	return p
}

// startedAsService says whether the program runs in session 0, where Windows
// keeps its services, apart from everyone who has signed in. A graphics card may
// behave differently there.
func startedAsService() (bool, error) {
	var session uint32
	err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session)
	return err == nil && session == 0, err
}

// remoteDesktop says whether the screen that is seen is that of another PC.
func remoteDesktop() (bool, error) {
	if err := procGetSystemMetrics.Find(); err != nil {
		return false, err
	}
	const remoteSession = 0x1000
	is, _, _ := procGetSystemMetrics.Call(remoteSession)
	return is != 0, nil
}

// adapters lists the graphics cards, and the graphics parts of processors, that
// Windows has at this moment.
func adapters() (all []Adapter, err error) {
	err = devices("PCI", func(set windows.DevInfo, dev *windows.DevInfoData) {
		ids := append(deviceTexts(set, dev, windows.SPDRP_COMPATIBLEIDS), deviceTexts(set, dev, windows.SPDRP_HARDWAREID)...)
		if showsPictures(ids) {
			all = append(all, readDevice(set, dev))
		}
	})
	return all, err
}

// devices goes through what is plugged in or built in at this moment, on one
// kind of bus or ("") on all. The list in the registry would also have what is
// long gone.
func devices(bus string, each func(windows.DevInfo, *windows.DevInfoData)) error {
	set, err := windows.SetupDiGetClassDevsEx(nil, bus, 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return err
	}
	defer set.Close()
	for i := range 2000 {
		dev, err := set.EnumDeviceInfo(i)
		if err != nil {
			break // the end of the list
		}
		each(set, dev)
	}
	return nil
}

func readDevice(set windows.DevInfo, dev *windows.DevInfoData) Adapter {
	a := Adapter{Vendor: vendorOfID(deviceTexts(set, dev, windows.SPDRP_HARDWAREID))}
	var status, problem uint32
	if windows.CM_Get_DevNode_Status(&status, &problem, dev.DevInst, 0) == nil {
		a.Works = status&windows.DN_STARTED != 0
		if status&windows.DN_HAS_PROBLEM != 0 {
			a.Works, a.Problem = false, int(problem)
		}
	}
	for _, driver := range deviceTexts(set, dev, windows.SPDRP_SERVICE) {
		if driver == "BasicDisplay" { // Windows' own, which can show pictures and nothing else
			a.Works = false
		}
	}
	if h, err := set.OpenDevRegKey(dev, windows.DICS_FLAG_GLOBAL, 0, windows.DIREG_DRV, windows.KEY_READ); err == nil {
		k := registry.Key(h)
		a.Name, _, _ = k.GetStringValue("DriverDesc")
		a.Driver, _, _ = k.GetStringValue("DriverVersion")
		a.DriverDate, _, _ = k.GetStringValue("DriverDate")
		k.Close()
	}
	return a
}

// deviceTexts reads a property of a device that is one text or several.
func deviceTexts(set windows.DevInfo, dev *windows.DevInfoData, property windows.SPDRP) []string {
	v, err := set.DeviceRegistryProperty(dev, property)
	if err != nil {
		return nil
	}
	switch v := v.(type) {
	case string:
		return []string{v}
	case []string:
		return v
	}
	return nil
}

// findNvidiaSmi looks for NVIDIA's own small program in the one place its driver
// puts it. By its full path, so that no other program of that name is started.
func findNvidiaSmi() string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return ""
	}
	exe := filepath.Join(dir, "nvidia-smi.exe")
	if st, err := os.Stat(exe); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return exe
}
