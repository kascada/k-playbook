package yamllite

import (
	"strings"
	"testing"
)

func TestStrictDocumentMarkersAtStreamStart(t *testing.T) {
	for _, input := range []string{"", "# Kommentar\n \n", "--- # Anfang\n", "---\n# Kommentar\n... # Ende\n"} {
		node, err := ParseStrict([]byte(input))
		if err != nil || node == nil || node.Kind != Mapping || len(node.Fields) != 0 {
			t.Errorf("leerer Stream oder explizit leeres Dokument %q nicht als leere Abbildung gelesen: %v", input, err)
		}
	}
	for _, input := range []string{"...", "... # Ende", "# Kommentar\n\n...\n", "...\n---\nkey: value\n"} {
		if node, err := ParseStrict([]byte(input)); node != nil || err == nil {
			t.Errorf("Endmarke ohne begonnenes Dokument in %q akzeptiert: %v", input, err)
		}
	}
}

func TestStrictDocumentBoundaries(t *testing.T) {
	for _, tt := range []struct{ name, input, line string }{
		{"second start on its own line", "key: value\n--- # Anfang\nother: value\n", "2"},
		{"second start with block mapping", "key: value\n--- other: value\n", "2"},
		{"second start with tab and flow mapping", "key: value\r\n---\t{other: value}\r\n", "2"},
		{"second start after an indented mapping", "key:\n  nested: value\n--- other: value\n", "3"},
		{"second start with BOM", "key: value\n\ufeff--- other: value\n", "2"},
		{"second start after an explicit end", "key: value\n...\n# Kommentar\n--- other: value\n", "4"},
		{"second start after a flow mapping", "{key: value}\n--- other: value\n", "2"},
		{"first start with inline content", "--- key: value\n", "1"},
		{"content on the closing marker line", "key: value\n... other: value\n", "2"},
		{"second closing marker", "key: value\n...\n...\n", "3"},
		{"indented content after flow root", "{key: value}\n  ...\n", "2"},
		{"indented content after explicit end", "key: value\n...\n  ---\n", "3"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			node, err := ParseStrict([]byte(tt.input))
			if node != nil || err == nil || !strings.Contains(err.Error(), "Zeile "+tt.line+":") {
				t.Fatalf("Dokumentgrenze nicht als Fehler in Zeile %s erkannt: %v", tt.line, err)
			}
		})
	}
}

func TestStrictDocumentMarkerSpellingsAsValues(t *testing.T) {
	for _, marker := range []string{"---", "..."} {
		t.Run(marker, func(t *testing.T) {
			input := "---\ninline: " + marker + " # Wert\nindented:\n  " + marker + " # Wert\n" +
				"flow: {key: " + marker + "}\nlist:\n  - " + marker + "\n  -\n    " + marker + "\n...\n"
			node, err := ParseStrict([]byte(input))
			if err != nil {
				t.Fatal(err)
			}
			items := node.Get("list").List()
			if len(items) != 2 {
				t.Fatalf("zwei Listeneinträge erwartet, erhalten: %d", len(items))
			}
			for _, value := range []*Node{node.Get("inline"), node.Get("indented"), node.Get("flow").Get("key"), items[0], items[1]} {
				if value == nil || value.Kind != Scalar || value.Value != marker || value.Quoted {
					t.Errorf("unquotierten Skalar %q erwartet, erhalten: %+v", marker, value)
				}
			}
			for _, input := range []string{"key: first\n  " + marker, "key:\n  first\n  " + marker, "key:\n  " + marker + "\n  second"} {
				if node, err := ParseStrict([]byte(input)); node != nil || err == nil {
					t.Errorf("nicht unterstützte mehrzeilige Fortsetzung in %q akzeptiert: %v", input, err)
				}
			}
		})
	}
}

