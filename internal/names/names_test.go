package names

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"uq-tempmon/internal/monitor"
)

func write(t *testing.T, path, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
		t.Fatal(err)
	}
}

const pciIDsFixture = `# comment
1002  Advanced Micro Devices, Inc. [AMD/ATI]
	164e  Raphael [Radeon 610M]
	7550  Navi 48 [Radeon RX 9070/9070 XT/9070 GRE]
		148c 2435  Some subsystem
10ec  Realtek Semiconductor Co., Ltd.
	8125  RTL8125 2.5GbE Controller
14c3  MEDIATEK Corp.
	0616  MT7922 802.11ax PCI Express Wireless Network Adapter
`

// machine builds a fake sysfs and returns the hwmon root plus matching sources.
type machine struct {
	t       *testing.T
	root    string
	sources Sources
	count   int
}

func newMachine(t *testing.T) *machine {
	root := t.TempDir()
	write(t, filepath.Join(root, "pci.ids"), pciIDsFixture)
	write(t, filepath.Join(root, "cpuinfo"), "processor\t: 0\nmodel name\t: AMD Ryzen 9 7900 12-Core Processor\n")
	write(t, filepath.Join(root, "board_name"), "B650 AORUS ELITE AX\n")
	return &machine{t: t, root: root, sources: Sources{
		PCIIDs:    []string{filepath.Join(root, "missing.ids"), filepath.Join(root, "pci.ids")},
		CPUInfo:   filepath.Join(root, "cpuinfo"),
		BoardName: filepath.Join(root, "board_name"),
	}}
}

// chip adds hwmonN whose device symlink points at devices/<device>; files are
// created relative to the devices directory.
func (m *machine) chip(device string, files map[string]string) string {
	m.t.Helper()
	chip := filepath.Join(m.root, "hwmon", "hwmon"+string(rune('0'+m.count)))
	m.count++
	if err := os.MkdirAll(chip, 0o755); err != nil {
		m.t.Fatal(err)
	}
	for name, value := range files {
		write(m.t, filepath.Join(m.root, "devices", name), value)
	}
	if device != "" {
		target := filepath.Join(m.root, "devices", device)
		if err := os.MkdirAll(target, 0o755); err != nil {
			m.t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(chip, "device")); err != nil {
			m.t.Fatal(err)
		}
	}
	return chip
}

