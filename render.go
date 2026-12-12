package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

type color int

const (
	border     color = 67
	accent     color = 81
	label      color = 110
	value      color = 252
	muted      color = 244
	success    color = 114
	warning    color = 203
	blue       color = 75
	green      color = 78
	purple     color = 141
	magenta    color = 176
	indigo     color = 69
	cobalt     color = 63
	periwinkle color = 99
	violet     color = 135
	pink       color = 177
	amber      color = 220
)

type row struct {
	key, text           string
	keyColor, textColor color
	rail                string
	percent             int
}

type card struct {
	art      string
	gradient []color
	rows     []row
}

func (c *card) add(key, text string, k, v color) {
	c.rows = append(c.rows, row{key: key, text: text, keyColor: k, textColor: v})
}

type screen struct {
	strings.Builder
	width int
	color bool
}

func length(text string) int { return utf8.RuneCountInString(text) }
func spaces(n int) string    { return strings.Repeat(" ", max(n, 0)) }
func rule(n int) string      { return strings.Repeat("─", n) }

func clip(text string, width int) string {
	if length(text) > width {
		return string([]rune(text)[:width-1]) + "…"
	}
	return text
}

func (s *screen) paint(c color, text string) string {
	if !s.color {
		return text
	}
	return fmt.Sprintf("\x1b[38;5;%dm%s\x1b[0m", c, text)
}

func (s *screen) centered(text string, c color) {
	text = clip(text, s.width-6)
	pad := s.width - 2 - length(text)
	edge := s.paint(border, "│")
	fmt.Fprintln(s, edge+spaces(pad/2)+s.paint(c, text)+spaces(pad-pad/2)+edge)
}

func (s *screen) render(header, greeting, date string, machine card, focus quote) {
	pad := (s.width - length(greeting) - length(date) - 2) / 2
	fmt.Fprintf(s, "%s%s  %s\n\n", spaces(pad), s.paint(accent, greeting), s.paint(muted, date))
	fmt.Fprintln(s, s.paint(border, "╭"+rule(s.width-2)+"╮"))
	lines := strings.Split(machine.art, "\n")
	artColor := func(i int) color {
		return machine.gradient[i*(len(machine.gradient)-1)/max(1, len(lines)-1)]
	}
	keyWidth, textWidth := 10, 1
	for _, r := range machine.rows {
		if r.rail != "" {
			keyWidth = max(keyWidth, length(r.key)+1)
			textWidth = max(textWidth, length(r.text))
		}
	}
	edge := s.paint(border, "│")
	if s.width >= 82 {
		artWidth := 12
		for _, line := range lines {
			artWidth = max(artWidth, length(line))
		}
		area := s.width - artWidth - 6
		// Artwork advances once per physical line, including wrapped values.
		artLine := 0
		prefix := func() {
			line, c := "", machine.rows[0].textColor
			if artLine < len(lines) {
				line, c = lines[artLine], artColor(artLine)
			}
			fmt.Fprintf(s, "%s %s   ", edge, s.paint(c, fmt.Sprintf("%-*s", artWidth, line)))
			artLine++
		}
		nextLine := func() {
			fmt.Fprintln(s, edge)
			prefix()
		}
		for i := 0; i < len(machine.rows)+2 || artLine < len(lines); i++ {
			prefix()
			switch {
			case i == 0:
				s.WriteString(s.paint(accent, fmt.Sprintf("%-*s", area, clip(header, area))))
			case i == 1:
				s.WriteString(s.paint(border, fmt.Sprintf("%-*s", area, rule(min(length(header), area)))))
			case i-2 < len(machine.rows):
				s.segment(machine.rows[i-2], area, keyWidth, textWidth, nextLine)
			default:
				s.WriteString(spaces(area))
			}
			fmt.Fprintln(s, edge)
		}
	} else {
		for i, line := range lines {
			s.centered(line, artColor(i))
		}
		s.centered(header, accent)
		s.centered(rule(length(header)), border)
		fmt.Fprintln(s, s.paint(border, "├"+rule(s.width-2)+"┤"))
		nextLine := func() { s.WriteString("  " + edge + "\n" + edge + "  ") }
		for _, r := range machine.rows {
			s.WriteString(edge + "  ")
			s.segment(r, s.width-6, keyWidth, textWidth, nextLine)
			fmt.Fprintln(s, "  "+edge)
		}
	}
	bottom := s.paint(border, "╰"+rule(s.width-2)+"╯")
	fmt.Fprintf(s, "%s\n\n", bottom)
	s.fortune(focus)
	fmt.Fprintf(s, "%s\n%s\n\n", bottom, s.paint(muted, "Ready when you are."))
}

