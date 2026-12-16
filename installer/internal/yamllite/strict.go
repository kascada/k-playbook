package yamllite

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// invalidStrictLineRune prüft die druckbaren YAML-Zeichen der bereits
// getrennten Zeile. LF und CR wurden als Zeilenumbrüche verarbeitet.
// Ob ein BOM an dieser Stelle zulässig ist, hängt vom Kontext ab.
func invalidStrictLineRune(r rune) bool {
	return !(r == '\t' || r >= 0x20 && r <= 0x7e || r == 0x85 ||
		r >= 0xa0 && r <= 0xd7ff || r >= 0xe000 && r <= 0xfffd ||
		r >= 0x10000 && r <= 0x10ffff)
}

func trimYAMLSpace(text string, strict bool) string {
	if strict {
		return strings.Trim(text, " \t")
	}
	return strings.TrimSpace(text)
}

// stripStrictComment erkennt Anführungszeichen nur am Anfang eines Knotens.
// Leerzeichen allein beginnen keinen neuen Knoten: Auch in `foo 'bar` gehört
// das Apostroph zum Plain-Skalar.
func stripStrictComment(line string) string {
	atStart := true
	var quote byte
	closedQuote := false
	depth := 0
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			switch {
			case quote == '"' && c == '\\':
				if i+1 < len(line) {
					i++
				}
			case c == quote:
				if quote == '\'' && i+1 < len(line) && line[i+1] == quote {
					i++
				} else {
					quote, closedQuote = 0, true
				}
			}
			continue
		}
		nextIsSpace := i+1 == len(line) || line[i+1] == ' ' || line[i+1] == '\t'
		switch {
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t' || depth > 0 && atStart):
			return line[:i]
		case c == ' ' || c == '\t':
		case atStart && (c == '\'' || c == '"'):
			quote, atStart = c, false
		case (atStart || depth > 0) && (c == '[' || c == '{'):
			depth++
			atStart, closedQuote = true, false
		case depth > 0 && (c == ']' || c == '}'):
			depth--
			atStart, closedQuote = false, false
		case depth > 0 && c == ',', c == ':' && (nextIsSpace || depth > 0 && closedQuote),
			depth == 0 && atStart && c == '-' && nextIsSpace:
			atStart, closedQuote = true, false
		default:
			atStart, closedQuote = false, false
		}
	}
	return line
}

func (p *parser) key(text string, line int) string {
	if !p.strict {
		return unquote(text)
	}
	key, err := strictKey(text, line, false)
	if err != nil {
		p.note("Zeile %d: %v", line, err)
	}
	return key
}

func (p *parser) scalar(text string, line int) *Node {
	if p.strict {
		node, err := strictScalar(text, line, false, false)
		if err == nil {
			return node
		}
		p.note("Zeile %d: %v", line, err)
	}
	return &Node{Kind: Scalar, Line: line, Value: unquote(text)}
}

func strictKey(text string, line int, inFlow bool) (string, error) {
	// Der Splitter hat den Trenn-Doppelpunkt bereits entfernt. Ein weiterer
	// Doppelpunkt am Ende gehört zum Plain-Schlüssel.
	node, err := strictScalar(text, line, inFlow, true)
	if err != nil {
		return "", err
	}
	if !node.Quoted {
		switch node.Value {
		case "":
			return "", fmt.Errorf("fehlender Schlüssel")
		case "<<":
			return "", fmt.Errorf("nicht unterstützter Merge-Key")
		}
	}
	return node.Value, nil
}

func strictScalar(text string, line int, inFlow, isKey bool) (*Node, error) {
	text = trimYAMLSpace(text, true)
	node := &Node{Kind: Scalar, Line: line, Value: text}
	if text == "" {
		return node, nil
	}
	switch text[0] {
	case '"':
		value, err := strconv.Unquote(text)
		if err != nil {
			return nil, fmt.Errorf("ungültiger Skalar in doppelten Anführungszeichen")
		}
		if !utf8.ValidString(value) {
			return nil, fmt.Errorf("ungültiges UTF-8 im dekodierten Skalar")
		}
		node.Quoted, node.Value = true, value
	case '\'':
		if len(text) < 2 || text[len(text)-1] != '\'' || strings.Contains(strings.ReplaceAll(text[1:len(text)-1], "''", ""), "'") {
			return nil, fmt.Errorf("ungültiger Skalar in einfachen Anführungszeichen")
		}
		node.Quoted, node.Value = true, unquote(text)
	default:
		if strings.ContainsRune(text, '\uFEFF') {
			return nil, fmt.Errorf("BOM außerhalb eines quotierten Skalars")
		}
		// Dokumentmarken werden an der Quellzeile erkannt, nicht am Skalartext.
		// Eingebettete Flow-Trennzeichen sind nur im Block literaler Text.
		if strings.ContainsRune(",{}[]&*!|>%@`", rune(text[0])) ||
			inFlow && strings.ContainsAny(text, ",{}[]") || strings.Contains(text, ": ") || strings.Contains(text, ":\t") ||
			!isKey && strings.HasSuffix(text, ":") ||
			strings.ContainsRune("?:-", rune(text[0])) && (len(text) == 1 || text[1] == ' ' || text[1] == '\t') {
			return nil, fmt.Errorf("nicht unterstützte Syntax im Skalar")
		}
	}
	return node, nil
}
