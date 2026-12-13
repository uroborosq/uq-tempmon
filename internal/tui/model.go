package tui

import (
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"uq-tempmon/internal/monitor"
)

const pollInterval = time.Second

type SensorReader interface {
	Read() (monitor.Snapshot, error)
}

type pollResultMsg struct {
	snapshot monitor.Snapshot
	err      error
}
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
	search.Placeholder = "адаптер или датчик"
	return Model{reader: reader, fallback: fallback, history: monitor.NewHistory(), search: search, sortMode: monitor.SortAdapter}
}

func (m Model) Init() tea.Cmd { return pollCmd(m.reader) }

func (m *Model) refresh() {
	m.visible = monitor.VisibleRows(m.rows, m.search.Value(), m.sortMode)
	s := m.screen()
	order := s.lay.order()
	found := false
	for _, id := range order {
		if id == m.selected {
			found = true
			break
		}
	}
	if !found {
		m.selected = ""
		if len(order) > 0 {
			m.selected = order[0]
		}
	}
	if m.selected != "" && s.window > 0 {
		first, last := s.lay.lineOf(m.selected), s.lay.lineOf(m.selected)
		if s.window >= 3 { // keep the panel border next to the row visible too
			first, last = first-1, last+1
		}
		if first < m.offset {
			m.offset = first
		}
		if last >= m.offset+s.window {
			m.offset = last - s.window + 1
		}
	}
	if maxOffset := s.lay.height() - s.window; m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// move shifts the selection along the on-screen reading order.
func (m *Model) move(delta int) {
	order := m.screen().lay.order()
	if len(order) == 0 {
		return
	}
	index := 0
	for i, id := range order {
		if id == m.selected {
			index = i
			break
		}
	}
	index = min(max(index+delta, 0), len(order)-1)
	m.selected = order[index]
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
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.searching {
			switch msg.String() {
			case "enter", "esc":
				m.searching = false
				m.search.Blur()
				return m, nil
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.refresh()
			return m, cmd
		}
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "/":
			m.searching = true
			return m, m.search.Focus()
		case "esc":
			m.search.SetValue("")
			m.refresh()
		case "s":
			m.sortMode = m.sortMode.Next()
			m.refresh()
		case "up", "k":
			m.move(-1)
		case "down", "j":
			m.move(1)
		case "pgup":
			m.move(-max(m.screen().window, 1))
		case "pgdown":
			m.move(max(m.screen().window, 1))
		}
	}
	return m, nil
}
