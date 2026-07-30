package document

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

var (
	headingRE = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	listRE    = regexp.MustCompile(`^(\s*(?:[-+*]|\d+\.)\s+)(.*)$`)
	tableRE   = regexp.MustCompile(`^\s*\|.*\|\s*$`)
	fenceRE   = regexp.MustCompile("^\\s*```")
)

func Parse(markdown string) Document {
	lines := strings.Split(strings.TrimRight(markdown, "\n"), "\n")
	var raw []struct {
		typ    BlockType
		prefix string
		body   string
	}
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			i++
			continue
		}
		if fenceRE.MatchString(line) {
			start := i
			i++
			for i < len(lines) {
				if fenceRE.MatchString(lines[i]) {
					i++
					break
				}
				i++
			}
			raw = append(raw, struct {
				typ    BlockType
				prefix string
				body   string
			}{typ: BlockCode, body: strings.Join(lines[start:i], "\n")})
			continue
		}
		if m := headingRE.FindStringSubmatch(line); m != nil {
			raw = append(raw, newRaw(BlockHeading, m[1]+" ", m[2]))
			i++
			continue
		}
		if m := listRE.FindStringSubmatch(line); m != nil {
			raw = append(raw, newRaw(BlockListItem, m[1], m[2]))
			i++
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), ">") {
			body := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), ">"))
			raw = append(raw, newRaw(BlockQuote, "> ", body))
			i++
			continue
		}
		if tableRE.MatchString(line) {
			raw = append(raw, newRaw(BlockTableCell, "", line))
			i++
			continue
		}
		if strings.TrimSpace(line) == "---" || strings.TrimSpace(line) == "***" {
			raw = append(raw, newRaw(BlockSeparator, "", strings.TrimSpace(line)))
			i++
			continue
		}
		start := i
		i++
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" &&
			!startsSpecial(lines[i]) {
			i++
		}
		raw = append(raw, newRaw(BlockParagraph, "", strings.Join(lines[start:i], "\n")))
	}

	doc := Document{}
	partCounter := 0
	for order, r := range raw {
		id := fmt.Sprintf("block-%04d", order+1)
		block := Block{ID: id, Type: r.typ, Order: order, Markdown: r.prefix + r.body}
		if r.typ == BlockCode || r.typ == BlockSeparator {
			block.Parts = []Part{{Text: block.Markdown}}
		} else {
			block.Parts = append(block.Parts, Part{Text: r.prefix})
			parts := tokenizeInline(r.body)
			for j := range parts {
				if parts[j].Translatable {
					partCounter++
					parts[j].ID = fmt.Sprintf("text-%04d", partCounter)
					block.Translatable = true
					block.SourceText += parts[j].Text
				}
			}
			block.Parts = append(block.Parts, parts...)
			if strings.HasPrefix(strings.TrimSpace(r.body), "![") {
				block.Type = BlockImage
			}
		}
		doc.Blocks = append(doc.Blocks, block)
	}
	return doc
}

func newRaw(typ BlockType, prefix, body string) struct {
	typ    BlockType
	prefix string
	body   string
} {
	return struct {
		typ    BlockType
		prefix string
		body   string
	}{typ, prefix, body}
}

func startsSpecial(line string) bool {
	t := strings.TrimSpace(line)
	return headingRE.MatchString(line) || listRE.MatchString(line) ||
		strings.HasPrefix(t, ">") || tableRE.MatchString(line) ||
		fenceRE.MatchString(line) || t == "---" || t == "***"
}

func tokenizeInline(s string) []Part {
	var parts []Part
	for len(s) > 0 {
		if strings.HasPrefix(s, "![") || strings.HasPrefix(s, "[") {
			image := strings.HasPrefix(s, "![")
			open := 1
			if image {
				open = 2
			}
			closeLabel := strings.Index(s[open:], "](")
			if closeLabel >= 0 {
				closeLabel += open
				closeURL := strings.Index(s[closeLabel+2:], ")")
				if closeURL >= 0 {
					closeURL += closeLabel + 2
					parts = appendLiteral(parts, s[:open])
					parts = appendText(parts, s[open:closeLabel])
					parts = appendLiteral(parts, s[closeLabel:closeURL+1])
					s = s[closeURL+1:]
					continue
				}
			}
		}
		if s[0] == '`' {
			if end := strings.Index(s[1:], "`"); end >= 0 {
				end += 2
				parts = appendLiteral(parts, s[:end])
				s = s[end:]
				continue
			}
		}
		if strings.Contains("*_~|", s[:1]) {
			n := 1
			for n < len(s) && s[n] == s[0] {
				n++
			}
			parts = appendLiteral(parts, s[:n])
			s = s[n:]
			continue
		}
		n := 1
		for n < len(s) && !strings.Contains("*_~|`[", s[n:n+1]) {
			n++
		}
		parts = appendText(parts, s[:n])
		s = s[n:]
	}
	return parts
}

func appendLiteral(parts []Part, s string) []Part {
	if s == "" {
		return parts
	}
	return append(parts, Part{Text: s})
}

func appendText(parts []Part, s string) []Part {
	if strings.TrimFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r)
	}) == "" {
		return appendLiteral(parts, s)
	}
	return append(parts, Part{Text: s, Translatable: true})
}
