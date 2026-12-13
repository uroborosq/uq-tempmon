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
	for i := range rows {
		ids[i] = rows[i].ID
	}
	return ids
}

func TestVisibleRowsFilterAndSort(t *testing.T) {
	rows := summaryFixture()
	if got := rowIDs(VisibleRows(rows, "K10TEMP", SortTemperature)); !reflect.DeepEqual(got, []string{"hot", "warm"}) {
		t.Fatalf("filtered IDs = %v", got)
	}
	if got := rowIDs(VisibleRows(rows, "", SortTemperature)); !reflect.DeepEqual(got, []string{"bad", "hot", "warm", "cool"}) {
		t.Fatalf("grouped temperature order = %v", got)
	}
	if got := rowIDs(VisibleRows(rows, "", SortSeverity)); !reflect.DeepEqual(got, []string{"bad", "hot", "warm", "cool"}) {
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

func TestVisibleRowsSearchesRawNames(t *testing.T) {
	rows := []Row{
		{ID: "cpu", Adapter: "Процессор · Ryzen 9 7900", Label: "общая", Driver: "k10temp", RawLabel: "Tctl"},
		{ID: "gpu", Adapter: "Видеокарта · Radeon RX 9070", Label: "край чипа", Driver: "amdgpu", RawLabel: "edge"},
	}
	for query, want := range map[string]string{"k10": "cpu", "tctl": "cpu", "радеон": "", "radeon": "gpu", "край": "gpu", "EDGE": "gpu"} {
		got := rowIDs(VisibleRows(rows, query, SortAdapter))
		if (want == "" && len(got) != 0) || (want != "" && !reflect.DeepEqual(got, []string{want})) {
			t.Errorf("query %q = %v, want %q", query, got, want)
		}
	}
}
