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

type Reader struct{ root string }

func NewReader(root string) *Reader { return &Reader{root: root} }

func readTemperature(path string) (float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	milli, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", path, err)
	}
	value := float64(milli) / 1000
	if value <= -273.15 {
		return 0, fmt.Errorf("parse %s: temperature at or below absolute zero", path)
	}
	return value, nil
}

func optionalTemperature(path string) *float64 {
	value, err := readTemperature(path)
	if err != nil {
		return nil
	}
	return &value
}

func optionalText(path, fallback string) string {
	data, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(data)) == "" {
		return fallback
	}
	return strings.TrimSpace(string(data))
}

func (r *Reader) Read() (monitor.Snapshot, error) {
	snapshot := monitor.Snapshot{At: time.Now()}
	chips, err := os.ReadDir(r.root)
	if err != nil {
		return snapshot, fmt.Errorf("scan hwmon root: %w", err)
	}
	for _, chip := range chips {
		if !strings.HasPrefix(chip.Name(), "hwmon") {
			continue
		}
		chipPath := filepath.Join(r.root, chip.Name())
		files, err := os.ReadDir(chipPath)
		if err != nil {
			return snapshot, fmt.Errorf("scan %s: %w", chipPath, err)
		}
		adapter := optionalText(filepath.Join(chipPath, "name"), chipPath)
		for _, file := range files {
			match := inputPattern.FindStringSubmatch(file.Name())
			if match == nil {
				continue
			}
			number := match[1]
			base := filepath.Join(chipPath, "temp"+number)
			reading := monitor.Reading{
				ID: base, Adapter: adapter,
				Label: optionalText(base+"_label", "temp"+number),
				Max:   optionalTemperature(base + "_max"), Crit: optionalTemperature(base + "_crit"),
			}
			reading.Temperature, reading.Err = readTemperature(base + "_input")
			snapshot.Readings = append(snapshot.Readings, reading)
		}
	}
	sort.Slice(snapshot.Readings, func(i, j int) bool { return snapshot.Readings[i].ID < snapshot.Readings[j].ID })
	return snapshot, nil
}