func (s *screen) segment(r row, area, keyWidth, textWidth int, nextLine func()) {
	key := r.key + ":"
	if r.rail == "" {
		keyWidth = max(10, length(key))
	}
	area = max(4, area-keyWidth-1)
	s.WriteString(s.paint(r.keyColor, fmt.Sprintf("%-*s", keyWidth, key)) + " ")
	switch {
	case r.key == "Location":
		text := r.text
		for {
			line, cells, rest := locationLine(text, area)
			s.WriteString(s.paint(r.textColor, line+spaces(area-cells)))
			if rest == "" {
				break
			}
			nextLine()
			s.WriteString(spaces(keyWidth + 1))
			text = rest
		}
	case r.key == "Colors":
		for i, c := range []color{warning, amber, green, accent, violet, magenta} {
			if i > 0 {
				s.WriteByte(' ')
			}
			s.WriteString(s.paint(c, "■"))
		}
		s.WriteString(spaces(area - 11))
	case r.rail != "" && r.text != unavailable:
		size := 12
		if s.width < 70 {
			size = 8
		}
		// Keep labels and readouts aligned across all disks and both gauges.
		size = max(4, min(size, area-textWidth-4))
		filled := (min(100, max(0, r.percent))*size + 50) / 100
		s.WriteString(spaces(area - textWidth - size - 4))
		s.WriteString(s.paint(muted, r.rail) + " ")
		bar := strings.Repeat("█", filled)
		empty := strings.Repeat("░", size-filled)
		if s.color {
			fmt.Fprintf(s, "\x1b[38;5;%dm%s\x1b[38;5;%dm%s\x1b[0m", r.textColor, bar, muted, empty)
		} else {
			s.WriteString(bar + empty)
		}
		s.WriteString(" " + s.paint(r.textColor, fmt.Sprintf("%*s", textWidth, r.text)) + " ")
	default:
		text := strings.ReplaceAll(r.text, "\n", " ")
		s.WriteString(s.paint(r.textColor, fmt.Sprintf("%-*s", area, clip(text, area))))
	}
}

// Measure terminal cells, not bytes or runes. Prefer a word boundary, but
// allow an unspaced place name to break between complete grapheme clusters.
func locationLine(text string, width int) (line string, cells int, rest string) {
	end, state := 0, -1
	space, beforeSpace := 0, 0
	for end < len(text) {
		cluster, _, size, next := uniseg.FirstGraphemeClusterInString(text[end:], state)
		if cluster == " " {
			space, beforeSpace = end, cells
		}
		if cells+size > width {
			if space > 0 {
				return text[:space], beforeSpace, strings.TrimLeft(text[space:], " ")
			}
			return text[:end], cells, text[end:]
		}
		end += len(cluster)
		cells += size
		state = next
	}
	return text, cells, ""
}

// Like fold -s, keep the breaking space at the end of the previous line.
func fold(text string, width int) []string {
	var lines []string
	for {
		end, last := 0, 0
		for range width {
			if end == len(text) {
				return append(lines, text)
			}
			ch, size := utf8.DecodeRuneInString(text[end:])
			end += size
			if ch == ' ' {
				last = end
			}
		}
		if end == len(text) {
			return append(lines, text)
		}
		if last > 0 {
			end = last
		}
		lines = append(lines, text[:end])
		text = text[end:]
	}
}

func (s *screen) fortune(q quote) {
	const title = "DEV FOCUS"
	if s.color {
		fmt.Fprintf(s, "\x1b[38;5;%dm╭─ \x1b[38;5;%dm%s \x1b[38;5;%dm%s╮\x1b[0m\n", border, accent, title, border, rule(s.width-len(title)-5))
	} else {
		fmt.Fprintln(s, "╭─ "+title+" "+rule(s.width-len(title)-5)+"╮")
	}
	edge := s.paint(border, "│")
	blank := s.paint(border, "│"+spaces(s.width-2)+"│")
	width := s.width - 9
	for _, paragraph := range strings.Split(q.text, "\n") {
		if paragraph == "" {
			fmt.Fprintln(s, blank)
			continue
		}
		mark := "❝"
		for _, line := range fold(paragraph, width) {
			fmt.Fprintf(s, "%s  %s  %s  %s\n", edge, s.paint(accent, mark), s.paint(value, fmt.Sprintf("%-*s", width, line)), edge)
			mark = " "
		}
	}
	fmt.Fprintln(s, blank)
	for _, line := range fold("— Code.ai · "+q.topic, s.width-6) {
		fmt.Fprintf(s, "%s%s%s  %s\n", edge, spaces(s.width-length(line)-4), s.paint(label, line), edge)
	}
}
