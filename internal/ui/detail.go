package ui

import (
	"container/list"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
)

type detailTab int

const (
	DetailTabCommit detailTab = iota
	DetailTabChangedFiles
	DetailTabFileTree
	DetailTabCI
)

type ciRowHit struct {
	RunIdx int
	OpenX1 int
	OpenX2 int
	URL    string
}

type commitTreeNode struct {
	Name     string
	FullPath string
	IsDir    bool
	File     *git.CommitFile
	Children []*commitTreeNode
	childMap map[string]*commitTreeNode
}

type commitTreeFlatItem struct {
	Name     string
	FullPath string
	IsDir    bool
	File     *git.CommitFile
	Depth    int
	Prefix   string
}

type ghLabelHit struct {
	Line  int
	X1    int
	X2    int
	Label string
}

type ghURLBtnHit struct {
	Line int
	X1   int
	X2   int
	URL  string
}

type ghCommitHit struct {
	Line      int
	X1        int
	X2        int
	Hash      string
	ShortHash string
}

type ghStateBadgeHit struct {
	Line int
	X1   int
	X2   int
}

type detailState struct {
	ActiveTab          detailTab
	DiffVP             viewport.Model
	CommitVP           viewport.Model
	FileCursor         int
	TabHits            []hitRegion
	DiffTitle          string
	RawDiff            string
	LastColorizedDiff  string
	LastColorizedWidth int
	LastColorizedWrap  bool
	LastColorizedTheme string
	LastColorizedTrans bool
	RawPreview         string
	PreviewTruncated   bool
	LastPreviewRaw     string
	LastPreviewWidth   int
	LastPreviewWrap    bool
	LastPreviewTheme   string
	LastPreviewTrans   bool
	CommitStatsLineIdx int
	GHFullTitle        string
	GHHeaderState      string
	GHHeaderHits       []hitRegion
	GHLabelHits        []ghLabelHit
	GHStateBadgeHit    *ghStateBadgeHit
	GHOpenURLHit       *ghURLBtnHit
	GHCopyURLHit       *ghURLBtnHit
	GHCommitHits       []ghCommitHit
	GHCommentBtnLine   int
	GHCommentBtnX1     int
	GHCommentBtnX2     int
	GHInlineStartRelY  int
	GHInlineFooterRelY int
	GHInlineCancelHit  hitRegion
	GHInlineSubmitHit  hitRegion
	DetailLineURL      map[int]string
	DetailLineHits     map[int][]mdLineHit
	DetailImageLines   map[int]string
	LastImgClickURL    string
	LastImgClickTime   time.Time

	// CommitVP content cache to avoid re-formatting on every scroll/motion frame
	lastCommitVPValid       bool
	lastCommitVPHash        string
	lastCommitVPWidth       int
	lastCommitVPChecksCount int
	lastCommitVPTheme       string
	lastCommitVPTrans       bool
	lastCommitVPLang        string
	lastCommitVPWordWrap    bool

	// GitHub PR/Issue Detail CommitVP content cache
	lastGHVPValid        bool
	lastGHVPKind         string
	lastGHVPNumber       int
	lastGHVPWidth        int
	lastGHVPImageCount   int
	lastGHVPImgLoading   int
	lastGHVPCommentCount int
	lastGHVPCommitCount  int
	lastGHVPCommentsLoad bool
	lastGHVPTheme        string
	lastGHVPTrans        bool
	lastGHVPLang         string
	lastGHVPWordWrap     bool
	lastGHVPLabelSig     string

	// Interactive hierarchical Commit File Tree (DetailTabFileTree)
	TreeRoot          *commitTreeNode
	TreeExpanded      map[string]bool
	TreeFlat          []commitTreeFlatItem
	TreeCursor        int
	TreeOffset        int
	TreeSnap          bool
	TreeLastClickIdx  int
	TreeLastClickTime time.Time

	// Interactive collapsible Changed-Files Tree (DetailTabChangedFiles)
	ChangedRoot          *commitTreeNode
	ChangedExpanded      map[string]bool
	ChangedFlat          []commitTreeFlatItem
	ChangedCursor        int
	ChangedOffset        int
	ChangedSnap          bool
	ChangedLastClickIdx  int
	ChangedLastClickTime time.Time

	// Commit CI check-runs list (DetailTabCI)
	CICursor        int
	CIOffset        int
	CISnap          bool
	CILastClickIdx  int
	CILastClickTime time.Time
	CIRowHits       []ciRowHit
	CITotalLines    int
}

func newDetailState() detailState {
	diffVP := viewport.New(80, 12)
	commitVP := viewport.New(80, 12)
	return detailState{
		ActiveTab:           DetailTabCommit,
		DiffVP:              diffVP,
		CommitVP:            commitVP,
		CommitStatsLineIdx:  -1,
		GHCommentBtnLine:    -1,
		GHInlineStartRelY:   -1,
		GHInlineFooterRelY:  -1,
		DetailLineURL:       make(map[int]string),
		DetailLineHits:      make(map[int][]mdLineHit),
		DetailImageLines:    make(map[int]string),
		TreeExpanded:        make(map[string]bool),
		TreeLastClickIdx:    -1,
		ChangedExpanded:     make(map[string]bool),
		ChangedLastClickIdx: -1,
		CILastClickIdx:      -1,
	}
}

func (m *App) emptyStateText(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "no_prs":
			return "Pull Request 없음"
		case "no_issues":
			return "이슈 없음"
		case "no_unstaged":
			return "변경된 파일 없음"
		case "no_staged":
			return "스테이지된 파일 없음"
		case "no_diff":
			return "변경 내용 없음"
		case "no_commits":
			return "커밋 없음"
		case "select_commit":
			return "커밋을 선택하세요"
		case "select_issue":
			return "이슈를 선택하세요"
		case "select_pr":
			return "Pull Request를 선택하세요"
		case "no_changed_files":
			return "변경된 파일 없음"
		case "no_tree_files":
			return "파일 없음"
		case "no_ci_runs":
			return "CI 실행 기록 없음"
		case "select_file":
			return "파일을 선택하세요"
		case "no_repo_files":
			return "파일 없음"
		}
	case "ja":
		switch key {
		case "no_prs":
			return "Pull Request なし"
		case "no_issues":
			return "Issue なし"
		case "no_unstaged":
			return "変更されたファイルなし"
		case "no_staged":
			return "ステージ済みファイルなし"
		case "no_diff":
			return "差分なし"
		case "no_commits":
			return "コミットなし"
		case "select_commit":
			return "コミットを選択"
		case "select_issue":
			return "Issue を選択"
		case "select_pr":
			return "Pull Request を選択"
		case "no_changed_files":
			return "変更ファイルなし"
		case "no_tree_files":
			return "ファイルなし"
		case "no_ci_runs":
			return "CI 実行なし"
		case "select_file":
			return "ファイルを選択"
		case "no_repo_files":
			return "ファイルなし"
		}
	case "zh-CN", "zh-TW":
		switch key {
		case "no_prs":
			return "暂无 Pull Request"
		case "no_issues":
			return "暂无议题"
		case "no_unstaged":
			return "没有未暂存的更改"
		case "no_staged":
			return "没有已暂存的更改"
		case "no_diff":
			return "无差异"
		case "no_commits":
			return "暂无提交"
		case "select_commit":
			return "请选择提交"
		case "select_issue":
			return "请选择议题"
		case "select_pr":
			return "请选择 Pull Request"
		case "no_changed_files":
			return "无更改文件"
		case "no_tree_files":
			return "无文件"
		case "no_ci_runs":
			return "暂无 CI 运行记录"
		case "select_file":
			return "请选择文件"
		case "no_repo_files":
			return "暂无文件"
		}
	}
	switch key {
	case "no_prs":
		return "No Pull Requests"
	case "no_issues":
		return "No Issues"
	case "no_unstaged":
		return "No Unstaged Changes"
	case "no_staged":
		return "No Staged Changes"
	case "no_diff":
		return "No Diff"
	case "no_commits":
		return "No Commits"
	case "select_commit":
		return "Select a Commit"
	case "select_issue":
		return "Select an Issue"
	case "select_pr":
		return "Select a Pull Request"
	case "no_changed_files":
		return "No Changed Files"
	case "no_tree_files":
		return "No Files"
	case "no_ci_runs":
		return "No CI Runs"
	case "select_file":
		return "Select a File"
	case "no_repo_files":
		return "No Files"
	default:
		return key
	}
}

func (d *detailState) setDiffContent(title, rawDiff string, width int, wordWrap bool) {
	d.DiffTitle = title
	d.RawDiff = rawDiff
	d.LastColorizedDiff = rawDiff
	d.LastColorizedWidth = width
	d.LastColorizedWrap = wordWrap
	d.LastColorizedTheme = CurrentTheme.Name
	d.LastColorizedTrans = TransparentMode
	d.RawPreview = ""
	d.PreviewTruncated = false
	d.LastPreviewRaw = ""
	d.LastPreviewWidth = 0
	d.DiffVP.SetContent(colorizeDiff(rawDiff, width, wordWrap))
	d.DiffVP.GotoTop()
}

func (d *detailState) setFilePreview(title, rawText, truncMsg string, truncated bool, width int, wordWrap bool) {
	d.DiffTitle = title
	d.RawDiff = ""
	d.LastColorizedDiff = ""
	d.LastColorizedWidth = 0
	d.RawPreview = rawText
	d.PreviewTruncated = truncated
	d.LastPreviewRaw = rawText
	d.LastPreviewWidth = width
	d.LastPreviewWrap = wordWrap
	d.LastPreviewTheme = CurrentTheme.Name
	d.LastPreviewTrans = TransparentMode
	d.DiffVP.SetContent(formatFilePreviewContentForFile(title, rawText, truncMsg, truncated, width, wordWrap))
	d.DiffVP.GotoTop()
}

type treePathItem struct {
	path string
	file *git.CommitFile
}

func buildSortedCommitTree(items []treePathItem) *commitTreeNode {
	root := &commitTreeNode{
		Name:     "",
		IsDir:    true,
		childMap: make(map[string]*commitTreeNode),
	}
	for _, item := range items {
		p := strings.TrimSpace(item.path)
		if p == "" {
			continue
		}
		parts := strings.Split(p, "/")
		cur := root
		var acc strings.Builder
		for i, part := range parts {
			if i > 0 {
				acc.WriteByte('/')
			}
			acc.WriteString(part)
			isDir := i < len(parts)-1
			child, ok := cur.childMap[part]
			if !ok {
				child = &commitTreeNode{
					Name:     part,
					FullPath: acc.String(),
					IsDir:    isDir,
					childMap: make(map[string]*commitTreeNode),
				}
				if !isDir {
					child.File = item.file
				}
				cur.childMap[part] = child
				cur.Children = append(cur.Children, child)
			} else if !isDir && item.file != nil {
				child.File = item.file
			}
			cur = child
		}
	}

	var sortTree func(n *commitTreeNode)
	sortTree = func(n *commitTreeNode) {
		sort.Slice(n.Children, func(i, j int) bool {
			if n.Children[i].IsDir != n.Children[j].IsDir {
				return n.Children[i].IsDir
			}
			return strings.ToLower(n.Children[i].Name) < strings.ToLower(n.Children[j].Name)
		})
		for _, ch := range n.Children {
			if ch.IsDir {
				sortTree(ch)
			}
		}
	}
	sortTree(root)
	return root
}

