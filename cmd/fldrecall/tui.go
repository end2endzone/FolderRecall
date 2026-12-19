package main

// This file contains reusable TUI pieces copied from `cmd/tui-example/main.go` and `cmd/tui-example/colors.go`.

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
