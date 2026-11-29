package exportfiles

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/tdewolff/parse/v2"
	htmllex "github.com/tdewolff/parse/v2/html"
)

type reference struct {
	start, end         int
	value, replacement string
	encode             func(string) string
}

func literal(s string) string { return s }

func references(source string, fields []string) ([]reference, error) {
	refs, base, err := coverReference(source, fields)
	if err != nil {
		return nil, err
	}
	body := source[base:]
	d := parser.Parse(body)
	excluded := make([]bool, len(body))
	used := map[string]string{}
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		switch b.Kind {
		case parser.CodeBlock, parser.HTMLBlock, parser.Paragraph, parser.Heading, parser.TableCell:
			for j := b.Start; j < b.End; j++ {
				excluded[j] = true
			}
			if b.Kind == parser.HTMLBlock {
				refs = append(refs, htmlReferences(body[b.Start:b.End], base+b.Start)...)
			}
		}
		for _, in := range d.Inlines(i) {
			switch in.Kind {
			case parser.HTML:
				refs = append(refs, htmlReferences(body[in.Start:in.End], base+in.Start)...)
			case parser.Code:
				for j := in.Start; j < in.End; j++ {
					excluded[j] = true
				}
			case parser.Link, parser.Image:
				if in.Auto {
					continue
				}
				raw := body[in.Start:in.End]
				close := labelEnd(raw)
				if close < 0 {
					continue
				}
				if close+1 < len(raw) && raw[close+1] == '(' {
					start, end := destinationSpan(raw, close+2)
					refs = append(refs, reference{start: base + in.Start + start, end: base + in.Start + end, value: in.Dest, encode: literal})
				} else {
					label := strings.TrimPrefix(raw[:close+1], "!")
					label = label[1 : len(label)-1]
					if suffix := raw[close+1:]; len(suffix) > 2 && suffix[0] == '[' {
						label = suffix[1 : len(suffix)-1]
					}
					used[parser.NormalizeLabel(label)] = in.Dest
				}
			}
		}
	}
	// Definitions have no public AST nodes. Locate only line-start candidates,
	// then ask the existing parser to validate each definition and its destination.
	seen := map[string]bool{}
	for at := 0; at < len(body); {
		lineEnd := strings.IndexByte(body[at:], '\n')
		if lineEnd < 0 {
			lineEnd = len(body) - at
		}
		line := body[at : at+lineEnd]
		start := 0
		for start < len(line) && (line[start] == ' ' || line[start] == '\t' || line[start] == '>') {
			start++
		}
		// A definition may start on the first line of a list item.
		marker := start
		for start < len(line) && line[start] >= '0' && line[start] <= '9' {
			start++
		}
		if start < len(line) && (strings.ContainsRune("-*+", rune(line[start])) && start == marker || start > marker && strings.ContainsRune(".)", rune(line[start]))) && start+1 < len(line) && strings.ContainsRune(" \t", rune(line[start+1])) {
			start++
			for start < len(line) && strings.ContainsRune(" \t", rune(line[start])) {
				start++
			}
		} else {
			start = marker
		}
		if start < len(line) && line[start] == '[' && !excluded[at+start] {
			close := labelEnd(line[start:])
			if close > 0 && start+close+1 < len(line) && line[start+close+1] == ':' {
				label := line[start+1 : start+close]
				key := parser.NormalizeLabel(label)
				if dest, ok := used[key]; ok && !seen[key] {
					candidate := body[at+start:]
					a, b := destinationSpan(candidate, close+2)
					// The probe also handles destinations continued onto the next line.
					probeEnd := b
					if b < len(candidate) && candidate[b] == '>' {
						probeEnd++
					}
					probe := parser.Parse(candidate[:probeEnd] + "\n\n![probe][" + label + "]")
					valid := false
					for j := 1; j < probe.Len(); j++ {
						for _, in := range probe.Inlines(j) {
							valid = valid || in.Kind == parser.Image && in.Dest == dest
						}
					}
					if valid {
						refs = append(refs, reference{start: base + at + start + a, end: base + at + start + b, value: dest, encode: literal})
						seen[key] = true
					}
				}
			}
		}
		at += lineEnd + 1
	}
	for key := range used {
		if !seen[key] {
			return nil, fmt.Errorf("cannot locate attachment reference definition: %s", key)
		}
	}
	return refs, nil
}

