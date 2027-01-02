package wiki52poke

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// EvolutionStep represents one directed edge in a Pokemon's evolution chain.
type EvolutionStep struct {
	FromName  string
	FromForm  string
	ToName    string
	ToForm    string
	Stage     int
	Condition string
	Method    string
	Level     *int
	Item      string
	Notes     string
}

type evoCell struct {
	Kind      string // "pokemon", "condition", "arrow", "empty"
	Name      string
	Form      string
	IsSelf    bool
	Stage     int
	Direction string
	Condition string
	Method    string
	Level     *int
	Item      string
}

var (
	reArrowChars  = regexp.MustCompile(`[→←↑↓↗↖↙↘]`)
	reEvoLevel    = regexp.MustCompile(`等级\s*(\d+)`)
	reEvoUseItem  = regexp.MustCompile(`使用\s*(.+?)(?:\s*$|\s*[（(])`)
	reEvoTradeItm = regexp.MustCompile(`携带\s*(.+?)\s*(?:交换|通信|$)`)
	reStageDigit  = regexp.MustCompile(`(\d)`)
)

// ParseEvolutionChain extracts evolution steps from all evolution tables under the "进化"
// section of a 52Poké Pokemon detail page HTML (supporting multi-table regional branches such
// as Meowth, Wooper, Slowpoke, and Sneasel while stopping at the next h2/h3 heading).
func ParseEvolutionChain(html, currentNameZh string) []EvolutionStep {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}

	var tables []*goquery.Selection
	doc.Find("h3").EachWithBreak(func(_ int, h *goquery.Selection) bool {
		txt := ToSimplified(CleanInlineText(h.Text()))
		if !strings.Contains(txt, "进化") || strings.Contains(txt, "形态") || strings.Contains(txt, "退化") {
			return true
		}

		// Handle both classic MediaWiki <h3> siblings and MW 1.42+ <div class="mw-heading mw-heading3"> wrappers.
		anchor := h
		if p := h.Parent(); p.Length() > 0 && (p.HasClass("mw-heading") || (h.NextAll().Length() == 0 && p.NextAll().Length() > 0)) {
			anchor = p
		}

		for sib := anchor.Next(); sib.Length() > 0; sib = sib.Next() {
			if isEvolutionSectionBoundary(sib) {
				break
			}
			tables = append(tables, collectTopLevelTables(sib)...)
		}
		if len(tables) > 0 {
			return false
		}
		return true
	})

	if len(tables) == 0 {
		return nil
	}

	var merged []EvolutionStep
	seen := make(map[string]bool)
	for _, tbl := range tables {
		for _, step := range parseEvolutionTable(tbl) {
			key := evoStepKey(step.FromName, step.FromForm, step.ToName, step.ToForm)
			if seen[key] {
				continue
			}
			seen[key] = true
			merged = append(merged, step)
		}
	}
	return merged
}

func isEvolutionSectionBoundary(sel *goquery.Selection) bool {
	if sel == nil || sel.Length() == 0 {
		return false
	}
	switch goquery.NodeName(sel) {
	case "h2", "h3":
		return true
	}
	if sel.HasClass("mw-heading2") || sel.HasClass("mw-heading3") {
		return true
	}
	return sel.Find("h2, h3").Length() > 0
}

// collectTopLevelTables returns outer <table> elements within node without descending into
// nested inner pokemon-card tables inside an outer evolution table.
func collectTopLevelTables(node *goquery.Selection) []*goquery.Selection {
	if node == nil || node.Length() == 0 {
		return nil
	}
	if goquery.NodeName(node) == "table" {
		return []*goquery.Selection{node}
	}
	var out []*goquery.Selection
	node.Children().Each(func(_ int, child *goquery.Selection) {
		out = append(out, collectTopLevelTables(child)...)
	})
	return out
}

func parseEvolutionTable(table *goquery.Selection) []EvolutionStep {
	tbody := table.ChildrenFiltered("tbody")
	container := table
	if tbody.Length() > 0 {
		container = tbody.First()
	}
	rows := container.ChildrenFiltered("tr")
	if rows.Length() == 0 {
		return nil
	}
	grid := buildEvoCellGrid(rows)
	if len(grid) == 0 {
		return nil
	}
	return extractEvolutionSteps(grid)
}

