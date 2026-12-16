// Package yamllite liest die Teilmenge von YAML, die k-playbook in
// Konfigurations- und Manifestdateien tatsächlich vorfindet: Blockabbildungen,
// Blocklisten, einfache Flow-Listen und -Abbildungen sowie Blockskalare.
//
// Warum kein YAML-Paket: das Werkzeug kommt bisher ohne YAML-Abhängigkeit aus —
// die K-PLAYBOOK.yaml wird zeilenweise gelesen —, und für das Versionsinventar
// ist die Zeilennummer jedes Fundes Pflicht: sie ist Teil der Herkunft
// (defaults/docs/handbook/version-inventory.md, „Data Model for an Inventory Row"). Die üblichen
// Pakete geben sie nur über Umwege heraus.
//
// Zwei Leser benutzen dieses Paket: der Sammler des Versionsinventars und der
// Leser der Quellenkonfiguration. Es hängt deshalb von nichts ab außer der
// Standardbibliothek — sonst entstünde ein Importzyklus zwischen `project` und
// dem Sammler.
//
// Anker an Wertpositionen — Abbildungswert, Listeneintrag, oberste Ebene —
// werden gelesen: `tag: &v "1.2.3"` liefert `1.2.3`, `b: &block` mit einem
// eingerückten Block darunter liefert den Block. Ein Anker ist ein Etikett am
// Wert; er ändert weder den Wert noch die Zeilennummer. Anker an Schlüsseln
// (`&a key: v`) und innerhalb von Flow-Sammlungen (`[&a x]`) bleiben Rohtext.
//
// Erkannt, aber nicht unterstützt: Aliase `*name` und der Merge-Key `<<`.
// Beide bleiben als Rohtext stehen und brechen den Lauf nicht ab — ein Alias
// an einer Wertposition ist ein Skalar mit dem wörtlichen Wert `*name`, `<<`
// ein gewöhnliches Feld mit diesem Wert. Ein Alias wird bewusst nicht
// aufgelöst: er ist eine Wiederverwendung, keine neue Aussage, und die
// Fundstelle eines aufgelösten Alias wäre die Zeile des Ankers — im
// Widerspruch dazu, dass jeder Fund seine eigene Quellzeile trägt. Ebenso
// nicht unterstützt: mehrere Dokumente je Datei und komplexe Schlüssel.
//
// Strukturelle Fehler — eine Einrückung, die zu keiner offenen Ebene passt,
// eine Zeile, die weder Schlüssel noch Listeneintrag ist, eine unbalancierte
// Flow-Klammer — brechen die ganze Datei ab: Parse liefert nil und einen
// Fehler, keinen Teilbaum. Der Fehlertext ist begrenzt (maxReportedProblems)
// und nennt, wie viele Hinweise er verschweigt; ein stilles Leerergebnis gibt
// es nicht.
package yamllite

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind unterscheidet die drei Knotenarten.
type Kind int

const (
	// Scalar ist ein einzelner Wert; ein Schlüssel ohne Wert ist ein leerer Scalar.
	Scalar Kind = iota
	// Mapping ist eine Abbildung mit erhaltener Schlüsselreihenfolge.
	Mapping
	// Sequence ist eine Liste.
	Sequence
)

// Node ist ein Knoten des gelesenen Baums. Line ist die 1-basierte Zeile, in
// der der Knoten beginnt — bei einem Skalar die Zeile seines Wertes, bei einer
// Abbildung die ihres ersten Schlüssels.
type Node struct {
	Kind   Kind
	Line   int
	Value  string
	Quoted bool // In ParseStrict: Der Skalar war in Anführungszeichen.
	Keys   []string
	Fields map[string]*Node
	Items  []*Node
	// Duplicates nennt die Schlüssel einer Abbildung, die mehr als einmal
	// vorkommen, je weiterem Vorkommen einen Eintrag mit dessen Zeile. Am
	// Ergebnis ändert ein doppelter Schlüssel nichts: Der letzte Wert gewinnt,
	// Keys führt ihn einmal — so war es immer, und die Leser des
	// Versionsinventars verlassen sich darauf. Wer doppelte Schlüssel als
	// Fehler ansieht (der Leser der GitHub-Zugangsdatei), liest sie hier ab.
	Duplicates []Duplicate
}

// Duplicate ist ein weiteres Vorkommen eines Schlüssels in derselben Abbildung.
type Duplicate struct {
	Key  string
	Line int
}

