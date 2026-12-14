package git

// GraphCell represents a single character cell in the commit graph.
type GraphCell struct {
	Char     string
	ColorIdx int
}

// GraphRow holds the rendered graph cells for one commit row and the
// connector row directly beneath it. Both slices share the same 2-char-per-lane
// grid (even indices 0, 2, 4, ... are lane columns; odd indices 1, 3, 5, ...
// are horizontal bridge columns).
type GraphRow struct {
	Cells          []GraphCell
	ConnectorCells []GraphCell
	NodeCol        int
	ColorIdx       int
}

const graphColorPaletteSize = 8

type graphLane struct {
	hash     string
	colorIdx int
}

type cellConn struct {
	up       bool
	down     bool
	left     bool
	right    bool
	colorIdx int
	hasColor bool
}

// BuildGraph computes a multi-lane Unicode commit graph for a
// topologically ordered slice of commits (newest first).
func BuildGraph(commits []Commit) []GraphRow {
	if len(commits) == 0 {
		return []GraphRow{}
	}

	rows := make([]GraphRow, len(commits))
	present := make(map[string]bool, len(commits))
	for _, c := range commits {
		if c.Hash != "" {
			present[c.Hash] = true
		}
	}
	lanes := make([]graphLane, 0, 8)
	nextColor := 0

	allocColor := func() int {
		c := nextColor % graphColorPaletteSize
		nextColor++
		return c
	}

	for rowIdx, commit := range commits {
		// 1. Locate active lane(s) expecting this commit.
		nodeLane := -1
		var nodeColor int
		for i, l := range lanes {
			if l.hash == commit.Hash && l.hash != "" {
				nodeLane = i
				nodeColor = l.colorIdx
				break
			}
		}

		hasIncoming := nodeLane != -1
		if !hasIncoming {
			nodeColor = allocColor()
			nodeLane = firstEmptyLane(lanes)
			if nodeLane == -1 {
				nodeLane = len(lanes)
				lanes = append(lanes, graphLane{hash: commit.Hash, colorIdx: nodeColor})
			} else {
				lanes[nodeLane] = graphLane{hash: commit.Hash, colorIdx: nodeColor}
			}
		}

		// Snapshot lanes before updating for parents.
		prevLanes := make([]graphLane, len(lanes))
		copy(prevLanes, lanes)

		// 2. Build nextLanes for the transition below this commit.
		nextLanes := make([]graphLane, len(lanes))
		copy(nextLanes, lanes)

		type branchTarget struct {
			lane     int
			colorIdx int
		}
		branchTargets := make([]branchTarget, 0)

		visibleParents := make([]string, 0, len(commit.Parents))
		for _, p := range commit.Parents {
			if present[p] {
				visibleParents = append(visibleParents, p)
			}
		}

		if len(visibleParents) == 0 {
			// Root commit or truncated/filtered parent: lane terminates here.
			nextLanes[nodeLane] = graphLane{}
		} else {
			// First visible parent continues down the same lane with the same color.
			nextLanes[nodeLane] = graphLane{
				hash:     visibleParents[0],
				colorIdx: nodeColor,
			}

			// Additional visible parents (merge commits) connect to an existing lane
			// tracking that parent or allocate a new lane.
			for _, parentHash := range visibleParents[1:] {
				existing := findLaneByHash(nextLanes, parentHash)
				if existing != -1 {
					branchTargets = append(branchTargets, branchTarget{
						lane:     existing,
						colorIdx: nextLanes[existing].colorIdx,
					})
					continue
				}

				laneIdx := firstEmptyLane(nextLanes)
				color := allocColor()
				if laneIdx == -1 {
					laneIdx = len(nextLanes)
					nextLanes = append(nextLanes, graphLane{hash: parentHash, colorIdx: color})
				} else {
					nextLanes[laneIdx] = graphLane{hash: parentHash, colorIdx: color}
				}
				branchTargets = append(branchTargets, branchTarget{
					lane:     laneIdx,
					colorIdx: color,
				})
			}
		}

		// 3. Look ahead to the next commit to detect lanes that converge into it.
		convergeTarget := -1
		convergeLanes := make([]int, 0)
		convergeSet := make(map[int]bool)
		if rowIdx+1 < len(commits) {
			nextHash := commits[rowIdx+1].Hash
			matches := make([]int, 0, 2)
			for i, l := range nextLanes {
				if l.hash == nextHash && l.hash != "" {
					matches = append(matches, i)
				}
			}
			if len(matches) > 1 {
				convergeTarget = matches[0]
				convergeLanes = matches[1:]
				for _, cl := range convergeLanes {
					convergeSet[cl] = true
				}
			}
		}

		// Compact internal empty lane holes leftward when no merge branch-outs
		// or convergences share this connector row, so active lanes stay contiguous
		// without overlapping crossings.
		type laneShift struct {
			fromLane int
			toLane   int
			colorIdx int
		}
		var shifts []laneShift
		var shiftedFromSet map[int]bool
		var compactedLanes []graphLane
		canCompact := len(branchTargets) == 0 && len(convergeLanes) == 0
		if canCompact {
			compactedLanes = make([]graphLane, 0, len(nextLanes))
			for i, l := range nextLanes {
				if l.hash == "" {
					continue
				}
				toLane := len(compactedLanes)
				compactedLanes = append(compactedLanes, l)
				if toLane < i {
					if shiftedFromSet == nil {
						shiftedFromSet = make(map[int]bool)
					}
					shiftedFromSet[i] = true
					shifts = append(shifts, laneShift{
						fromLane: i,
						toLane:   toLane,
						colorIdx: l.colorIdx,
					})
				}
			}
		}

		// 4. Determine shared 2-char-per-lane grid width for Cells and ConnectorCells.
		numLanes := len(prevLanes)
		if len(nextLanes) > numLanes {
			numLanes = len(nextLanes)
		}
		if nodeLane+1 > numLanes {
			numLanes = nodeLane + 1
		}
		gridWidth := numLanes*2 - 1
		if gridWidth < 1 {
			gridWidth = 1
		}

		// 5. Render commit node row (Cells).
		cells := make([]GraphCell, gridWidth)
		for i := range cells {
			cells[i] = GraphCell{Char: " ", ColorIdx: 0}
		}
		for i := 0; i < len(prevLanes); i++ {
			if i == nodeLane || prevLanes[i].hash == "" {
				continue
			}
			cells[i*2] = GraphCell{Char: "│", ColorIdx: prevLanes[i].colorIdx}
		}
		cells[nodeLane*2] = GraphCell{
			Char:     commitNodeGlyph(commit, hasIncoming, len(visibleParents) > 0),
			ColorIdx: nodeColor,
		}

		// 6. Render connector row below this commit (ConnectorCells).
		conns := make([]cellConn, gridWidth)
		passThrough := make(map[int]bool)

		for i := 0; i < len(nextLanes); i++ {
			if nextLanes[i].hash == "" {
				continue
			}
			col := i * 2
			fromAbove := (i == nodeLane && len(visibleParents) > 0) ||
				(i < len(prevLanes) && prevLanes[i].hash != "")
			if fromAbove {
				conns[col].up = true
			}
			if !convergeSet[i] && !shiftedFromSet[i] {
				conns[col].down = true
			}
			conns[col].colorIdx = nextLanes[i].colorIdx
			conns[col].hasColor = true

			if i != nodeLane && fromAbove && !convergeSet[i] && !shiftedFromSet[i] {
				passThrough[i] = true
			}
		}

		branchTargetSet := make(map[int]bool, len(branchTargets))
		for _, bt := range branchTargets {
			branchTargetSet[bt.lane] = true
		}

		// Draw merge branch-out connectors from nodeLane to each secondary parent lane.
		for _, bt := range branchTargets {
			if bt.lane == nodeLane {
				continue
			}
			srcCol := nodeLane * 2
			dstCol := bt.lane * 2
			conns[dstCol].down = true
			if !conns[dstCol].hasColor {
				conns[dstCol].colorIdx = bt.colorIdx
				conns[dstCol].hasColor = true
			}

			if dstCol > srcCol {
				conns[srcCol].right = true
				conns[dstCol].left = true
				for x := srcCol + 1; x < dstCol; x++ {
					if x%2 == 1 {
						conns[x].left = true
						conns[x].right = true
						if !conns[x].hasColor {
							conns[x].colorIdx = bt.colorIdx
							conns[x].hasColor = true
						}
					} else {
						laneIdx := x / 2
						if !passThrough[laneIdx] || branchTargetSet[laneIdx] {
							conns[x].left = true
							conns[x].right = true
							if !conns[x].hasColor {
								conns[x].colorIdx = bt.colorIdx
								conns[x].hasColor = true
							}
						}
					}
				}
			} else {
				conns[srcCol].left = true
				conns[dstCol].right = true
				for x := dstCol + 1; x < srcCol; x++ {
					if x%2 == 1 {
						conns[x].left = true
						conns[x].right = true
						if !conns[x].hasColor {
							conns[x].colorIdx = bt.colorIdx
							conns[x].hasColor = true
						}
					} else {
						laneIdx := x / 2
						if !passThrough[laneIdx] || branchTargetSet[laneIdx] {
							conns[x].left = true
							conns[x].right = true
							if !conns[x].hasColor {
								conns[x].colorIdx = bt.colorIdx
								conns[x].hasColor = true
							}
						}
					}
				}
			}
		}

		// Draw convergence connectors into convergeTarget for lanes merging at nextCommit.
		if convergeTarget != -1 {
			dstCol := convergeTarget * 2
			conns[dstCol].down = true
			for _, cl := range convergeLanes {
				srcCol := cl * 2
				clColor := nextLanes[cl].colorIdx
				conns[srcCol].up = true
				conns[srcCol].down = false
				conns[srcCol].left = true
				conns[srcCol].colorIdx = clColor
				conns[srcCol].hasColor = true
				conns[dstCol].right = true

				for x := dstCol + 1; x < srcCol; x++ {
					if x%2 == 1 {
						conns[x].left = true
						conns[x].right = true
						if !conns[x].hasColor {
							conns[x].colorIdx = clColor
							conns[x].hasColor = true
						}
					} else {
						laneIdx := x / 2
						if !passThrough[laneIdx] || convergeSet[laneIdx] {
							conns[x].left = true
							conns[x].right = true
							if !conns[x].hasColor {
								conns[x].colorIdx = clColor
								conns[x].hasColor = true
							}
						}
					}
				}
			}
		}

		// Draw leftward compaction connectors for active lanes shifting across empty holes.
		for _, s := range shifts {
			fromCol := s.fromLane * 2
			toCol := s.toLane * 2
			conns[fromCol].up = true
			conns[fromCol].left = true
			conns[toCol].down = true
			conns[toCol].right = true
			if !conns[toCol].hasColor {
				conns[toCol].colorIdx = s.colorIdx
				conns[toCol].hasColor = true
			}
			for x := toCol + 1; x < fromCol; x++ {
				conns[x].left = true
				conns[x].right = true
				if !conns[x].hasColor {
					conns[x].colorIdx = s.colorIdx
					conns[x].hasColor = true
				}
			}
		}

		connectorCells := make([]GraphCell, gridWidth)
		for i, c := range conns {
			ch := boxChar(c.up, c.down, c.left, c.right)
			color := 0
			if ch != " " {
				color = c.colorIdx
			}
			connectorCells[i] = GraphCell{Char: ch, ColorIdx: color}
		}

		rows[rowIdx] = GraphRow{
			Cells:          cells,
			ConnectorCells: connectorCells,
			NodeCol:        nodeLane,
			ColorIdx:       nodeColor,
		}

		// 7. Clear converged lanes and compact/trim empty lanes for the next row.
		for _, cl := range convergeLanes {
			nextLanes[cl] = graphLane{}
		}
		if canCompact {
			lanes = compactedLanes
		} else {
			lanes = trimTrailingEmptyLanes(nextLanes)
		}
	}

	return rows
}