func TestPermissiveDocumentMarkers(t *testing.T) {
	node, err := Parse([]byte("...\n"))
	if err != nil || node == nil || node.Kind != Mapping || len(node.Fields) != 0 {
		t.Fatalf("permissives Lesen einer isolierten Endmarke geändert: %v", err)
	}
	node, err = Parse([]byte("first: ---\nsecond: ...\n  ...\nignored: value\n"))
	if err != nil || node.Get("first").Str() != "---" || node.Get("second").Str() != "..." || node.Get("ignored") != nil {
		t.Fatalf("permissives Lesen von Inline-Werten oder eingerückter Endmarke geändert: %v", err)
	}
}

func TestStrictMarkerLikeKeysAndValues(t *testing.T) {
	node, err := ParseStrict([]byte("---key: first\n...key: second\n'--- key': third\nkey: --- value\nnested:\n  --- key: fourth\n"))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"---key": "first", "...key": "second", "--- key": "third", "key": "--- value"} {
		if got := node.Get(key).Str(); got != want {
			t.Errorf("Schlüssel %q: %q statt %q", key, got, want)
		}
	}
	if got := node.Get("nested").Get("--- key").Str(); got != "fourth" {
		t.Errorf("eingerückter Schlüssel fälschlich als Dokumentgrenze behandelt: %q", got)
	}
}

func TestStrictDocumentMarkerSpellingsAsKeys(t *testing.T) {
	for _, input := range []string{
		"--- # Anfang\n---: first\n...: second\n... # Ende\n",
		"{---: first, ...: second}\n",
		"nested:\n  ---: first\n  ...: second\n",
	} {
		t.Run(input, func(t *testing.T) {
			node, err := ParseStrict([]byte(input))
			if err != nil {
				t.Fatal(err)
			}
			if nested := node.Get("nested"); nested != nil {
				node = nested
			}
			if node.Get("---").Str() != "first" || node.Get("...").Str() != "second" {
				t.Fatal("Schlüssel mit der Schreibweise einer Dokumentmarke nicht gelesen")
			}
		})
	}
}

func TestStrictFlowTokenComments(t *testing.T) {
	for _, input := range []string{
		"extra: [# note]",
		"extra: [one,# note]",
		"extra: {#note: ignored}",
		"extra: {one: value,#note: ignored}",
		`extra: {"key":#note}`,
		"extra: {key: [#note]}",
		"extra: [one # note]",
	} {
		if node, err := ParseStrict([]byte(input)); node != nil || err == nil {
			t.Errorf("Kommentar verdeckt Flow-Ende in %q, aber die Eingabe wurde akzeptiert", input)
		}
	}

	node, err := ParseStrict([]byte(`extra: ['#first',"#second",foo#bar,foo:#bar,{key#tag: value#tag,'#key':"#value"}] # Kommentar`))
	if err != nil {
		t.Fatal(err)
	}
	items := node.Get("extra").List()
	if len(items) != 5 {
		t.Fatalf("5 Einträge erwartet, erhalten: %d", len(items))
	}
	for i, want := range []string{"#first", "#second", "foo#bar", "foo:#bar"} {
		if got := items[i].Str(); got != want {
			t.Errorf("Listeneintrag %d: %q statt %q", i, got, want)
		}
	}
	if items[4].Get("key#tag").Str() != "value#tag" || items[4].Get("#key").Str() != "#value" {
		t.Fatal("Raute in Flow-Schlüssel oder -Wert verändert")
	}
}

func TestPermissiveFlowKeepsLeadingHash(t *testing.T) {
	node, err := Parse([]byte("extra: [#first,one,#last]"))
	if err != nil {
		t.Fatal(err)
	}
	items := node.Get("extra").List()
	if len(items) != 3 || items[0].Str() != "#first" || items[2].Str() != "#last" {
		t.Fatal("permissives Lesen von Rauten in Flow-Listen geändert")
	}
}

func TestPermissiveInlineDocumentMarkerStillAKey(t *testing.T) {
	node, err := Parse([]byte("key: value\n--- other: second\n... other: third\n"))
	if err != nil || node.Get("--- other").Str() != "second" || node.Get("... other").Str() != "third" {
		t.Fatalf("permissives Lesen von Schlüsseln geändert: %v", err)
	}
}