// Get folgt einem Schlüsselpfad und liefert nil, sobald ein Schritt ins Leere
// führt. Alle Zugriffe sind nil-fest, damit Aufrufer nicht bei jedem Schritt
// prüfen müssen.
func (n *Node) Get(path ...string) *Node {
	current := n
	for _, key := range path {
		if current == nil || current.Kind != Mapping {
			return nil
		}
		current = current.Fields[key]
	}
	return current
}

// Str liefert den Skalarwert oder den leeren String.
func (n *Node) Str() string {
	if n == nil || n.Kind != Scalar {
		return ""
	}
	return n.Value
}

// Int liefert den Skalarwert als ganze Zahl.
func (n *Node) Int() (int, bool) {
	if n == nil || n.Kind != Scalar {
		return 0, false
	}
	value, err := strconv.Atoi(strings.TrimSpace(n.Value))
	if err != nil {
		return 0, false
	}
	return value, true
}

// At liefert die Zeilennummer, nil-fest.
func (n *Node) At() int {
	if n == nil {
		return 0
	}
	return n.Line
}

// Items liefert die Listeneinträge; für alles andere nil.
func (n *Node) List() []*Node {
	if n == nil || n.Kind != Sequence {
		return nil
	}
	return n.Items
}

// MapKeys liefert die Schlüssel einer Abbildung in Dateireihenfolge. Die
// Reihenfolge ist Teil des Vertrags: das Inventar wird deterministisch
// gerendert, und eine Schlüsselreihenfolge aus einer Go-Map wäre es nicht.
func (n *Node) MapKeys() []string {
	if n == nil || n.Kind != Mapping {
		return nil
	}
	return n.Keys
}

// Parse liest ein Dokument. Ein zweites Dokument in derselben Datei wird nicht
// gelesen — die Quellen des Versionsinventars kennen keines.
func Parse(data []byte) (*Node, error) {
	return parse(data, false)
}

// ParseStrict liest die Teilmenge aus defaults/docs/handbook/models.md.
func ParseStrict(data []byte) (*Node, error) {
	return parse(data, true)
}

func parse(data []byte, strict bool) (*Node, error) {
	if strict && !utf8.Valid(data) {
		return nil, fmt.Errorf("ungültiges UTF-8 in der YAML-Datei")
	}
	lines, err := scanLines(string(data), strict)
	if err != nil {
		return nil, err
	}
	parser := &parser{lines: lines, strict: strict}
	if strict {
		if line, ok := parser.peek(); ok {
			switch line.text {
			case "---":
				parser.index++
			case "...":
				return nil, fmt.Errorf("Zeile %d: Dokumentende ohne Dokumentanfang", line.num)
			}
		}
	} else {
		parser.skipDocumentStart()
		parser.skipTopLevelAnchor()
	}

	first, ok := parser.peek()
	if !ok {
		return &Node{Kind: Mapping, Fields: map[string]*Node{}}, nil
	}
	root := parser.parseBlock(first.indent)
	if strict {
		if line, ok := parser.peek(); ok && line.text == "..." {
			parser.index++
		}
		if line, ok := parser.peek(); ok {
			parser.note("Zeile %d: unerwarteter Inhalt nach dem Dokument", line.num)
		}
	}
	if err := parser.err(); err != nil {
		return nil, err
	}
	return root, nil
}

// maxReportedProblems begrenzt, wie viele Hinweise der Fehlertext von Parse
// nennt. Ein einziger Ursachenfehler — etwa ein Block, der zu keinem Schlüssel
// gehört — erzeugt sonst je Folgezeile einen Hinweis, und der Fehlertext
// wächst mit der Datei statt mit dem Problem. Die Grenze gilt für den Text,
// nicht für die Wirkung: Parse liefert bei jedem strukturellen Problem nil.
const maxReportedProblems = 10

type sourceLine struct {
	num    int
	indent int
	text   string
	raw    string
	blank  bool
}