func flattenSortedCommitTree(root *commitTreeNode, expanded map[string]bool) []commitTreeFlatItem {
	if root == nil {
		return nil
	}
	flat := make([]commitTreeFlatItem, 0, 64)
	var walk func(n *commitTreeNode, indent string, depth int)
	walk = func(n *commitTreeNode, indent string, depth int) {
		for i, ch := range n.Children {
			isLast := i == len(n.Children)-1
			prefix := ""
			nextIndent := ""
			if depth > 0 {
				branch := "├─ "
				nextIndent = indent + "│  "
				if isLast {
					branch = "└─ "
					nextIndent = indent + "   "
				}
				prefix = indent + branch
			}
			flat = append(flat, commitTreeFlatItem{
				Name:     ch.Name,
				FullPath: ch.FullPath,
				IsDir:    ch.IsDir,
				File:     ch.File,
				Depth:    depth,
				Prefix:   prefix,
			})
			if ch.IsDir && expanded[ch.FullPath] {
				walk(ch, nextIndent, depth+1)
			}
		}
	}
	walk(root, "", 0)
	return flat
}

func (d *detailState) setFileTree(files []string, _ string) {
	items := make([]treePathItem, 0, len(files))
	for _, p := range files {
		items = append(items, treePathItem{path: p})
	}
	root := buildSortedCommitTree(items)
	d.TreeRoot = root
	d.TreeExpanded = make(map[string]bool)
	if len(root.Children) <= 6 {
		for _, ch := range root.Children {
			if ch.IsDir {
				d.TreeExpanded[ch.FullPath] = true
			}
		}
	}
	d.TreeCursor = 0
	d.TreeOffset = 0
	d.rebuildFlatTree()
}

func (d *detailState) rebuildFlatTree() {
	d.TreeFlat = flattenSortedCommitTree(d.TreeRoot, d.TreeExpanded)
	if len(d.TreeFlat) == 0 {
		d.TreeCursor = 0
	} else {
		d.TreeCursor = clamp(d.TreeCursor, 0, len(d.TreeFlat)-1)
	}
}

func (d *detailState) selectedTreeItem() *commitTreeFlatItem {
	if len(d.TreeFlat) == 0 {
		return nil
	}
	idx := clamp(d.TreeCursor, 0, len(d.TreeFlat)-1)
	return &d.TreeFlat[idx]
}

func (d *detailState) setCommitFiles(files []git.CommitFile) {
	items := make([]treePathItem, 0, len(files))
	for i := range files {
		cf := files[i]
		items = append(items, treePathItem{path: cf.Path, file: &cf})
	}
	root := buildSortedCommitTree(items)
	d.ChangedRoot = root
	d.ChangedExpanded = make(map[string]bool)
	// Auto-expand all folders by default for commits with <= 100 files; keep huge commits collapsed.
	if len(files) <= 100 {
		var expandAll func(n *commitTreeNode)
		expandAll = func(n *commitTreeNode) {
			for _, ch := range n.Children {
				if ch.IsDir {
					d.ChangedExpanded[ch.FullPath] = true
					expandAll(ch)
				}
			}
		}
		expandAll(root)
	}
	d.ChangedCursor = 0
	d.ChangedOffset = 0
	d.rebuildChangedFlat()
}

func (d *detailState) rebuildChangedFlat() {
	d.ChangedFlat = flattenSortedCommitTree(d.ChangedRoot, d.ChangedExpanded)
	if len(d.ChangedFlat) == 0 {
		d.ChangedCursor = 0
	} else {
		d.ChangedCursor = clamp(d.ChangedCursor, 0, len(d.ChangedFlat)-1)
	}
}

func (m *App) commitDiffFilesOrdered() []string {
	if m.detail.ChangedRoot != nil {
		var out []string
		var walk func(n *commitTreeNode)
		walk = func(n *commitTreeNode) {
			for _, ch := range n.Children {
				if ch.IsDir {
					walk(ch)
				} else if ch.FullPath != "" {
					out = append(out, ch.FullPath)
				}
			}
		}
		walk(m.detail.ChangedRoot)
		if len(out) > 0 {
			return out
		}
	}
	if len(m.commitFiles) == 0 {
		return nil
	}
	out := make([]string, 0, len(m.commitFiles))
	for _, f := range m.commitFiles {
		if f.Path != "" {
			out = append(out, f.Path)
		}
	}
	return out
}

func (d *detailState) selectedChangedItem() *commitTreeFlatItem {
	if len(d.ChangedFlat) == 0 {
		return nil
	}
	idx := clamp(d.ChangedCursor, 0, len(d.ChangedFlat)-1)
	return &d.ChangedFlat[idx]
}

const (
	maxColorizeDiffBytes = 512 * 1024
	maxColorizeDiffLines = 10000
	maxColorizeLineBytes = 8192
	colorizeDiffCacheMax = 8
	diffSpaces128        = "                                                                                                                                "
)

type colorizeDiffCacheKey struct {
	rawHash      uint64
	rawLen       int
	width        int
	wordWrap     bool
	themeName    string
	bgHex        string
	addBgHex     string
	delBgHex     string
	hunkBgHex    string
	transparent  bool
	colorProfile any
}

type colorizeDiffCacheEntry struct {
	key      colorizeDiffCacheKey
	raw      string
	rendered string
}

var (
	colorizeDiffCacheMu    sync.Mutex
	colorizeDiffCacheLRU   = list.New()
	colorizeDiffCacheIndex = make(map[colorizeDiffCacheKey]*list.Element, colorizeDiffCacheMax)
)

type diffStyleAffix struct {
	style  lipgloss.Style
	prefix string
	suffix string
	ok     bool
}

func makeDiffStyleAffix(st lipgloss.Style) diffStyleAffix {
	probe := st.Render("X")
	if idx := strings.IndexByte(probe, 'X'); idx >= 0 {
		return diffStyleAffix{
			style:  st,
			prefix: probe[:idx],
			suffix: probe[idx+1:],
			ok:     true,
		}
	}
	return diffStyleAffix{style: st}
}

func writeDiffSpaces(out *strings.Builder, n int) {
	for n > 0 {
		chunk := n
		if chunk > len(diffSpaces128) {
			chunk = len(diffSpaces128)
		}
		out.WriteString(diffSpaces128[:chunk])
		n -= chunk
	}
}

func plainDisplayWidth(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			return runewidth.StringWidth(s)
		}
	}
	return len(s)
}

func getColorizeDiffCache(key colorizeDiffCacheKey, raw string) (string, bool) {
	colorizeDiffCacheMu.Lock()
	defer colorizeDiffCacheMu.Unlock()
	if elem, ok := colorizeDiffCacheIndex[key]; ok {
		entry := elem.Value.(*colorizeDiffCacheEntry)
		if entry.raw == raw {
			colorizeDiffCacheLRU.MoveToFront(elem)
			return entry.rendered, true
		}
	}
	return "", false
}

func putColorizeDiffCache(key colorizeDiffCacheKey, raw, rendered string) {
	colorizeDiffCacheMu.Lock()
	defer colorizeDiffCacheMu.Unlock()
	if elem, ok := colorizeDiffCacheIndex[key]; ok {
		colorizeDiffCacheLRU.MoveToFront(elem)
		entry := elem.Value.(*colorizeDiffCacheEntry)
		entry.raw = raw
		entry.rendered = rendered
		return
	}
	if colorizeDiffCacheLRU.Len() >= colorizeDiffCacheMax {
		if oldest := colorizeDiffCacheLRU.Back(); oldest != nil {
			colorizeDiffCacheLRU.Remove(oldest)
			delete(colorizeDiffCacheIndex, oldest.Value.(*colorizeDiffCacheEntry).key)
		}
	}
	elem := colorizeDiffCacheLRU.PushFront(&colorizeDiffCacheEntry{
		key:      key,
		raw:      raw,
		rendered: rendered,
	})
	colorizeDiffCacheIndex[key] = elem
}