func TestDescribeKnownDevices(t *testing.T) {
	m := newMachine(t)
	gpu := m.chip("pci0/0000:03:00.0", map[string]string{"pci0/0000:03:00.0/vendor": "0x1002\n", "pci0/0000:03:00.0/device": "0x7550\n"})
	igpu := m.chip("pci0/0000:12:00.0", map[string]string{"pci0/0000:12:00.0/vendor": "0x1002\n", "pci0/0000:12:00.0/device": "0x164e\n"})
	wifi := m.chip("pci0/0000:0f:00.0/ieee80211/phy0", map[string]string{"pci0/0000:0f:00.0/vendor": "0x14c3\n", "pci0/0000:0f:00.0/device": "0x0616\n"})
	lan := m.chip("pci0/0000:0e:00.0/mdio_bus/r8169-0-e00/r8169-0-e00:00", map[string]string{"pci0/0000:0e:00.0/vendor": "0x10ec\n", "pci0/0000:0e:00.0/device": "0x8125\n"})
	unknownPCI := m.chip("pci0/0000:20:00.0", map[string]string{"pci0/0000:20:00.0/vendor": "0x1002\n", "pci0/0000:20:00.0/device": "0xffff\n"})
	ssd := m.chip("pci0/0000:04:00.0/nvme/nvme0", map[string]string{"pci0/0000:04:00.0/nvme/nvme0/model": "WD_BLACK SN850X HS 2000GB               \n"})
	cpu := m.chip("pci0/0000:00:18.3", nil)
	board := m.chip("platform/wmi", nil)
	dimm2 := m.chip("i2c-2/2-0051", nil)
	dimm4 := m.chip("i2c-2/2-0053", nil)
	acpi := m.chip("", nil)
	usb := m.chip("pci0/0000:10:00.0", nil)
	odd := m.chip("", nil)

	resolver := NewResolver(m.sources, nil)
	for _, test := range []struct {
		chip, driver, label string
		title, name         string
	}{
		{gpu, "amdgpu", "edge", "Видеокарта · Radeon RX 9070", "край чипа"},
		{gpu, "amdgpu", "junction", "Видеокарта · Radeon RX 9070", "горячая точка"},
		{gpu, "amdgpu", "mem", "Видеокарта · Radeon RX 9070", "видеопамять"},
		{igpu, "amdgpu", "edge", "Видеокарта · Radeon 610M", "край чипа"},
		{unknownPCI, "amdgpu", "edge", "Видеокарта", "край чипа"},
		{wifi, "mt7921_phy0", "temp1", "Wi‑Fi · MT7922 802.11ax", "чип"},
		{lan, "r8169_0_e00:00", "temp1", "Сеть · RTL8125 2.5GbE", "чип"},
		{ssd, "nvme", "Composite", "SSD · WD_BLACK SN850X HS 2000GB", "общая"},
		{ssd, "nvme", "Sensor 2", "SSD · WD_BLACK SN850X HS 2000GB", "датчик 2"},
		{cpu, "k10temp", "Tctl", "Процессор · Ryzen 9 7900", "общая"},
		{cpu, "k10temp", "Tccd2", "Процессор · Ryzen 9 7900", "кристалл 2"},
		{cpu, "coretemp", "Package id 0", "Процессор · Ryzen 9 7900", "корпус"},
		{cpu, "coretemp", "Core 11", "Процессор · Ryzen 9 7900", "ядро 11"},
		{board, "gigabyte_wmi", "temp3", "Плата · B650 AORUS ELITE AX", "датчик 3"},
		{board, "nct6799", "SYSTIN", "Плата · B650 AORUS ELITE AX", "SYSTIN"},
		{dimm2, "spd5118", "temp1", "Память", "модуль 2"},
		{dimm4, "spd5118", "temp1", "Память", "модуль 4"},
		{acpi, "acpitz", "temp1", "Термозона ACPI", "датчик 1"},
		{usb, "prom21_xhci", "temp1", "Чипсет (USB)", "чип"},
		{usb, "prom21_xhci", "temp2", "Чипсет (USB)", "чип 2"},
		{odd, "mystery_chip", "temp1", "mystery_chip", "temp1"},
		{odd, "mystery_chip", "Tctl", "mystery_chip", "общая"},
	} {
		title, name := resolver.Describe(filepath.Join(test.chip, "temp1"), test.driver, test.label)
		if title != test.title || name != test.name {
			t.Errorf("%s/%s = %q, %q; want %q, %q", test.driver, test.label, title, name, test.title, test.name)
		}
	}
}

func TestDescribeWithoutSources(t *testing.T) {
	m := newMachine(t)
	gpu := m.chip("pci0/0000:03:00.0", map[string]string{"pci0/0000:03:00.0/vendor": "0x1002\n", "pci0/0000:03:00.0/device": "0x7550\n"})
	resolver := NewResolver(Sources{}, nil)
	for driver, want := range map[string]string{"amdgpu": "Видеокарта", "k10temp": "Процессор", "gigabyte_wmi": "Плата", "nvme": "SSD"} {
		if title, _ := resolver.Describe(filepath.Join(gpu, "temp1"), driver, "temp1"); title != want {
			t.Errorf("%s without sources = %q, want %q", driver, title, want)
		}
	}
	if title, name := resolver.Describe("relative-id", "spd5118", "temp1"); title != "Память" || name != "датчик 1" {
		t.Errorf("dimm without device = %q, %q", title, name)
	}
}

