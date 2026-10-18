// Package diagram renders a design as a layered SVG.
//
// Layout is deliberately not a general graph algorithm. Cloud reference
// diagrams are conventionally layered — external, edge, compute, data, and so
// on — so assigning each resource its declared layer, then stacking within the
// column, produces something that reads like the genre rather than like a
// physics simulation.
//
// Icons are referenced as separate documents through <image> rather than inlined.
// Every icon in the official sets carries internal id attributes (gradients and
// clip paths among them), and inlining several would collide those ids and
// silently paint one service with another's colours.
package diagram

import (
	"fmt"
	"strings"

	"github.com/bredwood/architectureos-prototype/internal/icons"
	"github.com/bredwood/architectureos-prototype/internal/model"
)

const (
	nodeW    = 148.0
	nodeH    = 104.0
	iconSize = 40.0
	colGap   = 76.0
	rowGap   = 34.0
	marginX  = 40.0
	marginY  = 68.0
	bottomPx = 32.0
)

// Layout holds a positioned node, ready to draw.
type Layout struct {
	resource    model.Resource
	resolved    icons.Resolved
	displayName string
	x, y        float64
}

// Render returns a standalone SVG document for the design.
func Render(d model.Design, m *icons.Map) (string, error) {
	nodes, err := resolve(d, m)
	if err != nil {
		return "", err
	}

	columns := groupByColumn(nodes, m.LayerOrder())

	// Only lay out columns that actually contain nodes, so a design without
	// messaging does not leave a hole in the middle of the diagram.
	var used []int
	for i, col := range columns {
		if len(col) > 0 {
			used = append(used, i)
		}
	}
	if len(used) == 0 {
		return "", fmt.Errorf("design %q has no resources to draw", d.ID)
	}

	position := make(map[string]*Layout, len(nodes))
	columnOf := make(map[int]int, len(used))
	maxRows := 0

	for slot, columnIndex := range used {
		columnOf[columnIndex] = slot
		col := columns[columnIndex]
		if len(col) > maxRows {
			maxRows = len(col)
		}
		for row, node := range col {
			node.x = marginX + float64(slot)*(nodeW+colGap)
			node.y = marginY + float64(row)*(nodeH+rowGap)
			position[node.resource.ID] = node
		}
	}

	width := marginX*2 + float64(len(used))*nodeW + float64(len(used)-1)*colGap
	height := marginY + float64(maxRows)*nodeH + float64(maxRows-1)*rowGap + bottomPx

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img" aria-label="%s architecture diagram">`,
		width, height, width, height, xmlEscape(fmt.Sprintf("%s design %s", d.Provider, d.Name)))

	b.WriteString(styles())
	b.WriteString(arrowMarker())

	for _, columnIndex := range used {
		slot := columnOf[columnIndex]
		x := marginX + float64(slot)*(nodeW+colGap)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="10" letter-spacing="1.4" fill="#6B6B73">%s</text>`,
			x, marginY-26, xmlEscape(strings.ToUpper(m.LayerOrder()[columnIndex])))
	}

	// Edges first, so nodes sit on top of them.
	for _, c := range d.Connections {
		from, okFrom := position[c.From]
		to, okTo := position[c.To]
		if !okFrom || !okTo {
			continue
		}
		b.WriteString(edge(from, to))
	}

	for _, columnIndex := range used {
		for _, node := range columns[columnIndex] {
			status := node.resource.Status
			if status == "" {
				status = "unknown"
			}
			// The title gives a hover cue; the health stripe and dot inside drawNode
			// carry the same state visually, per component.
			fmt.Fprintf(&b, `<g class="node" data-resource="%s" data-status="%s"><title>%s — %s</title>`,
				xmlEscape(node.resource.ID), xmlEscape(status),
				xmlEscape(node.displayName), xmlEscape(statusWord(status)))
			b.WriteString(drawNode(node))
			b.WriteString(`</g>`)
		}
	}
	b.WriteString(`</svg>`)
	return b.String(), nil
}

// resolve turns each resource into display information, failing loudly on an
// unknown type so a bad design never reaches the browser as an empty box.
func resolve(d model.Design, m *icons.Map) ([]*Layout, error) {
	out := make([]*Layout, 0, len(d.Resources))

	for _, r := range d.Resources {
		provider := r.Provider
		if provider == "" {
			provider = d.Provider
		}

		resolved, err := m.Resolve(r.Type, provider)
		if err != nil {
			return nil, fmt.Errorf("design %s, resource %s: %w", d.ID, r.ID, err)
		}

		out = append(out, &Layout{
			resource:    r,
			resolved:    resolved,
			displayName: model.ResourceLabel(r),
		})
	}

	return out, nil
}

func groupByColumn(nodes []*Layout, layerOrder []string) [][]*Layout {
	index := make(map[string]int, len(layerOrder))
	for i, layer := range layerOrder {
		index[layer] = i
	}

	columns := make([][]*Layout, len(layerOrder))
	last := len(layerOrder) - 1

	for _, node := range nodes {
		col, ok := index[node.resolved.Layer]
		if !ok {
			// An undeclared layer must still land somewhere drawable rather than
			// growing a column the header lookup cannot name.
			col = last
		}
		columns[col] = append(columns[col], node)
	}

	return columns
}

func drawNode(node *Layout) string {
	var b strings.Builder

	fmt.Fprintf(&b,
		`<rect x="%.1f" y="%.1f" width="%.0f" height="%.0f" rx="8" fill="#FFFFFF" stroke="#E4E5E7"/>`,
		node.x, node.y, nodeW, nodeH)

	centerX := node.x + nodeW/2
	label := truncate(node.displayName, 18)
	providerName := truncate(node.resolved.ProviderName, 22)

	statusY := node.y + 96
	if node.resolved.IconURL != "" {
		fmt.Fprintf(&b,
			`<image href="%s" x="%.1f" y="%.1f" width="%.0f" height="%.0f" preserveAspectRatio="xMidYMid meet"/>`,
			xmlEscape(node.resolved.IconURL), centerX-iconSize/2, node.y+12, iconSize, iconSize)

		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="11.5" font-weight="600" fill="#0A0A0B">%s</text>`,
			centerX, node.y+70, xmlEscape(label))
		if providerName != "" {
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="9.5" fill="#6B6B73">%s</text>`,
				centerX, node.y+83, xmlEscape(providerName))
		}
	} else {
		// No icon for this capability: show the name rather than borrowing another
		// service's artwork.
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="11.5" font-weight="600" fill="#0A0A0B">%s</text>`,
			centerX, node.y+44, xmlEscape(label))
		if providerName != "" {
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="9.5" fill="#6B6B73">%s</text>`,
				centerX, node.y+59, xmlEscape(providerName))
		}
		statusY = node.y + 78
	}

	// The health signal sits on the component itself, as a labelled dot: green when
	// healthy, red when failing. It is what the modal repeats in words. Nothing sets
	// "error" yet — real telemetry will — so today every component reads healthy.
	colour := healthColor(node.resource.Status)
	if colour == "" {
		colour = "#9A9AA0"
	}
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="10" fill="%s">● %s</text>`,
		centerX, statusY, colour, statusWord(node.resource.Status))

	return b.String()
}

