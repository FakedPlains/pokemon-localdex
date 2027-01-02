package wiki52poke

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// GenerationStructuredData stores parsed structured UI blocks for a generation/version change entry
// (e.g. Legends: Arceus agile/strong style tables, Champions stat cards & adjustment history).
type GenerationStructuredData struct {
	Blocks []GenerationContentBlock `json:"blocks"`
}

// GenerationContentBlock represents one semantic block inside a generation change entry.
// Supported types: "text", "list", "kv", "table", "collapsible".
type GenerationContentBlock struct {
	Type     string                   `json:"type"`
	Title    string                   `json:"title,omitempty"`
	Text     string                   `json:"text,omitempty"`
	Items    []string                 `json:"items,omitempty"`
	Pairs    []GenerationKVPair       `json:"pairs,omitempty"`
	Rows     [][]GenerationTableCell  `json:"rows,omitempty"`
	Children []GenerationContentBlock `json:"children,omitempty"`
}

// GenerationKVPair represents one label/value entry inside a "kv" stat card block.
type GenerationKVPair struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Full  bool   `json:"full,omitempty"`
}

// GenerationTableCell represents one cell inside a "table" block, preserving header/span metadata.
type GenerationTableCell struct {
	Text     string `json:"text"`
	IsHeader bool   `json:"isHeader,omitempty"`
	ColSpan  int    `json:"colSpan,omitempty"`
	RowSpan  int    `json:"rowSpan,omitempty"`
}

func cleanGenInlineText(s string) string {
	s = CleanWikiSummary(s)
	s = strings.ReplaceAll(s, "[折叠]", "")
	s = strings.ReplaceAll(s, "[展开]", "")
	s = strings.ReplaceAll(s, "[摺疊]", "")
	s = strings.ReplaceAll(s, "[展開]", "")
	return strings.TrimSpace(ToSimplified(s))
}

func hasRichGenerationBlocks(blocks []GenerationContentBlock) bool {
	for _, b := range blocks {
		switch b.Type {
		case "kv", "table", "collapsible":
			return true
		}
	}
	return false
}

// parseGenerationNode converts one top-level DOM node inside a generation-change subsection
// into structured content blocks without duplicating nested-table text.
func parseGenerationNode(sel *goquery.Selection) []GenerationContentBlock {
	if sel == nil || sel.Length() == 0 {
		return nil
	}
	nodeName := goquery.NodeName(sel)
	switch nodeName {
	case "ul", "ol":
		var items []string
		sel.ChildrenFiltered("li").Each(func(_ int, li *goquery.Selection) {
			if t := cleanGenInlineText(li.Text()); t != "" {
				items = append(items, t)
			}
		})
		if len(items) == 0 {
			return nil
		}
		return []GenerationContentBlock{{Type: "list", Items: items}}
	case "dl":
		var items []string
		sel.ChildrenFiltered("dt, dd").Each(func(_ int, ch *goquery.Selection) {
			if t := cleanGenInlineText(ch.Text()); t != "" {
				items = append(items, t)
			}
		})
		if len(items) == 0 {
			return nil
		}
		return []GenerationContentBlock{{Type: "list", Items: items}}
	case "table":
		return parseGenerationTable(sel, "")
	case "p":
		if t := cleanGenInlineText(sel.Text()); t != "" {
			return []GenerationContentBlock{{Type: "text", Text: t}}
		}
		return nil
	case "div":
		if sel.HasClass("mw-collapsible") {
			if blk := parseCollapsibleBlock(sel); blk != nil {
				return []GenerationContentBlock{*blk}
			}
			return nil
		}
		// If a wrapper div contains structured children (tables, lists, collapsibles), recurse
		// instead of flattening its entire subtree into raw text.
		var out []GenerationContentBlock
		hasBlockChild := false
		sel.Children().Each(func(_ int, ch *goquery.Selection) {
			name := goquery.NodeName(ch)
			if name == "table" || name == "ul" || name == "ol" || name == "dl" || name == "p" || name == "div" {
				hasBlockChild = true
				out = append(out, parseGenerationNode(ch)...)
			}
		})
		if hasBlockChild {
			return out
		}
		if t := cleanGenInlineText(sel.Text()); t != "" {
			return []GenerationContentBlock{{Type: "text", Text: t}}
		}
		return nil
	default:
		return nil
	}
}

func directTableRows(tbl *goquery.Selection) []*goquery.Selection {
	var rows []*goquery.Selection
	tbl.Children().Each(func(_ int, ch *goquery.Selection) {
		switch goquery.NodeName(ch) {
		case "tr":
			rows = append(rows, ch)
		case "thead", "tbody", "tfoot":
			ch.ChildrenFiltered("tr").Each(func(_ int, tr *goquery.Selection) {
				rows = append(rows, tr)
			})
		}
	})
	return rows
}

