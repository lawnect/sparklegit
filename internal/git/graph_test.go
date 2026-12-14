package git

import (
	"strings"
	"testing"
)

func cellsString(cells []GraphCell) string {
	var b strings.Builder
	for _, c := range cells {
		b.WriteString(c.Char)
	}
	return b.String()
}

func TestBuildGraphEmpty(t *testing.T) {
	if rows := BuildGraph(nil); len(rows) != 0 {
		t.Fatalf("expected 0 rows for nil input, got %d", len(rows))
	}
	if rows := BuildGraph([]Commit{}); len(rows) != 0 {
		t.Fatalf("expected 0 rows for empty input, got %d", len(rows))
	}
}

func TestBuildGraphLinear(t *testing.T) {
	commits := []Commit{
		{
			Hash:    "c3",
			Parents: []string{"c2"},
			Refs:    []Ref{{Name: "main", FullName: "refs/heads/main", Type: "branch", IsHead: true}},
		},
		{Hash: "c2", Parents: []string{"c1"}},
		{Hash: "c1", Parents: nil},
	}

	rows := BuildGraph(commits)
	if len(rows) != len(commits) {
		t.Fatalf("expected %d rows, got %d", len(commits), len(rows))
	}

	baseColor := rows[0].ColorIdx

	// Row 0: pushed HEAD tip start ┬ with │ connector below
	if got := cellsString(rows[0].Cells); got != "┬" {
		t.Errorf("row 0 Cells = %q, want %q", got, "┬")
	}
	if got := cellsString(rows[0].ConnectorCells); got != "│" {
		t.Errorf("row 0 ConnectorCells = %q, want %q", got, "│")
	}
	if rows[0].ConnectorCells[0].ColorIdx != baseColor {
		t.Errorf("row 0 ConnectorCells color = %d, want %d", rows[0].ConnectorCells[0].ColorIdx, baseColor)
	}

	// Row 1: pushed normal commit │ with │ connector below
	if got := cellsString(rows[1].Cells); got != "│" {
		t.Errorf("row 1 Cells = %q, want %q", got, "│")
	}
	if got := cellsString(rows[1].ConnectorCells); got != "│" {
		t.Errorf("row 1 ConnectorCells = %q, want %q", got, "│")
	}
	if rows[1].ColorIdx != baseColor {
		t.Errorf("row 1 ColorIdx = %d, want %d", rows[1].ColorIdx, baseColor)
	}

	// Row 2: pushed root commit ┴ with no dangling │ below
	if got := cellsString(rows[2].Cells); got != "┴" {
		t.Errorf("row 2 Cells = %q, want %q", got, "┴")
	}
	if got := cellsString(rows[2].ConnectorCells); got != " " {
		t.Errorf("row 2 ConnectorCells = %q, want %q (no dangling line below root)", got, " ")
	}
}

func TestBuildGraphBranchAndMerge(t *testing.T) {
	// c4 (merge of c3 and f1)
	// ├─╮
	// │ f1 (parent c1)
	// │ │
	// c3 (parent c2)
	// │ │
	// c2 (parent c1)
	// ├─╯
	// c1 (root)
	commits := []Commit{
		{Hash: "c4", Parents: []string{"c3", "f1"}},
		{Hash: "f1", Parents: []string{"c1"}},
		{Hash: "c3", Parents: []string{"c2"}},
		{Hash: "c2", Parents: []string{"c1"}},
		{Hash: "c1", Parents: nil},
	}

	rows := BuildGraph(commits)
	if len(rows) != len(commits) {
		t.Fatalf("expected %d rows, got %d", len(commits), len(rows))
	}

	wantCells := []string{
		"┬  ",
		"│ │",
		"│ │",
		"│ │",
		"┴",
	}
	wantConnectors := []string{
		"├─╮",
		"│ │",
		"│ │",
		"├─╯",
		" ",
	}
	wantNodeCols := []int{0, 1, 0, 0, 0}

	for i, r := range rows {
		if len(r.Cells) != len(r.ConnectorCells) {
			t.Errorf("row %d: len(Cells)=%d != len(ConnectorCells)=%d", i, len(r.Cells), len(r.ConnectorCells))
		}
		if r.NodeCol != wantNodeCols[i] {
			t.Errorf("row %d: NodeCol = %d, want %d", i, r.NodeCol, wantNodeCols[i])
		}
		if got := cellsString(r.Cells); got != wantCells[i] {
			t.Errorf("row %d Cells = %q, want %q", i, got, wantCells[i])
		}
		if got := cellsString(r.ConnectorCells); got != wantConnectors[i] {
			t.Errorf("row %d ConnectorCells = %q, want %q", i, got, wantConnectors[i])
		}
	}

	// Main lane and feature lane should have distinct colors.
	if rows[0].Cells[0].ColorIdx == rows[1].Cells[2].ColorIdx {
		t.Errorf("expected distinct colors for main and feature lanes, both got %d", rows[0].Cells[0].ColorIdx)
	}
}