func edge(from, to *Layout) string {
	fromRight := from.x + nodeW
	toLeft := to.x

	// Forward edges leave the source's right side; anything heading backwards
	// (or within the same column) uses the facing sides instead.
	var x1, x2, y1, y2 float64
	if to.x >= from.x+nodeW {
		x1, y1 = fromRight, from.y+nodeH/2
		x2, y2 = toLeft, to.y+nodeH/2
	} else {
		x1, y1 = from.x, from.y+nodeH/2
		x2, y2 = to.x+nodeW, to.y+nodeH/2
	}

	mid := (x1 + x2) / 2
	return fmt.Sprintf(
		`<path d="M %.1f %.1f C %.1f %.1f, %.1f %.1f, %.1f %.1f" fill="none" stroke="#C9CBCF" stroke-width="1.2" marker-end="url(#arrow)"/>`,
		x1, y1, mid, y1, mid, y2, x2, y2)
}

// healthColor maps a resource status to the stripe and dot colour. Empty means
// the status is unknown, so nothing is drawn rather than implying health.
func healthColor(status string) string {
	switch status {
	case "ok":
		return "#4F7C5F"
	case "error":
		return "#B3261E"
	default:
		return ""
	}
}

func statusWord(status string) string {
	switch status {
	case "ok":
		return "healthy"
	case "error":
		return "failing"
	default:
		return "unknown"
	}
}

func styles() string {
	return `<style>` +
		`text{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,"Liberation Mono",monospace;}` +
		`</style>`
}

func arrowMarker() string {
	return `<defs><marker id="arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto-start-reverse">` +
		`<path d="M 0 1 L 7 4 L 0 7 z" fill="#C9CBCF"/></marker></defs>`
}

func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func xmlEscape(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return replacer.Replace(s)
}
