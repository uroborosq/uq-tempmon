# uq-tempmon Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Linux Bubble Tea monitor that reads every hwmon temperature sensor each second, highlights warning/critical readings, and provides search, sorting, scrolling, a summary, and a five-minute selected-sensor graph.

**Architecture:** `internal/hwmon` performs filesystem I/O and returns domain snapshots. `internal/monitor` owns thresholds, filtering, sorting, summaries, and bounded history without UI or filesystem dependencies. `internal/tui` polls through asynchronous Bubble Tea commands, keeps selection by sensor ID, and renders the dashboard; `main.go` only validates flags and wires the packages.

**Tech Stack:** Go 1.27, Bubble Tea, Bubbles text input, Lip Gloss, Linux `/sys/class/hwmon`, standard Go tests.

## Global Constraints

- Support only Linux hwmon; the production root is exactly `/sys/class/hwmon`.
- Read-only monitoring: never write to hwmon and never require root.
- Poll immediately, then wait one second after each completed result; never overlap polls or block Bubble Tea input on filesystem I/O.
- Default fallback threshold: `85` °C, configurable only with `-threshold`; reject NaN, infinities, and values at or below `-273.15`.
- Use `tempN_max` for warning and `tempN_crit` for critical, falling back independently; critical is raised to warning if necessary.
- Compare unrounded temperatures; display temperatures with one decimal place.
- Keep at most 300 samples per sensor and discard samples older than five minutes; failed reads create graph gaps.
- Keep all monitoring state in memory. No config file, persistence, notifications, fan control, or plotting dependency.
- Follow the approved spec: `docs/superpowers/specs/2026-11-22-uq-tempmon-design.md`.

## File Structure

- `go.mod`, `go.sum`: module and Charmbracelet dependencies.
- `main.go`: CLI validation and program startup.
- `internal/monitor/types.go`: snapshot, reading, row, status, threshold evaluation, fallback validation.
- `internal/monitor/types_test.go`: threshold and status boundary tests.
- `internal/monitor/filter.go`: search, sorting, and summary.
- `internal/monitor/filter_test.go`: filtering, ordering, and hottest-sensor tests.
- `internal/monitor/history.go`: timestamped five-minute/300-sample ring storage.
- `internal/monitor/history_test.go`: retention, capacity, isolation, and error-gap tests.
- `internal/hwmon/reader.go`: discovery and parsing of hwmon files.
- `internal/hwmon/reader_test.go`: temporary-directory filesystem tests.
- `internal/tui/graph.go`: selected-sensor sparkline and graph bounds.
- `internal/tui/graph_test.go`: scaling, flat lines, gaps, and empty-data tests.
- `internal/tui/model.go`: polling messages, Bubble Tea updates, keys, filtering, selection, and scrolling.
- `internal/tui/model_test.go`: fake-reader polling and interaction tests.
- `internal/tui/view.go`: summary, adaptive table, selected-sensor graph, and styles.
- `internal/tui/view_test.go`: rendering and narrow-terminal tests.

---

### Task 1: Domain Types and Threshold Evaluation

**Files:**
- Create: `go.mod`
- Create: `internal/monitor/types.go`
- Test: `internal/monitor/types_test.go`

**Interfaces:**
- Consumes: nothing outside the standard library.
- Produces: `Reading`, `Snapshot`, `Row`, `Sample`, `Status`, `EffectiveThresholds`, `Evaluate`, and `ValidateFallback` exactly as declared below; all later tasks use these types.

- [ ] **Step 1: Initialize the module and write failing threshold tests**

Run:

```bash
go mod init uq-tempmon
mkdir -p internal/monitor
```

Write `internal/monitor/types_test.go`:

```go
package monitor

import (
	"errors"
	"math"
	"testing"
	"time"
)

func floatPtr(v float64) *float64 { return &v }

func TestEffectiveThresholdsAndBoundaries(t *testing.T) {
	warning, critical := EffectiveThresholds(floatPtr(80), floatPtr(95), 85)
	if warning != 80 || critical != 95 {
		t.Fatalf("hardware thresholds = %v/%v, want 80/95", warning, critical)
	}
	warning, critical = EffectiveThresholds(floatPtr(90), floatPtr(80), 85)
	if warning != 90 || critical != 90 {
		t.Fatalf("inverted thresholds = %v/%v, want 90/90", warning, critical)
	}
	warning, critical = EffectiveThresholds(nil, nil, 85)
	if warning != 85 || critical != 85 {
		t.Fatalf("fallback thresholds = %v/%v, want 85/85", warning, critical)
	}

	snapshot := Snapshot{At: time.Now(), Readings: []Reading{
		{ID: "warning", Temperature: 80, Max: floatPtr(80), Crit: floatPtr(95)},
		{ID: "critical", Temperature: 95, Max: floatPtr(80), Crit: floatPtr(95)},
		{ID: "normal", Temperature: 79.99, Max: floatPtr(80), Crit: floatPtr(95)},
		{ID: "broken", Err: errors.New("read failed")},
	}}
	rows := Evaluate(snapshot, 85)
	want := []Status{Warning, Critical, Normal, Error}
	for i := range rows {
		if rows[i].Status != want[i] {
			t.Errorf("row %q status = %v, want %v", rows[i].ID, rows[i].Status, want[i])
		}
	}
}

func TestValidateFallback(t *testing.T) {
	for _, valid := range []float64{-100, 0, 85, 120} {
		if err := ValidateFallback(valid); err != nil {
			t.Errorf("ValidateFallback(%v) returned %v", valid, err)
		}
	}
	for _, invalid := range []float64{-273.15, -300, math.NaN(), math.Inf(1)} {
		if err := ValidateFallback(invalid); err == nil {
			t.Errorf("ValidateFallback(%v) returned nil", invalid)
		}
	}
}
```

- [ ] **Step 2: Run the tests and confirm compilation fails**

Run: `go test ./internal/monitor`