func TestBuildGraphOctopusAndMultiBranch(t *testing.T) {
	// Octopus merge m1 with 3 parents: a1, b1, c1, all sharing root r0
	commits := []Commit{
		{Hash: "m1", Parents: []string{"a1", "b1", "c1"}},
		{Hash: "c1", Parents: []string{"r0"}},
		{Hash: "b1", Parents: []string{"r0"}},
		{Hash: "a1", Parents: []string{"r0"}},
		{Hash: "r0", Parents: nil},
	}

	rows := BuildGraph(commits)
	if len(rows) != len(commits) {
		t.Fatalf("expected %d rows, got %d", len(commits), len(rows))
	}

	wantCells := []string{
		"┬    ",
		"│ │ │",
		"│ │ │",
		"│ │ │",
		"┴",
	}
	wantConnectors := []string{
		"├─┬─╮",
		"│ │ │",
		"│ │ │",
		"├─┴─╯",
		" ",
	}

	for i, r := range rows {
		if got := cellsString(r.Cells); got != wantCells[i] {
			t.Errorf("row %d Cells = %q, want %q", i, got, wantCells[i])
		}
		if got := cellsString(r.ConnectorCells); got != wantConnectors[i] {
			t.Errorf("row %d ConnectorCells = %q, want %q", i, got, wantConnectors[i])
		}
		if r.ColorIdx < 0 || r.ColorIdx >= graphColorPaletteSize {
			t.Errorf("row %d: ColorIdx out of range: %d", i, r.ColorIdx)
		}
		for j, cell := range r.Cells {
			if cell.ColorIdx < 0 || cell.ColorIdx >= graphColorPaletteSize {
				t.Errorf("row %d col %d: ColorIdx out of range: %d", i, j, cell.ColorIdx)
			}
		}
		for j, cell := range r.ConnectorCells {
			if cell.ColorIdx < 0 || cell.ColorIdx >= graphColorPaletteSize {
				t.Errorf("row %d connector col %d: ColorIdx out of range: %d", i, j, cell.ColorIdx)
			}
		}
	}
}

func TestBuildGraphTruncatedHistory(t *testing.T) {
	// Parents "missing1", "missing2", "missing3" never appear in the commit slice;
	// missing parents must NOT spawn runaway ghost lanes.
	commits := []Commit{
		{Hash: "head", Parents: []string{"missing1", "missing2"}},
		{Hash: "otherTip", Parents: []string{"missing3"}},
		{Hash: "remoteOnly", Parents: []string{"missing4"}, RemoteOnly: true},
	}

	rows := BuildGraph(commits)
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(rows))
	}
	for i, r := range rows {
		if r.NodeCol != 0 {
			t.Errorf("row %d NodeCol = %d, want 0 (no runaway ghost lanes)", i, r.NodeCol)
		}
		if got := cellsString(r.ConnectorCells); got != " " {
			t.Errorf("row %d ConnectorCells = %q, want %q", i, got, " ")
		}
	}
	if got := cellsString(rows[0].Cells); got != "●" {
		t.Errorf("isolated commit row 0 Cells = %q, want %q", got, "●")
	}
	if got := cellsString(rows[1].Cells); got != "●" {
		t.Errorf("isolated commit row 1 Cells = %q, want %q", got, "●")
	}
	if got := cellsString(rows[2].Cells); got != "↓" {
		t.Errorf("remoteOnly row 2 Cells = %q, want %q", got, "↓")
	}
}

func TestBuildGraphUnpushedDots(t *testing.T) {
	commits := []Commit{
		{
			Hash:     "u2",
			Parents:  []string{"u1"},
			Unpushed: true,
			Refs:     []Ref{{Name: "main", FullName: "refs/heads/main", Type: "branch", IsHead: true}},
		},
		{Hash: "u1", Parents: []string{"p0"}, Unpushed: true},
		{Hash: "p0", Parents: nil, Unpushed: false},
	}

	rows := BuildGraph(commits)
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(rows))
	}
	if got := cellsString(rows[0].Cells); got != "↑" {
		t.Errorf("unpushed HEAD row 0 Cells = %q, want %q", got, "↑")
	}
	if got := cellsString(rows[1].Cells); got != "↑" {
		t.Errorf("unpushed row 1 Cells = %q, want %q", got, "↑")
	}
	if got := cellsString(rows[2].Cells); got != "┴" {
		t.Errorf("pushed root row 2 Cells = %q, want %q", got, "┴")
	}
}