func TestQuotedEmptyMappingKeyDuplicates(t *testing.T) {
	for form, input := range map[string]string{
		"block": "outer:\n  '': first\n  \"\": second\n  ' ': space\n  '<<': literal\n",
		"flow":  `outer: {'': first, "": second, ' ': space, '<<': literal}`,
	} {
		for name, parse := range map[string]func([]byte) (*Node, error){"strict": ParseStrict, "permissive": Parse} {
			t.Run(form+"/"+name, func(t *testing.T) {
				root, err := parse([]byte(input))
				if err != nil {
					t.Fatal(err)
				}
				node := root.Get("outer")
				if node.Get("").Str() != "second" || node.Get(" ").Str() != "space" || node.Get("<<").Str() != "literal" ||
					len(node.Duplicates) != 1 || node.Duplicates[0].Key != "" {
					t.Fatalf("Schlüssel oder Duplikate für %q falsch gelesen: %+v", input, node)
				}
			})
		}
	}
}

func TestPermissiveFlowMappingStillAllowsOmittedKey(t *testing.T) {
	node, err := Parse([]byte(`outer: {: note, other: value}`))
	if err != nil || node.Get("outer", "").Str() != "note" || node.Get("outer", "other").Str() != "value" {
		t.Fatalf("permissives Lesen eines fehlenden Flow-Schlüssels geändert: %v", err)
	}
}

func TestStrictBlockKeysWithApostrophes(t *testing.T) {
	node, err := ParseStrict([]byte("outer:\n  author's key: first # Kommentar\n  'author''s: key': second\n  list:\n    - editor's key: third\n"))
	if err != nil {
		t.Fatal(err)
	}
	outer := node.Get("outer")
	for key, want := range map[string]string{"author's key": "first", "author's: key": "second"} {
		if got := outer.Get(key).Str(); got != want {
			t.Errorf("Schlüssel %q: %q statt %q", key, got, want)
		}
	}
	items := outer.Get("list").List()
	if len(items) != 1 || items[0].Get("editor's key").Str() != "third" {
		t.Fatal("Schlüssel im Listeneintrag nicht gelesen")
	}
}

func TestStrictBlockPlainScalarComma(t *testing.T) {
	for _, input := range []string{"key: ,value\n", ",key: value\n", "list:\n  - ,value\n"} {
		if node, err := ParseStrict([]byte(input)); node != nil || err == nil {
			t.Errorf("führendes Komma in %q nicht abgelehnt: %v", input, err)
		}
	}
	for input, want := range map[string]string{"key: ',value'\n": ",value", "key: first,second\n": "first,second"} {
		node, err := ParseStrict([]byte(input))
		if err != nil || node.Get("key").Str() != want {
			t.Errorf("zulässiges Komma in %q nicht gelesen: %v", input, err)
		}
	}
}

func TestStrictPlainValuesRejectTrailingColon(t *testing.T) {
	for _, input := range []string{"key: value:\n", "{key: value:}", "{key: [value:]}"} {
		if node, err := ParseStrict([]byte(input)); node != nil || err == nil {
			t.Errorf("abschließender Doppelpunkt im Wert %q nicht abgelehnt: %v", input, err)
		}
	}
}