func directRowCells(tr *goquery.Selection) []*goquery.Selection {
	var cells []*goquery.Selection
	tr.Children().Each(func(_ int, ch *goquery.Selection) {
		name := goquery.NodeName(ch)
		if name == "th" || name == "td" {
			cells = append(cells, ch)
		}
	})
	return cells
}

func optionalSpan(cell *goquery.Selection, attr string) int {
	if v := parseSpanAttr(cell, attr); v > 1 {
		return v
	}
	return 0
}

// findTopLevelChildTables returns nested <table> elements directly owned by cell (not tables
// further nested inside another inner table).
func findTopLevelChildTables(cell *goquery.Selection) []*goquery.Selection {
	var out []*goquery.Selection
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			if c.Data == "table" {
				out = append(out, cell.FindNodes(c))
				continue // do not descend into grandchild tables
			}
			walk(c)
		}
	}
	if len(cell.Nodes) > 0 {
		walk(cell.Nodes[0])
	}
	return out
}

// findTopLevelCollapsibles returns .mw-collapsible elements owned by cell outside nested tables.
func findTopLevelCollapsibles(cell *goquery.Selection) []*goquery.Selection {
	var out []*goquery.Selection
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			if c.Data == "table" {
				continue
			}
			sel := cell.FindNodes(c)
			if sel.HasClass("mw-collapsible") {
				out = append(out, sel)
				continue
			}
			walk(c)
		}
	}
	if len(cell.Nodes) > 0 {
		walk(cell.Nodes[0])
	}
	return out
}

// parseGenerationTable parses a 52Poké Wiki move/ability/item change table.
// Outer wrapper tables (e.g. Legends: Arceus / Champions rounded cards containing an inner <table>)
// contribute only their caption/title row and delegate data extraction to the inner table,
// eliminating the 3x text duplication caused by descendant .Find("tr")/.Find("td") traversals.
func parseGenerationTable(tbl *goquery.Selection, inheritedTitle string) []GenerationContentBlock {
	rows := directTableRows(tbl)
	if len(rows) == 0 {
		return nil
	}

	// Pass 1: detect wrapper tables that hold one or more inner <table> elements.
	hasNestedTable := false
	for _, tr := range rows {
		for _, cell := range directRowCells(tr) {
			if len(findTopLevelChildTables(cell)) > 0 {
				hasNestedTable = true
				break
			}
		}
		if hasNestedTable {
			break
		}
	}
	if hasNestedTable {
		var out []GenerationContentBlock
		pendingTitle := inheritedTitle
		for _, tr := range rows {
			cells := directRowCells(tr)
			if len(cells) == 0 {
				continue
			}
			rowHasTable := false
			for _, cell := range cells {
				innerTables := findTopLevelChildTables(cell)
				if len(innerTables) > 0 {
					rowHasTable = true
					for _, inner := range innerTables {
						out = append(out, parseGenerationTable(inner, pendingTitle)...)
						pendingTitle = ""
					}
					for _, coll := range findTopLevelCollapsibles(cell) {
						if blk := parseCollapsibleBlock(coll); blk != nil {
							out = append(out, *blk)
						}
					}
				}
			}
			if rowHasTable {
				continue
			}
			// Non-table row inside a wrapper table: either a collapsible footer or a title banner.
			if len(cells) == 1 {
				if colls := findTopLevelCollapsibles(cells[0]); len(colls) > 0 {
					for _, coll := range colls {
						if blk := parseCollapsibleBlock(coll); blk != nil {
							out = append(out, *blk)
						}
					}
					continue
				}
				if t := cleanGenInlineText(cells[0].Text()); t != "" {
					if pendingTitle == "" {
						pendingTitle = t
					} else {
						out = append(out, GenerationContentBlock{Type: "text", Text: t})
					}
				}
			}
		}
		return out
	}

	// Pass 2: leaf data table — separate embedded collapsible rows from tabular rows.
	var dataRows [][]GenerationTableCell
	var trailingBlocks []GenerationContentBlock

	for _, tr := range rows {
		cells := directRowCells(tr)
		if len(cells) == 0 {
			continue
		}
		if len(cells) == 1 {
			if colls := findTopLevelCollapsibles(cells[0]); len(colls) > 0 {
				for _, coll := range colls {
					if blk := parseCollapsibleBlock(coll); blk != nil {
						trailingBlocks = append(trailingBlocks, *blk)
					}
				}
				continue
			}
		}
		row := make([]GenerationTableCell, 0, len(cells))
		hasContent := false
		for _, cell := range cells {
			txt := cleanGenInlineText(cell.Text())
			if txt != "" {
				hasContent = true
			}
			row = append(row, GenerationTableCell{
				Text:     txt,
				IsHeader: goquery.NodeName(cell) == "th",
				ColSpan:  optionalSpan(cell, "colspan"),
				RowSpan:  optionalSpan(cell, "rowspan"),
			})
		}
		if hasContent {
			dataRows = append(dataRows, row)
		}
	}

	title := inheritedTitle
	// Promote a single-cell top banner row to the block title when followed by multi-column rows.
	if title == "" && len(dataRows) >= 2 && len(dataRows[0]) == 1 && len(dataRows[1]) >= 2 {
		title = dataRows[0][0].Text
		dataRows = dataRows[1:]
	}

	var out []GenerationContentBlock
	if len(dataRows) > 0 {
		if pairs, ok := tryBuildKVPairs(dataRows); ok {
			out = append(out, GenerationContentBlock{
				Type:  "kv",
				Title: title,
				Pairs: pairs,
			})
		} else {
			out = append(out, GenerationContentBlock{
				Type:  "table",
				Title: title,
				Rows:  dataRows,
			})
		}
	}
	out = append(out, trailingBlocks...)
	return out
}

