package hwmon

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, root, name, value string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
		t.Fatal(err)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.At.IsZero() || len(snapshot.Readings) != 2 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	first := snapshot.Readings[0]
	if first.ID != filepath.Join(root, "hwmon0", "temp1") || first.Adapter != "k10temp" || first.Label != "Tctl" || first.Temperature != 51.234 {
		t.Fatalf("first reading = %+v", first)
	}
	if first.Max == nil || *first.Max != 80 || first.Crit == nil || *first.Crit != 95 {
		t.Fatalf("thresholds = %+v", first)
	}
	second := snapshot.Readings[1]
	if second.Label != "temp2" || second.Adapter != "k10temp" || second.Max != nil || second.Crit != nil {
		t.Fatalf("fallback reading = %+v", second)
	}
}

func TestReaderReportsInputErrorsAndRootErrors(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "hwmon0/temp1_input", "not-a-number\n")
	snapshot, err := NewReader(root).Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Readings) != 1 || snapshot.Readings[0].Err == nil {
		t.Fatalf("input error = %+v", snapshot)
	}
	if _, err := NewReader(filepath.Join(root, "missing")).Read(); err == nil {
		t.Fatal("missing root must return an error")
	}
}

func TestReaderAllowsEmptyRoot(t *testing.T) {
	snapshot, err := NewReader(t.TempDir()).Read()
	if err != nil || len(snapshot.Readings) != 0 {
		t.Fatalf("empty root = %+v, %v", snapshot, err)
	}
}
