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
	Driver      string // raw hwmon driver name when Adapter was replaced by a readable title
	RawLabel    string // raw hwmon label when Label was replaced by a readable name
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
	Driver            string
	RawLabel          string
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
			Driver: reading.Driver, RawLabel: reading.RawLabel,
			Temperature: reading.Temperature, WarningThreshold: warning,
			CriticalThreshold: critical, Status: status, Err: reading.Err,
		})
	}
	return rows
}