func colorizeDiff(raw string, width int, wordWrap bool) string {
	if strings.TrimSpace(raw) == "" {
		return padSurface(surfaceStyle(ColorTextMuted, ColorBg).Render("  (no diff to display)"), max(20, width), ColorBg)
	}
	if width < 20 {
		width = 80
	}

	cacheKey := colorizeDiffCacheKey{
		rawHash:      fnv64aString(raw),
		rawLen:       len(raw),
		width:        width,
		wordWrap:     wordWrap,
		themeName:    CurrentTheme.Name,
		bgHex:        string(ColorBg),
		addBgHex:     string(ColorDiffAddBg),
		delBgHex:     string(ColorDiffDelBg),
		hunkBgHex:    string(ColorDiffHunkBg),
		transparent:  TransparentMode,
		colorProfile: lipgloss.ColorProfile(),
	}
	if cached, ok := getColorizeDiffCache(cacheKey, raw); ok {
		return cached
	}

	wrapW := max(8, width-2)
	work := raw
	truncated := false
	if len(work) > maxColorizeDiffBytes {
		cut := maxColorizeDiffBytes
		if nl := strings.IndexByte(work[cut:], '\n'); nl >= 0 && nl < 4096 {
			cut += nl
		} else if nl := strings.LastIndexByte(work[:cut], '\n'); nl > 0 {
			cut = nl
		} else {
			for cut > 0 && !utf8.RuneStart(work[cut]) {
				cut--
			}
		}
		work = work[:cut]
		truncated = true
	}
	if strings.ContainsRune(work, '\r') {
		work = strings.ReplaceAll(work, "\r\n", "\n")
	}
	lines := strings.Split(work, "\n")
	diffFileCount := 0
	for _, l := range lines {
		if strings.HasPrefix(l, "diff --git ") {
			diffFileCount++
		}
	}
	stripSingleHeader := diffFileCount <= 1

	metaAffix := makeDiffStyleAffix(surfaceStyle(ColorYellow, ColorBg).Bold(true))
	fileAffix := makeDiffStyleAffix(surfaceStyle(ColorOrange, ColorBg).Bold(true))
	hunkAffix := makeDiffStyleAffix(StyleDiffHunk)
	addAffix := makeDiffStyleAffix(StyleDiffAdd)
	delAffix := makeDiffStyleAffix(StyleDiffDel)
	ctxAffix := makeDiffStyleAffix(surfaceStyle(ColorText, ColorBg))
	truncAffix := makeDiffStyleAffix(surfaceStyle(ColorTextMuted, ColorBg))
	bgPadAffix := makeDiffStyleAffix(lipgloss.NewStyle().Background(ColorBg))
	padLead := surfaceStyle(ColorText, ColorBg).Render("  ")
	opaque := !TransparentMode

	var out strings.Builder
	out.Grow(len(work) + len(lines)*24)
	lineCount := 0
	lineCapped := false

	writeRendered := func(sl string, fullBg, isCtx bool, bg lipgloss.Color, affix diffStyleAffix) {
		if lineCount > 0 {
			out.WriteByte('\n')
		}
		lineCount++
		slW := plainDisplayWidth(sl)
		lineW := 2 + slW
		if !affix.ok || lineW > width || strings.IndexByte(sl, '\x1b') >= 0 {
			if fullBg {
				out.WriteString(padStyledRight(affix.style.Render("  "+sl), width, bg))
			} else {
				out.WriteString(padSurface(padLead+affix.style.Render(sl), width, ColorBg))
			}
			return
		}
		padN := width - lineW
		if fullBg {
			out.WriteString(affix.prefix)
			out.WriteString("  ")
			out.WriteString(sl)
			writeDiffSpaces(&out, padN)
			out.WriteString(affix.suffix)
			return
		}
		if isCtx && opaque {
			out.WriteString(affix.prefix)
			out.WriteString("  ")
			out.WriteString(sl)
			writeDiffSpaces(&out, padN)
			out.WriteString(affix.suffix)
			return
		}
		out.WriteString(padLead)
		out.WriteString(affix.prefix)
		out.WriteString(sl)
		out.WriteString(affix.suffix)
		if padN > 0 {
			if opaque {
				if bgPadAffix.ok {
					out.WriteString(bgPadAffix.prefix)
					writeDiffSpaces(&out, padN)
					out.WriteString(bgPadAffix.suffix)
				} else {
					out.WriteString(lipgloss.NewStyle().Background(ColorBg).Render(strings.Repeat(" ", padN)))
				}
			} else {
				writeDiffSpaces(&out, padN)
			}
		}
	}

	emitLine := func(line string, fullBg, isCtx bool, bg lipgloss.Color, affix diffStyleAffix) {
		if lineCount >= maxColorizeDiffLines {
			lineCapped = true
			return
		}
		expanded := line
		if strings.ContainsRune(expanded, '\t') {
			expanded = strings.ReplaceAll(expanded, "\t", "    ")
		}
		if len(expanded) > maxColorizeLineBytes {
			cut := maxColorizeLineBytes
			for cut > 0 && !utf8.RuneStart(expanded[cut]) {
				cut--
			}
			expanded = expanded[:cut] + "…"
		}
		if len(expanded) <= wrapW || plainDisplayWidth(expanded) <= wrapW {
			writeRendered(expanded, fullBg, isCtx, bg, affix)
			return
		}
		if !wordWrap {
			writeRendered(truncateText(expanded, wrapW), fullBg, isCtx, bg, affix)
			return
		}
		sub := wrapPlainLines(expanded, wrapW)
		for _, sl := range sub {
			if lineCount >= maxColorizeDiffLines {
				lineCapped = true
				return
			}
			writeRendered(sl, fullBg, isCtx, bg, affix)
		}
	}

	renderLines := func(skipHeader bool) {
		out.Reset()
		lineCount = 0
		lineCapped = false
		inFileHeader := skipHeader
		for _, line := range lines {
			if lineCount >= maxColorizeDiffLines {
				lineCapped = true
				break
			}
			isHeaderLine := strings.HasPrefix(line, "diff --git ") ||
				strings.HasPrefix(line, "index ") ||
				strings.HasPrefix(line, "old mode ") ||
				strings.HasPrefix(line, "new mode ") ||
				strings.HasPrefix(line, "new file mode ") ||
				strings.HasPrefix(line, "deleted file mode ") ||
				strings.HasPrefix(line, "--- ") ||
				strings.HasPrefix(line, "+++ ")
			if inFileHeader {
				if isHeaderLine {
					continue
				}
				inFileHeader = false
			}
			switch {
			case strings.HasPrefix(line, "diff --git") || strings.HasPrefix(line, "index ") ||
				strings.HasPrefix(line, "new file") || strings.HasPrefix(line, "deleted file"):
				emitLine(line, false, false, ColorBg, metaAffix)
			case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
				emitLine(line, false, false, ColorBg, fileAffix)
			case strings.HasPrefix(line, "@@"):
				emitLine(line, true, false, ColorDiffHunkBg, hunkAffix)
			case strings.HasPrefix(line, "+"):
				emitLine(line, true, false, ColorDiffAddBg, addAffix)
			case strings.HasPrefix(line, "-"):
				emitLine(line, true, false, ColorDiffDelBg, delAffix)
			default:
				emitLine(line, false, true, ColorBg, ctxAffix)
			}
		}
	}

	renderLines(stripSingleHeader)
	if stripSingleHeader && lineCount == 0 {
		renderLines(false)
	}
	if truncated || lineCapped {
		notice := truncateText("… (diff truncated for display)", wrapW)
		writeRendered(notice, false, false, ColorBg, truncAffix)
	}
	res := out.String()
	putColorizeDiffCache(cacheKey, raw, res)
	return res
}

func (m *App) renderDetailPane(width, height int) string {
	if width < 8 || height < 3 {
		return ""
	}

	focused := m.focus == FocusDetail
	innerW := width
	innerH := height
	contentW := max(8, innerW-2)

	if m.activeView == ViewLocalChanges {
		m.detail.TabHits = m.detail.TabHits[:0]
		return m.renderCommitComposerPane(width, height)
	}
	if m.activeView == ViewFiles {
		m.detail.TabHits = m.detail.TabHits[:0]
		return m.renderFilePreviewDetailPane(width, height, contentW, focused)
	}
	if m.activeView == ViewIssues {
		m.detail.TabHits = m.detail.TabHits[:0]
		return m.renderIssueDetailPane(width, height, contentW, focused)
	}
	if m.activeView == ViewPullRequests {
		m.detail.TabHits = m.detail.TabHits[:0]
		return m.renderPRDetailPane(width, height, contentW, focused)
	}

	// Tab row (row 0) — exclusively for ViewCommits, no redundant outer title above tabs
	m.detail.TabHits = m.detail.TabHits[:0]
	cm := m.selectedCommit()
	var ciSummary *github.CheckSummary
	if cm != nil {
		if cs, ok := m.commitChecks[cm.Hash]; ok && cs != nil && cs.State != "" && cs.State != "none" {
			ciSummary = cs
		}
	}
	if ciSummary == nil && m.detail.ActiveTab == DetailTabCI {
		m.detail.ActiveTab = DetailTabCommit
	}

	type detailTabSpec struct {
		id       string
		tab      detailTab
		label    string
		prefix   string
		prefixFg lipgloss.Color
	}
	tabs := []detailTabSpec{
		{id: "detail:commit", tab: DetailTabCommit, label: m.tr.TabCommit},
		{id: "detail:changed_files", tab: DetailTabChangedFiles, label: m.tr.TabChangedFiles},
		{id: "detail:tree", tab: DetailTabFileTree, label: m.tr.TabFileTree},
	}
	if ciSummary != nil {
		ciGlyph, ciFg := "●", ColorYellow
		switch ciSummary.State {
		case "success":
			ciGlyph, ciFg = "✓", ColorGreen
		case "failure":
			ciGlyph, ciFg = "✗", ColorRed
		}
		tabs = append(tabs, detailTabSpec{
			id:       "detail:ci",
			tab:      DetailTabCI,
			label:    "CI",
			prefix:   ciGlyph + " ",
			prefixFg: ciFg,
		})
	}

	curX := 2
	var tabParts []string
	for _, t := range tabs {
		st := StylePanelTabInactive
		if m.detail.ActiveTab == t.tab {
			st = StylePanelTabActive
		}
		rendered := st.Render(t.label)
		if t.prefix != "" {
			rendered = surfaceStyle(t.prefixFg, ColorBg).Bold(true).Render(t.prefix) + rendered
		}
		w := lipgloss.Width(rendered)
		m.detail.TabHits = append(m.detail.TabHits, hitRegion{
			X1: curX,
			X2: curX + w,
			ID: t.id,
		})
		tabParts = append(tabParts, rendered)
		curX += w + 2
	}

	gap := surfaceStyle(ColorTextMuted, ColorBg).Render("  ")
	tabLine := gap + strings.Join(tabParts, gap)

	layoutBtn, closeBtn, rightGroup := m.renderDetailHeaderControls()
	tabW := lipgloss.Width(tabLine)
	rightW := lipgloss.Width(rightGroup)
	if gapW := innerW - tabW - rightW; gapW >= 1 {
		m.detail.TabHits = append(m.detail.TabHits, detailHeaderControlHits(tabW+gapW, layoutBtn, closeBtn)...)
		tabLine += surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", gapW)) + rightGroup
	}

	lines := make([]string, 0, innerH)
	lines = append(lines, padSurface(tabLine, innerW, ColorBg))
	if innerH > 2 {
		lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, innerW))))
	}

	bodyH := innerH - len(lines)
	if bodyH < 1 {
		bodyH = 1
	}

	m.detail.DiffVP.Width = contentW
	m.detail.DiffVP.Height = bodyH
	m.detail.CommitVP.Width = contentW
	m.detail.CommitVP.Height = bodyH

	switch m.detail.ActiveTab {
	case DetailTabCommit:
		if cm == nil {
			m.detail.CommitStatsLineIdx = -1
			m.detail.lastCommitVPValid = false
			lines = append(lines, renderEmptyState(innerW, bodyH, "\ue725", m.emptyStateText("select_commit"), ColorBg)...)
			break
		}
		body := m.renderCommitDetailTab(contentW, bodyH)
		total := m.detail.CommitVP.TotalLineCount()
		sb := renderScrollbar(bodyH, total, m.detail.CommitVP.YOffset, bodyH)
		sbGap := padSurface(" ", 1, ColorBg)
		bodyLines := strings.Split(body, "\n")
		for i := 0; i < bodyH; i++ {
			l := ""
			if i < len(bodyLines) {
				l = bodyLines[i]
			}
			lines = append(lines, padSurface(l, contentW, ColorBg)+sb[i]+sbGap)
		}
	case DetailTabChangedFiles:
		lines = append(lines, m.renderChangedFilesTree(contentW, bodyH, focused)...)
	case DetailTabFileTree:
		treeLines := m.renderCommitFileTree(contentW, bodyH, focused)
		lines = append(lines, treeLines...)
	case DetailTabCI:
		lines = append(lines, m.renderCommitCITab(contentW, bodyH, focused)...)
	}

	return joinPaneLines(lines, width, height, ColorBg)
}

