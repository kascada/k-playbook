package yamllite

import (
	"fmt"
	"strings"
)

// parseFlow liest die einzeilige Schreibweise `[a, b]` und `{k: v}`. Sie kommt
// in den gelesenen Quellen vor — `tags: [versions, inventory]` im Frontmatter,
// `generated: { by: …, at: … }` ebendort, `roots: []` in der leeren
// Quellenkonfiguration.
//
// Eine unbalancierte Klammer ist ein Fehler und kein halb gelesener Wert: eine
// defekte Konfiguration halb zu deuten hieße, eine andere Vertrauensgrenze
// anzuwenden als die aufgeschriebene.
func parseFlow(text string, line int, strict bool) (*Node, error) {
	parser := &flowParser{text: text, line: line, strict: strict}
	node, err := parser.parseValue()
	if err != nil {
		return nil, err
	}
	parser.skipSpace()
	if parser.index < len(parser.text) {
		if strict {
			return nil, fmt.Errorf("unerwarteter Inhalt nach dem Flow-Wert")
		}
		return nil, fmt.Errorf("überzähliges Zeichen %q nach dem Flow-Wert", parser.text[parser.index])
	}
	return node, nil
}

type flowParser struct {
	strict bool
	text   string
	index  int
	line   int
}

func (f *flowParser) skipSpace() {
	for f.index < len(f.text) && (f.text[f.index] == ' ' || f.text[f.index] == '\t') {
		f.index++
	}
}

func (f *flowParser) parseValue() (*Node, error) {
	f.skipSpace()
	if f.index >= len(f.text) {
		return &Node{Kind: Scalar, Line: f.line}, nil
	}
	switch f.text[f.index] {
	case '[':
		return f.parseSequence()
	case '{':
		return f.parseMapping()
	}
	text, err := f.readUntil(false)
	if err != nil {
		return nil, err
	}
	if f.strict {
		return strictScalar(text, f.line, true, false)
	}
	return &Node{Kind: Scalar, Line: f.line, Value: unquote(text)}, nil
}

func (f *flowParser) parseSequence() (*Node, error) {
	f.index++ // [
	node := &Node{Kind: Sequence, Line: f.line}
	for {
		f.skipSpace()
		if f.index >= len(f.text) {
			return nil, fmt.Errorf("nicht geschlossene Flow-Liste")
		}
		if f.text[f.index] == ']' {
			f.index++
			return node, nil
		}
		if f.strict && f.text[f.index] == ',' {
			return nil, fmt.Errorf("fehlender Eintrag in der Flow-Liste")
		}
		item, err := f.parseValue()
		if err != nil {
			return nil, err
		}
		node.Items = append(node.Items, item)
		f.skipSpace()
		if f.index < len(f.text) && f.text[f.index] == ',' {
			f.index++
			continue
		}
		if f.index >= len(f.text) || f.text[f.index] != ']' {
			return nil, fmt.Errorf("nicht geschlossene Flow-Liste")
		}
	}
}

func (f *flowParser) parseMapping() (*Node, error) {
	f.index++ // {
	node := &Node{Kind: Mapping, Line: f.line, Fields: map[string]*Node{}}
	for {
		f.skipSpace()
		if f.index >= len(f.text) {
			return nil, fmt.Errorf("nicht geschlossene Flow-Abbildung")
		}
		if f.text[f.index] == '}' {
			f.index++
			return node, nil
		}
		raw, err := f.readUntil(true)
		if err != nil {
			return nil, err
		}
		key := unquote(raw)
		if f.strict {
			var err error
			key, err = strictKey(raw, f.line, true)
			if err != nil {
				return nil, err
			}
		}
		f.skipSpace()
		if f.index >= len(f.text) || f.text[f.index] != ':' {
			if f.strict {
				return nil, fmt.Errorf("Doppelpunkt nach Schlüssel in der Flow-Abbildung erwartet")
			}
			return nil, fmt.Errorf("Schlüssel %q ohne Doppelpunkt in der Flow-Abbildung", key)
		}
		f.index++
		value, err := f.parseValue()
		if err != nil {
			return nil, err
		}
		if _, seen := node.Fields[key]; !seen {
			node.Keys = append(node.Keys, key)
		} else {
			node.Duplicates = append(node.Duplicates, Duplicate{Key: key, Line: f.line})
		}
		node.Fields[key] = value
		f.skipSpace()
		if f.index < len(f.text) && f.text[f.index] == ',' {
			f.index++
			continue
		}
		if f.index >= len(f.text) || f.text[f.index] != '}' {
			return nil, fmt.Errorf("nicht geschlossene Flow-Abbildung")
		}
	}
}

// readUntil liest einen Skalar bis zum nächsten Trennzeichen. stopAtColon gilt
// beim Schlüssel einer Flow-Abbildung.
func (f *flowParser) readUntil(stopAtColon bool) (string, error) {
	start := f.index
	var quote byte
	for f.index < len(f.text) {
		char := f.text[f.index]
		switch {
		case quote != 0:
			next := f.index + 1
			if quote == '"' && char == '\\' {
				if next == len(f.text) {
					return "", fmt.Errorf("unvollständige Escape-Sequenz im Flow-Skalar")
				}
				f.index++
			} else if char == quote {
				if f.strict && quote == '\'' && next < len(f.text) && f.text[next] == quote {
					f.index++
				} else {
					quote = 0
				}
			}
		// Der ältere Leser wertet auch eingebettete Anführungszeichen als Begrenzer.
		case (!f.strict || f.index == start) && (char == '\'' || char == '"'):
			quote = char
		case char == ',' || char == ']' || char == '}' || stopAtColon && char == ':' && f.keySeparator(start):
			return trimYAMLSpace(f.text[start:f.index], f.strict), nil
		}
		f.index++
	}
	if f.strict && quote != 0 {
		return "", fmt.Errorf("nicht geschlossene Anführungszeichen im Flow-Skalar")
	}
	return trimYAMLSpace(f.text[start:f.index], f.strict), nil
}

func (f *flowParser) keySeparator(start int) bool {
	if !f.strict || f.text[start] == '\'' || f.text[start] == '"' {
		return true
	}
	// Im Plain-Skalar bleibt ein Doppelpunkt vor einem weiteren Textzeichen Teil des Schlüssels.
	next := f.index + 1
	return next == len(f.text) || strings.ContainsRune(" \t,[]{}", rune(f.text[next]))
}