func TestCleanNames(t *testing.T) {
	for input, want := range map[string]string{
		"AMD Ryzen 9 7900 12-Core Processor":       "Ryzen 9 7900",
		"Intel(R) Core(TM) i7-9700K CPU @ 3.60GHz": "Core i7-9700K",
		"AMD Ryzen 7 5800U with Radeon Graphics":   "Ryzen 7 5800U",
		"13th Gen Intel(R) Core(TM) i5-13600K":     "Core i5-13600K",
		"":                                         "",
	} {
		if got := cleanCPU(input); got != want {
			t.Errorf("cleanCPU(%q) = %q, want %q", input, got, want)
		}
	}
	for input, want := range map[string]string{
		"Navi 48 [Radeon RX 9070/9070 XT/9070 GRE]":            "Radeon RX 9070",
		"RTL8125 2.5GbE Controller":                            "RTL8125 2.5GbE",
		"MT7922 802.11ax PCI Express Wireless Network Adapter": "MT7922 802.11ax",
		"Wi-Fi 6 AX200": "Wi-Fi 6 AX200",
		"Controller":    "",
	} {
		if got := cleanPCI(input); got != want {
			t.Errorf("cleanPCI(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "names")
	write(t, path, "# мои имена\n\ngigabyte_wmi = Материнка\n gigabyte_wmi/temp3=процессор  \nnothing/here = x\nname = with = equals\n")
	overrides, err := LoadOverrides(path)
	if err != nil {
		t.Fatal(err)
	}
	if overrides["name"] != "with = equals" {
		t.Errorf("value with '=' = %q", overrides["name"])
	}
	m := newMachine(t)
	board := m.chip("platform/wmi", nil)
	resolver := NewResolver(m.sources, overrides)
	if title, name := resolver.Describe(filepath.Join(board, "temp3"), "gigabyte_wmi", "temp3"); title != "Материнка" || name != "процессор" {
		t.Errorf("overridden = %q, %q", title, name)
	}
	if title, name := resolver.Describe(filepath.Join(board, "temp4"), "gigabyte_wmi", "temp4"); title != "Материнка" || name != "датчик 4" {
		t.Errorf("partly overridden = %q, %q", title, name)
	}

	if overrides, err := LoadOverrides(filepath.Join(t.TempDir(), "absent")); err != nil || len(overrides) != 0 {
		t.Errorf("missing file = %v, %v", overrides, err)
	}
	for _, bad := range []string{"just text\n", "ok = fine\n = value\n", "key =   \n"} {
		write(t, path, bad)
		if _, err := LoadOverrides(path); err == nil || !strings.Contains(err.Error(), "строка") {
			t.Errorf("LoadOverrides(%q) error = %v", bad, err)
		}
	}
}

type stubReader struct {
	snapshot monitor.Snapshot
	calls    int
}

func (s *stubReader) Read() (monitor.Snapshot, error) {
	s.calls++
	copied := s.snapshot
	copied.Readings = append([]monitor.Reading(nil), s.snapshot.Readings...)
	return copied, nil
}

func TestReaderRenamesAndCaches(t *testing.T) {
	m := newMachine(t)
	ssd := m.chip("nvme0", map[string]string{"nvme0/model": "Fast Disk\n"})
	inner := &stubReader{snapshot: monitor.Snapshot{At: time.Now(), Readings: []monitor.Reading{
		{ID: filepath.Join(ssd, "temp1"), Adapter: "nvme", Label: "Composite", Temperature: 40},
	}}}
	reader := NewReader(inner, NewResolver(m.sources, nil))
	snapshot, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	got := snapshot.Readings[0]
	if got.Adapter != "SSD · Fast Disk" || got.Label != "общая" || got.Driver != "nvme" || got.RawLabel != "Composite" || got.Temperature != 40 {
		t.Fatalf("renamed reading = %+v", got)
	}
	write(t, filepath.Join(m.root, "devices", "nvme0", "model"), "Other Disk\n")
	snapshot, _ = reader.Read()
	if snapshot.Readings[0].Adapter != "SSD · Fast Disk" {
		t.Fatalf("names must be cached, got %q", snapshot.Readings[0].Adapter)
	}
}