func scanLines(content string, strict bool) ([]sourceLine, error) {
	withoutComment := stripComment
	if strict {
		withoutComment = stripStrictComment
		content = strings.TrimPrefix(content, "\uFEFF")
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if strict {
		content = strings.ReplaceAll(content, "\r", "\n")
	}
	raw := strings.Split(content, "\n")
	lines := make([]sourceLine, 0, len(raw))
	for index, text := range raw {
		if strict && strings.ContainsFunc(text, invalidStrictLineRune) {
			return nil, fmt.Errorf("Zeile %d: unzulässiges YAML-Eingabezeichen", index+1)
		}
		body := withoutComment(text)
		if strict && strings.ContainsRune(text[len(body):], '\uFEFF') {
			return nil, fmt.Errorf("Zeile %d: BOM außerhalb eines quotierten Skalars", index+1)
		}
		stripped := strings.TrimRight(body, " \t")
		if trimYAMLSpace(stripped, strict) == "" {
			lines = append(lines, sourceLine{num: index + 1, raw: text, blank: true})
			continue
		}
		indent := 0
		for indent < len(stripped) && (stripped[indent] == ' ' || stripped[indent] == '\t') {
			if stripped[indent] == '\t' {
				return nil, fmt.Errorf("Zeile %d: Tabulator in der Einrückung", index+1)
			}
			indent++
		}
		lines = append(lines, sourceLine{num: index + 1, indent: indent, text: stripped, raw: text})
	}
	return lines, nil
}

// stripComment entfernt einen Kommentar. Ein `#` mitten im Wort bleibt stehen —
// `image: foo#bar` ist kein Kommentar, `image: foo # bar` schon.
func stripComment(line string) string {
	single, double := false, false
	for index := 0; index < len(line); index++ {
		char := line[index]
		switch {
		case single:
			if char == '\'' {
				single = false
			}
		case double:
			if char == '\\' {
				index++
			} else if char == '"' {
				double = false
			}
		case char == '\'':
			single = true
		case char == '"':
			double = true
		case char == '#':
			if index == 0 || line[index-1] == ' ' || line[index-1] == '\t' {
				return line[:index]
			}
		}
	}
	return line
}

type parser struct {
	strict bool
	lines  []sourceLine
	index  int
	// problems hält die ersten maxReportedProblems verschiedenen Hinweise;
	// seen zählt alle verschiedenen, damit der Fehlertext sagen kann, wie
	// viele er verschweigt. Ein wiederholter Hinweis zählt nicht doppelt.
	problems []string
	seen     map[string]bool
}

func (p *parser) peek() (sourceLine, bool) {
	for p.index < len(p.lines) && p.lines[p.index].blank {
		p.index++
	}
	if p.index >= len(p.lines) {
		return sourceLine{}, false
	}
	return p.lines[p.index], true
}

func (p *parser) skipDocumentStart() {
	line, ok := p.peek()
	if !ok {
		return
	}
	trimmed := strings.TrimSpace(line.text)
	if trimmed == "---" {
		p.index++
		return
	}
	// `--- &name` etikettiert das ganze Dokument; das Etikett zählt nicht.
	if strings.HasPrefix(trimmed, "--- ") {
		if rest, anchored := stripAnchor(trimmed[4:]); anchored && rest == "" {
			p.index++
		}
	}
}

// skipTopLevelAnchor übergeht ein Etikett, das allein auf der ersten Zeile
// steht (`&name`) und den Wurzelknoten benennt.
func (p *parser) skipTopLevelAnchor() {
	if line, ok := p.peek(); ok {
		if rest, anchored := stripAnchor(line.text); anchored && rest == "" {
			p.index++
		}
	}
}

// stripAnchor trennt ein führendes Anker-Token `&name` ab und liefert den
// verbleibenden Wert. Ein Anker ist ein Etikett am Wert: er ändert weder den
// Wert noch die Schachtelung darunter, und er verschiebt keine Zeilennummer.
// Bleibt nichts übrig, steht der Wert — Block, Liste oder gar nichts — auf
// den folgenden Zeilen, genau wie bei einem leeren Rest ohne Anker.
//
// Die Funktion ist die eine Stelle, an der Anker gelesen werden; jede
// Wertposition — Abbildungswert, Listeneintrag, oberste Ebene — ruft sie auf.
// Anker an Schlüsseln (`&a key: v`) und innerhalb von Flow-Sammlungen
// (`[&a x]`) werden bewusst nicht erkannt und bleiben Rohtext.
func stripAnchor(text string) (rest string, anchored bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "&") {
		return text, false
	}
	end := strings.IndexAny(text, " \t")
	if end < 0 {
		return "", true
	}
	return strings.TrimSpace(text[end:]), true
}

