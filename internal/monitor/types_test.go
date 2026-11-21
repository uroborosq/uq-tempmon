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
