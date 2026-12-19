package main

// This file implements a TUI for picking a snapshot to recall.
// The implementation is a modified copy of the model in `cmd/tui-example/main.go`.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/end2endzone/FolderRecall/internal/age"
	"github.com/end2endzone/FolderRecall/internal/recall"
	"github.com/end2endzone/go-tui-helper/tui/components/titledborderedpanels"
	"github.com/end2endzone/go-tui-helper/tui/components/titledborderedpanels/textpanel"
	"github.com/end2endzone/go-tui-helper/tui/components/titledborderedpanels/textpanelwithscrollbar"
	"github.com/end2endzone/go-tui-helper/tui/layout"
	"github.com/end2endzone/go-tui-helper/tui/lipglossutil"
	"github.com/end2endzone/go-tui-helper/tui/navigation"
	"github.com/end2endzone/go-tui-helper/tui/theme"
)

// Force model to always implements interface tea.Model
var _ tea.Model = (*snapshotPickerModel)(nil)

// Focusable elements of the UI
type UIComponent int

const (
	UnknownPanelId     UIComponent = iota // 0
	SnapshotsPanelId                      // 1
	DirectoriesPanelId                    // 2
	SearchPanelId                         // 3
	ComponentCount     = 3
)

// Declare all panel names as constants
const (
	LeftColumnName       string = "LeftColumn"
	SearchPanelName      string = "SearchPanel"
	SnapshotsPanelName   string = "SnapshotsPanel"
	DirectoriesPanelName string = "DirectoriesPanel"
)

const snapshotTimestampFormat = "2006-01-02 15:04:05"

type snapshotPickerModel struct {
	theme      theme.Theme
	snapshots  []*recall.Snapshot
	filtered   []*recall.Snapshot
	selected   *recall.Snapshot // The snapshot selected by the user when pressing Enter. nil if cancelled.
	navigation navigation.Model
	table      table.Model
	searchText textinput.Model
	layoutTree *layout.Node
	panels     struct {
		snapshots   textpanel.Model
		search      textpanel.Model
		directories textpanelwithscrollbar.Model
	}
	nodes struct {
		search      *layout.Node
		snapshots   *layout.Node
		directories *layout.Node
	}
	initialized bool
	width       int
	height      int
}

// FindSnapshotIndex finds the given snapshot in the given list of snapshots.
// Returns the index where the snapshot is found.
// Returns -1 if the snapshot is not found.
func FindSnapshotIndex(query *recall.Snapshot, snapshots []*recall.Snapshot) int {
	for i := range snapshots {
		if query == snapshots[i] {
			return i
		}
	}
	return -1
}

func hasSnapshotChanged(before *recall.Snapshot, after *recall.Snapshot) bool {
	return before != after
}

// snapshotPickerTree describes the layout of the panels.
func snapshotPickerTree() *layout.Node {
	return layout.Row(layout.Policy{}, // root's own Size is ignored
		layout.ColWithName(LeftColumnName, layout.Policy{Fixed: 40}, // column 1: fixed 40 cols wide
			layout.Leaf(SnapshotsPanelName, layout.Policy{Grow: 1, Min: minContentHeight}), // fills remaining height
			layout.Leaf(SearchPanelName, layout.Policy{Fixed: 3}),                          // fixed height
		),
		layout.Leaf(DirectoriesPanelName, layout.Policy{Grow: 1}), // column 2: fills remaining width
	)
}

func newSnapshotPickerModel(snapshots []*recall.Snapshot) snapshotPickerModel {
	columns := []table.Column{
		{Title: "Date", Width: 19},
		{Title: "Age", Width: 14},
		{Title: "Dirs", Width: 4},
	}

	t := table.New(
		table.WithColumns(columns),
		table.WithFocused(true),
	)

	searchText := textinput.New()
	searchText.Placeholder = "filter"
	searchText.CharLimit = 156
	searchText.Width = 40

	m := snapshotPickerModel{
		theme:      theme.NewTheme(),
		snapshots:  snapshots,
		table:      t,
		searchText: searchText,
		layoutTree: snapshotPickerTree(),
	}

	// Set panel's and their titles
	// Note: must be done before filling the table since filling the table updates the directories panel.
	m.panels.snapshots = textpanel.New()
	m.panels.search = textpanel.New()
	m.panels.directories = textpanelwithscrollbar.New()

	m.panels.snapshots.Title = "Snapshots"
	m.panels.search.Title = "Search"
	m.panels.directories.Title = "Directories"

	// Fill Table
	m.FillSnapshotsTable("")

	// Now that Snapshots table is filled, we know how wide it is.
	// Set left panels width based on this.
	tableWidth := lipglossutil.GetTableColumnsWidth(&m.table)
	tableWidth += 4 // +2 for padding (1 on each side), +2 borders
	m.layoutTree.Find(LeftColumnName).Policy.Fixed = tableWidth

	// Pre-find the leaf panels
	m.nodes.search = m.layoutTree.Find(SearchPanelName)
	m.nodes.snapshots = m.layoutTree.Find(SnapshotsPanelName)
	m.nodes.directories = m.layoutTree.Find(DirectoriesPanelName)

	// Setup navigation panels
	m.navigation.IDs = []int{int(SnapshotsPanelId), int(SearchPanelId), int(DirectoriesPanelId)}
	m.navigation.SetFocusedComponentByValue(int(SnapshotsPanelId))

	// Set a default style for all panels
	// Fixes the "unable to scroll to bottom" issue.
	m.panels.snapshots.SetPanelStyle(m.theme.UnfocusedPanel.BorderStyle)
	m.panels.search.SetPanelStyle(m.theme.UnfocusedPanel.BorderStyle)
	m.panels.directories.SetPanelStyle(m.theme.UnfocusedPanel.BorderStyle)

	// Focus snapshots by default
	activeComponent := UIComponent(m.navigation.CurrentFocusedComponent())
	m.FocusComponent(activeComponent)

	return m
}