Expected: FAIL with `undefined: EffectiveThresholds` and related undefined domain symbols.

- [ ] **Step 3: Implement the domain types and evaluation**

Write `internal/monitor/types.go`:

```go
package monitor

import (
	"fmt"
	"math"
	"time"
)

type Status uint8

const (
	Normal Status = iota
	Warning
	Critical
	Error
)

func (s Status) String() string {
	switch s {
	case Normal:
		return "normal"
	case Warning:
		return "warning"
	case Critical:
		return "critical"
	case Error:
		return "error"
	default:
		return "unknown"
	}
}

type Reading struct {
	ID          string
	Adapter     string
	Label       string
	Temperature float64
	Max         *float64
	Crit        *float64
	Err         error
}

type Snapshot struct {
	At       time.Time
	Readings []Reading
}

type Row struct {
	ID                string
	Adapter           string
	Label             string
	Temperature       float64
	WarningThreshold  float64
	CriticalThreshold float64
	Status            Status
	Err               error
}

type Sample struct {
	At          time.Time
	Temperature float64
	Err         error
}

func ValidateFallback(value float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= -273.15 {
		return fmt.Errorf("threshold must be finite and above absolute zero")
	}
	return nil
}

func EffectiveThresholds(max, crit *float64, fallback float64) (float64, float64) {
	warning := fallback
	if max != nil {
		warning = *max
	}
	critical := fallback
	if crit != nil {
		critical = *crit
	}
	if critical < warning {
		critical = warning
	}
	return warning, critical
}

func Evaluate(snapshot Snapshot, fallback float64) []Row {
	rows := make([]Row, 0, len(snapshot.Readings))
	for _, reading := range snapshot.Readings {
		warning, critical := EffectiveThresholds(reading.Max, reading.Crit, fallback)
		status := Normal
		switch {
		case reading.Err != nil:
			status = Error
		case reading.Temperature >= critical:
			status = Critical
		case reading.Temperature >= warning:
			status = Warning
		}
		rows = append(rows, Row{
			ID: reading.ID, Adapter: reading.Adapter, Label: reading.Label,
			Temperature: reading.Temperature, WarningThreshold: warning,
			CriticalThreshold: critical, Status: status, Err: reading.Err,
		})
	}
	return rows
}
```

- [ ] **Step 4: Run the tests and confirm they pass**

Run: `go test ./internal/monitor`

Expected: PASS, including exact equality at warning/critical thresholds and error precedence.

- [ ] **Step 5: Commit**

```bash
git add go.mod internal/monitor/types.go internal/monitor/types_test.go
git commit -m "feat: add temperature domain evaluation"
```

---

### Task 2: Filtering, Sorting, and Summary

**Files:**
- Create: `internal/monitor/filter.go`
- Test: `internal/monitor/filter_test.go`

**Interfaces:**
- Consumes: `Row`, `Status`, and status constants from Task 1.
- Produces: `SortMode`, `SortTemperature`, `SortSeverity`, `SortAdapter`, `SortMode.Next`, `SortMode.String`, `VisibleRows`, `Summary`, and `Summarize`.

- [ ] **Step 1: Write failing filtering and sorting tests**

Write `internal/monitor/filter_test.go`:

```go
package monitor

import (
	"errors"
	"reflect"
	"testing"
)

func summaryFixture() []Row {
	return []Row{
		{ID: "cool", Adapter: "nvme", Label: "Composite", Temperature: 40, Status: Normal},
		{ID: "hot", Adapter: "k10temp", Label: "Tctl", Temperature: 95, Status: Critical},
		{ID: "warm", Adapter: "k10temp", Label: "Tccd1", Temperature: 82, Status: Warning},
		{ID: "bad", Adapter: "acpitz", Label: "temp1", Status: Error, Err: errors.New("bad input")},
	}
}

func rowIDs(rows []Row) []string {
	ids := make([]string, len(rows))
	for i := range rows { ids[i] = rows[i].ID }
	return ids
}

func TestVisibleRowsFilterAndSort(t *testing.T) {
	rows := summaryFixture()
	if got := rowIDs(VisibleRows(rows, "K10TEMP", SortTemperature)); !reflect.DeepEqual(got, []string{"hot", "warm"}) {
		t.Fatalf("filtered IDs = %v", got)
	}
	if got := rowIDs(VisibleRows(rows, "", SortTemperature)); !reflect.DeepEqual(got, []string{"hot", "warm", "cool", "bad"}) {
		t.Fatalf("temperature order = %v", got)
	}
	if got := rowIDs(VisibleRows(rows, "", SortSeverity)); !reflect.DeepEqual(got, []string{"hot", "bad", "warm", "cool"}) {
		t.Fatalf("severity order = %v", got)
	}
	if got := rowIDs(VisibleRows(rows, "", SortAdapter)); !reflect.DeepEqual(got, []string{"bad", "warm", "hot", "cool"}) {
		t.Fatalf("adapter order = %v", got)
	}
	if SortTemperature.Next() != SortSeverity || SortSeverity.Next() != SortAdapter || SortAdapter.Next() != SortTemperature {
		t.Fatal("sort mode cycle is broken")
	}
}

func TestSummarize(t *testing.T) {
	summary := Summarize(summaryFixture())
	if summary.Normal != 1 || summary.Warning != 1 || summary.Critical != 1 || summary.Errors != 1 {
		t.Fatalf("counts = %+v", summary)
	}
	if !summary.HasHottest || summary.HottestID != "hot" || summary.HottestTemperature != 95 {
		t.Fatalf("hottest = %+v", summary)
	}
	if got := Summarize(nil); got.HasHottest {
		t.Fatal("empty rows must not have a hottest sensor")
	}
}
```

- [ ] **Step 2: Verify the tests fail**

Run: `go test ./internal/monitor`

Expected: FAIL with undefined `SortMode`, `VisibleRows`, and `Summarize`.

- [ ] **Step 3: Implement pure view ordering and summary**