func (p *parser) note(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	if p.seen == nil {
		p.seen = map[string]bool{}
	}
	if p.seen[text] {
		return
	}
	p.seen[text] = true
	if len(p.problems) < maxReportedProblems {
		p.problems = append(p.problems, text)
	}
}

// err fasst die gesammelten Hinweise zu einem Fehler zusammen; nil, wenn es
// keine gab. Was über die Grenze hinausgeht, wird gezählt und nicht still
// weggelassen.
func (p *parser) err() error {
	if len(p.seen) == 0 {
		return nil
	}
	text := strings.Join(p.problems, "; ")
	if hidden := len(p.seen) - len(p.problems); hidden > 0 {
		text += fmt.Sprintf("; … und %d weitere Hinweise", hidden)
	}
	return fmt.Errorf("%s", text)
}

func (p *parser) parseBlock(indent int) *Node {
	line, ok := p.peek()
	if !ok || line.indent < indent {
		return &Node{Kind: Mapping, Fields: map[string]*Node{}}
	}
	if p.strict {
		text := line.text[line.indent:]
		if text[0] == '{' || text[0] == '[' {
			p.index++
			return p.parseValue(line, indent, text)
		}
	}
	if isSequenceItem(line.text, p.strict) {
		p.index++
		return p.parseSequence(line)
	}
	if p.strict && !p.isDocumentBreak(line) {
		if _, _, found := splitKey(line.text, true); !found {
			p.index++
			return p.scalar(line.text, line.num)
		}
	}
	return p.parseMapping(indent)
}

func (p *parser) parseMapping(indent int) *Node {
	node := &Node{Kind: Mapping, Fields: map[string]*Node{}}
	for {
		line, ok := p.peek()
		if !ok || line.indent < indent || p.isDocumentBreak(line) {
			break
		}
		if isSequenceItem(line.text, p.strict) && line.indent == indent {
			break
		}
		if line.indent > indent {
			p.note("Zeile %d: Einrückung passt zu keiner offenen Ebene", line.num)
			p.index++
			continue
		}
		key, rest, found := splitKey(line.text, p.strict)
		if !found {
			if p.strict {
				p.note("Zeile %d: Schlüssel mit Doppelpunkt erwartet", line.num)
			} else {
				p.note("Zeile %d: weder Schlüssel noch Listeneintrag: %q", line.num, strings.TrimSpace(line.text))
			}
			p.index++
			continue
		}
		if node.Line == 0 {
			node.Line = line.num
		}
		p.index++
		key = p.key(key, line.num)
		child := p.parseValue(line, indent, rest)
		if _, seen := node.Fields[key]; !seen {
			node.Keys = append(node.Keys, key)
		} else {
			node.Duplicates = append(node.Duplicates, Duplicate{Key: key, Line: line.num})
		}
		node.Fields[key] = child
	}
	return node
}

func (p *parser) parseValue(keyLine sourceLine, indent int, rest string) *Node {
	if p.strict {
		rest = trimYAMLSpace(rest, true)
	} else {
		rest, _ = stripAnchor(rest)
	}
	switch {
	case rest == "":
		next, ok := p.peek()
		if !ok {
			return &Node{Kind: Scalar, Line: keyLine.num}
		}
		if next.indent > indent && !p.isDocumentBreak(next) {
			return p.parseBlock(next.indent)
		}
		if next.indent == indent && isSequenceItem(next.text, p.strict) {
			p.index++
			return p.parseSequence(next)
		}
		return &Node{Kind: Scalar, Line: keyLine.num}
	case rest[0] == '|' || rest[0] == '>':
		if p.strict {
			return p.scalar(rest, keyLine.num)
		}
		return p.parseBlockScalar(keyLine, indent, rest[0] == '>')
	case rest[0] == '[' || rest[0] == '{':
		node, err := parseFlow(rest, keyLine.num, p.strict)
		if err != nil {
			p.note("Zeile %d: %v", keyLine.num, err)
			return &Node{Kind: Scalar, Line: keyLine.num, Value: rest}
		}
		return node
	default:
		return p.scalar(rest, keyLine.num)
	}
}