// ActiveComponent return the active focused component in the main UI.
func (m *snapshotPickerModel) ActiveComponent() UIComponent {
	if m.table.Focused() {
		return SnapshotsPanelId
	} else if m.panels.directories.Focused() {
		return DirectoriesPanelId
	} else if m.searchText.Focused() {
		return SearchPanelId
	}

	return UnknownPanelId
}

// FocusComponent focuses the given component and blur other components.
func (m *snapshotPickerModel) FocusComponent(c UIComponent) {
	switch c {
	case SnapshotsPanelId:
		m.table.Focus()
		m.panels.directories.Blur()
		m.searchText.Blur()
	case DirectoriesPanelId:
		m.table.Blur()
		m.panels.directories.Focus()
		m.searchText.Blur()
	case SearchPanelId:
		m.table.Blur()
		m.panels.directories.Blur()
		m.searchText.Focus()
	default:
		m.table.Blur()
		m.panels.directories.Blur()
		m.searchText.Blur()
	}

	// Sync navigation pane
	m.navigation.SetFocusedComponentByValue(int(c))
}

// FocusNextComponent focuses the next component.
func (m *snapshotPickerModel) FocusNextComponent() {
	newFocusedComponent := UIComponent(m.navigation.NextFocusedComponent())
	m.FocusComponent(newFocusedComponent)
}

// FocusPreviousComponent focuses the previous component.
func (m *snapshotPickerModel) FocusPreviousComponent() {
	newFocusedComponent := UIComponent(m.navigation.PreviousFocusedComponent())
	m.FocusComponent(newFocusedComponent)
}

// GetPanels returns the list of all panels in the model
func (m *snapshotPickerModel) GetPanels() []titledborderedpanels.TitledBorderedPanel {
	return []titledborderedpanels.TitledBorderedPanel{
		&m.panels.snapshots,
		&m.panels.search,
		&m.panels.directories,
	}
}

// GetPanelsByFocusState returns the panel that contains the currently focused component and the other panels.
func (m *snapshotPickerModel) GetPanelsByFocusState() (focusedPanel titledborderedpanels.TitledBorderedPanel, unfocusedPanels []titledborderedpanels.TitledBorderedPanel) {
	switch m.ActiveComponent() {
	case SnapshotsPanelId:
		focusedPanel = &m.panels.snapshots
		unfocusedPanels = []titledborderedpanels.TitledBorderedPanel{
			&m.panels.search,
			&m.panels.directories,
		}
		return
	case DirectoriesPanelId:
		focusedPanel = &m.panels.directories
		unfocusedPanels = []titledborderedpanels.TitledBorderedPanel{
			&m.panels.snapshots,
			&m.panels.search,
		}
		return
	case SearchPanelId:
		focusedPanel = &m.panels.search
		unfocusedPanels = []titledborderedpanels.TitledBorderedPanel{
			&m.panels.snapshots,
			&m.panels.directories,
		}
		return
	default:
		return nil, m.GetPanels()
	}
}

// GetPanelFromId gets the matching panel given a panel id.
// Returns nil if the panel id is unknown.
func (m *snapshotPickerModel) GetPanelFromId(id UIComponent) titledborderedpanels.TitledBorderedPanel {
	switch id {
	case SearchPanelId:
		return &m.panels.search
	case SnapshotsPanelId:
		return &m.panels.snapshots
	case DirectoriesPanelId:
		return &m.panels.directories
	}
	return nil
}

// SelectedSnapshot returns the current snapshot selected in the left table.
// Returns nil if no snapshot is selected.
func (m *snapshotPickerModel) SelectedSnapshot() *recall.Snapshot {
	cursor := m.table.Cursor()
	if cursor >= 0 && cursor < len(m.filtered) {
		return m.filtered[cursor]
	}
	return nil
}

