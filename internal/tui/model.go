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
	search.Placeholder = "adapter or sensor"
	return Model{reader: reader, fallback: fallback, history: monitor.NewHistory(), search: search, sortMode: monitor.SortAdapter}
}

func (m Model) Init() tea.Cmd { return pollCmd(m.reader) }

func (m Model) tableHeight() int {
	height := m.height - 2
	if m.pollErr != nil {
		height--
	}
	if height < 1 {
		height = 1
	}
	return height
}

func (m *Model) refresh() {
	m.visible = monitor.VisibleRows(m.rows, m.search.Value(), m.sortMode)
	selectedIndex := -1
	for i := range m.visible {
		if m.visible[i].ID == m.selected {
			selectedIndex = i
			break
		}
	}
	if selectedIndex < 0 && len(m.visible) > 0 {
		m.selected = m.visible[0].ID
	}
	if len(m.visible) == 0 {
		m.selected = ""
	}
	if m.selected != "" {
		line := selectedPanelGridLine(m.visible, m.width, m.selected)
		if line < m.offset {
			m.offset = line
		}
		if line >= m.offset+m.tableHeight() {
			m.offset = line - m.tableHeight() + 1
		}
	}
	maxOffset := panelGridLineCount(m.visible, m.width) - m.tableHeight()
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *Model) move(delta int) {
	if len(m.visible) == 0 {
		return
	}
	index := 0
	for i := range m.visible {
		if m.visible[i].ID == m.selected {
			index = i
			break
		}
	}
	index += delta
	if index < 0 {
		index = 0
	}
	if index >= len(m.visible) {
		index = len(m.visible) - 1
	}
	m.selected = m.visible[index].ID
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
			m.move(-m.tableHeight())
		case "pgdown":
			m.move(m.tableHeight())
		}
	}
	return m, nil
}