func (m *App) renderWorkingDiffContent(width, height int) []string {
	contentW := max(8, width-2)
	lines := make([]string, 0, height)

	if len(m.statusFiles) == 0 {
		return renderEmptyState(width, height, "✓", m.emptyStateText("no_diff"), ColorBg)
	}

	row := m.selectedChangeRow()
	if row == nil {
		return renderEmptyState(width, height, "✓", m.emptyStateText("no_diff"), ColorBg)
	}

	if m.detail.RawDiff != "" && (m.detail.LastColorizedDiff != m.detail.RawDiff ||
		m.detail.LastColorizedWidth != contentW ||
		m.detail.LastColorizedWrap != m.wordWrap ||
		m.detail.LastColorizedTheme != m.theme.Name ||
		m.detail.LastColorizedTrans != TransparentMode) {
		m.detail.DiffVP.SetContent(colorizeDiff(m.detail.RawDiff, contentW, m.wordWrap))
		m.detail.LastColorizedDiff = m.detail.RawDiff
		m.detail.LastColorizedWidth = contentW
		m.detail.LastColorizedWrap = m.wordWrap
		m.detail.LastColorizedTheme = m.theme.Name
		m.detail.LastColorizedTrans = TransparentMode
	}
	m.detail.DiffVP.Width = contentW
	m.detail.DiffVP.Height = height
	body := m.detail.DiffVP.View()
	total := m.detail.DiffVP.TotalLineCount()
	sb := renderScrollbar(height, total, m.detail.DiffVP.YOffset, height)
	sbGap := padSurface(" ", 1, ColorBg)
	bodyLines := strings.Split(body, "\n")
	for i := 0; i < height; i++ {
		l := ""
		if i < len(bodyLines) {
			l = bodyLines[i]
		}
		lines = append(lines, padSurface(l, contentW, ColorBg)+sb[i]+sbGap)
	}
	return lines
}

func (m *App) renderFilePreviewDetailPane(width, height, contentW int, focused bool) string {
	bodyH := max(1, height-2)
	if m.detail.DiffTitle == "" {
		hdr := strings.TrimSuffix(strings.TrimSpace(m.tr.DetailPreviewPrefix), ":")
		lines := make([]string, 0, height)
		lines = append(lines, renderPaneHeader(hdr, "", width, focused, ColorBg))
		lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))
		lines = append(lines, renderEmptyState(width, bodyH, "\ue5ff", m.emptyStateText("select_file"), ColorBg)...)
		return joinPaneLines(lines, width, height, ColorBg)
	}
	if m.detail.RawPreview != "" && (m.detail.LastPreviewRaw != m.detail.RawPreview ||
		m.detail.LastPreviewWidth != contentW ||
		m.detail.LastPreviewWrap != m.wordWrap ||
		m.detail.LastPreviewTheme != m.theme.Name ||
		m.detail.LastPreviewTrans != TransparentMode) {
		m.detail.DiffVP.SetContent(formatFilePreviewContentForFile(m.detail.DiffTitle, m.detail.RawPreview, m.tr.FileTruncated, m.detail.PreviewTruncated, contentW, m.wordWrap))
		m.detail.LastPreviewRaw = m.detail.RawPreview
		m.detail.LastPreviewWidth = contentW
		m.detail.LastPreviewWrap = m.wordWrap
		m.detail.LastPreviewTheme = m.theme.Name
		m.detail.LastPreviewTrans = TransparentMode
	}
	return m.renderDiffVPBox(m.tr.DetailPreviewPrefix+m.detail.DiffTitle, width, height, bodyH, contentW, focused)
}

func (m *App) renderDiffVPBox(boxTitle string, width, height, bodyH, contentW int, focused bool) string {
	m.detail.DiffVP.Width = contentW
	m.detail.DiffVP.Height = bodyH
	body := m.detail.DiffVP.View()
	total := m.detail.DiffVP.TotalLineCount()
	sb := renderScrollbar(bodyH, total, m.detail.DiffVP.YOffset, bodyH)
	sbGap := padSurface(" ", 1, ColorBg)
	bodyLines := strings.Split(body, "\n")
	lines := make([]string, 0, height)
	lines = append(lines, renderPaneHeader(boxTitle, "", width, focused, ColorBg))
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))
	for i := 0; i < bodyH; i++ {
		l := ""
		if i < len(bodyLines) {
			l = bodyLines[i]
		}
		lines = append(lines, padSurface(l, contentW, ColorBg)+sb[i]+sbGap)
	}
	return joinPaneLines(lines, width, height, ColorBg)
}

func (m *App) renderCommitFileTree(contentW, height int, focused bool) []string {
	items := m.detail.TreeFlat
	if len(items) == 0 {
		return renderEmptyState(contentW+2, height, "\ue5ff", m.emptyStateText("no_tree_files"), ColorBg)
	}

	m.detail.TreeCursor = clamp(m.detail.TreeCursor, 0, len(items)-1)
	if m.detail.TreeSnap {
		if m.detail.TreeCursor < m.detail.TreeOffset {
			m.detail.TreeOffset = m.detail.TreeCursor
		}
		if m.detail.TreeCursor >= m.detail.TreeOffset+height {
			m.detail.TreeOffset = m.detail.TreeCursor - height + 1
		}
		m.detail.TreeSnap = false
	}
	maxOff := len(items) - height
	if maxOff < 0 {
		maxOff = 0
	}
	m.detail.TreeOffset = clamp(m.detail.TreeOffset, 0, maxOff)

	sb := renderScrollbar(height, len(items), m.detail.TreeOffset, height)
	sbGap := padSurface(" ", 1, ColorBg)
	out := make([]string, 0, height)

	for r := 0; r < height; r++ {
		idx := m.detail.TreeOffset + r
		if idx >= len(items) {
			out = append(out, padSurface("", contentW, ColorBg)+sb[r]+sbGap)
			continue
		}
		it := items[idx]
		isSel := idx == m.detail.TreeCursor
		mutedEntry := isMutedTreeEntry(it.Name)
		bg := ColorBg
		fg := ColorText
		if mutedEntry {
			fg = ColorTextDim
		}
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
		}

		var icon string
		var iconFg lipgloss.Color
		nameSuffix := ""
		if it.IsDir {
			if m.detail.TreeExpanded[it.FullPath] {
				icon = "\ue5fe "
			} else {
				icon = "\ue5ff "
			}
			iconFg = ColorBlue
			if mutedEntry && !isSel {
				iconFg = ColorTextDim
			}
			nameSuffix = "/"
		} else {
			icon, iconFg = fileTypeGlyph(it.Name)
			if mutedEntry && !isSel && iconFg == ColorRed {
				iconFg = ColorTextDim
			}
		}

		indentStr := rowStyle(ColorBorder, bg, isSel).Render("  " + it.Prefix)
		iconStr := rowStyle(iconFg, bg, isSel).Bold(it.IsDir).Render(icon)
		nameAvail := contentW - lipgloss.Width(indentStr) - lipgloss.Width(iconStr)
		if nameAvail < 6 {
			nameAvail = 6
		}
		nameFg := fg
		if it.IsDir && !isSel && !mutedEntry {
			nameFg = ColorTextBright
		}
		nameStr := rowStyle(nameFg, bg, isSel).Bold(it.IsDir && !mutedEntry).Render(padRight(it.Name+nameSuffix, nameAvail))
		out = append(out, padRowRight(indentStr+iconStr+nameStr, contentW, bg, isSel)+sb[r]+sbGap)
	}
	return out
}

func (m *App) renderChangedFilesTree(contentW, height int, focused bool) []string {
	items := m.detail.ChangedFlat
	if len(items) == 0 {
		return renderEmptyState(contentW+2, height, "✓", m.emptyStateText("no_changed_files"), ColorBg)
	}

	m.detail.ChangedCursor = clamp(m.detail.ChangedCursor, 0, len(items)-1)
	if m.detail.ChangedSnap {
		if m.detail.ChangedCursor < m.detail.ChangedOffset {
			m.detail.ChangedOffset = m.detail.ChangedCursor
		}
		if m.detail.ChangedCursor >= m.detail.ChangedOffset+height {
			m.detail.ChangedOffset = m.detail.ChangedCursor - height + 1
		}
		m.detail.ChangedSnap = false
	}
	maxOff := max(0, len(items)-height)
	m.detail.ChangedOffset = clamp(m.detail.ChangedOffset, 0, maxOff)

	sb := renderScrollbar(height, len(items), m.detail.ChangedOffset, height)
	sbGap := padSurface(" ", 1, ColorBg)
	out := make([]string, 0, height)

	for r := 0; r < height; r++ {
		idx := m.detail.ChangedOffset + r
		if idx >= len(items) {
			out = append(out, padSurface("", contentW, ColorBg)+sb[r]+sbGap)
			continue
		}
		it := items[idx]
		isSel := idx == m.detail.ChangedCursor
		bg := ColorBg
		fg := ColorText
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
		}

		indentStr := rowStyle(ColorBorder, bg, isSel).Render("  " + it.Prefix)
		if it.IsDir {
			icon := "\ue5ff "
			if m.detail.ChangedExpanded[it.FullPath] {
				icon = "\ue5fe "
			}
			iconStr := rowStyle(ColorBlue, bg, isSel).Bold(true).Render(icon)
			nameAvail := max(6, contentW-lipgloss.Width(indentStr)-lipgloss.Width(iconStr))
			nameFg := ColorTextBright
			if isSel {
				nameFg = ColorTextBright
			}
			nameStr := rowStyle(nameFg, bg, isSel).Bold(true).Render(padRight(it.Name+"/", nameAvail))
			out = append(out, padRowRight(indentStr+iconStr+nameStr, contentW, bg, isSel)+sb[r]+sbGap)
			continue
		}

		status := "M"
		addStr, delStr := "", ""
		if it.File != nil {
			if it.File.Status != "" {
				status = it.File.Status
			}
			addStr = fmt.Sprintf("+%d", it.File.Additions)
			delStr = fmt.Sprintf("-%d", it.File.Deletions)
		}
		badgeSt := statusBadgeStyle(status)
		if isSel || !TransparentMode {
			badgeSt = badgeSt.Background(bg)
		}
		badge := badgeSt.Render(status)
		sp := rowStyle(fg, bg, isSel).Render(" ")
		statsW := 0
		statsStr := ""
		if addStr != "" || delStr != "" {
			statsStr = sp + rowStyle(ColorGreen, bg, isSel).Render(addStr) + sp + rowStyle(ColorRed, bg, isSel).Render(delStr)
			statsW = lipgloss.Width(statsStr)
		}
		nameAvail := max(6, contentW-lipgloss.Width(indentStr)-lipgloss.Width(badge)-1-statsW)
		nameStr := rowStyle(fg, bg, isSel).Bold(isSel && focused).Render(padRight(it.Name, nameAvail))
		out = append(out, padRowRight(indentStr+badge+sp+nameStr+statsStr, contentW, bg, isSel)+sb[r]+sbGap)
	}
	return out
}

func formatCheckDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Second {
		return "<1s"
	}
	totalSec := int(d.Round(time.Second).Seconds())
	if totalSec < 60 {
		return fmt.Sprintf("%ds", totalSec)
	}
	mins := totalSec / 60
	secs := totalSec % 60
	if mins < 60 {
		if secs == 0 {
			return fmt.Sprintf("%dm", mins)
		}
		return fmt.Sprintf("%dm %ds", mins, secs)
	}
	hrs := mins / 60
	remMins := mins % 60
	if remMins == 0 {
		return fmt.Sprintf("%dh", hrs)
	}
	return fmt.Sprintf("%dh %dm", hrs, remMins)
}

