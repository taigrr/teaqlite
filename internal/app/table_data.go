package app

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

type TableDataModel struct {
	Shared       *SharedData
	searchInput  textinput.Model
	searching    bool
	selectedRow  int
	gPressed     bool
	keyMap       TableDataKeyMap
	help         help.Model
	showFullHelp bool
	focused      bool
	id           int
}

// TableDataOption is a functional option for configuring TableDataModel
type TableDataOption func(*TableDataModel)

// WithTableDataKeyMap sets the key map
func WithTableDataKeyMap(km TableDataKeyMap) TableDataOption {
	return func(m *TableDataModel) {
		m.keyMap = km
	}
}

func NewTableDataModel(shared *SharedData, opts ...TableDataOption) *TableDataModel {
	searchInput := textinput.New()
	searchInput.Placeholder = "Search rows..."
	searchInput.CharLimit = 50
	searchInput.SetWidth(30)

	m := &TableDataModel{
		Shared:      shared,
		searchInput: searchInput,
		selectedRow: 0,
		keyMap:      DefaultTableDataKeyMap(),
		help:        help.New(),
		focused:     true,
		id:          nextID(),
	}

	// Apply options
	for _, opt := range opts {
		opt(m)
	}

	return m
}

// ID returns the unique ID of the model
func (m TableDataModel) ID() int {
	return m.id
}

// Focus sets the focus state
func (m *TableDataModel) Focus() {
	m.focused = true
	if m.searching {
		m.searchInput.Focus()
	}
}

// Blur removes focus
func (m *TableDataModel) Blur() {
	m.focused = false
	m.searchInput.Blur()
}

// Focused returns the focus state
func (m TableDataModel) Focused() bool {
	return m.focused
}

func (m *TableDataModel) Init() tea.Cmd {
	return nil
}

func (m *TableDataModel) Update(msg tea.Msg) (viewModel, tea.Cmd) {
	if !m.focused {
		return m, nil
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case ToggleHelpMsg:
		m.showFullHelp = !m.showFullHelp
		return m, nil

	case tea.KeyPressMsg:
		if m.searching {
			return m.handleSearchInput(msg)
		}
		return m.handleNavigation(msg)
	}

	// Update search input for non-key messages when searching
	if m.searching {
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
		// Update filter when search input changes
		m.filterData()
	}

	return m, tea.Batch(cmds...)
}

func (m *TableDataModel) handleSearchInput(msg tea.KeyMsg) (viewModel, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keyMap.Escape):
		m.searching = false
		m.searchInput.Blur()
		m.filterData()
	case key.Matches(msg, m.keyMap.Enter):
		m.searching = false
		m.searchInput.Blur()
		m.filterData()
	default:
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		m.filterData()
		return m, cmd
	}
	return m, nil
}