func TestStrictBlockPlainScalarBrackets(t *testing.T) {
	input := `key: provider/id[preview] # Kommentar
indented:
  provider/id{preview
list:
  - provider/id]#suffix
  - provider/id [preview, beta}
key[preview: value
key}: other
`
	node, err := ParseStrict([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"key": "provider/id[preview]", "indented": "provider/id{preview",
		"key[preview": "value", "key}": "other",
	} {
		if got := node.Get(key).Str(); got != want {
			t.Errorf("Schlüssel %q: %q statt %q", key, got, want)
		}
	}
	items := node.Get("list").List()
	if len(items) != 2 || items[0].Str() != "provider/id]#suffix" || items[1].Str() != "provider/id [preview, beta}" {
		t.Fatal("eingebettete Klammern in Listeneinträgen nicht wörtlich gelesen")
	}
}

func TestStrictBracketSyntax(t *testing.T) {
	for _, input := range []string{
		"key: ]preview", "key: }preview", "key: [preview", "key: {preview",
		"key: id[preview: beta]", "{key: id[preview]}", "{key: id{preview}}",
		"{key: id]preview}", "{key: id}preview}", "{key[preview]: value}",
		"{key: [id[preview]]}",
	} {
		if node, err := ParseStrict([]byte(input)); node != nil || err == nil {
			t.Errorf("unzulässige Klammerform in %q akzeptiert: %v", input, err)
		}
	}
	node, err := ParseStrict([]byte(`key: {"key[preview]": 'id[preview]{beta},rc', nested: ["id]", {key: value}]}`))
	if err != nil {
		t.Fatal(err)
	}
	flow := node.Get("key")
	if got := flow.Get("key[preview]").Str(); got != "id[preview]{beta},rc" {
		t.Errorf("quotierte Klammern im Flow-Wert nicht wörtlich gelesen: %q", got)
	}
	items := flow.Get("nested").List()
	if len(items) != 2 || items[0].Str() != "id]" || items[1].Get("key").Str() != "value" {
		t.Fatal("verschachtelte Flow-Sammlung nicht als Struktur gelesen")
	}
}

func TestStrictFileMustBeUTF8(t *testing.T) {
	for _, input := range []string{"# \xff\n", "key: value # \xff\n", "key: value\n...\n# \xff\n"} {
		if node, err := ParseStrict([]byte(input)); node != nil || err == nil || !strings.Contains(err.Error(), "UTF-8") {
			t.Errorf("ungültige Dateikodierung in %q nicht abgelehnt: %v", input, err)
		}
	}
	if node, err := ParseStrict([]byte("key: value # gültiger Kommentar\n")); err != nil || node.Get("key").Str() != "value" {
		t.Fatalf("gültiger UTF-8-Kommentar nicht akzeptiert: %v", err)
	}
}

func TestStrictInputCharactersBeforeCommentRemoval(t *testing.T) {
	for _, r := range []rune{'\x00', '\x0b', '\x1b', '\x7f', '\u0084', '\u009f', '\ufffe', '\uffff'} {
		for _, prefix := range []string{"# ", "key: value # ", "key: value\n...\n# ", "key: "} {
			input := prefix + string(r) + "\n"
			if node, err := ParseStrict([]byte(input)); node != nil || err == nil || !strings.Contains(err.Error(), "YAML-Eingabezeichen") {
				t.Errorf("unzulässiges Eingabezeichen U+%04X nach %q nicht abgelehnt: %v", r, prefix, err)
			}
		}
	}
	for _, eol := range []string{"\n", "\r\n", "\r"} {
		node, err := ParseStrict([]byte("#\tKommentar 😀\u0085" + eol + "key: value" + eol))
		if err != nil || node.Get("key").Str() != "value" {
			t.Errorf("gültige Eingabe mit Zeilenende %q nicht gelesen: %v", eol, err)
		}
	}
}

func TestStrictBOMOutsideQuotedScalar(t *testing.T) {
	for _, tt := range []struct{ name, input, line string }{
		{"second leading BOM", "\uFEFF\uFEFFkey: value\n", "1"},
		{"after a blank line", "\n\uFEFFkey: value\n", "2"},
		{"in a block key", "outer:\n  ke\uFEFFy: value\n", "2"},
		{"in a plain value", "key: val\uFEFFue\n", "1"},
		{"in a flow key", "{\uFEFFkey: value}\n", "1"},
		{"in a flow value", "{key: [val\uFEFFue]}\n", "1"},
		{"outside a quoted value", "key: 'value'\uFEFF\n", "1"},
		{"in a comment", "key: value # \uFEFF\n", "1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			node, err := ParseStrict([]byte(tt.input))
			if node != nil || err == nil || !strings.Contains(err.Error(), "Zeile "+tt.line+":") {
				t.Fatalf("BOM nicht als Fehler in Zeile %s erkannt: %v", tt.line, err)
			}
		})
	}
}

