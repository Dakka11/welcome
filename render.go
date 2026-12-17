package main

import (
	"fmt"
	"strings"

	"welcome/internal/termtext"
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
	wrap                bool
}

type artwork struct {
	compact, wide string
	gradient      []color
}

type card struct {
	logo artwork
	rows []row
}

func (c *card) add(key, text string, k, v color) {
	c.rows = append(c.rows, row{key: key, text: text, keyColor: k, textColor: v})
}

type screen struct {
	strings.Builder
	width     int
	color     bool
	trueColor bool
}

func spaces(n int) string { return strings.Repeat(" ", max(n, 0)) }
func rule(n int) string   { return strings.Repeat("─", n) }

func (s *screen) paint(c color, text string) string {
	if !s.color {
		return text
	}
	return fmt.Sprintf("\x1b[38;5;%dm%s\x1b[0m", c, text)
}

func (s *screen) centered(text string, c color) {
	edge := s.paint(border, "│")
	fmt.Fprintln(s, edge+"  "+s.paint(c, termtext.Fit(text, s.width-6, termtext.Center))+"  "+edge)
}

func (s *screen) render(header, greeting, date string, machine card, focus quote) {
	header, greeting, date = sanitize(header), sanitize(greeting), sanitize(date)
	space := s.width - termtext.Width(greeting) - termtext.Width(date) - 2
	if space >= 0 {
		fmt.Fprintf(s, "%s%s  %s\n\n", spaces(space/2), s.paint(accent, greeting), s.paint(muted, date))
	} else {
		fmt.Fprintln(s, s.paint(accent, termtext.Fit(greeting, s.width, termtext.Center)))
		fmt.Fprintln(s, s.paint(muted, termtext.Fit(date, s.width, termtext.Center)))
		s.WriteByte('\n')
	}
	fmt.Fprintln(s, s.paint(border, "╭"+rule(s.width-2)+"╮"))
	wide := s.width >= 82
	art := machine.logo.compact
	if wide && machine.logo.wide != "" {
		art = machine.logo.wide
	}
	lines := strings.Split(art, "\n")
	artColor := func(i int) color {
		gradient := machine.logo.gradient
		return gradient[i*(len(gradient)-1)/max(1, len(lines)-1)]
	}
	keyWidth, textWidth := 10, 1
	for _, r := range machine.rows {
		if r.rail != "" {
			keyWidth = max(keyWidth, termtext.Width(r.key)+1)
			textWidth = max(textWidth, termtext.Width(r.text))
		}
	}
	edge := s.paint(border, "│")
	if wide {
		artWidth := 12
		for _, line := range lines {
			artWidth = max(artWidth, termtext.Width(line))
		}
		area := s.width - artWidth - 6
		// Artwork advances once per physical line, including wrapped values.
		artLine := 0
		prefix := func() {
			line, c := "", value
			if artLine < len(lines) {
				line, c = lines[artLine], artColor(artLine)
			}
			fmt.Fprintf(s, "%s %s   ", edge, s.paint(c, termtext.Fit(line, artWidth, termtext.Left)))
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
				s.WriteString(s.paint(accent, termtext.Fit(header, area, termtext.Left)))
			case i == 1:
				n := min(termtext.Width(header), area)
				s.WriteString(s.paint(border, rule(n)+spaces(area-n)))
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
		s.centered(rule(min(termtext.Width(header), s.width-6)), border)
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
	r.key = sanitize(r.key)
	if r.rail == "" {
		keyWidth = max(10, termtext.Width(r.key)+1)
	}
	// Long display and device names still leave room for the value.
	var key string
	if keyWidth > area-5 {
		keyWidth = area - 5
		key = termtext.Fit(r.key, keyWidth-1, termtext.Left) + ":"
	} else {
		key = termtext.Fit(r.key+":", keyWidth, termtext.Left)
	}
	area -= keyWidth + 1
	s.WriteString(s.paint(r.keyColor, key) + " ")
	switch {
	case r.wrap:
		text := sanitize(r.text)
		for {
			line, rest := termtext.CutLine(text, area, false)
			s.WriteString(s.paint(r.textColor, termtext.Fit(line, area, termtext.Left)))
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
	case r.rail != "" && r.text != unavailable && area >= textWidth+8:
		size := 12
		if s.width < 70 {
			size = 8
		}
		// Keep labels and readouts aligned across all disks and both gauges.
		size = min(size, area-textWidth-4)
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
		s.WriteString(" " + s.paint(r.textColor, termtext.Fit(sanitize(r.text), textWidth, termtext.Right)) + " ")
	default:
		text := sanitize(r.text)
		s.WriteString(s.paint(r.textColor, termtext.Fit(text, area, termtext.Left)))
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
		for _, line := range termtext.Fold(paragraph, width) {
			fmt.Fprintf(s, "%s  %s  %s  %s\n", edge, s.paint(accent, mark), s.paint(value, termtext.Fit(line, width, termtext.Left)), edge)
			mark = " "
		}
	}
	fmt.Fprintln(s, blank)
	for _, line := range termtext.Fold("— welcome · "+q.topic, s.width-6) {
		fmt.Fprintf(s, "%s  %s  %s\n", edge, s.paint(label, termtext.Fit(line, s.width-6, termtext.Right)), edge)
	}
}
