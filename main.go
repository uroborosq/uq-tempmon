package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"uq-tempmon/internal/hwmon"
	"uq-tempmon/internal/monitor"
	"uq-tempmon/internal/names"
	"uq-tempmon/internal/tui"
)

func main() {
	threshold := flag.Float64("threshold", 85, "fallback warning and critical temperature in °C")
	flag.Parse()
	if err := monitor.ValidateFallback(*threshold); err != nil {
		fmt.Fprintf(os.Stderr, "uq-tempmon: %v\n", err)
		os.Exit(2)
	}
	overrides, err := names.LoadOverrides(names.DefaultOverridesPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "uq-tempmon: %v\n", err)
		os.Exit(2)
	}
	reader := names.NewReader(hwmon.NewReader("/sys/class/hwmon"), names.NewResolver(names.SystemSources(), overrides))
	model := tui.NewModel(reader, *threshold)
	if _, err := tea.NewProgram(model, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "uq-tempmon: %v\n", err)
		os.Exit(1)
	}
}
