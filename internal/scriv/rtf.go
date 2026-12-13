// Package scriv reads Scrivener (.scriv) projects and extracts only the story
// text and the manuscript structure. Formatting and metadata are dropped.
package scriv

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Scrivener leaves style markers such as <$Scr_Ps::0> ... <!$Scr_Ps::0> in
// the text of documents that use custom styles. The text between them stays.
var scrivenerTag = regexp.MustCompile(`<!?\$Scr_[A-Za-z0-9_]+::\d+>`)

// Destinations whose content is never visible text.
var skipDestinations = map[string]bool{
	"fonttbl": true, "colortbl": true, "stylesheet": true, "info": true,
	"header": true, "footer": true, "headerl": true, "headerr": true,
	"footerl": true, "footerr": true, "pict": true, "listtable": true,
	"listoverridetable": true, "rsidtbl": true, "generator": true,
	"filetbl": true, "revtbl": true, "footnote": true, "object": true,
	"themedata": true, "colorschememapping": true, "latentstyles": true,
	"datastore": true,
}

// Control words that stand for a character.
var symbolWords = map[string]string{
	"emdash": "\u2014", "endash": "\u2013", "lquote": "\u2018",
	"rquote": "\u2019", "ldblquote": "\u201C", "rdblquote": "\u201D",
	"bullet": "\u2022", "emspace": "\u2003", "enspace": "\u2002",
	"tab": "\t", "line": "\n",
}

// Windows-1252 characters for bytes 0x80-0x9F.
var cp1252 = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// plainRune maps characters that are layout artefacts in plain text: a
// non-breaking space becomes a space, line/paragraph separators a newline.
func plainRune(r rune) string {
	switch r {
	case 0xA0:
		return " "
	case 0x2028, 0x2029:
		return "\n"
	}
	return string(r)
}

type rtfState struct {
	skip bool // inside a group whose text must be ignored
	uc   int  // number of fallback characters after \u
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }

// RTFToText converts RTF to plain text. Paragraphs (\par) become newlines.
// It is tuned for the RTF Scrivener writes, not for arbitrary RTF.
func RTFToText(data []byte) string {
	s := string(data)
	var out strings.Builder
	var stack []rtfState
	cur := rtfState{uc: 1}
	skipLeft := 0         // fallback characters still to be skipped after \u
	justOpened := false   // the previous token was '{'
	var pendingHigh rune  // high surrogate waiting for its low half

	emit := func(str string) {
		if !cur.skip {
			out.WriteString(str)
		}
	}

	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '{':
			stack = append(stack, cur)
			justOpened = true
			i++
		case c == '}':
			if n := len(stack); n > 0 {
				cur = stack[n-1]
				stack = stack[:n-1]
			}
			justOpened = false
			i++
		case c == '\r' || c == '\n':
			i++ // raw line breaks carry no meaning in RTF
		case c == '\\':
			i++
			if i >= len(s) {
				break
			}
			if isLetter(s[i]) {
				start := i
				for i < len(s) && isLetter(s[i]) {
					i++
				}
				word := s[start:i]
				param, hasParam := 0, false
				pstart := i
				if i < len(s) && s[i] == '-' {
					i++
				}
				for i < len(s) && isDigit(s[i]) {
					i++
				}
				if i > pstart {
					if v, err := strconv.Atoi(s[pstart:i]); err == nil {
						param, hasParam = v, true
					}
				}
				if i < len(s) && s[i] == ' ' {
					i++ // the delimiter space belongs to the control word
				}
				if justOpened && skipDestinations[word] {
					cur.skip = true
				}
				justOpened = false
				switch word {
				case "par":
					emit("\n")
				case "uc":
					if hasParam {
						cur.uc = param
					}
				case "u":
					n := param
					if n < 0 {
						n += 65536
					}
					r := rune(n)
					switch {
					case r >= 0xD800 && r <= 0xDBFF:
						pendingHigh = r
					case r >= 0xDC00 && r <= 0xDFFF && pendingHigh != 0:
						emit(string(utf16.DecodeRune(pendingHigh, r)))
						pendingHigh = 0
					default:
						emit(plainRune(r))
					}
					skipLeft = cur.uc
				default:
					if sym, ok := symbolWords[word]; ok {
						emit(sym)
					}
				}
				continue
			}
			// control symbol
			sym := s[i]
			i++
			switch sym {
			case '*':
				if justOpened {
					cur.skip = true
				}
				continue // keep justOpened as it was
			case '\'':
				if i+1 < len(s) {
					v, err := strconv.ParseUint(s[i:i+2], 16, 8)
					i += 2
					if err == nil {
						if skipLeft > 0 {
							skipLeft--
						} else {
							r := rune(v)
							if v >= 0x80 && v <= 0x9F {
								r = cp1252[v-0x80]
							}
							emit(plainRune(r))
						}
					}
				}
			case '\\', '{', '}':
				if skipLeft > 0 {
					skipLeft--
				} else {
					emit(string(sym))
				}
			case '~':
				emit(" ")
			case '_':
				emit("-")
			case '\n', '\r':
				emit("\n")
			}
			justOpened = false
		default:
			justOpened = false
			i++
			if skipLeft > 0 {
				skipLeft--
				continue
			}
			if !cur.skip {
				out.WriteByte(c)
			}
		}
	}
	return cleanText(out.String())
}

// cleanText trims trailing spaces on each line and blank lines at both ends.
func cleanText(s string) string {
	s = scrivenerTag.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}