Write `internal/monitor/filter.go`:

```go
package monitor

import (
	"sort"
	"strings"
)

type SortMode uint8

const (
	SortTemperature SortMode = iota
	SortSeverity
	SortAdapter
)

func (m SortMode) Next() SortMode { return (m + 1) % 3 }

func (m SortMode) String() string {
	switch m {
	case SortTemperature:
		return "temperature"
	case SortSeverity:
		return "severity"
	case SortAdapter:
		return "adapter"
	default:
		return "unknown"
	}
}

func severityRank(status Status) int {
	switch status {
	case Critical:
		return 0
	case Error:
		return 1
	case Warning:
		return 2
	default:
		return 3
	}
}

func compareIdentity(a, b Row) bool {
	if a.Adapter != b.Adapter { return a.Adapter < b.Adapter }
	if a.Label != b.Label { return a.Label < b.Label }
	return a.ID < b.ID
}

func compareTemperature(a, b Row) bool {
	if (a.Status == Error) != (b.Status == Error) { return a.Status != Error }
	if a.Status != Error && a.Temperature != b.Temperature { return a.Temperature > b.Temperature }
	return compareIdentity(a, b)
}

func VisibleRows(rows []Row, query string, mode SortMode) []Row {
	query = strings.ToLower(strings.TrimSpace(query))
	visible := make([]Row, 0, len(rows))
	for _, row := range rows {
		haystack := strings.ToLower(row.Adapter + " " + row.Label)
		if query == "" || strings.Contains(haystack, query) { visible = append(visible, row) }
	}
	sort.SliceStable(visible, func(i, j int) bool {
		a, b := visible[i], visible[j]
		switch mode {
		case SortSeverity:
			if severityRank(a.Status) != severityRank(b.Status) { return severityRank(a.Status) < severityRank(b.Status) }
			return compareTemperature(a, b)
		case SortAdapter:
			return compareIdentity(a, b)
		default:
			return compareTemperature(a, b)
		}
	})
	return visible
}

type Summary struct {
	Normal, Warning, Critical, Errors int
	HottestID, HottestName           string
	HottestTemperature               float64
	HasHottest                       bool
}

func Summarize(rows []Row) Summary {
	var summary Summary
	for _, row := range rows {
		switch row.Status {
		case Normal: summary.Normal++
		case Warning: summary.Warning++
		case Critical: summary.Critical++
		case Error: summary.Errors++
		}
		if row.Status != Error && (!summary.HasHottest || row.Temperature > summary.HottestTemperature) {
			summary.HasHottest = true
			summary.HottestID = row.ID
			summary.HottestName = row.Adapter + " " + row.Label
			summary.HottestTemperature = row.Temperature
		}
	}
	return summary
}
```

- [ ] **Step 4: Verify the tests pass**

Run: `go test ./internal/monitor`

Expected: PASS; input row order is not mutated because `VisibleRows` builds a new slice.

- [ ] **Step 5: Commit**

```bash
git add internal/monitor/filter.go internal/monitor/filter_test.go
git commit -m "feat: add sensor filtering and sorting"
```

---

### Task 3: Five-Minute Sensor History

**Files:**
- Create: `internal/monitor/history.go`
- Test: `internal/monitor/history_test.go`

**Interfaces:**
- Consumes: `Snapshot`, `Reading`, and `Sample` from Task 1.
- Produces: `HistoryLimit`, `HistoryWindow`, `NewHistory() *History`, `(*History).Add(Snapshot)`, and `(*History).Samples(id string, now time.Time) []Sample`.

- [ ] **Step 1: Write failing retention and gap tests**

Write `internal/monitor/history_test.go`:

```go
package monitor

import (
	"errors"
	"testing"
	"time"
)

func TestHistoryCapacityWindowAndErrors(t *testing.T) {
	history := NewHistory()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i <= HistoryLimit; i++ {
		at := base.Add(time.Duration(i) * time.Second)
		history.Add(Snapshot{At: at, Readings: []Reading{{ID: "cpu", Temperature: float64(i)}}})
	}
	samples := history.Samples("cpu", base.Add(HistoryLimit*time.Second))
	if len(samples) != HistoryLimit || samples[0].Temperature != 1 || samples[299].Temperature != 300 {
		t.Fatalf("bounded history: len=%d first=%+v last=%+v", len(samples), samples[0], samples[len(samples)-1])
	}

	history.Add(Snapshot{At: base.Add(6 * time.Minute), Readings: []Reading{{ID: "cpu", Err: errors.New("missing")}}})
	samples = history.Samples("cpu", base.Add(6*time.Minute))
	if len(samples) != 241 || samples[0].Temperature != 61 || samples[len(samples)-1].Err == nil {
		t.Fatalf("old samples were not pruned or error gap missing: len=%d first=%+v last=%+v", len(samples), samples[0], samples[len(samples)-1])
	}
}

func TestHistorySeparatesSensorsAndReturnsCopy(t *testing.T) {
	history := NewHistory()
	at := time.Now()
	history.Add(Snapshot{At: at, Readings: []Reading{{ID: "a", Temperature: 50}, {ID: "b", Temperature: 60}}})
	a := history.Samples("a", at)
	a[0].Temperature = 999
	if history.Samples("a", at)[0].Temperature != 50 || history.Samples("b", at)[0].Temperature != 60 {
		t.Fatal("history mixed sensors or exposed its backing array")
	}
}
```

- [ ] **Step 2: Verify the tests fail**

Run: `go test ./internal/monitor`

Expected: FAIL with undefined `HistoryLimit` and `NewHistory`.

- [ ] **Step 3: Implement bounded timestamped storage**

Write `internal/monitor/history.go`:

```go
package monitor

import "time"

const (
	HistoryLimit  = 300
	HistoryWindow = 5 * time.Minute
)

type History struct { samples map[string][]Sample }

func NewHistory() *History { return &History{samples: make(map[string][]Sample)} }

func trimSamples(samples []Sample, now time.Time) []Sample {
	cutoff := now.Add(-HistoryWindow)
	first := 0
	for first < len(samples) && !samples[first].At.After(cutoff) { first++ }
	samples = samples[first:]
	if len(samples) > HistoryLimit { samples = samples[len(samples)-HistoryLimit:] }
	return samples
}

func (h *History) Add(snapshot Snapshot) {
	for _, reading := range snapshot.Readings {
		samples := append(h.samples[reading.ID], Sample{
			At: snapshot.At, Temperature: reading.Temperature, Err: reading.Err,
		})
		h.samples[reading.ID] = trimSamples(samples, snapshot.At)
	}
}

func (h *History) Samples(id string, now time.Time) []Sample {
	trimmed := trimSamples(h.samples[id], now)
	h.samples[id] = trimmed
	return append([]Sample(nil), trimmed...)
}
```

- [ ] **Step 4: Verify the tests pass**

Run: `go test ./internal/monitor`

Expected: PASS; errors remain as samples with `Err != nil`, and exactly five-minute-old samples are retained.

- [ ] **Step 5: Commit**

```bash
git add internal/monitor/history.go internal/monitor/history_test.go
git commit -m "feat: retain five-minute temperature history"
```

---

### Task 4: hwmon Discovery and Parsing

**Files:**
- Create: `internal/hwmon/reader.go`
- Test: `internal/hwmon/reader_test.go`

**Interfaces:**
- Consumes: `monitor.Reading` and `monitor.Snapshot` from Task 1.
- Produces: `NewReader(root string) *Reader` and `(*Reader).Read() (monitor.Snapshot, error)`; `Reader` satisfies the TUI `SensorReader` interface in Task 6.

- [ ] **Step 1: Write failing filesystem fixture tests**

Write `internal/hwmon/reader_test.go`:

```go
package hwmon

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, root, name, value string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, []byte(value), 0o644); err != nil { t.Fatal(err) }
}

func TestReaderDiscoversSensorsAndOptionalValues(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "hwmon0/name", "k10temp\n")
	writeFile(t, root, "hwmon0/temp1_input", "51234\n")
	writeFile(t, root, "hwmon0/temp1_label", "Tctl\n")
	writeFile(t, root, "hwmon0/temp1_max", "80000\n")
	writeFile(t, root, "hwmon0/temp1_crit", "95000\n")
	writeFile(t, root, "hwmon0/temp2_input", "85000\n")
	writeFile(t, root, "hwmon0/temp2_max", "invalid\n")

	snapshot, err := NewReader(root).Read()
	if err != nil { t.Fatal(err) }
	if snapshot.At.IsZero() || len(snapshot.Readings) != 2 { t.Fatalf("snapshot = %+v", snapshot) }
	first := snapshot.Readings[0]
	if first.ID != filepath.Join(root, "hwmon0", "temp1") || first.Adapter != "k10temp" || first.Label != "Tctl" || first.Temperature != 51.234 {
		t.Fatalf("first reading = %+v", first)
	}
	if first.Max == nil || *first.Max != 80 || first.Crit == nil || *first.Crit != 95 { t.Fatalf("thresholds = %+v", first) }
	second := snapshot.Readings[1]
	if second.Label != "temp2" || second.Adapter != filepath.Join(root, "hwmon0") || second.Max != nil || second.Crit != nil {
		t.Fatalf("fallback reading = %+v", second)
	}
}

func TestReaderReportsInputErrorsAndRootErrors(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "hwmon0/temp1_input", "not-a-number\n")
	snapshot, err := NewReader(root).Read()
	if err != nil { t.Fatal(err) }
	if len(snapshot.Readings) != 1 || snapshot.Readings[0].Err == nil { t.Fatalf("input error = %+v", snapshot) }
	if _, err := NewReader(filepath.Join(root, "missing")).Read(); err == nil { t.Fatal("missing root must return an error") }
}

func TestReaderAllowsEmptyRoot(t *testing.T) {
	snapshot, err := NewReader(t.TempDir()).Read()
	if err != nil || len(snapshot.Readings) != 0 { t.Fatalf("empty root = %+v, %v", snapshot, err) }
}
```

- [ ] **Step 2: Verify the tests fail**

Run: `go test ./internal/hwmon`

Expected: FAIL because `NewReader` is undefined.

- [ ] **Step 3: Implement the read-only scanner**

Write `internal/hwmon/reader.go`:

```go
package hwmon

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"uq-tempmon/internal/monitor"
)

var inputPattern = regexp.MustCompile(`^temp([0-9]+)_input$`)

type Reader struct { root string }

func NewReader(root string) *Reader { return &Reader{root: root} }

func readTemperature(path string) (float64, error) {
	data, err := os.ReadFile(path)
	if err != nil { return 0, err }
	milli, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil { return 0, fmt.Errorf("parse %s: %w", path, err) }
	value := float64(milli) / 1000
	if value <= -273.15 { return 0, fmt.Errorf("parse %s: temperature at or below absolute zero", path) }
	return value, nil
}

func optionalTemperature(path string) *float64 {
	value, err := readTemperature(path)
	if err != nil { return nil }
	return &value
}

func optionalText(path, fallback string) string {
	data, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(data)) == "" { return fallback }
	return strings.TrimSpace(string(data))
}

func (r *Reader) Read() (monitor.Snapshot, error) {
	snapshot := monitor.Snapshot{At: time.Now()}
	chips, err := os.ReadDir(r.root)
	if err != nil { return snapshot, fmt.Errorf("scan hwmon root: %w", err) }
	for _, chip := range chips {
		if !strings.HasPrefix(chip.Name(), "hwmon") { continue }
		chipPath := filepath.Join(r.root, chip.Name())
		files, err := os.ReadDir(chipPath)
		if err != nil { return snapshot, fmt.Errorf("scan %s: %w", chipPath, err) }
		adapter := optionalText(filepath.Join(chipPath, "name"), chipPath)
		for _, file := range files {
			match := inputPattern.FindStringSubmatch(file.Name())
			if match == nil { continue }
			number := match[1]
			base := filepath.Join(chipPath, "temp"+number)
			reading := monitor.Reading{
				ID: base, Adapter: adapter,
				Label: optionalText(base+"_label", "temp"+number),
				Max: optionalTemperature(base+"_max"), Crit: optionalTemperature(base+"_crit"),
			}
			reading.Temperature, reading.Err = readTemperature(base + "_input")
			snapshot.Readings = append(snapshot.Readings, reading)
		}
	}
	sort.Slice(snapshot.Readings, func(i, j int) bool { return snapshot.Readings[i].ID < snapshot.Readings[j].ID })
	return snapshot, nil
}
```

