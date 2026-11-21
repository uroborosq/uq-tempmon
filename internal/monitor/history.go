package monitor

import "time"

const (
	HistoryLimit  = 300
	HistoryWindow = 5 * time.Minute
)

type History struct{ samples map[string][]Sample }

func NewHistory() *History { return &History{samples: make(map[string][]Sample)} }

func trimSamples(samples []Sample, now time.Time) []Sample {
	cutoff := now.Add(-HistoryWindow)
	first := 0
	for first < len(samples) && !samples[first].At.After(cutoff) {
		first++
	}
	samples = samples[first:]
	if len(samples) > HistoryLimit {
		samples = samples[len(samples)-HistoryLimit:]
	}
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
