package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"embed"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"unicode/utf8"

	"welcome/internal/termtext"

	"github.com/rivo/uniseg"
)

//go:embed fonts/*.tlf
var fonts embed.FS

// The two mono TLFs are ZIP-compressed. The small font is plain UTF-8.
// Read only as far as the last requested glyph, keeping its full advance.
func glyphs(name, text string, width int) []string {
	data, err := fonts.ReadFile("fonts/" + name + ".tlf")
	if err != nil {
		return nil
	}
	var src io.Reader = bytes.NewReader(data)
	if bytes.HasPrefix(data, []byte("PK")) {
		archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(archive.File) != 1 {
			return nil
		}
		file, err := archive.File[0].Open()
		if err != nil {
			return nil
		}
		defer file.Close()
		src = file
	}
	scan := bufio.NewScanner(src)
	scan.Scan()
	header := strings.Fields(scan.Text())
	height, _ := strconv.Atoi(header[1])
	comments, _ := strconv.Atoi(header[5])
	hardblank := scan.Text()[5:6]
	for range comments {
		scan.Scan()
	}
	wanted := map[rune][]string{}
	for _, ch := range text {
		wanted[ch] = nil
	}
	remaining := len(wanted)
	// TLF starts with printable ASCII and seven German letters. Further
	// characters each have a Unicode code point on a separate line.
	german := []rune("ÄÖÜäöüß")
	for index := 0; remaining > 0; index++ {
		ch := rune(index + 32)
		if index >= 95+len(german) {
			if !scan.Scan() {
				return nil
			}
			tag, _, _ := strings.Cut(scan.Text(), " ")
			n, err := strconv.ParseInt(tag, 0, 32)
			if err != nil {
				return nil
			}
			ch = rune(n)
		} else if index >= 95 {
			ch = german[index-95]
		}
		rows, need := wanted[ch]
		for i := range height {
			if !scan.Scan() {
				return nil
			}
			if !need || rows != nil {
				continue
			}
			line := strings.TrimRight(scan.Text(), " ")
			// One end marker per line, two on the glyph's final line.
			_, size := utf8.DecodeLastRuneInString(line)
			if i == height-1 {
				size *= 2
			}
			wanted[ch] = append(wanted[ch], strings.ReplaceAll(line[:len(line)-size], hardblank, " "))
		}
		if need && rows == nil {
			remaining--
		}
	}
	lines := make([]strings.Builder, height)
	advance := 0
	for _, ch := range text {
		glyph := wanted[ch]
		advance += termtext.Width(glyph[0])
		if advance > width {
			return nil
		}
		for i, line := range glyph {
			lines[i].WriteString(line)
		}
	}
	raw := make([]string, len(lines))
	for i := range lines {
		raw[i] = lines[i].String()
	}
	start, end := 0, len(raw)
	for start < end && strings.TrimSpace(raw[start]) == "" {
		start++
	}
	for end > start && strings.TrimSpace(raw[end-1]) == "" {
		end--
	}
	return raw[start:end]
}

func bannerLines(text string, columns, width int) []string {
	// The TLF index has one glyph per rune; the rendered lines use cells.
	count := utf8.RuneCountInString(text)
	for _, font := range []struct {
		name                string
		minColumns, advance int
	}{{"mono12", 74, 10}, {"mono9", 53, 7}, {"future", 0, 1}} {
		if columns >= font.minColumns && count*font.advance <= width {
			if lines := glyphs(font.name, text, width); len(lines) > 0 {
				return lines
			}
		}
	}
	return termtext.Fold(text, width)
}

func rgb256(r, g, b int) int {
	return 16 + 36*(r*6/256) + 6*(g*6/256) + (b*6/256)
}

func (s *screen) banner(text string, columns int) {
	phase := rand.Float64() * 2 * math.Pi
	for y, line := range bannerLines(text, columns, s.width) {
		line = spaces((s.width-termtext.Width(line))/2) + line
		if !s.color {
			fmt.Fprintln(s, line)
			continue
		}
		// The original rainbow advances one phase step per line and a
		// third of a step per cell, with channels a third of a turn apart.
		x := phase + float64(y)*0.10
		for state := -1; line != ""; {
			cluster, rest, cells, next := uniseg.FirstGraphemeClusterInString(line, state)
			if cluster == " " {
				s.WriteByte(' ')
			} else {
				rgb := func(offset float64) int { return int(math.Sin(x+offset)*127 + 128) }
				r, g, b := rgb(0), rgb(2*math.Pi/3), rgb(4*math.Pi/3)
				if s.trueColor {
					fmt.Fprintf(s, "\x1b[38;2;%d;%d;%dm%s\x1b[39m", r, g, b, cluster)
				} else {
					fmt.Fprintf(s, "\x1b[38;5;%dm%s\x1b[39m", rgb256(r, g, b), cluster)
				}
			}
			x += float64(cells) * 0.10 / 3
			line, state = rest, next
		}
		s.WriteByte('\n')
	}
}