- [ ] **Step 4: Run all reader and monitor tests**

Run: `go test ./internal/hwmon ./internal/monitor`

Expected: PASS; malformed optional thresholds fall back without creating row errors, while malformed input creates `Reading.Err`.

- [ ] **Step 5: Commit**

```bash
git add internal/hwmon/reader.go internal/hwmon/reader_test.go
git commit -m "feat: read temperature sensors from hwmon"
```

---

### Task 5: Selected-Sensor Graph

**Files:**
- Create: `internal/tui/graph.go`
- Test: `internal/tui/graph_test.go`

**Interfaces:**
- Consumes: `monitor.Sample` from Task 1.
- Produces: `graphBounds(samples []monitor.Sample) (min, max float64, ok bool)` and `renderGraph(samples []monitor.Sample, width int) string` for Task 7.

- [ ] **Step 1: Write failing sparkline tests**

Write `internal/tui/graph_test.go`:

```go
package tui

import (
	"errors"
	"testing"

	"uq-tempmon/internal/monitor"
)

func TestRenderGraphScaleGapsAndWidth(t *testing.T) {
	samples := []monitor.Sample{
		{Temperature: 50}, {Temperature: 100}, {Err: errors.New("gap")}, {Temperature: 75},
	}
	if got := renderGraph(samples, 4); got != "▁█ ▅" { t.Fatalf("graph = %q", got) }
	if got := renderGraph(samples, 2); got != " ▅" { t.Fatalf("truncated graph = %q", got) }
	min, max, ok := graphBounds(samples)
	if !ok || min != 50 || max != 100 { t.Fatalf("bounds = %v/%v/%v", min, max, ok) }
}

func TestRenderGraphFlatAndEmpty(t *testing.T) {
	flat := []monitor.Sample{{Temperature: 60}, {Temperature: 60}}
	if got := renderGraph(flat, 2); got != "▄▄" { t.Fatalf("flat graph = %q", got) }
	if got := renderGraph([]monitor.Sample{{Err: errors.New("missing")}}, 4); got != "no temperature history" { t.Fatalf("empty graph = %q", got) }
	if got := renderGraph(flat, 0); got != "" { t.Fatalf("zero-width graph = %q", got) }
}
```

- [ ] **Step 2: Verify the tests fail**

Run: `go test ./internal/tui`

Expected: FAIL because graph functions are undefined.

- [ ] **Step 3: Implement dependency-free graph rendering**

Write `internal/tui/graph.go`:

```go
package tui

import (
	"math"

	"uq-tempmon/internal/monitor"
)

var graphLevels = []rune("▁▂▃▄▅▆▇█")

func graphBounds(samples []monitor.Sample) (float64, float64, bool) {
	min, max := 0.0, 0.0
	ok := false
	for _, sample := range samples {
		if sample.Err != nil { continue }
		if !ok || sample.Temperature < min { min = sample.Temperature }
		if !ok || sample.Temperature > max { max = sample.Temperature }
		ok = true
	}
	return min, max, ok
}

func renderGraph(samples []monitor.Sample, width int) string {
	if width <= 0 { return "" }
	min, max, ok := graphBounds(samples)
	if !ok { return "no temperature history" }
	if len(samples) > width { samples = samples[len(samples)-width:] }
	graph := make([]rune, len(samples))
	for i, sample := range samples {
		if sample.Err != nil { graph[i] = ' '; continue }
		if max == min { graph[i] = '▄'; continue }
		level := int(math.Round((sample.Temperature - min) / (max - min) * float64(len(graphLevels)-1)))
		graph[i] = graphLevels[level]
	}
	return string(graph)
}
```

- [ ] **Step 4: Verify graph tests pass**

Run: `go test ./internal/tui`

Expected: PASS with exact output `▁█ ▅`; the latest `width` samples are used and errors remain spaces.

- [ ] **Step 5: Commit**

```bash
git add internal/tui/graph.go internal/tui/graph_test.go
git commit -m "feat: render selected sensor history"
```

---

### Task 6: Bubble Tea Polling and Interaction Model

**Files:**
- Modify: `go.mod`
- Create: `go.sum`
- Create: `internal/tui/model.go`
- Test: `internal/tui/model_test.go`

**Interfaces:**
- Consumes: all monitor APIs from Tasks 1–3; any `Read() (monitor.Snapshot, error)` implementation, including hwmon Task 4; graph functions are used only by Task 7.
- Produces: `SensorReader`, `NewModel(reader SensorReader, fallback float64) Model`, `(Model).Init() tea.Cmd`, `(Model).Update(tea.Msg) (tea.Model, tea.Cmd)`, and `(Model).View() string` (View implemented in Task 7).

- [ ] **Step 1: Install declared UI dependencies and write failing model tests**

Run:

```bash
go get github.com/charmbracelet/bubbletea github.com/charmbracelet/bubbles github.com/charmbracelet/lipgloss
```

Write `internal/tui/model_test.go`:

