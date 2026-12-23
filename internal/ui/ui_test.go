package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

func TestTableTruncatesByDisplayWidth(t *testing.T) {
	for _, output := range []string{
		strings.Repeat("x", 50),
		strings.Repeat("界", 21),
		strings.Repeat("👍🏽", 30),
	} {
		table := RenderTable([]string{"Job", "Output"}, [][]string{{"作業", output}}, []int{8, 38})
		row := strings.Split(table, "\n")[3]
		if !utf8.ValidString(row) || !strings.Contains(row, "…") || lipgloss.Width(row) != 51 {
			t.Errorf("expected a valid, truncated 51-column row, got %q", row)
		}
	}
	if got := Truncate("line\r\n\x1b[31mred\x1b[0m\t\xff", 20); got != "line red �" {
		t.Errorf("unexpected plain text %q", got)
	}
	if got := Truncate("éééééé", 4); got != "ééé…" {
		t.Errorf("unexpected truncation %q", got)
	}
}
