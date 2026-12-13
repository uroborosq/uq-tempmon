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
	if a.Adapter != b.Adapter {
		return a.Adapter < b.Adapter
	}
	if a.Label != b.Label {
		return a.Label < b.Label
	}
	return a.ID < b.ID
}

func compareTemperature(a, b Row) bool {
	if (a.Status == Error) != (b.Status == Error) {
		return a.Status != Error
	}
	if a.Status != Error && a.Temperature != b.Temperature {
		return a.Temperature > b.Temperature
	}
	return compareIdentity(a, b)
}

func VisibleRows(rows []Row, query string, mode SortMode) []Row {
	query = strings.ToLower(strings.TrimSpace(query))
	visible := make([]Row, 0, len(rows))
	for _, row := range rows {
		haystack := strings.ToLower(row.Adapter + " " + row.Label + " " + row.Driver + " " + row.RawLabel)
		if query == "" || strings.Contains(haystack, query) {
			visible = append(visible, row)
		}
	}
	sort.SliceStable(visible, func(i, j int) bool { return compareIdentity(visible[i], visible[j]) })
	for start := 0; start < len(visible); {
		end := start + 1
		for end < len(visible) && visible[end].Adapter == visible[start].Adapter {
			end++
		}
		group := visible[start:end]
		sort.SliceStable(group, func(i, j int) bool {
			a, b := group[i], group[j]
			switch mode {
			case SortSeverity:
				if severityRank(a.Status) != severityRank(b.Status) {
					return severityRank(a.Status) < severityRank(b.Status)
				}
				return compareTemperature(a, b)
			case SortAdapter:
				return compareIdentity(a, b)
			default:
				return compareTemperature(a, b)
			}
		})
		start = end
	}
	return visible
}

type Summary struct {
	Normal, Warning, Critical, Errors int
	HottestID, HottestName            string
	HottestTemperature                float64
	HasHottest                        bool
}

func Summarize(rows []Row) Summary {
	var summary Summary
	for _, row := range rows {
		switch row.Status {
		case Normal:
			summary.Normal++
		case Warning:
			summary.Warning++
		case Critical:
			summary.Critical++
		case Error:
			summary.Errors++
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