```go
package tui

import (
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"uq-tempmon/internal/monitor"
)

type stubReader struct { snapshot monitor.Snapshot; err error }
func (s stubReader) Read() (monitor.Snapshot, error) { return s.snapshot, s.err }

func testSnapshot(at time.Time, temperature float64) monitor.Snapshot {
	return monitor.Snapshot{At: at, Readings: []monitor.Reading{
		{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: temperature},
		{ID: "disk", Adapter: "nvme", Label: "Composite", Temperature: 40},
	}}
}

func updateModel(t *testing.T, model Model, msg tea.Msg) Model {
	t.Helper()
	updated, _ := model.Update(msg)
	return updated.(Model)
}

func TestPollingUpdatesHistoryAndErrorsClearRows(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, pollResultMsg{snapshot: testSnapshot(at, 95)})
	if model.pollErr != nil || len(model.rows) != 2 || model.rows[0].Status != monitor.Critical || len(model.history.Samples("cpu", at)) != 1 {
		t.Fatalf("successful poll = %+v", model)
	}
	model = updateModel(t, model, pollResultMsg{err: errors.New("root unavailable")})
	if model.pollErr == nil || len(model.rows) != 0 || len(model.visible) != 0 { t.Fatalf("failed poll = %+v", model) }
}

func TestSelectionFilterAndSortKeys(t *testing.T) {
	at := time.Now()
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, pollResultMsg{snapshot: testSnapshot(at, 95)})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if model.sortMode != monitor.SortSeverity { t.Fatalf("sort mode = %v", model.sortMode) }
	model.selected = "disk"
	model = updateModel(t, model, pollResultMsg{snapshot: testSnapshot(at.Add(time.Second), 50)})
	if model.selected != "disk" { t.Fatalf("selection changed to %q", model.selected) }
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}, Alt: false})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if !model.searching || model.search.Value() != "nvme" || len(model.visible) != 1 || model.selected != "disk" {
		t.Fatalf("search = %q visible=%v selected=%q", model.search.Value(), model.visible, model.selected)
	}
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEsc})
	if model.searching || model.search.Value() != "" || len(model.visible) != 2 { t.Fatalf("clear search = %+v", model) }
}

func TestInitAndTickReturnCommands(t *testing.T) {
	model := NewModel(stubReader{snapshot: testSnapshot(time.Now(), 50)}, 85)
	if model.Init() == nil { t.Fatal("Init must start the first poll") }
	updated, cmd := model.Update(tickMsg{})
	if cmd == nil || updated.(Model).pollErr != nil { t.Fatal("tick must schedule a poll") }
}
```

- [ ] **Step 2: Verify the tests fail**

Run: `go test ./internal/tui`

Expected: compilation FAIL because `SensorReader`, `NewModel`, `pollResultMsg`, and `tickMsg` are undefined; `View` is intentionally still missing until Task 7, so stop after confirming these model symbols are absent rather than treating that as the final test state.

- [ ] **Step 3: Implement the update loop and add a temporary compile-only View declaration requirement**

Write `internal/tui/model.go` exactly below. The `View` method belongs in `internal/tui/view.go`; create that file in Task 7. To run this task's tests independently, create `internal/tui/view.go` now with only the minimal `View` stub shown below; Task 7 replaces it using TDD.

`internal/tui/model.go`:

```go
package tui

import (
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"uq-tempmon/internal/monitor"
)

const pollInterval = time.Second

type SensorReader interface { Read() (monitor.Snapshot, error) }

type pollResultMsg struct { snapshot monitor.Snapshot; err error }
type tickMsg struct{}

func pollCmd(reader SensorReader) tea.Cmd {
	return func() tea.Msg { snapshot, err := reader.Read(); return pollResultMsg{snapshot: snapshot, err: err} }
}

func tickCmd() tea.Cmd {
	return tea.Tick(pollInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

type Model struct {
	reader      SensorReader
	fallback    float64
	history     *monitor.History
	rows        []monitor.Row
	visible     []monitor.Row
	lastSuccess time.Time
	pollErr     error
	search      textinput.Model
	searching   bool
	sortMode    monitor.SortMode
	selected    string
	offset      int
	width       int
	height      int
}

func NewModel(reader SensorReader, fallback float64) Model {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "adapter or sensor"
	return Model{reader: reader, fallback: fallback, history: monitor.NewHistory(), search: search}
}

func (m Model) Init() tea.Cmd { return pollCmd(m.reader) }

func (m Model) tableHeight() int {
	height := m.height - 8
	if height < 1 { height = 1 }
	return height
}

func (m *Model) refresh() {
	m.visible = monitor.VisibleRows(m.rows, m.search.Value(), m.sortMode)
	selectedIndex := -1
	for i := range m.visible { if m.visible[i].ID == m.selected { selectedIndex = i; break } }
	if selectedIndex < 0 && len(m.visible) > 0 { m.selected = m.visible[0].ID; selectedIndex = 0 }
	if len(m.visible) == 0 { m.selected = "" }
	if selectedIndex >= 0 {
		if selectedIndex < m.offset { m.offset = selectedIndex }
		if selectedIndex >= m.offset+m.tableHeight() { m.offset = selectedIndex - m.tableHeight() + 1 }
	}
	if m.offset >= len(m.visible) { m.offset = len(m.visible) - 1 }
	if m.offset < 0 { m.offset = 0 }
}

func (m *Model) move(delta int) {
	if len(m.visible) == 0 { return }
	index := 0
	for i := range m.visible { if m.visible[i].ID == m.selected { index = i; break } }
	index += delta
	if index < 0 { index = 0 }
	if index >= len(m.visible) { index = len(m.visible) - 1 }
	m.selected = m.visible[index].ID
	m.refresh()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.refresh()
		return m, nil
	case pollResultMsg:
		m.pollErr = msg.err
		if msg.err != nil {
			m.rows = nil
		} else {
			m.rows = monitor.Evaluate(msg.snapshot, m.fallback)
			m.lastSuccess = msg.snapshot.At
			m.history.Add(msg.snapshot)
		}
		m.refresh()
		return m, tickCmd()
	case tickMsg:
		return m, pollCmd(m.reader)
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" { return m, tea.Quit }
		if m.searching {
			switch msg.String() {
			case "enter", "esc": m.searching = false; m.search.Blur(); return m, nil
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.refresh()
			return m, cmd
		}
		switch msg.String() {
		case "q": return m, tea.Quit
		case "/": m.searching = true; return m, m.search.Focus()
		case "esc": m.search.SetValue(""); m.refresh()
		case "s": m.sortMode = m.sortMode.Next(); m.refresh()
		case "up", "k": m.move(-1)
		case "down", "j": m.move(1)
		case "pgup": m.move(-m.tableHeight())
		case "pgdown": m.move(m.tableHeight())
		}
	}
	return m, nil
}
```

