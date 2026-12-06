package main

// This file contains reusable TUI pieces copied from `cmd/tui-example/main.go` and `cmd/tui-example/colors.go`.

import (
	"fmt"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

type PanelStyles struct {
	TitleStyle  lipgloss.Style
	BorderStyle lipgloss.Style
	TableStyles table.Styles
}

type Theme struct {
	FocusedPanel   PanelStyles
	UnfocusedPanel PanelStyles
}

func NewTheme() Theme {
	theme := Theme{
		FocusedPanel: PanelStyles{
			BorderStyle: lipgloss.NewStyle().Padding(0, 1).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("63")),
			TitleStyle:  lipgloss.NewStyle().Padding(0, 1).Background(lipgloss.Color("63")).Bold(true),
			TableStyles: table.DefaultStyles(),
		},
		UnfocusedPanel: PanelStyles{
			BorderStyle: lipgloss.NewStyle().Padding(0, 1).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")),
			TitleStyle:  lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color("205")),
			TableStyles: table.DefaultStyles(),
		},
	}

	// Set table.Styles for focused tables
	{
		tmp := table.DefaultStyles()
		tmp.Header = tmp.Header.
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("240")).
			BorderBottom(true).
			Bold(true)
		tmp.Selected = tmp.Selected.
			Foreground(theme.FocusedPanel.TitleStyle.GetForeground()). // use same colors as the border
			Background(theme.FocusedPanel.TitleStyle.GetBackground()). // use same colors as the border
			Bold(true)
		theme.FocusedPanel.TableStyles = tmp
	}

	// Set table.Styles for unfocused tables
	// Basicaly, remove background colors when unselected.
	theme.UnfocusedPanel.TableStyles.Header = theme.FocusedPanel.TableStyles.Header
	theme.UnfocusedPanel.TableStyles.Selected = theme.FocusedPanel.TableStyles.Selected.
		Foreground(BrightBlue).
		UnsetBackground()

	return theme
}

// Theme display constants
const (
	borderWidth           = 1
	leftRightPaddingWidth = 1
	scrollBarWidth        = 2                                     // For example " █", note the space before the scroll bar cursor
	minTableItems         = 1                                     // Minimum number of data rows (excluding table's header rows)
	tableHeaderHeight     = 2                                     // Tables renders columns names in a 2 lines header
	minTableHeight        = minTableItems + tableHeaderHeight     // A full table height includes 2 line table header
	minContentHeight      = 4 + minTableHeight                    // For right panel, that is: + 2 lines for the table, minTableItems, 2 lines cursor indicator footer
	minViewportTextWidth  = 1                                     // Minimum width of the text (exclusing the scroll bars characters)
	minRightViewportWidth = minViewportTextWidth + scrollBarWidth // 1 character wide + scroll bar
	minRightWidth         = minRightViewportWidth +
		2*borderWidth +
		2*leftRightPaddingWidth // 2 characters for border, 2 characters for padding
)

func getTableColumnsWidth(t *table.Model) int {
	width := 0
	columns := t.Columns()
	for _, c := range columns {
		width += 1 + c.Width + 1 // each column is padded with 1 space. In other words, a 25 characters wide columns is 27 characters long.
	}
	return width
}

func TruncatValueAsPerTableColumn(value string, table table.Model, columnIdx int) string {
	columns := table.Columns()

	// Assert columnIdx not out of range
	if columnIdx < 0 || columnIdx >= len(columns) {
		err := fmt.Errorf("invalid column index %d on a table with %d columns", columnIdx, len(columns))
		panic(err)
	}

	column := columns[columnIdx]

	width := column.Width
	substring := value[0:min(len(value), width)]

	// It is truncated? For example "Harry Potter and the Phi…"
	if len(substring) == width {
		// Potentially truncated.
		if len(value) > len(substring) {
			// Yes it is
			substring = value[0:width-1] + "…"
		}
	}

	return substring
}
