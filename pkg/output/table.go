package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/fatih/color"
)

// Table renders formatted, color-coded table output to the terminal.
type Table struct {
	headers []string
	rows    [][]string
	writer  io.Writer
}

// NewTable creates a new table with the given headers.
func NewTable(w io.Writer, headers ...string) *Table {
	return &Table{
		headers: headers,
		writer:  w,
	}
}

// AddRow appends a row of values to the table.
func (t *Table) AddRow(values ...string) {
	t.rows = append(t.rows, values)
}

// Render prints the table with aligned columns and colored headers.
func (t *Table) Render() {
	if len(t.headers) == 0 {
		return
	}

	widths := make([]int, len(t.headers))
	for i, h := range t.headers {
		widths[i] = len(h)
	}
	for _, row := range t.rows {
		for i, val := range row {
			if i < len(widths) && len(val) > widths[i] {
				widths[i] = len(val)
			}
		}
	}

	headerColor := color.New(color.FgCyan, color.Bold)
	sep := "+"
	for _, w := range widths {
		sep += strings.Repeat("-", w+2) + "+"
	}

	fmt.Fprintln(t.writer, sep)
	fmt.Fprint(t.writer, "|")
	for i, h := range t.headers {
		headerColor.Fprintf(t.writer, " %-*s ", widths[i], h)
		fmt.Fprint(t.writer, "|")
	}
	fmt.Fprintln(t.writer)
	fmt.Fprintln(t.writer, sep)

	for _, row := range t.rows {
		fmt.Fprint(t.writer, "|")
		for i, val := range row {
			if i < len(widths) {
				fmt.Fprintf(t.writer, " %-*s ", widths[i], val)
			}
			fmt.Fprint(t.writer, "|")
		}
		fmt.Fprintln(t.writer)
	}
	fmt.Fprintln(t.writer, sep)
}

// StatusColor returns the appropriate color function for a status string.
func StatusColor(status string) *color.Color {
	switch strings.ToLower(status) {
	case "ready", "running", "healthy", "true":
		return color.New(color.FgGreen)
	case "notready", "pending", "warning", "false":
		return color.New(color.FgYellow)
	case "failed", "crashloopbackoff", "error", "unhealthy":
		return color.New(color.FgRed)
	default:
		return color.New(color.Reset)
	}
}

// PrintHeader prints a styled section header.
func PrintHeader(w io.Writer, title string) {
	bold := color.New(color.FgWhite, color.Bold)
	fmt.Fprintln(w)
	bold.Fprintf(w, "=== %s ===\n", title)
	fmt.Fprintln(w)
}