func renderCheckRunPill(status, conclusion string) string {
	if !strings.EqualFold(status, "completed") {
		return renderCIBadge("pending")
	}
	switch strings.ToLower(strings.TrimSpace(conclusion)) {
	case "success":
		return renderCIBadge("success")
	case "skipped", "neutral", "stale":
		return lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorTextMuted).Bold(true).Render(" − ")
	default:
		return renderCIBadge("failure")
	}
}

func (m *App) renderCommitCITab(contentW, height int, focused bool) []string {
	m.detail.CIRowHits = m.detail.CIRowHits[:0]
	cm := m.selectedCommit()
	if cm == nil {
		m.detail.CITotalLines = 0
		return renderEmptyState(contentW+2, height, "\ue725", m.emptyStateText("select_commit"), ColorBg)
	}

	runs, loaded := m.commitCheckRuns[cm.Hash]
	if !loaded && m.commitCheckRunsLoading[cm.Hash] {
		m.detail.CITotalLines = 0
		return m.renderGHCenteredSpinner(contentW+2, height)
	}
	if len(runs) == 0 {
		m.detail.CITotalLines = 0
		return renderEmptyState(contentW+2, height, "●", m.emptyStateText("no_ci_runs"), ColorBg)
	}

	m.detail.CICursor = clamp(m.detail.CICursor, 0, len(runs)-1)

	type ciLine struct {
		runIdx int
		text   string
		openX1 int
		openX2 int
		url    string
	}
	flat := make([]ciLine, 0, len(runs)*2)
	runStart := make([]int, len(runs))
	runEnd := make([]int, len(runs))

	for i, run := range runs {
		runStart[i] = len(flat)
		isSel := i == m.detail.CICursor
		bg := ColorBg
		fg := ColorTextBright
		if isSel {
			bg = ColorSelectionDim
		}

		lead := rowStyle(fg, bg, isSel).Render("  ")
		pill := renderCheckRunPill(run.Status, run.Conclusion)
		sp1 := rowStyle(fg, bg, isSel).Render(" ")

		metaParts := make([]string, 0, 2)
		if !strings.EqualFold(run.Status, "completed") {
			if run.Status != "" {
				metaParts = append(metaParts, run.Status)
			} else {
				metaParts = append(metaParts, "pending")
			}
		} else {
			if run.Conclusion != "" {
				metaParts = append(metaParts, run.Conclusion)
			}
			if !run.StartedAt.IsZero() && !run.CompletedAt.IsZero() && !run.CompletedAt.Before(run.StartedAt) {
				metaParts = append(metaParts, formatCheckDuration(run.CompletedAt.Sub(run.StartedAt)))
			}
		}
		metaTxt := ""
		if len(metaParts) > 0 {
			metaTxt = "  " + strings.Join(metaParts, " · ")
		}

		openGlyph := ""
		openW := 0
		if run.HTMLURL != "" {
			openGlyph = rowStyle(ColorBlue, bg, isSel).Bold(true).Render(" ↗")
			openW = lipgloss.Width(openGlyph)
		}

		metaSt := rowStyle(ColorTextMuted, bg, isSel).Render(metaTxt)
		metaW := lipgloss.Width(metaSt)
		leadW := lipgloss.Width(lead) + lipgloss.Width(pill) + lipgloss.Width(sp1)
		nameAvail := max(6, contentW-leadW-metaW-openW-1)
		nameSt := rowStyle(fg, bg, isSel).Bold(true).Render(truncateText(run.Name, nameAvail))

		prefixLine := lead + pill + sp1 + nameSt + metaSt
		openX1 := lipgloss.Width(prefixLine)
		openX2 := openX1 + openW
		if openW == 0 {
			openX1, openX2 = -1, -1
		}
		rowStr := padRowRight(prefixLine+openGlyph, contentW, bg, isSel)
		flat = append(flat, ciLine{
			runIdx: i,
			text:   rowStr,
			openX1: openX1,
			openX2: openX2,
			url:    run.HTMLURL,
		})

		if outTitle := strings.Join(strings.Fields(run.OutputTitle), " "); outTitle != "" {
			subAvail := max(6, contentW-6)
			subStr := rowStyle(ColorTextMuted, bg, isSel).Render("      " + truncateText(outTitle, subAvail))
			flat = append(flat, ciLine{
				runIdx: i,
				text:   padRowRight(subStr, contentW, bg, isSel),
				openX1: -1,
				openX2: -1,
				url:    run.HTMLURL,
			})
		}
		runEnd[i] = len(flat)
	}

	m.detail.CITotalLines = len(flat)
	if m.detail.CISnap {
		st := runStart[m.detail.CICursor]
		en := runEnd[m.detail.CICursor]
		if st < m.detail.CIOffset {
			m.detail.CIOffset = st
		}
		if en > m.detail.CIOffset+height {
			m.detail.CIOffset = max(0, en-height)
		}
		m.detail.CISnap = false
	}
	maxOff := max(0, len(flat)-height)
	m.detail.CIOffset = clamp(m.detail.CIOffset, 0, maxOff)

	sb := renderScrollbar(height, len(flat), m.detail.CIOffset, height)
	sbGap := padSurface(" ", 1, ColorBg)
	out := make([]string, 0, height)
	for r := 0; r < height; r++ {
		idx := m.detail.CIOffset + r
		if idx >= len(flat) {
			out = append(out, padSurface("", contentW, ColorBg)+sb[r]+sbGap)
			m.detail.CIRowHits = append(m.detail.CIRowHits, ciRowHit{RunIdx: -1, OpenX1: -1, OpenX2: -1})
			continue
		}
		fl := flat[idx]
		out = append(out, fl.text+sb[r]+sbGap)
		m.detail.CIRowHits = append(m.detail.CIRowHits, ciRowHit{
			RunIdx: fl.runIdx,
			OpenX1: fl.openX1,
			OpenX2: fl.openX2,
			URL:    fl.url,
		})
	}
	return out
}

func (m *App) statsMetaLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "변경:"
	case "ja":
		return "変更:"
	case "zh-CN":
		return "变更:"
	case "zh-TW":
		return "變更:"
	case "es":
		return "Cambios:"
	case "fr":
		return "Stats:"
	case "de":
		return "Stats:"
	default:
		return "Stats:"
	}
}

func (m *App) renderCommitDetailTab(width, height int) string {
	m.detail.CommitVP.Width = width
	m.detail.CommitVP.Height = height
	cm := m.selectedCommit()
	if cm == nil {
		m.detail.CommitStatsLineIdx = -1
		m.detail.lastCommitVPValid = false
		return strings.Join(renderEmptyState(width, max(1, height), "\ue725", m.emptyStateText("select_commit"), ColorBg), "\n")
	}

	checksCount := 0
	if cs, ok := m.commitChecks[cm.Hash]; ok && cs != nil {
		checksCount = cs.Total
	}
	if m.detail.lastCommitVPValid &&
		m.detail.lastCommitVPHash == cm.Hash &&
		m.detail.lastCommitVPWidth == width &&
		m.detail.lastCommitVPChecksCount == checksCount &&
		m.detail.lastCommitVPTheme == m.theme.Name &&
		m.detail.lastCommitVPTrans == m.transparent &&
		m.detail.lastCommitVPLang == m.lang &&
		m.detail.lastCommitVPWordWrap == m.wordWrap {
		return m.detail.CommitVP.View()
	}

	var b strings.Builder

	metaLabel := func(k, v string) {
		line := surfaceStyle(ColorTextMuted, ColorBg).Bold(true).Render("  "+padRight(k, 10)) +
			surfaceStyle(ColorTextBright, ColorBg).Render(v)
		b.WriteString(padSurface(line, width, ColorBg))
		b.WriteByte('\n')
	}

	authorStr := cm.Author
	if cm.Email != "" {
		authorStr = fmt.Sprintf("%s <%s>", cm.Author, cm.Email)
	}
	metaLabel(m.tr.MetaAuthor, authorStr)

	rel := formatCompactRelTime(cm.Date, m.lang)
	if rel == "" {
		rel = cm.RelativeDate
	}
	dateStr := rel
	if !cm.Date.IsZero() {
		dateStr = fmt.Sprintf("%s (%s)", cm.Date.Format("2006-01-02 15:04:05 -0700"), rel)
	}
	metaLabel(m.tr.MetaDate, dateStr)
	metaLabel(m.tr.MetaCommit, lipgloss.NewStyle().Foreground(ColorCyan).Render(cm.Hash))

	if len(cm.Parents) > 0 {
		shortParents := make([]string, 0, len(cm.Parents))
		for _, p := range cm.Parents {
			if len(p) > 8 {
				shortParents = append(shortParents, p[:8])
			} else {
				shortParents = append(shortParents, p)
			}
		}
		metaLabel(m.tr.MetaParents, strings.Join(shortParents, ", "))
	}

	m.detail.CommitStatsLineIdx = strings.Count(b.String(), "\n")
	statsPrefix := surfaceStyle(ColorTextMuted, ColorBg).Bold(true).Render("  " + padRight(m.statsMetaLabel(), 10))
	if len(m.commitFiles) == 0 {
		b.WriteString(padSurface(statsPrefix+surfaceStyle(ColorTextMuted, ColorBg).Render(m.tr.NoFiles), width, ColorBg))
	} else {
		totalAdd, totalDel := 0, 0
		for _, cf := range m.commitFiles {
			totalAdd += cf.Additions
			totalDel += cf.Deletions
		}
		sp := surfaceStyle(ColorText, ColorBg).Render(" ")
		sumLine := statsPrefix +
			surfaceStyle(ColorBlue, ColorBg).Bold(true).Render(fmt.Sprintf(m.tr.ChangedFilesSummary, len(m.commitFiles))) +
			sp + sp +
			surfaceStyle(ColorGreen, ColorBg).Bold(true).Render(fmt.Sprintf("+%d", totalAdd)) +
			sp +
			surfaceStyle(ColorRed, ColorBg).Bold(true).Render(fmt.Sprintf("-%d", totalDel)) +
			surfaceStyle(ColorTextMuted, ColorBg).Render("  ›")
		b.WriteString(padSurface(sumLine, width, ColorBg))
	}
	b.WriteByte('\n')

	if cs, ok := m.commitChecks[cm.Hash]; ok && cs != nil && cs.Total > 0 {
		summary := fmt.Sprintf("%s %d passed, %d failed, %d pending (%d total)",
			ciIndicator(cs.State, ColorBg, false), cs.Success, cs.Failure, cs.Pending, cs.Total)
		metaLabel(m.tr.MetaChecks, summary)
		for i, cr := range cs.Checks {
			if i >= 5 {
				b.WriteString(StyleMuted.Render(fmt.Sprintf("            ... +%d\n", len(cs.Checks)-5)))
				break
			}
			st := cr.Conclusion
			if cr.Status != "completed" {
				st = cr.Status
			}
			b.WriteString("            ")
			b.WriteString(ciIndicator(st, ColorBg, false))
			b.WriteString(" ")
			b.WriteString(lipgloss.NewStyle().Foreground(ColorText).Render(cr.Name))
			b.WriteString(StyleMuted.Render(" (" + st + ")"))
			b.WriteByte('\n')
		}
	}

	b.WriteString(padSurface("", width, ColorBg))
	b.WriteByte('\n')
	wrapW := max(16, width-4)
	var subjLines []string
	if m.wordWrap {
		subjLines = wrapPlainLines(strings.ReplaceAll(cm.Subject, "\t", "    "), wrapW)
	} else {
		subjLines = []string{truncateText(strings.ReplaceAll(cm.Subject, "\t", "    "), wrapW)}
	}
	for _, sl := range subjLines {
		b.WriteString(padSurface(surfaceStyle(ColorTextBright, ColorBg).Bold(true).Render("  "+sl), width, ColorBg))
		b.WriteByte('\n')
	}
	if strings.TrimSpace(cm.Body) != "" {
		b.WriteString(padSurface("", width, ColorBg))
		b.WriteByte('\n')
		for _, line := range strings.Split(cm.Body, "\n") {
			if strings.TrimSpace(line) == "" {
				b.WriteString(padSurface("", width, ColorBg))
				b.WriteByte('\n')
				continue
			}
			expanded := strings.ReplaceAll(line, "\t", "    ")
			var bodyLines []string
			if m.wordWrap {
				bodyLines = wrapPlainLines(expanded, wrapW)
			} else {
				bodyLines = []string{truncateText(expanded, wrapW)}
			}
			for _, wl := range bodyLines {
				b.WriteString(padSurface(surfaceStyle(ColorText, ColorBg).Render("  "+wl), width, ColorBg))
				b.WriteByte('\n')
			}
		}
	}

	m.detail.CommitVP.SetContent(b.String())
	m.detail.lastCommitVPValid = true
	m.detail.lastCommitVPHash = cm.Hash
	m.detail.lastCommitVPWidth = width
	m.detail.lastCommitVPChecksCount = checksCount
	m.detail.lastCommitVPTheme = m.theme.Name
	m.detail.lastCommitVPTrans = m.transparent
	m.detail.lastCommitVPLang = m.lang
	m.detail.lastCommitVPWordWrap = m.wordWrap
	return m.detail.CommitVP.View()
}