// Die erste Zeile ist bereits verbraucht. Bei einer kompakten Liste zeigt
// line.indent auf den inneren Listenstrich derselben Quellzeile.
func (p *parser) parseSequence(line sourceLine) *Node {
	indent := line.indent
	node := &Node{Kind: Sequence, Line: line.num}
	for {
		trimmed := line.text[indent:]
		offset := 1
		for offset < len(trimmed) && trimmed[offset] == ' ' {
			offset++
		}
		content := trimYAMLSpace(trimmed[offset:], p.strict)
		if !p.strict {
			content, _ = stripAnchor(content)
		}
		itemIndent := indent + offset

		switch {
		case content == "":
			next, ok := p.peek()
			if ok && next.indent > indent {
				node.Items = append(node.Items, p.parseBlock(next.indent))
			} else {
				node.Items = append(node.Items, &Node{Kind: Scalar, Line: line.num})
			}
		case p.strict && trimmed[offset] == '-' && isSequenceItem(content, true):
			inner := line
			inner.indent = itemIndent
			node.Items = append(node.Items, p.parseSequence(inner))
		case content[0] == '|' || content[0] == '>':
			if p.strict {
				node.Items = append(node.Items, p.scalar(content, line.num))
			} else {
				node.Items = append(node.Items, p.parseBlockScalar(line, indent, content[0] == '>'))
			}
		case content[0] == '[' || content[0] == '{':
			item, err := parseFlow(content, line.num, p.strict)
			if err != nil {
				p.note("Zeile %d: %v", line.num, err)
				item = &Node{Kind: Scalar, Line: line.num, Value: content}
			}
			node.Items = append(node.Items, item)
		default:
			if key, rest, found := splitKey(content, p.strict); found {
				node.Items = append(node.Items, p.parseItemMapping(line, itemIndent, p.key(key, line.num), rest))
			} else {
				node.Items = append(node.Items, p.scalar(content, line.num))
			}
		}
		next, ok := p.peek()
		if !ok || next.indent != indent || !isSequenceItem(next.text, p.strict) {
			return node
		}
		p.index++
		line = next
	}
}

// parseItemMapping liest einen Listeneintrag, dessen erster Schlüssel schon auf
// der Strichzeile steht. Die weiteren Schlüssel desselben Eintrags stehen
// darunter auf der Spalte des ersten.
func (p *parser) parseItemMapping(line sourceLine, itemIndent int, key string, rest string) *Node {
	node := &Node{Kind: Mapping, Line: line.num, Fields: map[string]*Node{}}
	node.Keys = append(node.Keys, key)
	node.Fields[key] = p.parseValue(line, itemIndent, rest)

	siblings := p.parseMapping(itemIndent)
	for _, siblingKey := range siblings.Keys {
		if _, seen := node.Fields[siblingKey]; !seen {
			node.Keys = append(node.Keys, siblingKey)
		} else {
			node.Duplicates = append(node.Duplicates, Duplicate{Key: siblingKey, Line: siblings.Fields[siblingKey].Line})
		}
		node.Fields[siblingKey] = siblings.Fields[siblingKey]
	}
	node.Duplicates = append(node.Duplicates, siblings.Duplicates...)
	return node
}

// parseBlockScalar liest den Rumpf eines Blockskalars als Text. indent ist die
// Spalte des Elternknotens — Schlüssel oder Listenstrich —; der Rumpf endet an
// der ersten Zeile, die nicht tiefer steht.
//
// Die Zeilen kommen aus scanLines, das Kommentare schon entfernt hat. Im Rumpf
// gibt es keine Kommentare: eine Zeile wie `# Ohne Passwort` ist dort Inhalt
// und wird aus dem Rohtext zurückgeholt, statt als Leerzeile zu gelten. Steht
// sie weniger tief als der Rumpf, bleibt sie ein Kommentar.
func (p *parser) parseBlockScalar(keyLine sourceLine, indent int, folded bool) *Node {
	var parts []string
	blockIndent := -1
	for p.index < len(p.lines) {
		line := p.lines[p.index]
		if line.blank {
			if content := rawContentLine(line); !content.blank && content.indent > indent && content.indent >= blockIndent {
				line = content
			}
		}
		if line.blank {
			parts = append(parts, "")
			p.index++
			continue
		}
		if line.indent <= indent {
			break
		}
		if blockIndent < 0 {
			blockIndent = line.indent
		}
		text := strings.TrimRight(line.raw, " \t")
		if len(text) >= blockIndent {
			text = text[blockIndent:]
		} else {
			text = strings.TrimSpace(text)
		}
		parts = append(parts, text)
		p.index++
	}
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	separator := "\n"
	if folded {
		separator = " "
	}
	return &Node{Kind: Scalar, Line: keyLine.num, Value: strings.Join(parts, separator)}
}

