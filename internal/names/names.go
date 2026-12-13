// Package names turns hwmon driver names and sensor labels into text a person
// can read: what the device is, which model it is and what is being measured.
package names

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"uq-tempmon/internal/monitor"
)

// Sources are the system files that device models are read from.
type Sources struct {
	PCIIDs    []string // candidate pci.ids locations, the first readable one wins
	CPUInfo   string
	BoardName string
}

func SystemSources() Sources {
	return Sources{
		PCIIDs:    []string{"/usr/share/hwdata/pci.ids", "/usr/share/misc/pci.ids", "/usr/share/pci.ids"},
		CPUInfo:   "/proc/cpuinfo",
		BoardName: "/sys/class/dmi/id/board_name",
	}
}

type modelSource uint8

const (
	modelNone modelSource = iota
	modelCPU
	modelPCI
	modelFile // <device>/model
	modelBoard
)

type deviceKind struct {
	prefix  string // driver name or its prefix
	title   string
	model   modelSource
	generic string // name for an unlabeled tempN
	dimm    bool
}

var deviceKinds = []deviceKind{
	{prefix: "k10temp", title: "Процессор", model: modelCPU, generic: "датчик"},
	{prefix: "zenpower", title: "Процессор", model: modelCPU, generic: "датчик"},
	{prefix: "coretemp", title: "Процессор", model: modelCPU, generic: "датчик"},
	{prefix: "amdgpu", title: "Видеокарта", model: modelPCI, generic: "датчик"},
	{prefix: "radeon", title: "Видеокарта", model: modelPCI, generic: "датчик"},
	{prefix: "nouveau", title: "Видеокарта", model: modelPCI, generic: "датчик"},
	{prefix: "i915", title: "Видеокарта", model: modelPCI, generic: "датчик"},
	{prefix: "xe", title: "Видеокарта", model: modelPCI, generic: "датчик"},
	{prefix: "nvme", title: "SSD", model: modelFile, generic: "датчик"},
	{prefix: "drivetemp", title: "Диск", model: modelFile, generic: "датчик"},
	{prefix: "spd5118", title: "Память", generic: "датчик", dimm: true},
	{prefix: "jc42", title: "Память", generic: "датчик", dimm: true},
	{prefix: "mt7", title: "Wi‑Fi", model: modelPCI, generic: "чип"},
	{prefix: "iwlwifi", title: "Wi‑Fi", model: modelPCI, generic: "чип"},
	{prefix: "ath1", title: "Wi‑Fi", model: modelPCI, generic: "чип"},
	{prefix: "r8169", title: "Сеть", model: modelPCI, generic: "чип"},
	{prefix: "igc", title: "Сеть", model: modelPCI, generic: "чип"},
	{prefix: "igb", title: "Сеть", model: modelPCI, generic: "чип"},
	{prefix: "e1000e", title: "Сеть", model: modelPCI, generic: "чип"},
	{prefix: "atlantic", title: "Сеть", model: modelPCI, generic: "чип"},
	{prefix: "prom21_xhci", title: "Чипсет (USB)", generic: "чип"},
	{prefix: "acpitz", title: "Термозона ACPI", generic: "датчик"},
	{prefix: "gigabyte_wmi", title: "Плата", model: modelBoard, generic: "датчик"},
	{prefix: "asus_wmi_sensors", title: "Плата", model: modelBoard, generic: "датчик"},
	{prefix: "asusec", title: "Плата", model: modelBoard, generic: "датчик"},
	{prefix: "nct67", title: "Плата", model: modelBoard, generic: "датчик"},
	{prefix: "it87", title: "Плата", model: modelBoard, generic: "датчик"},
}

func kindOf(driver string) (deviceKind, bool) {
	for _, kind := range deviceKinds {
		if strings.HasPrefix(driver, kind.prefix) {
			return kind, true
		}
	}
	return deviceKind{}, false
}

var labelNames = []struct {
	pattern *regexp.Regexp
	name    string // $1 is the sensor number
}{
	{regexp.MustCompile(`(?i)^tctl$`), "общая"},
	{regexp.MustCompile(`(?i)^tdie$`), "кристалл"},
	{regexp.MustCompile(`(?i)^tccd(\d+)$`), "кристалл $1"},
	{regexp.MustCompile(`(?i)^edge$`), "край чипа"},
	{regexp.MustCompile(`(?i)^junction$`), "горячая точка"},
	{regexp.MustCompile(`(?i)^mem$`), "видеопамять"},
	{regexp.MustCompile(`(?i)^composite$`), "общая"},
	{regexp.MustCompile(`(?i)^sensor (\d+)$`), "датчик $1"},
	{regexp.MustCompile(`(?i)^package id \d+$`), "корпус"},
	{regexp.MustCompile(`(?i)^core (\d+)$`), "ядро $1"},
}

var (
	unlabeled   = regexp.MustCompile(`^temp(\d+)$`)
	dimmAddress = regexp.MustCompile(`^\d+-00(5[0-7])$`)
	brackets    = regexp.MustCompile(`\[([^\]]+)\]`)
	spaces      = regexp.MustCompile(`\s+`)
	cpuNoise    = regexp.MustCompile(`(?i)\(R\)|\(TM\)|\bAMD\b|\bIntel\b|\d+(st|nd|rd|th) Gen\b|\bCPU\b|@.*$|\d+-Core Processor|\bProcessor\b|with Radeon.*$`)
	pciNoise    = regexp.MustCompile(`\b(Controller|Adapter|PCI Express|Wireless|Network)\b`)
)