func buildEvoCellGrid(rows *goquery.Selection) [][]*evoCell {
	numRows := rows.Length()
	if numRows == 0 {
		return nil
	}

	maxCols := 0
	rows.Each(func(_ int, row *goquery.Selection) {
		cols := 0
		row.ChildrenFiltered("td").Each(func(_ int, td *goquery.Selection) {
			cs := parseSpanAttr(td, "colspan")
			cols += cs
		})
		if cols > maxCols {
			maxCols = cols
		}
	})
	if maxCols == 0 {
		return nil
	}

	grid := make([][]*evoCell, numRows)
	for r := range grid {
		grid[r] = make([]*evoCell, maxCols)
	}

	rows.Each(func(rowIdx int, row *goquery.Selection) {
		colIdx := 0
		row.ChildrenFiltered("td").Each(func(_ int, td *goquery.Selection) {
			for colIdx < maxCols && grid[rowIdx][colIdx] != nil {
				colIdx++
			}
			if colIdx >= maxCols {
				return
			}
			rowspan := parseSpanAttr(td, "rowspan")
			colspan := parseSpanAttr(td, "colspan")
			info := classifyEvoCell(td)

			for r := 0; r < rowspan; r++ {
				for c := 0; c < colspan; c++ {
					ri, ci := rowIdx+r, colIdx+c
					if ri < numRows && ci < maxCols {
						grid[ri][ci] = info
					}
				}
			}
			colIdx += colspan
		})
	})

	return grid
}