func (d *detailState) hitTab(x int) string {
	for _, h := range d.TabHits {
		if x >= h.X1 && x < h.X2 {
			return h.ID
		}
	}
	return ""
}

type ghMetaPair struct {
	Label       string
	Value       string
	Color       lipgloss.Color
	BadgeBg     lipgloss.Color
	Bold        bool
	StateAction bool
}

func (m *App) renderIssueDetailPane(width, height, contentW int, focused bool) string {
	iss := m.selectedIssue()
	if iss == nil {
		return m.renderGitHubEmptyDetail(m.tr.Issues, "⊙", m.emptyStateText("select_issue"), width, height, focused)
	}
	stateKey := "open"
	stateText := m.tr.StateOpen
	stateColor := ColorGreen
	stateBg := ColorDiffAddBg
	if strings.EqualFold(iss.State, "closed") {
		stateKey = "closed"
		stateText = m.tr.StateClosed
		stateColor = ColorPurple
		stateBg = ColorBadgeRemoteBg
	}
	if iss.PlanningStatus != nil && strings.TrimSpace(iss.PlanningStatus.Name) != "" {
		stateKey, stateColor, stateBg = planningStatusDisplay(iss.PlanningStatus)
		stateText = m.planningStatusLabel(iss.PlanningStatus)
	}
	meta := []ghMetaPair{
		{Label: m.tr.MetaAuthor, Value: "@" + iss.Author, Color: ColorTextBright},
		{Label: m.tr.MetaState, Value: stateText, Color: stateColor, BadgeBg: stateBg, Bold: true, StateAction: true},
		{Label: m.tr.MetaComments, Value: fmt.Sprintf("%d", iss.Comments), Color: ColorText},
		{Label: m.tr.MetaDate, Value: formatRelativeTime(iss.UpdatedAt), Color: ColorTextMuted},
	}
	return m.renderGitHubDetailPane("issue", iss.Number, "⊙", stateKey, iss.Title, iss.HTMLURL, meta, iss.Labels, iss.Body, width, height, contentW, focused)
}

func (m *App) renderPRDetailPane(width, height, contentW int, focused bool) string {
	pr := m.selectedPR()
	if pr == nil {
		return m.renderGitHubEmptyDetail(m.tr.PullRequests, "⇄", m.emptyStateText("select_pr"), width, height, focused)
	}
	stateKey := "open"
	stateText := m.tr.StateOpen
	stateColor := ColorGreen
	stateBg := ColorDiffAddBg
	if strings.EqualFold(pr.State, "merged") {
		stateKey = "merged"
		if m.lang == "ko" {
			stateText = "병합됨"
		} else {
			stateText = "Merged"
		}
		stateColor = ColorPurple
		stateBg = ColorBadgeRemoteBg
	} else if strings.EqualFold(pr.State, "closed") {
		stateKey = "closed"
		stateText = m.tr.StateClosed
		stateColor = ColorPurple
		stateBg = ColorBadgeRemoteBg
	} else if pr.Draft {
		stateKey = "draft"
		stateText = m.tr.StateDraft
		stateColor = ColorTextMuted
		stateBg = ColorButtonBg
	}
	stateAction := !strings.EqualFold(stateKey, "merged") && !strings.EqualFold(stateKey, "draft")
	if !strings.EqualFold(pr.State, "merged") && pr.PlanningStatus != nil && strings.TrimSpace(pr.PlanningStatus.Name) != "" {
		stateKey, stateColor, stateBg = planningStatusDisplay(pr.PlanningStatus)
		stateText = m.planningStatusLabel(pr.PlanningStatus)
		stateAction = true
	}
	meta := []ghMetaPair{
		{Label: m.tr.MetaAuthor, Value: "@" + pr.Author, Color: ColorTextBright},
		{Label: m.tr.MetaState, Value: stateText, Color: stateColor, BadgeBg: stateBg, Bold: true, StateAction: stateAction},
		{Label: m.tr.MetaBranches, Value: fmt.Sprintf("%s → %s", pr.HeadRef, pr.BaseRef), Color: ColorPurple},
		{Label: m.tr.MetaDate, Value: formatRelativeTime(pr.UpdatedAt), Color: ColorTextMuted},
	}
	return m.renderGitHubDetailPane("pr", pr.Number, "⇄", stateKey, pr.Title, pr.HTMLURL, meta, pr.Labels, pr.Body, width, height, contentW, focused)
}

func (m *App) renderDetailHeaderControls() (layoutBtn, closeBtn, rightGroup string) {
	layoutIcon := "⬓"
	if m.isHorizontalLayout() {
		layoutIcon = "◫"
	}
	layoutBtn = lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBlue).Render(" " + layoutIcon + " ")
	closeBtn = lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorTextMuted).Render(" × ")
	sp1 := surfaceStyle(ColorText, ColorBg).Render(" ")
	rightGroup = layoutBtn + sp1 + closeBtn + sp1
	return layoutBtn, closeBtn, rightGroup
}

func detailHeaderControlHits(startX int, layoutBtn, closeBtn string) []hitRegion {
	layoutW := lipgloss.Width(layoutBtn)
	closeX := startX + layoutW + 1
	closeW := lipgloss.Width(closeBtn)
	return []hitRegion{
		{X1: startX, X2: startX + layoutW, ID: "detail:toggle_layout"},
		{X1: closeX, X2: closeX + closeW, ID: "detail:close"},
	}
}

func (m *App) renderGitHubEmptyDetail(title, emptyIcon, emptyMsg string, width, height int, focused bool) string {
	bodyH := max(1, height-2)
	layoutBtn, closeBtn, controlsGroup := m.renderDetailHeaderControls()
	controlsW := lipgloss.Width(controlsGroup)
	tColor := ColorTextBright
	if focused {
		tColor = ColorBlue
	}
	maxTitleW := max(4, width-controlsW-4)
	leftStr := surfaceStyle(tColor, ColorBg).Bold(true).Render("  " + truncateText(title, maxTitleW))
	leftW := lipgloss.Width(leftStr)
	m.detail.GHHeaderHits = nil
	var hdrRow string
	if gap := width - leftW - controlsW; gap >= 1 {
		m.detail.GHHeaderHits = detailHeaderControlHits(leftW+gap, layoutBtn, closeBtn)
		hdrRow = leftStr + surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", gap)) + controlsGroup
	} else {
		hdrRow = padSurface(leftStr, width, ColorBg)
	}
	lines := make([]string, 0, height)
	lines = append(lines, hdrRow)
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))
	lines = append(lines, renderEmptyState(width, bodyH, emptyIcon, emptyMsg, ColorBg)...)
	return joinPaneLines(lines, width, height, ColorBg)
}

func (m *App) ghDetailBtnLabel(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "edit":
			return "편집"
		case "comment":
			return "댓글"
		case "comments_hdr":
			return "댓글"
		case "no_comments":
			return "댓글이 없습니다."
		case "loading_comments":
			return "댓글 불러오는 중..."
		}
	case "ja":
		switch key {
		case "edit":
			return "編集"
		case "comment":
			return "コメント"
		case "comments_hdr":
			return "コメント"
		case "no_comments":
			return "コメントはありません。"
		case "loading_comments":
			return "コメントを読み込み中..."
		}
	case "zh-CN", "zh-TW":
		switch key {
		case "edit":
			return "编辑"
		case "comment":
			return "评论"
		case "comments_hdr":
			return "评论"
		case "no_comments":
			return "暂无评论。"
		case "loading_comments":
			return "正在加载评论..."
		}
	}
	switch key {
	case "edit":
		return "Edit"
	case "comment":
		return "Comment"
	case "comments_hdr":
		return "Comments"
	case "no_comments":
		return "No comments yet."
	case "loading_comments":
		return "Loading comments..."
	default:
		return key
	}
}

