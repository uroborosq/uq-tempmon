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