// onSelectedSnapshotChanged refreshes the right panel when the selected snapshot in the left table changes.
func (m *snapshotPickerModel) onSelectedSnapshotChanged() {
	snapshot := m.SelectedSnapshot()
	if snapshot == nil {
		// There is no snapshot selected, clear the right panel content
		m.panels.directories.SetContent("")
		return
	}

	paths := make([]string, len(snapshot.Directories))
	for i, dir := range snapshot.Directories {
		paths[i] = dir.Path
	}
	m.panels.directories.SetContent(strings.Join(paths, "\n"))
}

// onFilterChanged refreshes the current model's UI elements when the user changes the current filter.
func (m *snapshotPickerModel) onFilterChanged() {
	previousSnapshot := m.SelectedSnapshot()

	// Rebuild the snapshots left table
	m.FillSnapshotsTable(m.searchText.Value())

	// Try to restore the previous selection
	if previousSnapshot == nil {
		return
	}

	index := FindSnapshotIndex(previousSnapshot, m.filtered)
	if index != -1 {
		// The new index matching the same previous snapshot is found
		m.table.SetCursor(index)

		// Fix a specific bug where the table's viewport does not update properly to show the selected value.
		truncatedValue, err := lipglossutil.TruncateValueAsPerTableColumn(previousSnapshot.Timestamp.Format(snapshotTimestampFormat), m.table, 0)
		if err != nil {
			panic(err)
		}
		if !strings.Contains(m.table.View(), truncatedValue) {
			// Try to fix the issue in a dirty way
			m.table.MoveUp(1)
			m.table.MoveDown(1)
		}
	} else {
		// The old snapshot is not found with the new search filter. Select the latest snapshot available.
		m.table.GotoBottom()
	}

	// Refresh the right panel
	m.onSelectedSnapshotChanged()
}

// FilterSnapshots filters the list of snapshots based on the given filter.
// A snapshot matches when one of its directories contains the filter (case insensitive).
func (m *snapshotPickerModel) FilterSnapshots(filter string) []*recall.Snapshot {
	filter = strings.ToLower(filter)

	filtered := []*recall.Snapshot{}
	for _, s := range m.snapshots {
		for _, dir := range s.Directories {
			if strings.Contains(strings.ToLower(dir.Path), filter) {
				filtered = append(filtered, s)
				break
			}
		}
	}
	return filtered
}

// FillSnapshotsTable updates the left table's rows based on the given filter
func (m *snapshotPickerModel) FillSnapshotsTable(filter string) {
	var filtered []*recall.Snapshot

	if len(filter) <= 1 {
		// No filter specified or filter too small and ignored
		filtered = m.snapshots
	} else {
		filtered = m.FilterSnapshots(filter)
	}

	rows := make([]table.Row, len(filtered))
	for i, s := range filtered {
		rows[i] = table.Row{
			s.Timestamp.Format(snapshotTimestampFormat),
			age.FormatAge(s.Timestamp),
			strconv.Itoa(len(s.Directories)),
		}
	}

	// Apply
	m.filtered = filtered
	m.table.SetRows(rows)

	// Note that cursor is modified by the table when we change the rows
	m.table.GotoBottom() // force latest snapshot to be selected

	// Force the right panel to update to the selection (or "unselection").
	m.onSelectedSnapshotChanged()
}

func (m snapshotPickerModel) Init() tea.Cmd {
	return nil
}