func (m *TableDataModel) handleNavigation(msg tea.KeyMsg) (viewModel, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keyMap.Back):
		m.gPressed = false
		return m, func() tea.Msg { return SwitchToTableListClearMsg{} }

	case key.Matches(msg, m.keyMap.Escape):
		m.gPressed = false
		if m.searchInput.Value() != "" {
			// Clear search filter
			m.searchInput.SetValue("")
			m.filterData()
			return m, nil
		}
		return m, func() tea.Msg { return SwitchToTableListClearMsg{} }

	case key.Matches(msg, m.keyMap.GoToStart):
		if m.gPressed {
			// Second g - go to absolute beginning (gg pattern like vim)
			prevPage := m.Shared.CurrentPage
			m.Shared.CurrentPage = 0
			if err := m.Shared.LoadTableData(); err == nil {
				m.filterData()
				m.selectedRow = 0
			} else {
				m.Shared.CurrentPage = prevPage
			}
			m.gPressed = false
		} else {
			// First g - wait for second g to complete gg sequence
			m.gPressed = true
		}
		return m, nil

	case key.Matches(msg, m.keyMap.GoToEnd):
		// Go to absolute end (G pattern like vim)
		prevPage := m.Shared.CurrentPage
		maxPage := (m.Shared.TotalRows - 1) / PageSize
		m.Shared.CurrentPage = maxPage
		if err := m.Shared.LoadTableData(); err == nil {
			m.filterData()
			m.selectedRow = max(0, len(m.Shared.FilteredData)-1)
		} else {
			m.Shared.CurrentPage = prevPage
		}
		m.gPressed = false
		return m, nil

	case key.Matches(msg, m.keyMap.Enter):
		m.gPressed = false
		if len(m.Shared.FilteredData) > 0 {
			return m, func() tea.Msg {
				return SwitchToRowDetailMsg{RowIndex: m.selectedRow}
			}
		}

	case key.Matches(msg, m.keyMap.Search):
		m.gPressed = false
		m.searching = true
		m.searchInput.SetValue("")
		m.searchInput.Focus()
		return m, nil

	case key.Matches(msg, m.keyMap.SQLMode):
		m.gPressed = false
		return m, func() tea.Msg { return SwitchToQueryMsg{} }

	case key.Matches(msg, m.keyMap.Refresh):
		m.gPressed = false
		if err := m.Shared.LoadTableData(); err == nil {
			m.filterData()
		}

	case key.Matches(msg, m.keyMap.Up):
		m.gPressed = false
		if m.selectedRow > 0 {
			m.selectedRow--
		} else if m.Shared.CurrentPage > 0 {
			// At top of current page, go to previous page
			m.Shared.CurrentPage--
			if err := m.Shared.LoadTableData(); err == nil {
				m.filterData()
				m.selectedRow = max(0, len(m.Shared.FilteredData)-1) // Go to last row of previous page
			} else {
				m.Shared.CurrentPage++
			}
		}

	case key.Matches(msg, m.keyMap.Down):
		m.gPressed = false
		if m.selectedRow < len(m.Shared.FilteredData)-1 {
			m.selectedRow++
		} else {
			// At bottom of current page, try to go to next page
			maxPage := (m.Shared.TotalRows - 1) / PageSize
			if m.Shared.CurrentPage < maxPage {
				m.Shared.CurrentPage++
				if err := m.Shared.LoadTableData(); err == nil {
					m.filterData()
					m.selectedRow = 0 // Go to first row of next page
				} else {
					m.Shared.CurrentPage--
				}
			}
		}

	case key.Matches(msg, m.keyMap.Left):
		m.gPressed = false
		if m.Shared.CurrentPage > 0 {
			m.Shared.CurrentPage--
			if err := m.Shared.LoadTableData(); err == nil {
				m.filterData()
				m.selectedRow = 0
			} else {
				m.Shared.CurrentPage++
			}
		}

	case key.Matches(msg, m.keyMap.Right):
		m.gPressed = false
		maxPage := (m.Shared.TotalRows - 1) / PageSize
		if m.Shared.CurrentPage < maxPage {
			m.Shared.CurrentPage++
			if err := m.Shared.LoadTableData(); err == nil {
				m.filterData()
				m.selectedRow = 0
			} else {
				m.Shared.CurrentPage--
			}
		}

	default:
		// Any other key resets the g state
		m.gPressed = false
	}
	return m, nil
}

func (m *TableDataModel) filterData() {
	searchValue := m.searchInput.Value()
	if searchValue == "" {
		m.Shared.FilteredData = make([][]string, len(m.Shared.TableData))
		copy(m.Shared.FilteredData, m.Shared.TableData)
	} else {
		// Fuzzy search with scoring for rows
		type rowMatch struct {
			row   []string
			score int
		}

		var matches []rowMatch
		searchLower := strings.ToLower(searchValue)

		for _, row := range m.Shared.TableData {
			bestScore := 0
			// Check each cell in the row and take the best score
			for _, cell := range row {
				score := m.fuzzyScore(strings.ToLower(cell), searchLower)
				if score > bestScore {
					bestScore = score
				}
			}

			if bestScore > 0 {
				matches = append(matches, rowMatch{row: row, score: bestScore})
			}
		}

		// Sort by score (highest first)
		sort.Slice(matches, func(i, j int) bool {
			return matches[i].score > matches[j].score
		})

		// Extract sorted rows
		m.Shared.FilteredData = make([][]string, len(matches))
		for i, match := range matches {
			m.Shared.FilteredData[i] = match.row
		}
	}

	if m.selectedRow >= len(m.Shared.FilteredData) {
		m.selectedRow = 0
	}
}