// labelEnd scans syntax only inside a parser-confirmed link or definition.
func labelEnd(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '`':
			n := 1
			for i+n < len(s) && s[i+n] == '`' {
				n++
			}
			if end := strings.Index(s[i+n:], strings.Repeat("`", n)); end >= 0 {
				i += n + end + n - 1
			} else {
				i += n - 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func destinationSpan(s string, at int) (int, int) {
	for at < len(s) && strings.ContainsRune(" \t\r\n", rune(s[at])) {
		at++
	}
	start, depth := at, 0
	angle := at < len(s) && s[at] == '<'
	if angle {
		at++
		start++
	}
	for at < len(s) {
		c := s[at]
		if c == '\\' && at+1 < len(s) {
			at += 2
			continue
		}
		if angle {
			if c == '>' {
				break
			}
		} else {
			if strings.ContainsRune(" \t\r\n", rune(c)) || c == ')' && depth == 0 {
				break
			}
			if c == '(' {
				depth++
			} else if c == ')' {
				depth--
			}
		}
		at++
	}
	return start, at
}

func htmlReferences(s string, base int) []reference {
	input := parse.NewInputString(s)
	lexer := htmllex.NewLexer(input)
	var refs []reference
	img := false
	for {
		kind, raw := lexer.Next()
		if kind == htmllex.ErrorToken {
			break
		}
		if kind == htmllex.StartTagToken {
			img = strings.EqualFold(string(lexer.Text()), "img")
		} else if kind == htmllex.AttributeToken && img && strings.EqualFold(string(lexer.AttrKey()), "src") {
			value := string(lexer.AttrVal())
			if value == "" {
				continue
			}
			start := input.Offset() - len(raw) + strings.Index(string(raw), "=") + 1
			for start < len(s) && strings.ContainsRune(" \t\r\n", rune(s[start])) {
				start++
			}
			if value[0] == '\'' || value[0] == '"' {
				start++
				value = value[1 : len(value)-1]
			}
			refs = append(refs, reference{start: base + start, end: base + start + len(value), value: html.UnescapeString(value), encode: html.EscapeString})
		}
	}
	return refs
}

// Metadata supports declared top-level YAML string scalars without reserializing
// unrelated front matter. Complex values fail explicitly instead of leaking paths.
func coverReference(s string, fields []string) ([]reference, int, error) {
	first, _, _ := strings.Cut(s, "\n")
	if strings.TrimSuffix(strings.TrimPrefix(first, "\ufeff"), "\r") != "---" {
		return nil, 0, nil
	}
	var refs []reference
	for at := len(first) + 1; at < len(s); {
		end := strings.IndexByte(s[at:], '\n')
		if end < 0 {
			end = len(s) - at
		}
		line := strings.TrimSuffix(s[at:at+end], "\r")
		if line == "---" || line == "..." {
			base := at + end
			if base < len(s) {
				base++
			}
			return refs, base, nil
		}
		field, _, hasField := strings.Cut(line, ":")
		matched := false
		for _, declared := range fields {
			matched = matched || declared == field
		}
		if hasField && matched {
			start := len(field) + 1
			for start < len(line) && (line[start] == ' ' || line[start] == '\t') {
				start++
			}
			value := strings.TrimSpace(line[start:])
			encode := literal
			stop := start + len(value)
			if strings.HasPrefix(value, "\"") {
				i := 1
				for i < len(value) {
					if value[i] == '\\' {
						i += 2
						continue
					}
					if value[i] == '"' {
						break
					}
					i++
				}
				if i >= len(value) {
					return nil, 0, fmt.Errorf("invalid front matter attachment string")
				}
				decoded, err := strconv.Unquote(value[:i+1])
				if err != nil {
					return nil, 0, err
				}
				start++
				stop = start + i - 1
				value = decoded
				encode = func(s string) string { q := strconv.Quote(s); return q[1 : len(q)-1] }
			} else if strings.HasPrefix(value, "'") {
				i := 1
				for i < len(value) {
					if value[i] == '\'' {
						if i+1 < len(value) && value[i+1] == '\'' {
							i += 2
							continue
						}
						break
					}
					i++
				}
				if i >= len(value) {
					return nil, 0, fmt.Errorf("invalid front matter attachment string")
				}
				start++
				stop = start + i - 1
				value = strings.ReplaceAll(value[1:i], "''", "'")
				encode = func(s string) string { return strings.ReplaceAll(s, "'", "''") }
			} else {
				if comment := strings.Index(value, " #"); comment >= 0 {
					value = strings.TrimSpace(value[:comment])
					stop = start + len(value)
				}
				if value != "" && strings.ContainsRune("|>{[&*!", rune(value[0])) {
					return nil, 0, fmt.Errorf("front matter attachment must be a string scalar")
				}
			}
			if value != "" && value != "null" && value != "~" && !strings.HasPrefix(value, "#") {
				refs = append(refs, reference{start: at + start, end: at + stop, value: value, encode: encode})
			}
		}
		at += end + 1
	}
	return nil, 0, fmt.Errorf("unterminated front matter")
}

func replaceReferences(source string, refs []reference) string {
	sort.Slice(refs, func(i, j int) bool { return refs[i].start < refs[j].start })
	var out strings.Builder
	at := 0
	for _, r := range refs {
		if r.replacement == "" || r.start < at {
			continue
		}
		out.WriteString(source[at:r.start])
		out.WriteString(r.replacement)
		at = r.end
	}
	out.WriteString(source[at:])
	return out.String()
}