// tryBuildKVPairs checks whether all rows consist strictly of alternating (th, td) key-value
// pairs without rowSpan (e.g. Champions and Legends: Z-A move stat cards).
func tryBuildKVPairs(rows [][]GenerationTableCell) ([]GenerationKVPair, bool) {
	if len(rows) == 0 {
		return nil, false
	}
	hasMultiPairRow := false
	for _, r := range rows {
		if len(r) == 0 || len(r)%2 != 0 || len(r) > 4 {
			return nil, false
		}
		if len(r) == 4 {
			hasMultiPairRow = true
		}
		for i := 0; i < len(r); i += 2 {
			k, v := r[i], r[i+1]
			if !k.IsHeader || v.IsHeader || k.Text == "" || k.RowSpan > 1 || v.RowSpan > 1 {
				return nil, false
			}
		}
	}

	pairs := make([]GenerationKVPair, 0, len(rows)*2)
	for _, r := range rows {
		singlePairRow := len(r) == 2
		for i := 0; i < len(r); i += 2 {
			val := r[i+1].Text
			if val == "" {
				val = "—"
			}
			full := (singlePairRow && (hasMultiPairRow || r[i+1].ColSpan >= 2)) || len([]rune(val)) > 18
			pairs = append(pairs, GenerationKVPair{
				Label: r[i].Text,
				Value: val,
				Full:  full,
			})
		}
	}
	return pairs, len(pairs) > 0
}

func parseCollapsibleBlock(div *goquery.Selection) *GenerationContentBlock {
	if div == nil || div.Length() == 0 {
		return nil
	}
	// Extract heading text from direct child nodes outside .mw-collapsible-content/.mw-collapsible-toggle.
	var titleParts []string
	if len(div.Nodes) > 0 {
		for c := div.Nodes[0].FirstChild; c != nil; c = c.NextSibling {
			switch c.Type {
			case html.TextNode:
				if t := cleanGenInlineText(c.Data); t != "" {
					titleParts = append(titleParts, t)
				}
			case html.ElementNode:
				sel := div.FindNodes(c)
				if sel.HasClass("mw-collapsible-content") || sel.HasClass("mw-collapsible-toggle") {
					continue
				}
				if t := cleanGenInlineText(sel.Text()); t != "" {
					titleParts = append(titleParts, t)
				}
			}
		}
	}
	title := strings.TrimSpace(strings.Join(titleParts, " "))
	if title == "" {
		title = "调整历史"
	}

	content := div.ChildrenFiltered(".mw-collapsible-content").First()
	if content.Length() == 0 {
		content = div.Find(".mw-collapsible-content").First()
	}
	if content.Length() == 0 {
		return nil
	}

	var children []GenerationContentBlock
	content.Children().Each(func(_ int, ch *goquery.Selection) {
		children = append(children, parseGenerationNode(ch)...)
	})
	if len(children) == 0 {
		if t := cleanGenInlineText(content.Text()); t != "" {
			children = append(children, GenerationContentBlock{Type: "text", Text: t})
		}
	}
	if len(children) == 0 {
		return nil
	}
	return &GenerationContentBlock{
		Type:     "collapsible",
		Title:    title,
		Children: children,
	}
}

// renderGenerationBlocksText produces a clean, readable, multi-line plain-text summary from
// structured blocks for DB description storage, miniprogram display, and fallback rendering.
func renderGenerationBlocksText(blocks []GenerationContentBlock) string {
	lines := renderBlocksToLines(blocks, false)
	if len(lines) == 0 {
		return ""
	}
	return ToSimplified(truncateRunes(strings.TrimSpace(strings.Join(lines, "\n")), 2000))
}