func TestStrictBOMAtStartAndInQuotedScalars(t *testing.T) {
	input := "\uFEFF---\n'\uFEFFkey': 'a\uFEFFb'\nflow: {key: \"\uFEFFvalue\", escaped: \"\\uFEFFvalue\"}\n"
	node, err := ParseStrict([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if got := node.Get("\uFEFFkey").Str(); got != "a\uFEFFb" || node.Get("key") != nil {
		t.Errorf("BOM in quotiertem Blockschlüssel oder -wert verändert: %q", got)
	}
	for _, key := range []string{"key", "escaped"} {
		if got := node.Get("flow").Get(key).Str(); got != "\uFEFFvalue" {
			t.Errorf("BOM in quotiertem Flow-Wert %q verändert: %q", key, got)
		}
	}
}

func TestStrictIndentedScalar(t *testing.T) {
	for _, tt := range []struct {
		input, want string
		quoted      bool
	}{
		{"provider/a:b # Kommentar", "provider/a:b", false},
		{"'a: b # c' # Kommentar", "a: b # c", true},
		{`"a: b # c" # Kommentar`, "a: b # c", true},
		{" a ", " a ", false},
	} {
		node, err := ParseStrict([]byte("key:\n  # Kommentar\n  " + tt.input + "\nnext: yes\n"))
		if err != nil {
			t.Fatal(err)
		}
		value := node.Get("key")
		if value == nil || value.Kind != Scalar || value.Value != tt.want || value.Quoted != tt.quoted || value.Line != 3 || node.Get("next").Str() != "yes" {
			t.Errorf("unerwarteter Knoten für %q: %+v", tt.input, value)
		}
	}
	for _, input := range []string{"key:\n  first\n  second\n", "key:\n  first\n  other: second\n", "key:\n  *alias\n"} {
		if node, err := ParseStrict([]byte(input)); node != nil || err == nil {
			t.Errorf("nicht unterstützte Syntax in %q akzeptiert: %v", input, err)
		}
	}
}

func TestStrictCompactNestedBlockSequence(t *testing.T) {
	node, err := ParseStrict([]byte("extra:\n  -  - - first\n       - second\n     - third\n  - fourth\nnext: fifth\n"))
	if err != nil {
		t.Fatal(err)
	}
	outer := node.Get("extra").List()
	if len(outer) != 2 || outer[1].Str() != "fourth" || node.Get("next").Str() != "fifth" {
		t.Fatal("äußere Liste oder folgender Schlüssel nicht gelesen")
	}
	inner := outer[0].List()
	if len(inner) != 2 || inner[1].Str() != "third" || outer[0].Line != 2 {
		t.Fatal("innere Liste nicht gelesen")
	}
	deep := inner[0].List()
	if len(deep) != 2 || deep[0].Str() != "first" || deep[1].Str() != "second" {
		t.Fatal("tiefste Liste nicht gelesen")
	}
}

func TestStrictDecodedScalarMustBeUTF8(t *testing.T) {
	for _, input := range []string{`key: "\xff"`, `"\xff": value`, `{key: "\xff"}`} {
		node, err := ParseStrict([]byte(input))
		if node != nil || err == nil || !strings.Contains(err.Error(), "UTF-8") {
			t.Errorf("ungültiges UTF-8 in %q nicht als solches abgelehnt: %v", input, err)
		}
	}
	node, err := ParseStrict([]byte(`key: "\xc3\xa4"`))
	if err != nil || node.Get("key").Str() != "ä" {
		t.Fatalf("gültige Folge dekodierter Bytes nicht gelesen: %v", err)
	}
}
