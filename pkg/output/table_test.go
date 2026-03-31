package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fatih/color"
)

func init() {
	// Disable color output in tests for predictable assertions.
	color.NoColor = true
}

func TestNewTable(t *testing.T) {
	var buf bytes.Buffer
	table := NewTable(&buf, "NAME", "STATUS")
	if table == nil {
		t.Fatal("expected non-nil table")
	}
	if len(table.headers) != 2 {
		t.Fatalf("expected 2 headers, got %d", len(table.headers))
	}
}

func TestTableRenderEmpty(t *testing.T) {
	var buf bytes.Buffer
	table := NewTable(&buf)
	table.Render()
	if buf.Len() != 0 {
		t.Fatalf("expected empty output for no headers, got %q", buf.String())
	}
}

func TestTableRenderWithRows(t *testing.T) {
	var buf bytes.Buffer
	table := NewTable(&buf, "NAME", "AGE")
	table.AddRow("node-1", "5d")
	table.AddRow("node-2", "10d")
	table.Render()

	out := buf.String()
	if !strings.Contains(out, "NAME") {
		t.Error("expected header NAME in output")
	}
	if !strings.Contains(out, "node-1") {
		t.Error("expected row node-1 in output")
	}
	if !strings.Contains(out, "node-2") {
		t.Error("expected row node-2 in output")
	}
	// Verify table structure has separators
	if !strings.Contains(out, "+") {
		t.Error("expected table separators in output")
	}
}

func TestTableColumnAlignment(t *testing.T) {
	var buf bytes.Buffer
	table := NewTable(&buf, "A", "B")
	table.AddRow("short", "longvalue12345")
	table.Render()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	// All separator lines should have the same length
	if len(lines) < 3 {
		t.Fatalf("expected at least 3 lines, got %d", len(lines))
	}
	sepLen := len(lines[0])
	if len(lines[2]) != sepLen {
		t.Errorf("separator lines have different lengths: %d vs %d", sepLen, len(lines[2]))
	}
}

func TestStatusColor(t *testing.T) {
	tests := []struct {
		status string
		expect string
	}{
		{"Ready", "green"},
		{"Running", "green"},
		{"NotReady", "yellow"},
		{"Pending", "yellow"},
		{"Failed", "red"},
		{"CrashLoopBackOff", "red"},
		{"unknown-status", "reset"},
	}

	for _, tt := range tests {
		c := StatusColor(tt.status)
		if c == nil {
			t.Errorf("StatusColor(%q) returned nil", tt.status)
		}
	}
}

func TestPrintHeader(t *testing.T) {
	var buf bytes.Buffer
	PrintHeader(&buf, "Test Section")
	out := buf.String()
	if !strings.Contains(out, "Test Section") {
		t.Error("expected section title in output")
	}
	if !strings.Contains(out, "===") {
		t.Error("expected === delimiters in output")
	}
}