Minimal temporary `internal/tui/view.go`:

```go
package tui

func (m Model) View() string { return "loading sensors..." }
```

- [ ] **Step 4: Run model and graph tests**

Run: `go test ./internal/tui`

Expected: PASS. The stub renders only loading text; full rendering is verified in Task 7. Also run `go test ./...` and expect all packages to pass.

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum internal/tui/model.go internal/tui/model_test.go internal/tui/view.go
git commit -m "feat: add nonblocking sensor polling model"
```

---

### Task 7: Dashboard Rendering

**Files:**
- Modify: `internal/tui/view.go`
- Test: `internal/tui/view_test.go`

**Interfaces:**
- Consumes: `Model` fields and `tableHeight` from Task 6, `renderGraph`/`graphBounds` from Task 5, and `monitor.Summarize` from Task 2.
- Produces: complete `(Model).View() string`, replacing the Task 6 stub; no new public API.

- [ ] **Step 1: Write failing rendering tests**

Write `internal/tui/view_test.go`:

```go
package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"uq-tempmon/internal/monitor"
)

func TestViewShowsSummaryRowsAndGraph(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 120, 24
	model = updateModel(t, model, pollResultMsg{snapshot: monitor.Snapshot{At: at, Readings: []monitor.Reading{
		{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: 95, Max: floatPtrForView(80), Crit: floatPtrForView(90)},
		{ID: "bad", Adapter: "nvme", Label: "Composite", Err: errors.New("read failed")},
	}}})
	view := model.View()
	for _, text := range []string{"k10temp", "Tctl", "95.0°C", "critical", "ERR", "12:00:00", "history", "current 95.0°C", "sort: temperature"} {
		if !strings.Contains(view, text) { t.Errorf("view missing %q:\n%s", text, view) }
	}
}

func TestViewNarrowAndGlobalError(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 55, 10
	model.rows = []monitor.Row{{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: 50, Status: monitor.Normal}}
	model.refresh()
	view := model.View()
	tableHeader := strings.Split(view, "\n")[2]
	if strings.Contains(tableHeader, "warn") || strings.Contains(tableHeader, "crit") || strings.Contains(tableHeader, "state") {
		t.Fatalf("narrow view retained hidden columns:\n%s", view)
	}
	model = updateModel(t, model, pollResultMsg{err: errors.New("root unavailable")})
	if view = model.View(); !strings.Contains(view, "root unavailable") || strings.Contains(view, "Tctl") { t.Fatalf("error view =\n%s", view) }
}

func floatPtrForView(v float64) *float64 { return &v }
```

- [ ] **Step 2: Verify rendering tests fail**

Run: `go test ./internal/tui`

Expected: FAIL because the stub view lacks adapter, status, summary, graph, and error content.

- [ ] **Step 3: Implement adaptive summary, table, and graph**

Replace `internal/tui/view.go`:

```go
package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

var (
	warningStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	criticalStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selectedStyle = lipgloss.NewStyle().Reverse(true)
)

func fit(text string, width int) string {
	if width <= 0 { return "" }
	if utf8.RuneCountInString(text) <= width { return text + strings.Repeat(" ", width-utf8.RuneCountInString(text)) }
	runes := []rune(text)
	if width == 1 { return "…" }
	return string(runes[:width-1]) + "…"
}

func rowStyle(status monitor.Status) lipgloss.Style {
	switch status {
	case monitor.Warning: return warningStyle
	case monitor.Critical: return criticalStyle
	case monitor.Error: return errorStyle
	default: return lipgloss.NewStyle()
	}
}

func renderTable(rows []monitor.Row, selected string, offset, width, height int) string {
	if len(rows) == 0 { return "no temperature sensors found" }
	mode := 0
	if width < 100 { mode = 1 }
	if width < 60 { mode = 2 }
	var header string
	switch mode {
	case 0: header = fmt.Sprintf("  %-20s %-20s %9s %9s %9s %-9s", "adapter", "sensor", "temp", "warn", "crit", "state")
	case 1: header = fmt.Sprintf("  %-24s %-24s %9s %-9s", "adapter", "sensor", "temp", "state")
	default: header = fmt.Sprintf("  %-22s %-22s %9s", "adapter", "sensor", "temp")
	}
	lines := []string{fit(header, width)}
	end := offset + height
	if end > len(rows) { end = len(rows) }
	for _, row := range rows[offset:end] {
		prefix := "  "
		if row.ID == selected { prefix = "> " }
		temperature := fmt.Sprintf("%8.1f°C", row.Temperature)
		if row.Status == monitor.Error { temperature = "      ERR" }
		var line string
		switch mode {
		case 0:
			line = fmt.Sprintf("%s%-20s %-20s %s %8.1f°C %8.1f°C %-9s", prefix, fit(row.Adapter, 20), fit(row.Label, 20), temperature, row.WarningThreshold, row.CriticalThreshold, row.Status)
		case 1:
			line = fmt.Sprintf("%s%-24s %-24s %s %-9s", prefix, fit(row.Adapter, 24), fit(row.Label, 24), temperature, row.Status)
		default:
			line = fmt.Sprintf("%s%-22s %-22s %s", prefix, fit(row.Adapter, 22), fit(row.Label, 22), temperature)
		}
		style := rowStyle(row.Status)
		if row.ID == selected { style = style.Inherit(selectedStyle) }
		lines = append(lines, style.Render(fit(line, width)))
	}
	return strings.Join(lines, "\n")
}