func tidy(text string) string { return strings.TrimSpace(spaces.ReplaceAllString(text, " ")) }

func cleanCPU(model string) string { return tidy(cpuNoise.ReplaceAllString(model, " ")) }

func cleanPCI(name string) string {
	if match := brackets.FindStringSubmatch(name); match != nil {
		name = match[1]
	}
	if slash := strings.Index(name, "/"); slash >= 0 {
		name = name[:slash]
	}
	return tidy(pciNoise.ReplaceAllString(name, " "))
}

func readTrimmed(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func cpuModel(path string) string {
	file, err := os.Open(path)
	if path == "" || err != nil {
		return ""
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if key, value, ok := strings.Cut(scanner.Text(), ":"); ok && strings.TrimSpace(key) == "model name" {
			return cleanCPU(value)
		}
	}
	return ""
}

// pciIDs finds the vendor and device ID of the nearest PCI ancestor of a device.
func pciIDs(device string) (vendor, product string, ok bool) {
	for dir := device; dir != "" && dir != "/" && dir != "."; dir = filepath.Dir(dir) {
		vendor = strings.TrimPrefix(readTrimmed(filepath.Join(dir, "vendor")), "0x")
		product = strings.TrimPrefix(readTrimmed(filepath.Join(dir, "device")), "0x")
		if len(vendor) == 4 && len(product) == 4 {
			return strings.ToLower(vendor), strings.ToLower(product), true
		}
	}
	return "", "", false
}

// pciName looks a device up in the first readable pci.ids file.
func pciName(paths []string, vendor, product string) string {
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		defer file.Close()
		inVendor := false
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "\t\t"):
			case !strings.HasPrefix(line, "\t"):
				if inVendor {
					return ""
				}
				inVendor = strings.HasPrefix(line, vendor+" ")
			case inVendor && strings.HasPrefix(line, "\t"+product+" "):
				return cleanPCI(line[1+len(product):])
			}
		}
		return ""
	}
	return ""
}

// Overrides maps "driver" to a panel title and "driver/label" to a sensor name.
type Overrides map[string]string

type described struct{ title, name string }

// Resolver names sensors and remembers the answers: names never change while
// the program runs, so system files are read once per sensor.
type Resolver struct {
	sources   Sources
	overrides Overrides
	cache     map[string]described
}

func NewResolver(sources Sources, overrides Overrides) *Resolver {
	return &Resolver{sources: sources, overrides: overrides, cache: make(map[string]described)}
}

func (r *Resolver) model(kind deviceKind, device string) string {
	switch kind.model {
	case modelCPU:
		return cpuModel(r.sources.CPUInfo)
	case modelBoard:
		return readTrimmed(r.sources.BoardName)
	case modelFile:
		if device != "" {
			return tidy(readTrimmed(filepath.Join(device, "model")))
		}
	case modelPCI:
		if vendor, product, ok := pciIDs(device); ok {
			return pciName(r.sources.PCIIDs, vendor, product)
		}
	}
	return ""
}

// Describe returns the panel title and the sensor name for one reading. id is
// the hwmon path of the sensor (…/hwmonN/tempM); driver and label are the raw
// hwmon values, which are returned unchanged when nothing better is known.
func (r *Resolver) Describe(id, driver, label string) (title, name string) {
	key := id + "\x00" + driver + "\x00" + label
	if cached, ok := r.cache[key]; ok {
		return cached.title, cached.name
	}
	title, name = driver, label
	device, _ := filepath.EvalSymlinks(filepath.Join(filepath.Dir(id), "device"))
	kind, known := kindOf(driver)
	if known {
		title = kind.title
		if model := r.model(kind, device); model != "" {
			title += " · " + model
		}
		if match := unlabeled.FindStringSubmatch(label); match != nil {
			number, _ := strconv.Atoi(match[1])
			address := dimmAddress.FindStringSubmatch(filepath.Base(device))
			switch {
			case kind.dimm && address != nil:
				slot, _ := strconv.ParseInt(address[1], 16, 0)
				name = "модуль " + strconv.Itoa(int(slot-0x50)+1)
			case kind.generic == "чип" && number == 1:
				name = kind.generic
			default:
				name = kind.generic + " " + match[1]
			}
		}
	}
	for _, known := range labelNames {
		if known.pattern.MatchString(label) {
			name = known.pattern.ReplaceAllString(label, known.name)
			break
		}
	}
	if custom, ok := r.overrides[driver]; ok {
		title = custom
	}
	if custom, ok := r.overrides[driver+"/"+label]; ok {
		name = custom
	}
	r.cache[key] = described{title, name}
	return title, name
}

// SensorReader is the source of raw hwmon readings.
type SensorReader interface {
	Read() (monitor.Snapshot, error)
}

// Reader renames every reading of the wrapped reader.
type Reader struct {
	inner    SensorReader
	resolver *Resolver
}

func NewReader(inner SensorReader, resolver *Resolver) *Reader {
	return &Reader{inner: inner, resolver: resolver}
}

func (r *Reader) Read() (monitor.Snapshot, error) {
	snapshot, err := r.inner.Read()
	for i := range snapshot.Readings {
		reading := &snapshot.Readings[i]
		reading.Driver, reading.RawLabel = reading.Adapter, reading.Label
		reading.Adapter, reading.Label = r.resolver.Describe(reading.ID, reading.Driver, reading.RawLabel)
	}
	return snapshot, err
}