// fuzzyScore calculates a fuzzy match score between text and pattern
// Returns 0 for no match, higher scores for better matches
func (m *TableDataModel) fuzzyScore(text, pattern string) int {
	if pattern == "" {
		return 1
	}

	textLen := len(text)
	patternLen := len(pattern)

	if patternLen > textLen {
		return 0
	}

	// Exact match gets highest score
	if text == pattern {
		return 1000
	}

	// Prefix match gets high score
	if strings.HasPrefix(text, pattern) {
		return 900
	}

	// Contains match gets medium score
	if strings.Contains(text, pattern) {
		return 800
	}

	// Fuzzy character sequence matching
	score := 0
	textIdx := 0
	patternIdx := 0
	consecutiveMatches := 0

	for textIdx < textLen && patternIdx < patternLen {
		if text[textIdx] == pattern[patternIdx] {
			score += 10
			consecutiveMatches++

			// Bonus for consecutive matches
			if consecutiveMatches > 1 {
				score += consecutiveMatches * 5
			}

			// Bonus for matches at word boundaries
			if textIdx == 0 || text[textIdx-1] == '_' || text[textIdx-1] == '-' || text[textIdx-1] == ' ' {
				score += 20
			}

			patternIdx++
		} else {
			consecutiveMatches = 0
		}
		textIdx++
	}

	// Must match all pattern characters
	if patternIdx < patternLen {
		return 0
	}

	// Bonus for shorter text (more precise match)
	score += (100 - textLen)

	return score
}

func (m *TableDataModel) View() string {
	var content strings.Builder

	tableName := ""
	if m.Shared.SelectedTable < len(m.Shared.FilteredTables) {
		tableName = m.Shared.FilteredTables[m.Shared.SelectedTable]
	}

	content.WriteString(TitleStyle.Render(fmt.Sprintf("Table: %s", tableName)))
	content.WriteString("\n")

	if m.searching {
		content.WriteString("\nSearch: ")
		content.WriteString(m.searchInput.View())
		content.WriteString("\n")
	} else if m.searchInput.Value() != "" {
		fmt.Fprintf(&content, "\nFiltered by: %s (%d/%d rows)",
			m.searchInput.Value(), len(m.Shared.FilteredData), len(m.Shared.TableData))
		content.WriteString("\n")
	}

	// Show pagination info
	totalPages := (m.Shared.TotalRows-1)/PageSize + 1
	fmt.Fprintf(&content, "Page %d/%d (%d total rows)\n\n",
		m.Shared.CurrentPage+1, totalPages, m.Shared.TotalRows)

	if len(m.Shared.FilteredData) == 0 {
		content.WriteString("No data found")
	} else {
		// Show column headers
		var headerRow strings.Builder
		for i, col := range m.Shared.Columns {
			if i > 0 {
				headerRow.WriteString(" | ")
			}
			headerRow.WriteString(TruncateString(col, 15))
		}
		content.WriteString(TitleStyle.Render(headerRow.String()))
		content.WriteString("\n")

		// Show data rows with scrolling within current page
		visibleCount := max(1, m.Shared.Height-10)
		totalRows := len(m.Shared.FilteredData)
		startIdx := 0

		// If there are more rows than can fit on screen, scroll the view
		if totalRows > visibleCount && m.selectedRow >= visibleCount {
			startIdx = m.selectedRow - visibleCount + 1
			// Ensure we don't scroll past the end
			startIdx = min(startIdx, totalRows-visibleCount)
		}

		endIdx := min(totalRows, startIdx+visibleCount)

		for i := startIdx; i < endIdx; i++ {
			row := m.Shared.FilteredData[i]
			var rowStr strings.Builder
			for j, cell := range row {
				if j > 0 {
					rowStr.WriteString(" | ")
				}
				rowStr.WriteString(TruncateString(cell, 15))
			}

			if i == m.selectedRow {
				content.WriteString(SelectedStyle.Render("> " + rowStr.String()))
			} else {
				content.WriteString(NormalStyle.Render("  " + rowStr.String()))
			}
			content.WriteString("\n")
		}
	}

	content.WriteString("\n")
	if m.searching {
		content.WriteString(HelpStyle.Render("Type to search • enter/esc: finish search"))
	} else {
		if m.showFullHelp {
			content.WriteString(m.help.FullHelpView(m.keyMap.FullHelp()))
		} else {
			content.WriteString(m.help.ShortHelpView(m.keyMap.ShortHelp()))
		}
	}

	return content.String()
}
