package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func printable(text string) bool {
	return text != "" && utf8.ValidString(text) && strings.IndexFunc(text, unicode.IsControl) == -1
}

// sanitize strips invalid UTF-8, ANSI escape sequences, and control characters
// so untrusted environment or OS strings cannot break the terminal frame.
func sanitize(text string) string {
	if text == "" {
		return ""
	}
	text = strings.ToValidUTF8(text, "")
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		if text[i] == '\x1b' {
			i++
			if i < len(text) && text[i] == '[' {
				i++
				for i < len(text) && (text[i] < 0x40 || text[i] > 0x7e) {
					i++
				}
				if i < len(text) {
					i++
				}
			} else if i < len(text) && text[i] == ']' {
				i++
				for i < len(text) && text[i] != '\a' && !(text[i] == '\x1b' && i+1 < len(text) && text[i+1] == '\\') {
					i++
				}
				if i < len(text) {
					if text[i] == '\x1b' {
						i += 2
					} else {
						i++
					}
				}
			} else if i < len(text) {
				i++
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteByte(' ')
		} else if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Provider text is composed here, from the name and ASN the lookup
// returned, so a name that contains the separator stays intact.
func (p provider) label(separator string) string {
	if p.asn == "" {
		return p.name
	}
	return join(p.name, separator, "AS"+p.asn)
}

func ispText(v4, v6 provider) string {
	switch {
	case v4 == v6:
		return v4.label(" · ")
	case v6 == provider{}:
		return "IPv4 " + v4.label(" · ")
	case v4 == provider{}:
		return "IPv6 " + v6.label(" · ")
	}
	return "v4 " + v4.label(" ") + " · v6 " + v6.label(" ")
}

// Every requested lookup contributes a row: a usable answer in the success
// color, a failure in the warning color. Location wraps; addresses clip.
func (r lookupResult) row(key string, wrap bool) row {
	text, textColor := r.text, success
	if r.state == lookupFailed {
		text, textColor = key+" unavailable", warning
	}
	return row{key: key, text: text, keyColor: indigo, textColor: textColor, wrap: wrap}
}

func (n *publicNetwork) rows(local []row) []row {
	n.pending.Wait()
	if n.geo.state == notRequested && n.ip4.state == notRequested && n.ip6.state == notRequested {
		return local
	}
	c := card{rows: make([]row, 0, len(local)+4)}
	if n.geo.state != notRequested {
		c.rows = append(c.rows, n.geo.row("Location", true))
	}
	c.rows = append(c.rows, local...)
	if n.ip4.state != notRequested {
		c.rows = append(c.rows, n.ip4.row("IPv4", false))
	}
	if n.ip6.state != notRequested {
		c.rows = append(c.rows, n.ip6.row("IPv6", false))
	}
	if text := ispText(n.isp4, n.isp6); text != "" {
		c.add("ISP", text, indigo, indigo)
	}
	return c.rows
}