func parseSpanAttr(sel *goquery.Selection, attr string) int {
	val, ok := sel.Attr(attr)
	if !ok {
		return 1
	}
	n, err := strconv.Atoi(strings.TrimSpace(val))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func classifyEvoCell(cell *goquery.Selection) *evoCell {
	innerTable := cell.Find("table").First()
	if innerTable.Length() > 0 {
		return extractPokemonFromEvoCell(innerTable)
	}

	text := ToSimplified(CleanInlineText(cell.Text()))
	if text != "" && isArrowOnly(text) {
		return &evoCell{Kind: "arrow", Direction: strings.TrimSpace(text)}
	}
	if len([]rune(strings.TrimSpace(text))) <= 1 {
		return &evoCell{Kind: "empty"}
	}
	return parseEvoConditionText(text)
}

func isArrowOnly(s string) bool {
	for _, r := range s {
		if !strings.ContainsRune("→←↑↓↗↖↙↘ ", r) {
			return false
		}
	}
	return true
}

func extractPokemonFromEvoCell(innerTable *goquery.Selection) *evoCell {
	nameCell := innerTable.Find("td.textblack").First()
	if nameCell.Length() == 0 {
		return &evoCell{Kind: "empty"}
	}
	link := nameCell.Find("a").First()
	if link.Length() == 0 {
		return &evoCell{Kind: "empty"}
	}
	name := ToSimplified(CleanInlineText(link.Text()))
	if name == "" {
		return &evoCell{Kind: "empty"}
	}
	isSelf := link.HasClass("mw-selflink")

	formText := ""
	if sm := nameCell.Find("small").First(); sm.Length() > 0 {
		raw := ToSimplified(CleanInlineText(sm.Text()))
		if raw != "" && strings.Contains(raw, "的样子") {
			formText = raw
		}
	}

	stage := -1
	innerTable.Find("small").EachWithBreak(func(_ int, sm *goquery.Selection) bool {
		t := ToSimplified(CleanInlineText(sm.Text()))
		if strings.Contains(t, "进化") || strings.Contains(t, "幼年") || strings.Contains(t, "未进化") {
			stage = inferEvoStage(t)
			return false
		}
		return true
	})

	return &evoCell{
		Kind:   "pokemon",
		Name:   name,
		Form:   formText,
		IsSelf: isSelf,
		Stage:  stage,
	}
}

func inferEvoStage(text string) int {
	if strings.Contains(text, "幼年") || strings.Contains(text, "未进化") {
		return 0
	}
	if m := reStageDigit.FindStringSubmatch(text); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	return -1
}

func parseEvoConditionText(text string) *evoCell {
	clean := strings.TrimSpace(reArrowChars.ReplaceAllString(text, ""))
	clean = reWhitespace.ReplaceAllString(clean, " ")

	method := "other"
	var level *int
	item := ""

	if m := reEvoLevel.FindStringSubmatch(clean); len(m) == 2 {
		if lv, err := strconv.Atoi(m[1]); err == nil {
			method = "level-up"
			level = &lv
		}
	}
	if m := reEvoUseItem.FindStringSubmatch(clean); len(m) == 2 {
		method = "item"
		item = strings.TrimSpace(m[1])
	}
	if strings.Contains(clean, "交换") || strings.Contains(clean, "通信") || strings.Contains(clean, "连接") {
		method = "trade"
		if m := reEvoTradeItm.FindStringSubmatch(clean); len(m) == 2 {
			item = strings.TrimSpace(m[1])
		}
	}
	if strings.Contains(clean, "亲密度") || strings.Contains(clean, "友好度") {
		method = "friendship"
	}
	if strings.Contains(clean, "联系绳") {
		method = "item"
		item = "联系绳"
	}

	return &evoCell{
		Kind:      "condition",
		Condition: clean,
		Method:    method,
		Level:     level,
		Item:      item,
	}
}

func evoStepKey(fromName, fromForm, toName, toForm string) string {
	return fromName + "|" + fromForm + "|" + toName + "|" + toForm
}

func buildEvoStep(from, to, cond *evoCell) EvolutionStep {
	step := EvolutionStep{
		FromName: from.Name,
		FromForm: from.Form,
		ToName:   to.Name,
		ToForm:   to.Form,
		Stage:    to.Stage,
		Method:   "other",
	}
	if cond != nil {
		step.Condition = cond.Condition
		if cond.Method != "" {
			step.Method = cond.Method
		}
		step.Level = cond.Level
		step.Item = cond.Item
	}
	return step
}

func extractEvolutionSteps(grid [][]*evoCell) []EvolutionStep {
	pokemonCount := 0
	for _, row := range grid {
		for _, cell := range row {
			if cell != nil && cell.Kind == "pokemon" {
				pokemonCount++
			}
		}
	}
	if pokemonCount <= 1 {
		return nil
	}

	var steps []EvolutionStep
	seen := make(map[string]bool)

	// Strategy 1: linear row scan [pokemon] [condition] [pokemon]
	for _, row := range grid {
		rowLen := len(row)
		for i := 0; i < rowLen; {
			cell := row[i]
			if cell == nil || cell.Kind != "pokemon" {
				i++
				continue
			}
			from := cell
			var cond *evoCell
			j := i + 1
			for j < rowLen {
				next := row[j]
				if next == nil || next.Kind == "empty" || next.Kind == "arrow" {
					j++
					continue
				}
				if next.Kind == "condition" {
					cond = next
					j++
					continue
				}
				if next.Kind == "pokemon" {
					if cond != nil {
						key := evoStepKey(from.Name, from.Form, next.Name, next.Form)
						if !seen[key] {
							seen[key] = true
							steps = append(steps, buildEvoStep(from, next, cond))
						}
					}
					from = next
					cond = nil
					j++
					continue
				}
				break
			}
			i = j
		}
	}

	// Strategy 2: arrow-based branching (e.g. Eevee)
	arrowSourceCounts := make(map[string]int)
	for rIdx, row := range grid {
		for cIdx, cell := range row {
			if cell == nil || cell.Kind != "arrow" {
				continue
			}
			srcR, srcC, ok := findArrowSource(grid, rIdx, cIdx, cell.Direction)
			if !ok {
				continue
			}
			sourceCell := grid[srcR][srcC]
			tgtR, tgtC, cond, okTgt := findArrowTargetAndCondition(grid, rIdx, cIdx, cell.Direction)
			if !okTgt || sourceCell == nil || sourceCell.Kind != "pokemon" {
				continue
			}
			targetCell := grid[tgtR][tgtC]
			if targetCell == nil || targetCell.Kind != "pokemon" {
				continue
			}
			arrowSourceCounts[sourceCell.Name]++
			key := evoStepKey(sourceCell.Name, sourceCell.Form, targetCell.Name, targetCell.Form)
			if !seen[key] {
				seen[key] = true
				steps = append(steps, buildEvoStep(sourceCell, targetCell, cond))
				revKey := evoStepKey(targetCell.Name, targetCell.Form, sourceCell.Name, sourceCell.Form)
				if seen[revKey] {
					delete(seen, revKey)
					filtered := steps[:0]
					for _, s := range steps {
						if s.FromName == targetCell.Name && s.FromForm == targetCell.Form &&
							s.ToName == sourceCell.Name && s.ToForm == sourceCell.Form {
							continue
						}
						filtered = append(filtered, s)
					}
					steps = filtered
				}
			}
		}
	}

	// Fix symmetric layout reverse-direction steps pointing into center hub Pokemon
	if len(arrowSourceCounts) > 0 {
		centerName := ""
		maxCnt := 0
		for name, cnt := range arrowSourceCounts {
			if cnt > maxCnt || (cnt == maxCnt && name < centerName) {
				maxCnt = cnt
				centerName = name
			}
		}
		fixed := make([]EvolutionStep, 0, len(steps))
		for _, step := range steps {
			if step.ToName == centerName && step.FromName != centerName {
				revKey := evoStepKey(step.FromName, step.FromForm, step.ToName, step.ToForm)
				fwdKey := evoStepKey(step.ToName, step.ToForm, step.FromName, step.FromForm)
				if !seen[fwdKey] {
					delete(seen, revKey)
					seen[fwdKey] = true
					step.FromName, step.ToName = step.ToName, step.FromName
					step.FromForm, step.ToForm = step.ToForm, step.FromForm
					fixed = append(fixed, step)
				}
			} else {
				fixed = append(fixed, step)
			}
		}
		steps = fixed
	}

	return steps
}

func findArrowSource(grid [][]*evoCell, row, col int, direction string) (int, int, bool) {
	var searchRows []int
	switch {
	case strings.ContainsAny(direction, "↑↗↖"):
		for r := row + 1; r < len(grid); r++ {
			searchRows = append(searchRows, r)
		}
	case strings.ContainsAny(direction, "↓↙↘"):
		for r := row - 1; r >= 0; r-- {
			searchRows = append(searchRows, r)
		}
	default:
		return 0, 0, false
	}

	dcOrder := []int{-1, 1, -2, 2}
	if strings.ContainsAny(direction, "↖↙") {
		dcOrder = []int{1, -1, 2, -2}
	}
	maxCols := len(grid[0])

	for _, r := range searchRows {
		if cell := grid[r][col]; cell != nil && cell.Kind == "pokemon" {
			return r, col, true
		}
	}
	for _, r := range searchRows {
		for _, dc := range dcOrder {
			c := col + dc
			if c >= 0 && c < maxCols {
				if cell := grid[r][c]; cell != nil && cell.Kind == "pokemon" {
					return r, c, true
				}
			}
		}
	}
	return 0, 0, false
}

func findArrowTargetAndCondition(grid [][]*evoCell, row, col int, direction string) (int, int, *evoCell, bool) {
	var searchRows []int
	switch {
	case strings.ContainsAny(direction, "↑↗↖"):
		for r := row - 1; r >= 0; r-- {
			searchRows = append(searchRows, r)
		}
	case strings.ContainsAny(direction, "↓↙↘"):
		for r := row + 1; r < len(grid); r++ {
			searchRows = append(searchRows, r)
		}
	default:
		return 0, 0, nil, false
	}

	maxCols := len(grid[0])
	targetR, targetC, found := 0, 0, false

	for _, r := range searchRows {
		if cell := grid[r][col]; cell != nil && cell.Kind == "pokemon" {
			targetR, targetC, found = r, col, true
			break
		}
	}
	if !found {
		dcOrder := []int{-1, 1, -2, 2}
		if strings.ContainsAny(direction, "↗↘") {
			dcOrder = []int{1, -1, 2, -2}
		}
		for _, r := range searchRows {
			for _, dc := range dcOrder {
				c := col + dc
				if c >= 0 && c < maxCols {
					if cell := grid[r][c]; cell != nil && cell.Kind == "pokemon" {
						targetR, targetC, found = r, c, true
						break
					}
				}
			}
			if found {
				break
			}
		}
	}
	if !found {
		return 0, 0, nil, false
	}

	minR, maxR := row, targetR
	if minR > maxR {
		minR, maxR = maxR, minR
	}

	var cond *evoCell
	for r := minR + 1; r < maxR; r++ {
		if cell := grid[r][col]; cell != nil && cell.Kind == "condition" {
			cond = cell
			break
		}
	}
	if cond == nil {
		colSet := map[int]bool{targetC: true, col - 1: true, col + 1: true, targetC - 1: true, targetC + 1: true}
		var cols []int
		for c := range colSet {
			if c != col && c >= 0 && c < maxCols {
				cols = append(cols, c)
			}
		}
		sort.Ints(cols)
		for _, c := range cols {
			for r := minR; r <= maxR; r++ {
				if cell := grid[r][c]; cell != nil && cell.Kind == "condition" {
					cond = cell
					break
				}
			}
			if cond != nil {
				break
			}
		}
	}

	return targetR, targetC, cond, true
}