func renderBlocksToLines(blocks []GenerationContentBlock, nested bool) []string {
	var lines []string
	multiBlock := len(blocks) > 1 || nested
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				lines = append(lines, b.Text)
			}
		case "list":
			for _, item := range b.Items {
				if item == "" {
					continue
				}
				if nested || (multiBlock && len(b.Items) > 1) {
					lines = append(lines, "· "+item)
				} else {
					lines = append(lines, item)
				}
			}
		case "kv":
			if b.Title != "" {
				lines = append(lines, b.Title)
			}
			var compact []string
			var fullLines []string
			for _, p := range b.Pairs {
				entry := p.Label + "：" + p.Value
				if p.Full {
					fullLines = append(fullLines, entry)
				} else {
					compact = append(compact, entry)
				}
			}
			if len(compact) > 0 {
				lines = append(lines, strings.Join(compact, " ｜ "))
			}
			lines = append(lines, fullLines...)
		case "table":
			if b.Title != "" {
				lines = append(lines, b.Title)
			}
			if laLines, ok := formatLegendsArceusTableLines(b.Rows); ok {
				lines = append(lines, laLines...)
			} else {
				for _, row := range b.Rows {
					if formatted := formatGenericTableRow(row); formatted != "" {
						lines = append(lines, formatted)
					}
				}
			}
		case "collapsible":
			if b.Title != "" {
				lines = append(lines, "【"+b.Title+"】")
			}
			lines = append(lines, renderBlocksToLines(b.Children, true)...)
		}
	}
	return lines
}

// formatLegendsArceusTableLines renders 52Poké's Legends: Arceus move table
// (PP / 威力 / 命中 / 效果 with 迅疾 & 刚猛 columns) into concise readable lines.
func formatLegendsArceusTableLines(rows [][]GenerationTableCell) ([]string, bool) {
	if len(rows) < 3 || len(rows[0]) != 4 {
		return nil, false
	}
	if rows[0][0].Text != "PP" || rows[0][2].Text != "迅疾" || rows[0][3].Text != "刚猛" {
		return nil, false
	}

	var lines []string
	lines = append(lines, "PP："+rows[0][1].Text)

	var effBase, effAgile, effStrong string
	inEffect := false
	for _, r := range rows[1:] {
		if len(r) == 0 {
			continue
		}
		head := r[0].Text
		switch {
		case head == "威力" && len(r) >= 4:
			lines = append(lines, "威力："+r[1].Text+"（迅疾 "+r[2].Text+" / 刚猛 "+r[3].Text+"）")
		case head == "命中" && len(r) == 3:
			lines = append(lines, "命中："+r[1].Text+"（刚猛 "+r[2].Text+"）")
		case head == "命中" && len(r) >= 4:
			lines = append(lines, "命中："+r[1].Text+"（迅疾 "+r[2].Text+" / 刚猛 "+r[3].Text+"）")
		case head == "效果" && len(r) >= 2:
			inEffect = true
			effBase = r[1].Text
		case inEffect && head == "迅疾" && len(r) >= 2:
			effAgile = r[1].Text
		case inEffect && head == "刚猛" && len(r) >= 2:
			effStrong = r[1].Text
		default:
			if formatted := formatGenericTableRow(r); formatted != "" {
				lines = append(lines, formatted)
			}
		}
	}

	if inEffect {
		if isDashOnly(effBase) && isDashOnly(effAgile) && isDashOnly(effStrong) {
			lines = append(lines, "效果：—")
		} else {
			eff := effBase
			if eff == "" {
				eff = "—"
			}
			var styles []string
			if effAgile != "" && !isDashOnly(effAgile) {
				styles = append(styles, "迅疾 "+effAgile)
			}
			if effStrong != "" && !isDashOnly(effStrong) {
				styles = append(styles, "刚猛 "+effStrong)
			}
			if len(styles) > 0 {
				eff += "（" + strings.Join(styles, " / ") + "）"
			}
			lines = append(lines, "效果："+eff)
		}
	}
	return lines, true
}

func isDashOnly(s string) bool {
	trimmed := strings.TrimSpace(s)
	return trimmed == "" || trimmed == "-" || trimmed == "—" || trimmed == "－" || trimmed == "无"
}

func formatGenericTableRow(row []GenerationTableCell) string {
	var cells []string
	for _, c := range row {
		if c.Text != "" {
			cells = append(cells, c.Text)
		}
	}
	if len(cells) == 0 {
		return ""
	}
	if row[0].IsHeader && len(cells) >= 2 {
		return cells[0] + "：" + strings.Join(cells[1:], " ｜ ")
	}
	return strings.Join(cells, " ｜ ")
}