func (m *App) renderGHDetailHeader(icon, itemState string, number int, fullTitle string, width int, focused bool) (string, []hitRegion) {
	if width <= 0 {
		return "", nil
	}
	tColor := ColorTextBright
	if focused {
		tColor = ColorBlue
	}
	editPill := renderToolbarPill("✎", m.ghDetailBtnLabel("edit"), ColorBlue, false)
	layoutBtn, closeBtn, controlsGroup := m.renderDetailHeaderControls()
	sp1Bg := surfaceStyle(ColorText, ColorBg).Render(" ")
	sp2 := surfaceStyle(ColorText, ColorBg).Render("  ")
	fullRight := editPill + sp1Bg + controlsGroup

	iconColor := ColorGreen
	switch strings.ToLower(itemState) {
	case "closed", "merged":
		iconColor = ColorPurple
	case "draft":
		iconColor = ColorTextMuted
	}

	leadPad := surfaceStyle(tColor, ColorBg).Render("  ")
	iconStyled := surfaceStyle(iconColor, ColorBg).Bold(true).Render(icon)
	iconW := lipgloss.Width(icon)
	sp1 := surfaceStyle(tColor, ColorBg).Render(" ")
	numStr := fmt.Sprintf("#%d", number)
	numStyled := surfaceStyle(tColor, ColorBg).Bold(true).Render(numStr)
	openGlyph := surfaceStyle(ColorBlue, ColorBg).Bold(true).Render(" ↗")
	openW := lipgloss.Width(openGlyph)

	prefixW := 2 + iconW + 1 + len(numStr) + 2
	includeEdit := true
	rightGroup := fullRight
	if width-lipgloss.Width(fullRight)-prefixW-4 < 4 {
		includeEdit = false
		rightGroup = controlsGroup
	}
	rightW := lipgloss.Width(rightGroup)

	buildLeft := func(rw int) (string, int, []hitRegion) {
		maxTitleW := max(4, width-rw-prefixW-4)
		truncTitle := truncateText(fullTitle, maxTitleW)
		titleW := lipgloss.Width(truncTitle)
		titleStyled := surfaceStyle(tColor, ColorBg).Bold(true).Render(truncTitle)
		left := leadPad + iconStyled + sp1 + numStyled + sp2 + titleStyled + openGlyph
		hits := make([]hitRegion, 0, 7)
		if !strings.EqualFold(itemState, "merged") {
			hits = append(hits, hitRegion{X1: 2, X2: 2 + iconW, ID: "gh:change_state"})
		}
		numX1 := 2 + iconW + 1
		numX2 := numX1 + len(numStr)
		hits = append(hits,
			hitRegion{X1: numX1, X2: numX2, ID: fmt.Sprintf("gh:copy_number:%d", number)},
			hitRegion{X1: prefixW, X2: prefixW + titleW, ID: "gh:title_tooltip"},
			hitRegion{X1: prefixW + titleW, X2: prefixW + titleW + openW, ID: "gh:open_item"},
		)
		return left, lipgloss.Width(left), hits
	}

	leftStr, leftW, hits := buildLeft(rightW)
	gap := width - leftW - rightW
	if gap < 1 && includeEdit {
		includeEdit = false
		rightGroup = controlsGroup
		rightW = lipgloss.Width(rightGroup)
		leftStr, leftW, hits = buildLeft(rightW)
		gap = width - leftW - rightW
	}
	if gap >= 1 {
		x := leftW + gap
		if includeEdit {
			editW := lipgloss.Width(editPill)
			hits = append(hits, hitRegion{X1: x, X2: x + editW, ID: "gh:edit_item"})
			x += editW + 1
		}
		hits = append(hits, detailHeaderControlHits(x, layoutBtn, closeBtn)...)
		return leftStr + surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", gap)) + rightGroup, hits
	}
	return padSurface(leftStr, width, ColorBg), hits
}

func (m *App) renderGitHubDetailPane(kind string, number int, icon, itemState, fullTitle, htmlURL string, meta []ghMetaPair, labels []string, body string, width, height, contentW int, focused bool) string {
	totalAvailH := max(1, height-2)
	inlineOpen := m.ghInlineCommentOpen && (m.ghInlineCommentTarget == 0 || m.ghInlineCommentTarget == number) && totalAvailH >= 7
	taH := 4
	bodyH := totalAvailH
	if inlineOpen {
		if totalAvailH < 12 {
			taH = clamp(totalAvailH-7, 2, 4)
		}
		composerH := 1 + (taH + 2) + 1
		bodyH = max(3, totalAvailH-composerH)
		m.detail.GHInlineStartRelY = 2 + bodyH
		m.detail.GHInlineFooterRelY = 2 + bodyH + 1 + (taH + 2)
	} else {
		m.detail.GHInlineStartRelY = -1
		m.detail.GHInlineFooterRelY = -1
		m.detail.GHInlineCancelHit = hitRegion{}
		m.detail.GHInlineSubmitHit = hitRegion{}
	}

	m.detail.GHFullTitle = fullTitle
	m.detail.GHHeaderState = itemState
	hdrRow, hdrHits := m.renderGHDetailHeader(icon, itemState, number, fullTitle, width, focused)
	m.detail.GHHeaderHits = hdrHits

	lines := make([]string, 0, height)
	lines = append(lines, hdrRow)
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))

	m.detail.CommitVP.Width = contentW
	m.detail.CommitVP.Height = bodyH

	sbGap := padSurface(" ", 1, ColorBg)
	imgCount := len(m.detailImageCache)
	imgLoading := len(m.detailImageLoading)
	comments := m.ghComments[number]
	commentCount := len(comments)
	commitCount := len(m.commits)
	commentsLoading := m.ghCommentsLoading[number]
	labelSig := strings.Join(labels, "\x00")
	if m.detail.lastGHVPValid &&
		m.detail.lastGHVPKind == kind &&
		m.detail.lastGHVPNumber == number &&
		m.detail.lastGHVPWidth == contentW &&
		m.detail.lastGHVPImageCount == imgCount &&
		m.detail.lastGHVPImgLoading == imgLoading &&
		m.detail.lastGHVPCommentCount == commentCount &&
		m.detail.lastGHVPCommitCount == commitCount &&
		m.detail.lastGHVPCommentsLoad == commentsLoading &&
		m.detail.lastGHVPTheme == m.theme.Name &&
		m.detail.lastGHVPTrans == m.transparent &&
		m.detail.lastGHVPLang == m.lang &&
		m.detail.lastGHVPWordWrap == m.wordWrap &&
		m.detail.lastGHVPLabelSig == labelSig {
		vpBody := m.detail.CommitVP.View()
		total := m.detail.CommitVP.TotalLineCount()
		sb := renderScrollbar(bodyH, total, m.detail.CommitVP.YOffset, bodyH)
		vpLines := strings.Split(vpBody, "\n")
		for i := 0; i < bodyH; i++ {
			l := ""
			if i < len(vpLines) {
				l = vpLines[i]
			}
			if !TransparentMode {
				l = paintOpaqueBg(l, ColorBg)
			}
			lines = append(lines, padSurface(l, contentW, ColorBg)+sb[i]+sbGap)
		}
		if inlineOpen {
			lines = append(lines, m.renderGHInlineCommentComposer(width, taH)...)
		}
		return joinPaneLines(lines, width, height, ColorBg)
	}

	m.detail.DetailLineURL = make(map[int]string)
	m.detail.DetailLineHits = make(map[int][]mdLineHit)
	m.detail.DetailImageLines = make(map[int]string)
	m.detail.GHLabelHits = m.detail.GHLabelHits[:0]
	m.detail.GHCommitHits = m.detail.GHCommitHits[:0]
	m.detail.GHStateBadgeHit = nil
	m.detail.GHOpenURLHit = nil
	m.detail.GHCopyURLHit = nil
	m.detail.GHCommentBtnLine = -1
	m.detail.GHCommentBtnX1 = 0
	m.detail.GHCommentBtnX2 = 0
	var b strings.Builder
	curLineIdx := 0
	writeContentLine := func(line, linkURL string) {
		b.WriteString(line)
		b.WriteByte('\n')
		if linkURL != "" {
			m.detail.DetailLineURL[curLineIdx] = linkURL
		}
		curLineIdx++
	}

	for _, mp := range meta {
		if mp.Value == "" {
			continue
		}
		fg := mp.Color
		if fg == "" {
			fg = ColorText
		}
		var valRendered string
		if mp.BadgeBg != "" {
			valRendered = lipgloss.NewStyle().Background(mp.BadgeBg).Foreground(fg).Bold(mp.Bold).Render(" " + mp.Value + " ")
		} else {
			valRendered = surfaceStyle(fg, ColorBg).Render(mp.Value)
		}
		prefix := "  " + surfaceStyle(ColorTextMuted, ColorBg).Bold(true).Render(padRight(mp.Label, 11))
		row := prefix + valRendered
		if mp.StateAction {
			prefixW := lipgloss.Width(prefix)
			m.detail.GHStateBadgeHit = &ghStateBadgeHit{
				Line: curLineIdx,
				X1:   prefixW,
				X2:   prefixW + lipgloss.Width(valRendered),
			}
		}
		writeContentLine(row, "")
	}
	if len(labels) > 0 {
		lblPrefix := "  " + lipgloss.NewStyle().Foreground(ColorTextMuted).Bold(true).Render(padRight(m.tr.MetaLabels, 11))
		contPrefix := strings.Repeat(" ", 13)
		curRow := lblPrefix
		curX := 13
		for _, lbl := range labels {
			pill := lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorBlue).
				Render(" " + lbl + " ")
			pw := lipgloss.Width(pill)
			if curX > 13 && curX+1+pw > max(16, contentW-1) {
				writeContentLine(curRow, "")
				curRow = contPrefix
				curX = 13
			}
			if curX > 13 {
				curRow += " "
				curX++
			}
			m.detail.GHLabelHits = append(m.detail.GHLabelHits, ghLabelHit{
				Line:  curLineIdx,
				X1:    curX,
				X2:    curX + pw,
				Label: lbl,
			})
			curRow += pill
			curX += pw
		}
		writeContentLine(curRow, "")
	}
	if htmlURL != "" {
		openBtn := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBlue).Bold(true).Render(" ↗ ")
		sep := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBorder).Render("│")
		copyBtn := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorButtonFg).Render(" ⧉ ")
		openW := lipgloss.Width(openBtn)
		sepW := lipgloss.Width(sep)
		copyW := lipgloss.Width(copyBtn)
		groupW := openW + sepW + copyW
		urlMaxW := max(12, contentW-16-groupW)
		urlPrefix := "  " +
			surfaceStyle(ColorTextMuted, ColorBg).Bold(true).Render(padRight("URL:", 11)) +
			surfaceStyle(ColorBlue, ColorBg).Render(truncateText(htmlURL, urlMaxW))
		prefixW := lipgloss.Width(urlPrefix)
		openX1 := prefixW + 1
		copyX1 := openX1 + openW + sepW
		m.detail.GHOpenURLHit = &ghURLBtnHit{Line: curLineIdx, X1: openX1, X2: openX1 + openW, URL: htmlURL}
		m.detail.GHCopyURLHit = &ghURLBtnHit{Line: curLineIdx, X1: copyX1, X2: copyX1 + copyW, URL: htmlURL}
		urlRow := urlPrefix + surfaceStyle(ColorText, ColorBg).Render(" ") + openBtn + sep + copyBtn
		writeContentLine(urlRow, "")
	}

	resolveCommit := func(tok string) (string, string, bool) {
		if !isLowerHexSHA(tok) {
			return "", "", false
		}
		for _, cm := range m.commits {
			if strings.HasPrefix(cm.Hash, tok) {
				sh := cm.ShortHash
				if sh == "" && len(cm.Hash) > 7 {
					sh = cm.Hash[:7]
				}
				return cm.Hash, sh, true
			}
		}
		return "", "", false
	}

	appendMarkdownBody := func(mdText string) {
		for _, ml := range renderMarkdownLinesWithResolver(mdText, contentW, m.wordWrap, resolveCommit) {
			if len(ml.Hits) > 0 {
				m.detail.DetailLineHits[curLineIdx] = append(m.detail.DetailLineHits[curLineIdx], ml.Hits...)
				for _, h := range ml.Hits {
					if h.Commit != "" {
						m.detail.GHCommitHits = append(m.detail.GHCommitHits, ghCommitHit{
							Line:      curLineIdx,
							X1:        h.X1,
							X2:        h.X2,
							Hash:      h.Commit,
							ShortHash: h.Short,
						})
					}
				}
			}
			if ml.IsImage && ml.URL != "" {
				m.detail.DetailImageLines[curLineIdx] = ml.URL
				writeContentLine(ml.Text, "")
			} else {
				writeContentLine(ml.Text, ml.URL)
			}
		}
	}

	imgs := ExtractMarkdownImages(body)
	if len(imgs) > 0 {
		firstURL := imgs[0].URL
		maxCols, maxRows := m.detailImageDims()
		imgKey := imageCacheKey{url: firstURL, maxCols: maxCols, maxRows: maxRows}
		if rendered, ok := m.detailImageCache[imgKey]; ok && rendered != "" {
			writeContentLine("", "")
			imgMargin := surfaceStyle(ColorText, ColorBg).Render("  ")
			for _, il := range strings.Split(strings.TrimSuffix(rendered, "\n"), "\n") {
				m.detail.DetailImageLines[curLineIdx] = firstURL
				writeContentLine(imgMargin+il, "")
			}
		} else if m.detailImageLoading[imgKey] {
			writeContentLine(surfaceStyle(ColorText, ColorBg).Render("  ")+paintSolidBg(m.spinner.View(), ColorBg), "")
		}
	}

	writeContentLine("", "")
	if strings.TrimSpace(body) == "" {
		writeContentLine("  "+StyleMuted.Render(m.tr.NoDescription), "")
	} else {
		appendMarkdownBody(body)
	}

	// Comments section: full-width solid hairline above header, full-width dashed ╌ between comments
	topDivLine := surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("─", max(8, contentW)))
	divLine := surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(8, contentW)))
	writeContentLine("", "")
	writeContentLine(topDivLine, "")
	hdrTxt := "  " + m.ghDetailBtnLabel("comments_hdr")
	hdrLine := surfaceStyle(ColorTextBright, ColorBg).Bold(true).Render(hdrTxt)
	if len(comments) > 0 {
		badge := lipgloss.NewStyle().
			Background(ColorButtonBg).
			Foreground(ColorBlue).
			Bold(true).
			Render(" " + formatBadgeCount(len(comments)) + " ")
		hdrLine += surfaceStyle(ColorText, ColorBg).Render(" ") + badge
	}
	commentPill := renderToolbarPill("+", m.ghDetailBtnLabel("comment"), ColorSelectionFg, true)
	leftHdrW := lipgloss.Width(hdrLine)
	pillW := lipgloss.Width(commentPill)
	rightMargin := 2
	hdrGap := max(1, contentW-rightMargin-leftHdrW-pillW)
	m.detail.GHCommentBtnLine = curLineIdx
	m.detail.GHCommentBtnX1 = leftHdrW + hdrGap
	m.detail.GHCommentBtnX2 = leftHdrW + hdrGap + pillW
	writeContentLine(hdrLine+surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", hdrGap))+commentPill, "")
	if commentsLoading && len(comments) == 0 {
		writeContentLine(surfaceStyle(ColorText, ColorBg).Render("  ")+paintSolidBg(m.spinner.View(), ColorBg), "")
	} else if len(comments) == 0 {
		for _, ln := range renderEmptyState(contentW, 4, "", m.ghDetailBtnLabel("no_comments"), ColorBg) {
			writeContentLine(ln, "")
		}
	} else {
		for _, c := range comments {
			writeContentLine(divLine, "")
			rel := formatCompactRelTime(c.CreatedAt, m.lang)
			if rel == "" {
				rel = formatRelativeTime(c.CreatedAt)
			}
			cMeta := "  " +
				lipgloss.NewStyle().Foreground(ColorBlue).Bold(true).Render("@"+c.Author) +
				lipgloss.NewStyle().Foreground(ColorTextMuted).Render(" · "+rel)
			writeContentLine(cMeta, c.HTMLURL)
			appendMarkdownBody(c.Body)
		}
	}

	m.detail.CommitVP.Width = contentW
	m.detail.CommitVP.Height = bodyH
	m.detail.CommitVP.SetContent(b.String())
	m.detail.lastGHVPValid = true
	m.detail.lastGHVPKind = kind
	m.detail.lastGHVPNumber = number
	m.detail.lastGHVPWidth = contentW
	m.detail.lastGHVPImageCount = imgCount
	m.detail.lastGHVPImgLoading = imgLoading
	m.detail.lastGHVPCommentCount = commentCount
	m.detail.lastGHVPCommitCount = commitCount
	m.detail.lastGHVPCommentsLoad = commentsLoading
	m.detail.lastGHVPTheme = m.theme.Name
	m.detail.lastGHVPTrans = m.transparent
	m.detail.lastGHVPLang = m.lang
	m.detail.lastGHVPWordWrap = m.wordWrap
	m.detail.lastGHVPLabelSig = labelSig
	vpBody := m.detail.CommitVP.View()
	total := m.detail.CommitVP.TotalLineCount()
	sb := renderScrollbar(bodyH, total, m.detail.CommitVP.YOffset, bodyH)
	vpLines := strings.Split(vpBody, "\n")
	for i := 0; i < bodyH; i++ {
		l := ""
		if i < len(vpLines) {
			l = vpLines[i]
		}
		if !TransparentMode {
			l = paintOpaqueBg(l, ColorBg)
		}
		lines = append(lines, padSurface(l, contentW, ColorBg)+sb[i]+sbGap)
	}
	if inlineOpen {
		lines = append(lines, m.renderGHInlineCommentComposer(width, taH)...)
	}
	return joinPaneLines(lines, width, height, ColorBg)
}