func (m Model) View() string {
	width := m.width
	if width <= 0 { width = 80 }
	summary := monitor.Summarize(m.rows)
	last := "never"
	if !m.lastSuccess.IsZero() { last = m.lastSuccess.Format("15:04:05") }
	header := fmt.Sprintf("uq-tempmon | last: %s | normal %d warning %d critical %d error %d", last, summary.Normal, summary.Warning, summary.Critical, summary.Errors)
	if summary.HasHottest { header += fmt.Sprintf(" | hottest: %s %.1f°C", summary.HottestName, summary.HottestTemperature) }
	controls := fmt.Sprintf("sort: %s | filter: %s | / search  s sort  ↑/↓ select  q quit", m.sortMode, m.search.Value())
	sections := []string{fit(header, width), fit(controls, width)}
	if m.pollErr != nil { sections = append(sections, errorStyle.Render(fit("poll error: "+m.pollErr.Error(), width))) }
	sections = append(sections, renderTable(m.visible, m.selected, m.offset, width, m.tableHeight()))
	if m.height >= 12 && m.selected != "" {
		samples := m.history.Samples(m.selected, m.lastSuccess)
		min, max, ok := graphBounds(samples)
		current := "ERR"
		for _, row := range m.rows {
			if row.ID == m.selected && row.Status != monitor.Error { current = fmt.Sprintf("%.1f°C", row.Temperature) }
		}
		stats := "current " + current + " | no valid samples"
		if ok { stats = fmt.Sprintf("current %s | min %.1f°C | max %.1f°C", current, min, max) }
		sections = append(sections, fit("history (5m) | "+stats, width), renderGraph(samples, width))
	}
	return strings.Join(sections, "\n")
}
```

- [ ] **Step 4: Run all tests and vet**

Run:

```bash
go test ./...
go vet ./...
```

Expected: PASS and no vet diagnostics. Verify the narrow test omits threshold headings and global errors remove stale rows.

- [ ] **Step 5: Commit**

```bash
git add internal/tui/view.go internal/tui/view_test.go
git commit -m "feat: render adaptive temperature dashboard"
```

---

### Task 8: CLI Wiring and End-to-End Verification

**Files:**
- Create: `main.go`

**Interfaces:**
- Consumes: `monitor.ValidateFallback`, `hwmon.NewReader`, `tui.NewModel`, and Bubble Tea program APIs from previous tasks.
- Produces: runnable `uq-tempmon` application with `-threshold` and production root `/sys/class/hwmon`.

- [ ] **Step 1: Add the executable entry point**

Write `main.go`:

```go
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"uq-tempmon/internal/hwmon"
	"uq-tempmon/internal/monitor"
	"uq-tempmon/internal/tui"
)

func main() {
	threshold := flag.Float64("threshold", 85, "fallback warning and critical temperature in °C")
	flag.Parse()
	if err := monitor.ValidateFallback(*threshold); err != nil {
		fmt.Fprintf(os.Stderr, "uq-tempmon: %v\n", err)
		os.Exit(2)
	}
	reader := hwmon.NewReader("/sys/class/hwmon")
	model := tui.NewModel(reader, *threshold)
	if _, err := tea.NewProgram(model, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "uq-tempmon: %v\n", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: Run the full automated verification**

Run:

```bash
gofmt -w main.go internal/monitor/*.go internal/hwmon/*.go internal/tui/*.go
go test ./...
go vet ./...
go build ./...
```

Expected: formatting produces no functional diff, all tests PASS, vet prints nothing, and build exits 0.

- [ ] **Step 3: Verify CLI validation**

Run: `go run . -threshold=-300`

Expected: the command exits non-zero; stderr contains `uq-tempmon: threshold must be finite and above absolute zero` and `exit status 2`. The `go run` wrapper itself may return shell status 1 while reporting the application's status 2. The alternate screen must not start.

- [ ] **Step 4: Exercise the real application**

Run: `go run .`

Verify interactively:

- Sensors visible under `/sys/class/hwmon/hwmon*/temp*_input` appear with adapter/label names and update approximately every second.
- `j/k` and arrows move selection without losing it on poll; `PgUp/PgDn` scroll long lists.
- `/`, a query, `Enter`, and `Esc` filter and clear correctly; typing `q` in search does not quit.
- `s` cycles temperature, severity, and adapter sorting.
- The five-minute graph changes with the selected sensor; warnings are yellow and critical rows red when hardware or fallback thresholds permit observing those states.
- Resizing hides threshold columns below 100 columns and state below 60; `q` and `Ctrl+C` restore the terminal.

Do not write to `/sys` to manufacture overheating. Automated fixtures already cover warning, critical, and read-error states.

- [ ] **Step 5: Inspect the deliverable and commit**

Run: `git status --short`

Expected: only intended `main.go` and any formatting changes are present; no binary, log, coverage, or temporary fixture files.

Commit:

```bash
git add main.go internal/monitor internal/hwmon internal/tui
git commit -m "feat: add uq-tempmon executable"
git status --short
```

Expected final status: clean working tree.

---

## Coverage Map

- Real-time all-sensor hwmon monitoring: Tasks 4, 6, and 8.
- Hardware/fallback thresholds and warning/critical highlighting: Tasks 1, 4, and 7.
- Summary, search, sorting, stable selection, scrolling, and adaptive layout: Tasks 2, 6, and 7.
- Five-minute selected-sensor history with read-error gaps: Tasks 3, 5, and 7.
- Partial/global errors and disappearing sensors: Tasks 4, 6, and 7.
- CLI validation, read-only production wiring, automated checks, and manual end-to-end verification: Tasks 1 and 8.