func TestBuildGraphCompactsEmptyLaneHoles(t *testing.T) {
	// Open 10 parallel branches from merge commit "m":
	// lane 0: main1 -> main0
	// lanes 1..8: b1..b8 -> base -> main0 (all 8 converge into base, leaving 7 empty holes)
	// lane 9: r1 -> r2 -> r3 -> r4 -> r5 -> main0 (rightmost branch continues for 5 commits)
	commits := []Commit{
		{Hash: "m", Parents: []string{"main1", "b1", "b2", "b3", "b4", "b5", "b6", "b7", "b8", "r1"}},
		{Hash: "b1", Parents: []string{"base"}},
		{Hash: "b2", Parents: []string{"base"}},
		{Hash: "b3", Parents: []string{"base"}},
		{Hash: "b4", Parents: []string{"base"}},
		{Hash: "b5", Parents: []string{"base"}},
		{Hash: "b6", Parents: []string{"base"}},
		{Hash: "b7", Parents: []string{"base"}},
		{Hash: "b8", Parents: []string{"base"}},
		{Hash: "base", Parents: []string{"main0"}},
		{Hash: "r1", Parents: []string{"r2"}},
		{Hash: "r2", Parents: []string{"r3"}},
		{Hash: "r3", Parents: []string{"r4"}},
		{Hash: "r4", Parents: []string{"r5"}},
		{Hash: "r5", Parents: []string{"main0"}},
		{Hash: "main1", Parents: []string{"main0"}},
		{Hash: "main0", Parents: nil},
	}

	rows := BuildGraph(commits)
	if len(rows) != len(commits) {
		t.Fatalf("expected %d rows, got %d", len(commits), len(rows))
	}

	validBox := map[string]bool{
		" ": true, "│": true, "─": true,
		"╭": true, "╮": true, "╰": true, "╯": true,
		"├": true, "┤": true, "┬": true, "┴": true, "┼": true,
		"●": true, "↑": true, "↓": true,
	}
	for i, r := range rows {
		if len(r.Cells) != len(r.ConnectorCells) {
			t.Fatalf("row %d: len(Cells)=%d != len(ConnectorCells)=%d", i, len(r.Cells), len(r.ConnectorCells))
		}
		for j, cell := range r.Cells {
			if !validBox[cell.Char] {
				t.Errorf("row %d cell %d: invalid glyph %q", i, j, cell.Char)
			}
			if cell.ColorIdx < 0 || cell.ColorIdx >= graphColorPaletteSize {
				t.Errorf("row %d cell %d: ColorIdx out of range: %d", i, j, cell.ColorIdx)
			}
		}
		for j, cell := range r.ConnectorCells {
			if !validBox[cell.Char] {
				t.Errorf("row %d connector %d: invalid glyph %q", i, j, cell.Char)
			}
			if cell.ColorIdx < 0 || cell.ColorIdx >= graphColorPaletteSize {
				t.Errorf("row %d connector %d: ColorIdx out of range: %d", i, j, cell.ColorIdx)
			}
		}
	}

	// Row 9 ("base") should compact lane 9 leftward into lane 2 with a smooth ╭───╯ elbow.
	baseConn := cellsString(rows[9].ConnectorCells)
	if !strings.Contains(baseConn, "╭") || !strings.Contains(baseConn, "─") || !strings.Contains(baseConn, "╯") {
		t.Errorf("row 9 (base) ConnectorCells = %q, expected compaction elbow ╭─...─╯", baseConn)
	}

	// Continuing commits r1..r5 (rows 10..14) must render compactly in <= 6 cells (no blank hole gap).
	for i := 10; i <= 14; i++ {
		if len(rows[i].Cells) > 6 {
			t.Errorf("row %d (%s) len(Cells) = %d (%q), want <= 6 after compaction",
				i, commits[i].Hash, len(rows[i].Cells), cellsString(rows[i].Cells))
		}
		if rows[i].NodeCol != 2 {
			t.Errorf("row %d (%s) NodeCol = %d, want 2 after compaction", i, commits[i].Hash, rows[i].NodeCol)
		}
	}
}
