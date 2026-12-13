// Package termtext fits plain text to terminal cells before ANSI colors are added.
package termtext

import (
	"strings"

	"github.com/rivo/uniseg"
)

// Width measures cells, not bytes or code points.
func Width(text string) int {
	for i := range len(text) {
		if text[i] < ' ' || text[i] > '~' {
			return uniseg.StringWidth(text)
		}
	}
	return len(text)
}

type Alignment int

const (
	Left Alignment = iota
	Center
	Right
)

// Fit clips with an ellipsis and pads to exactly width cells. A double-width
// cluster at the clipping point may leave a spare cell even after clipping.
func Fit(text string, width int, align Alignment) string {
	if width <= 0 {
		return ""
	}
	cells := Width(text)
	if cells > width {
		end, used := 0, 0
		for state := -1; end < len(text); {
			cluster, _, size, next := uniseg.FirstGraphemeClusterInString(text[end:], state)
			if used+size >= width {
				break
			}
			end, used, state = end+len(cluster), used+size, next
		}
		text, cells = text[:end]+"…", used+1
	}
	pad := width - cells
	if pad == 0 {
		return text
	}
	left := 0
	switch align {
	case Center:
		left = pad / 2
	case Right:
		left = pad
	}
	return strings.Repeat(" ", left) + text + strings.Repeat(" ", pad-left)
}

// CutLine prefers a space at or before the right edge. With no break point,
// consume at least one whole cluster, even if it is wider than the field.
// Wrapped rows discard separating spaces; banners and quotes retain them.
func CutLine(text string, width int, keepSpaces bool) (line, rest string) {
	end, cells, last := 0, 0, 0
	for state := -1; end < len(text); {
		cluster, _, size, next := uniseg.FirstGraphemeClusterInString(text[end:], state)
		if !keepSpaces && cluster == " " {
			last = end
		}
		if cells+size > width {
			if last > 0 {
				rest = text[last:]
				// A space with a combining mark is not a separator.
				for !keepSpaces && strings.HasPrefix(rest, " ") {
					space, tail, _, _ := uniseg.FirstGraphemeClusterInString(rest, -1)
					if space != " " {
						break
					}
					rest = tail
				}
				return text[:last], rest
			}
			if end == 0 {
				end = len(cluster)
			}
			return text[:end], text[end:]
		}
		end, cells, state = end+len(cluster), cells+size, next
		if keepSpaces && cluster == " " {
			last = end
		}
	}
	return text, ""
}

// Fold preserves the input exactly when the returned lines are joined.
func Fold(text string, width int) []string {
	var lines []string
	for {
		line, rest := CutLine(text, width, true)
		lines = append(lines, line)
		if rest == "" {
			return lines
		}
		text = rest
	}
}