// rawContentLine bewertet eine als leer gescannte Zeile neu nach ihrem
// Rohtext. Leer bleibt sie nur, wenn sie wirklich nichts enthält.
func rawContentLine(line sourceLine) sourceLine {
	text := strings.TrimRight(line.raw, " \t")
	indent := 0
	for indent < len(text) && text[indent] == ' ' {
		indent++
	}
	if indent == len(text) {
		return line
	}
	line.blank = false
	line.indent = indent
	line.text = text
	return line
}

func isSequenceItem(text string, strict bool) bool {
	trimmed := trimYAMLSpace(text, strict)
	if !strings.HasPrefix(trimmed, "-") {
		return false
	}
	return len(trimmed) == 1 || trimmed[1] == ' '
}

func (p *parser) isDocumentBreak(line sourceLine) bool {
	if !p.strict {
		text := strings.TrimSpace(line.text)
		return text == "---" || text == "..."
	}
	// Dokumentmarken stehen an Spalte eins. Auch eine Marke mit folgendem
	// Inhalt muss die Abbildung beenden; verbraucht werden nur einzelne Marken.
	if line.indent != 0 {
		return false
	}
	text := line.text
	if len(text) > 3 && (text[3] == ' ' || text[3] == '\t') {
		text = text[:3]
	}
	return text == "---" || text == "..."
}

// splitKey trennt `schlüssel: rest`. Der Doppelpunkt zählt nur außerhalb von
// Anführungszeichen und Flow-Klammern und nur, wenn ein Leerzeichen oder das
// Zeilenende folgt — sonst wäre `image: foo:1.2` zweimal geteilt.
// Im strikten Modus eröffnet eine Klammer nur am Knotenanfang eine Sammlung.
func splitKey(text string, strict bool) (string, string, bool) {
	if strict {
		// Nur am Anfang eines Schlüssels öffnen Anführungszeichen einen Skalar.
		text = strings.TrimLeft(text, " \t")
	}
	single, double := false, false
	depth := 0
	for index := 0; index < len(text); index++ {
		char := text[index]
		switch {
		case single:
			if char == '\'' {
				if strict && index+1 < len(text) && text[index+1] == '\'' {
					index++
				} else {
					single = false
				}
			}
		case double:
			if char == '\\' {
				index++
			} else if char == '"' {
				double = false
			}
		case char == '\'' && (!strict || index == 0):
			single = true
		case char == '"' && (!strict || index == 0):
			double = true
		case (char == '[' || char == '{') && (!strict || index == 0 || depth > 0):
			depth++
		case char == ']' || char == '}':
			if depth > 0 {
				depth--
			}
		case char == ':' && depth == 0:
			if index+1 >= len(text) || text[index+1] == ' ' || text[index+1] == '\t' {
				key := trimYAMLSpace(text[:index], strict)
				if key == "" {
					return "", "", false
				}
				return key, text[index+1:], true
			}
		}
	}
	return "", "", false
}

func unquote(value string) string {
	value = strings.TrimSpace(value)
	if len(value) < 2 {
		return value
	}
	if value[0] == '"' && value[len(value)-1] == '"' {
		if unquoted, err := strconv.Unquote(value); err == nil {
			return unquoted
		}
		return value[1 : len(value)-1]
	}
	if value[0] == '\'' && value[len(value)-1] == '\'' {
		return strings.ReplaceAll(value[1:len(value)-1], "''", "'")
	}
	return value
}

// Frontmatter schneidet den YAML-Block zwischen den beiden `---`-Zeilen am
// Anfang eines Markdown-Dokuments heraus. Ohne Frontmatter ist das zweite
// Ergebnis false. Die erste Zeile des Blocks ist Zeile 2 des Dokuments; wer
// Zeilen des Blocks meldet, zählt eine dazu. Das Inventar (FrontmatterBlock)
// und die Quellenkonfiguration (versionsources) schneiden hier, damit
// Frontmatter an genau einer Stelle erkannt wird.
func Frontmatter(data []byte) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", false
	}
	for index := 1; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == "---" {
			return strings.Join(lines[1:index], "\n"), true
		}
	}
	return "", false
}