func (m *App) renderGHInlineCommentComposer(width, taH int) []string {
	out := make([]string, 0, 1+taH+2+1)
	out = append(out, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("─", max(1, width))))

	inputBg := ColorPanelHeaderBg
	boxW := max(12, width-4)
	innerAreaW := max(8, boxW-2)
	bColor := ColorBorder
	if m.focus == FocusGHComment {
		bColor = ColorBorderActive
	}
	m.ghInlineCommentInput.Prompt = ""
	m.ghInlineCommentInput.ShowLineNumbers = false
	m.ghInlineCommentInput.Placeholder = m.ghModalText("comment_placeholder")
	m.ghInlineCommentInput.SetWidth(innerAreaW)
	m.ghInlineCommentInput.SetHeight(taH)
	for _, st := range []*textarea.Style{&m.ghInlineCommentInput.FocusedStyle, &m.ghInlineCommentInput.BlurredStyle} {
		if TransparentMode {
			st.Base = lipgloss.NewStyle().Foreground(ColorText)
			st.Text = lipgloss.NewStyle().Foreground(ColorTextBright)
			st.Placeholder = lipgloss.NewStyle().Foreground(ColorTextMuted)
			st.CursorLine = lipgloss.NewStyle()
			st.EndOfBuffer = lipgloss.NewStyle()
			st.Prompt = lipgloss.NewStyle()
		} else {
			st.Base = lipgloss.NewStyle().Background(inputBg).Foreground(ColorText)
			st.Text = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextBright)
			st.Placeholder = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextMuted)
			st.CursorLine = lipgloss.NewStyle().Background(inputBg)
			st.EndOfBuffer = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextDim)
			st.Prompt = lipgloss.NewStyle().Background(inputBg)
		}
	}
	rawBody := paintOpaqueBg(m.ghInlineCommentInput.View(), inputBg)
	if !TransparentMode {
		bRawLines := strings.Split(rawBody, "\n")
		for bi, bl := range bRawLines {
			bRawLines[bi] = padStyledRight(bl, innerAreaW, inputBg)
		}
		rawBody = strings.Join(bRawLines, "\n")
	}
	boxSt := lipgloss.NewStyle().
		Foreground(ColorText).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(bColor).
		Width(boxW)
	if !TransparentMode {
		boxSt = boxSt.Background(inputBg).BorderBackground(ColorBg)
	}
	leadPad := surfaceStyle(ColorText, ColorBg).Render("  ")
	for _, bl := range strings.Split(boxSt.Render(rawBody), "\n") {
		out = append(out, padSurface(leadPad+bl, width, ColorBg))
	}

	cancelBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorButtonFg).
		Render(" " + m.tr.ConfirmCancelBtn + " ")
	var submitBtn string
	if m.ghInlineCommentSubmitting {
		sp := m.spinner.View()
		if !TransparentMode {
			sp = paintSolidBg(sp, ColorSelectionBg)
		}
		sbSt := lipgloss.NewStyle().Background(ColorSelectionBg).Foreground(ColorSelectionFg).Bold(true)
		submitBtn = sbSt.Render(" ") + sp + sbSt.Render(" ")
	} else {
		submitBtn = lipgloss.NewStyle().
			Background(ColorSelectionBg).
			Foreground(ColorSelectionFg).
			Bold(true).
			Render(" " + m.ghModalText("comment_submit") + " ")
	}
	cancelW := lipgloss.Width(cancelBtn)
	submitW := lipgloss.Width(submitBtn)
	rightMargin := 2
	leftGap := max(2, width-rightMargin-cancelW-submitW)
	m.detail.GHInlineCancelHit = hitRegion{X1: leftGap, X2: leftGap + cancelW, ID: "gh:inline_comment_cancel"}
	m.detail.GHInlineSubmitHit = hitRegion{X1: leftGap + cancelW, X2: leftGap + cancelW + submitW, ID: "gh:inline_comment_submit"}
	footer := surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", leftGap)) + cancelBtn + submitBtn
	out = append(out, padSurface(footer, width, ColorBg))
	return out
}

func wrapPlainLines(s string, width int) []string {
	if width <= 4 || len(s) <= width || plainDisplayWidth(s) <= width {
		return []string{s}
	}
	out := make([]string, 0, len(s)/width+1)
	var cur strings.Builder
	curW := 0
	for _, r := range s {
		var rw int
		if r >= 0x20 && r < 0x7f {
			rw = 1
		} else {
			rw = runewidth.RuneWidth(r)
		}
		if curW+rw > width && curW > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
		}
		cur.WriteRune(r)
		curW += rw
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