func commitNodeGlyph(c Commit, hasIncoming, hasOutgoing bool) string {
	if c.Unpushed {
		return "↑"
	}
	if c.RemoteOnly {
		return "↓"
	}
	switch {
	case !hasIncoming && !hasOutgoing:
		return "●"
	case !hasIncoming && hasOutgoing:
		return "┬"
	case hasIncoming && !hasOutgoing:
		return "┴"
	default:
		return "│"
	}
}

func boxChar(up, down, left, right bool) string {
	switch {
	case up && down && left && right:
		return "┼"
	case up && down && right:
		return "├"
	case up && down && left:
		return "┤"
	case down && left && right:
		return "┬"
	case up && left && right:
		return "┴"
	case down && right:
		return "╭"
	case down && left:
		return "╮"
	case up && right:
		return "╰"
	case up && left:
		return "╯"
	case up && down:
		return "│"
	case left && right:
		return "─"
	case up || down:
		return "│"
	case left || right:
		return "─"
	default:
		return " "
	}
}

func firstEmptyLane(lanes []graphLane) int {
	for i, l := range lanes {
		if l.hash == "" {
			return i
		}
	}
	return -1
}

func findLaneByHash(lanes []graphLane, hash string) int {
	if hash == "" {
		return -1
	}
	for i, l := range lanes {
		if l.hash == hash {
			return i
		}
	}
	return -1
}

func trimTrailingEmptyLanes(lanes []graphLane) []graphLane {
	end := len(lanes)
	for end > 0 && lanes[end-1].hash == "" {
		end--
	}
	return lanes[:end]
}
