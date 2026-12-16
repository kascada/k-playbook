package yamllite

import (
	"strings"
	"testing"
)

func TestFlowScannerStopsAtIncompleteEscape(t *testing.T) {
	for _, stopAtColon := range []bool{false, true} {
		f := flowParser{text: `"text` + string('\\')}
		if _, err := f.readUntil(stopAtColon); err == nil || !strings.Contains(err.Error(), "Escape-Sequenz") {
			t.Fatalf("readUntil(%t): erwarteter Escape-Fehler, erhalten: %v", stopAtColon, err)
		}
		if f.index > len(f.text) {
			t.Fatalf("Scanposition %d liegt hinter dem Eingabeende %d", f.index, len(f.text))
		}
	}
}

func TestPermissiveFlowKeepsEmptyListItems(t *testing.T) {
	input := []byte("tags: [versions,, inventory]\n")
	node, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	items := node.Get("tags").List()
	if len(items) != 3 || items[0].Str() != "versions" || items[1].Kind != Scalar || items[1].Str() != "" || items[2].Str() != "inventory" {
		t.Fatalf("erwartet drei Einträge mit leerem Skalar in der Mitte, erhalten: %v", items)
	}
	if node, err := ParseStrict(input); node != nil || err == nil || !strings.Contains(err.Error(), "fehlender Eintrag") {
		t.Fatalf("strikter Leser muss den fehlenden Eintrag ablehnen: %v", err)
	}
}

func TestPermissiveFlowKeepsEmbeddedQuotes(t *testing.T) {
	node, err := Parse([]byte(`tags: [prefix"one,two", prefix'one,two']
fields: {prefix"a:b": value}`))
	if err != nil {
		t.Fatal(err)
	}
	items := node.Get("tags").List()
	if len(items) != 2 || items[0].Str() != `prefix"one,two"` || items[1].Str() != `prefix'one,two'` {
		t.Fatalf("eingebettete Anführungszeichen trennen keine Einträge: %v", items)
	}
	if got := node.Get("fields").Get(`prefix"a:b"`).Str(); got != "value" {
		t.Fatalf("Doppelpunkt in eingebetteten Anführungszeichen trennt keinen Schlüssel: %q", got)
	}
}

func TestStrictFlowDistinguishesColonInPlainKey(t *testing.T) {
	node, err := ParseStrict([]byte(`{provider:model: selected, "quoted":compact, nested:[item]}`))
	if err != nil {
		t.Fatal(err)
	}
	if node.Get("provider:model").Str() != "selected" || node.Get("provider") != nil || node.Get("quoted").Str() != "compact" {
		t.Fatalf("unerwartete Schlüssel oder Werte: %v", node.MapKeys())
	}
	if items := node.Get("nested").List(); len(items) != 1 || items[0].Str() != "item" {
		t.Fatal("Liste nach einem Doppelpunkt ohne Abstand nicht gelesen")
	}
	if node, err := ParseStrict([]byte(`{provider:model}`)); err == nil || node != nil {
		t.Fatalf("Plain-Schlüssel ohne Trennzeichen nicht abgelehnt: %v", err)
	}
}

func TestStrictFlowAllowsExplicitEmptyValuesAndTrailingComma(t *testing.T) {
	node, err := ParseStrict([]byte(`{list: ['', "",], empty: [], omitted: }`))
	if err != nil {
		t.Fatal(err)
	}
	items := node.Get("list").List()
	if len(items) != 2 || !items[0].Quoted || !items[1].Quoted || items[0].Str() != "" || items[1].Str() != "" {
		t.Fatalf("erwartet zwei leere quotierte Listeneinträge, erhalten: %+v", items)
	}
	if empty := node.Get("empty"); empty == nil || empty.Kind != Sequence || len(empty.Items) != 0 {
		t.Fatalf("erwartet leere Liste, erhalten: %+v", empty)
	}
	if omitted := node.Get("omitted"); omitted == nil || omitted.Kind != Scalar || omitted.Str() != "" {
		t.Fatalf("erwartet leeren Abbildungswert, erhalten: %+v", omitted)
	}
}