func (m snapshotPickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	// Get current component
	activeComponent := m.ActiveComponent()

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		// Resolve panels size based on available space
		layout.Resolve(m.layoutTree, m.width, m.height-2) // 2 lines for the help string (the help string itself and a final \n)

		tableHeight := m.nodes.snapshots.Dimension.H - 2*borderWidth - 2 // 2 lines cursor indicator footer
		m.table.SetHeight(tableHeight)

		// On first display, scroll the table to the latest snapshot
		if !m.initialized {
			m.initialized = true
			m.table.GotoBottom()
		}

		// Copy resolved node sizes to their matching panels
		m.panels.snapshots.SetSize(m.nodes.snapshots.Dimension.W, m.nodes.snapshots.Dimension.H)
		m.panels.search.SetSize(m.nodes.search.Dimension.W, m.nodes.search.Dimension.H)
		m.panels.directories.SetSize(m.nodes.directories.Dimension.W, m.nodes.directories.Dimension.H)

		// The right viewport dimensions have changed.
		// Force updating the right viewport with new automatically wrapped content.
		m.onSelectedSnapshotChanged()

		return m, tea.Batch(cmds...) // Message consumed
	case tea.KeyMsg:
		switch msg.String() {
		case "q":
			if activeComponent != SearchPanelId {
				// only allow q to quit when its not the search string that has focus
				m.selected = nil
				return m, tea.Quit
			}
		case "esc", "ctrl+c":
			m.selected = nil
			return m, tea.Quit

		case "enter":
			switch activeComponent {
			case SnapshotsPanelId:
				selected := m.SelectedSnapshot()
				if selected != nil {
					m.selected = selected
					return m, tea.Quit
				}
				return m, nil // Message consumed
			case SearchPanelId:
				m.FocusComponent(SnapshotsPanelId)
				return m, nil // Message consumed
			}

		case "shift+tab":
			m.FocusPreviousComponent()
			return m, tea.Batch(cmds...) // Message consumed
		case "tab":
			m.FocusNextComponent()
			return m, tea.Batch(cmds...) // Message consumed

		case "right", "left":
			// Quickly change from between left and right panels
			switch activeComponent {
			case SnapshotsPanelId:
				m.FocusComponent(DirectoriesPanelId)
				return m, tea.Batch(cmds...) // Message consumed
			case DirectoriesPanelId:
				m.FocusComponent(SnapshotsPanelId)
				return m, tea.Batch(cmds...) // Message consumed
			}
		}
	}

	// The message was not consumed by previous code.
	// Delegate the msg to the active panel
	switch activeComponent {
	case SnapshotsPanelId:
		previousSnapshot := m.SelectedSnapshot()

		m.table, cmd = m.table.Update(msg)
		cmds = append(cmds, cmd)

		// Check if the selected snapshot has changed
		if hasSnapshotChanged(previousSnapshot, m.SelectedSnapshot()) {
			m.onSelectedSnapshotChanged()

			// And move the right viewport to the top of the view
			m.panels.directories.GotoTop()
		}
	case DirectoriesPanelId:
		abstractModel, cmd := m.panels.directories.Update(msg)
		directoriesModel, ok := abstractModel.(*textpanelwithscrollbar.Model)
		if ok {
			m.panels.directories = *directoriesModel
		} else {
			panic("Interface update returned an unexpected underlying type")
		}
		cmds = append(cmds, cmd)
	case SearchPanelId:
		previousFilter := m.searchText.Value()

		m.searchText, cmd = m.searchText.Update(msg)
		cmds = append(cmds, cmd)

		// If the filter has changed
		if previousFilter != m.searchText.Value() {
			m.onFilterChanged()
		}
	}

	return m, tea.Batch(cmds...)
}

func (m snapshotPickerModel) View() string {
	// Get all panels by focus state
	focusedPanel, unfocusedPanels := m.GetPanelsByFocusState()

	// handle focus panel
	if focusedPanel != nil {
		focusedPanel.SetPanelStyle(m.theme.FocusedPanel.BorderStyle)
		focusedPanel.SetTitleStyle(m.theme.FocusedPanel.TitleStyle)
	}

	// handle unfocused panels
	for _, p := range unfocusedPanels {
		p.SetPanelStyle(m.theme.UnfocusedPanel.BorderStyle)
		p.SetTitleStyle(m.theme.UnfocusedPanel.TitleStyle)
	}

	// Update the snapshots table styles based on focused panel
	if &m.panels.snapshots == focusedPanel {
		m.table.SetStyles(m.theme.FocusedPanel.TableStyles)
	} else {
		m.table.SetStyles(m.theme.UnfocusedPanel.TableStyles)
	}

	positionIndicatorText := fmt.Sprintf("[%d/%d]", m.table.Cursor()+1, len(m.table.Rows()))

	// Panel's content
	m.panels.search.SetContent(m.searchText.View())
	m.panels.snapshots.SetContent(m.table.View() + "\n" + positionIndicatorText)
	// directories panel is already updated in onSelectedSnapshotChanged()

	help := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(
		"Tab/←/→: Switch Panel  |  ↑/↓: Scroll  |  Enter: Recall  |  q: Quit",
	)

	// Join all panels
	leftColumn := lipgloss.JoinVertical(lipgloss.Left, m.panels.snapshots.View(), m.panels.search.View())
	panels := lipgloss.JoinHorizontal(lipgloss.Top, leftColumn, m.panels.directories.View())
	return panels + "\n" + help
}

// runSnapshotPicker shows a TUI for picking a snapshot within the given list of snapshots.
// Returns the selected snapshot or nil if the user cancelled.
func runSnapshotPicker(snapshots []*recall.Snapshot) (*recall.Snapshot, error) {
	p := tea.NewProgram(newSnapshotPickerModel(snapshots), tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		return nil, err
	}

	m, ok := finalModel.(snapshotPickerModel)
	if !ok {
		return nil, fmt.Errorf("snapshot picker returned an unexpected model type")
	}

	return m.selected, nil
}
