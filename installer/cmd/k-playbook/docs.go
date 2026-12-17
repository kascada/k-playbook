package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/kascada/k-playbook/installer/internal/project"
)

// openDocsWork und openDocsReadmes sind austauschbar, damit Tests den Node
// nicht fragen.
var (
	openDocsWork    = project.OpenDocsWork
	openDocsReadmes = project.OpenDocsReadmes
)

// runDocs holt erzeugte Doku aus der Projekt-Collection in ein
// Arbeitsverzeichnis und veröffentlicht sie wieder (Task 109): k-playbook
// docs checkout|publish <erzeuger> — dieselbe Fachlogik, die die
// MCP-Werkzeuge k_playbook_docs_checkout und k_playbook_docs_publish als
// Hülle anbieten. docs exclude add trägt dauerhafte Ausschlüsse für den
// Code-Scan ein (Task 116, runDocsExclude), docs include add zusätzliche
// Wurzeln (Task 211, runDocsInclude); docs readme schreibt die README.md
// unter keph:/docs/ aus den Vorlagen (Task 137, runDocsReadme).
//
// Ohne --json steht auf stdout eine knappe Zeile je Dokument; mit --json die
// Antwort als JSON. Ein Fehler endet mit Exit 1 und nennt seinen Code; ein
// publish, das nicht alles veröffentlicht hat, ebenso — nach der Ausgabe.
func runDocs(args []string) error {
	if len(args) == 0 {
		printDocsUsage(os.Stdout)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "-h", "--help", "help":
		printDocsUsage(os.Stdout)
		return nil
	case "checkout", "publish":
	case "exclude":
		return runDocsExclude(rest)
	case "include":
		return runDocsInclude(rest)
	case "readme":
		return runDocsReadme(rest)
	case "scope":
		return runDocsScope(rest)
	case "orders":
		return runDocsOrders(rest)
	case "order":
		return runDocsOrder(rest)
	default:
		printDocsUsage(os.Stderr)
		return fmt.Errorf("unbekannter Unterbefehl: docs %s", sub)
	}

	usage := map[string]string{
		"checkout": "docs checkout <" + strings.Join(project.DocsProducerNames(), "|") + "> [--discard] [--json]",
		"publish":  "docs publish <" + strings.Join(project.DocsProducerNames(), "|") + "> [--allow-hints] [--check] [--json]",
	}[sub]
	var asJSON, discard, allowHints, check, help bool
	var positional []string
	for _, arg := range rest {
		switch {
		case arg == "--json":
			asJSON = true
		case arg == "-h" || arg == "--help":
			help = true
		case arg == "--discard" && sub == "checkout":
			discard = true
		case arg == "--allow-hints" && sub == "publish":
			allowHints = true
		case arg == "--check" && sub == "publish":
			check = true
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unbekannte Option %s — erwartet wird %s", arg, usage)
		default:
			positional = append(positional, arg)
		}
	}
	if help {
		printDocsUsage(os.Stdout)
		return nil
	}
	if len(positional) != 1 {
		return fmt.Errorf("erwartet wird %s", usage)
	}
	if _, err := project.DocsProducerByName(positional[0]); err != nil {
		return docError(err)
	}

	projectDir, err := todoProjectDir()
	if err != nil {
		return err
	}
	work, err := openDocsWork(projectDir)
	if err != nil {
		return docError(err)
	}
	ctx := context.Background()

	if sub == "checkout" {
		result, err := work.Checkout(ctx, positional[0], project.DocsCheckoutOptions{Discard: discard})
		if err != nil {
			return docError(err)
		}
		if asJSON {
			return printDocsJSON(result)
		}
		printDocsCheckout(os.Stdout, result)
		return nil
	}

	result, err := work.Publish(ctx, positional[0], project.DocsPublishOptions{AllowHints: allowHints, Check: check})
	if asJSON && (err == nil || result.Producer != "") {
		if printErr := printDocsJSON(result); printErr != nil {
			return printErr
		}
	} else if err == nil {
		printDocsPublish(os.Stdout, result)
	} else if line := result.Rebuild.Summary(); line != "" && !asJSON {
		fmt.Println(line)
	}
	if err != nil {
		return docError(err)
	}
	if result.Check {
		// Der Prüfmodus schreibt nichts; was er findet, steht in der Ausgabe.
		return nil
	}
	if !result.Cleaned {
		open := result.Open
		if len(open) == 0 {
			open = []string{result.Readme.Path}
		}
		return fmt.Errorf("nicht alles veröffentlicht, offen: %s — Arbeitsverzeichnis und Merkdatei bleiben", strings.Join(open, ", "))
	}
	if result.Readme.Status == project.DocsFailed {
		// Nur die Vorlage fehlt: Die Dokumente sind veröffentlicht und
		// aufgeräumt, gescheitert ist allein der README-Schritt.
		return fmt.Errorf("Dokumente veröffentlicht, aber %s nicht geschrieben: %s (%s)",
			result.Readme.Ref, result.Readme.Message, result.Readme.Code)
	}
	return nil
}

// runDocsExclude ist `k-playbook docs exclude add <muster>… [--json]`: trägt
// Muster in docs.exclude von K-PLAYBOOK.yaml ein (project.AddDocsExclude) —
// dieselbe Fachlogik wie das MCP-Werkzeug k_playbook_docs_exclude_add. Nach
// `--` zählt alles als Muster, auch was mit - beginnt. Verworfene Muster enden
// nach der Ausgabe mit Exit 1.
func runDocsExclude(args []string) error {
	const usage = "docs exclude add <muster>… [--json]"
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printDocsUsage(os.Stdout)
		return nil
	}
	if args[0] != "add" {
		printDocsUsage(os.Stderr)
		return fmt.Errorf("unbekannter Unterbefehl: docs exclude %s — erwartet wird %s", args[0], usage)
	}
	var asJSON, literal bool
	var patterns []string
	for _, arg := range args[1:] {
		switch {
		case literal:
			patterns = append(patterns, arg)
		case arg == "--":
			literal = true
		case arg == "--json":
			asJSON = true
		case arg == "-h" || arg == "--help":
			printDocsUsage(os.Stdout)
			return nil
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unbekannte Option %s — erwartet wird %s", arg, usage)
		default:
			patterns = append(patterns, arg)
		}
	}
	if len(patterns) == 0 {
		return fmt.Errorf("kein Muster angegeben — erwartet wird %s", usage)
	}

	projectDir, err := todoProjectDir()
	if err != nil {
		return err
	}
	result, err := project.AddDocsExclude(projectDir, patterns)
	if err != nil {
		return docError(err)
	}
	if asJSON {
		if err := printDocsJSON(result); err != nil {
			return err
		}
	} else {
		printDocsExclude(os.Stdout, result)
	}
	if len(result.Rejected) > 0 {
		rejected := make([]string, 0, len(result.Rejected))
		for _, problem := range result.Rejected {
			rejected = append(rejected, displayDocsPattern(problem.Pattern))
		}
		return fmt.Errorf("verworfen, nicht eingetragen: %s", strings.Join(rejected, ", "))
	}
	return nil
}

// runDocsInclude ist `k-playbook docs include add <pfad>… [--json]`: trägt
// Pfade in docs.include von K-PLAYBOOK.yaml ein (project.AddDocsInclude) —
// dieselbe Fachlogik wie das MCP-Werkzeug k_playbook_docs_include_add. Nach
// `--` zählt alles als Pfad. Verworfene Pfade enden nach der Ausgabe mit Exit 1;
// ein eingetragener, den es nicht gibt, nicht.
func runDocsInclude(args []string) error {
	const usage = "docs include add <pfad>… [--json]"
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printDocsUsage(os.Stdout)
		return nil
	}
	if args[0] != "add" {
		printDocsUsage(os.Stderr)
		return fmt.Errorf("unbekannter Unterbefehl: docs include %s — erwartet wird %s", args[0], usage)
	}
	var asJSON, literal bool
	var paths []string
	for _, arg := range args[1:] {
		switch {
		case literal:
			paths = append(paths, arg)
		case arg == "--":
			literal = true
		case arg == "--json":
			asJSON = true
		case arg == "-h" || arg == "--help":
			printDocsUsage(os.Stdout)
			return nil
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unbekannte Option %s — erwartet wird %s", arg, usage)
		default:
			paths = append(paths, arg)
		}
	}
	if len(paths) == 0 {
		return fmt.Errorf("kein Pfad angegeben — erwartet wird %s", usage)
	}

	projectDir, err := todoProjectDir()
	if err != nil {
		return err
	}
	result, err := project.AddDocsInclude(projectDir, paths)
	if err != nil {
		return docError(err)
	}
	if asJSON {
		if err := printDocsJSON(result); err != nil {
			return err
		}
	} else {
		printDocsInclude(os.Stdout, result)
	}
	if len(result.Rejected) > 0 {
		rejected := make([]string, 0, len(result.Rejected))
		for _, problem := range result.Rejected {
			rejected = append(rejected, displayDocsPattern(problem.Pattern))
		}
		return fmt.Errorf("verworfen, nicht eingetragen: %s", strings.Join(rejected, ", "))
	}
	return nil
}

// printDocsInclude schreibt die Antwort von docs include add ohne --json.
func printDocsInclude(out io.Writer, result project.DocsIncludeResult) {
	if len(result.Added) > 0 {
		fmt.Fprintf(out, "Eingetragen in %s: %s\n", project.DisplayPath(result.Config), strings.Join(result.Added, ", "))
	} else {
		fmt.Fprintf(out, "Nichts neu; %s unverändert.\n", project.DisplayPath(result.Config))
	}
	for _, problem := range result.Rejected {
		fmt.Fprintf(out, "Verworfen: %s — %s\n", displayDocsPattern(problem.Pattern), problem.Reason)
	}
	if len(result.Missing) > 0 {
		fmt.Fprintf(out, "Gibt es nicht (eingetragen, gescannt wird nichts): %s\n", strings.Join(result.Missing, ", "))
	}
	fmt.Fprintf(out, "docs.include: %s\n", joinOrDash(result.Include))
}

// runDocsReadme ist `k-playbook docs readme [<pfad>] [--check] [--json]`:
// schreibt die README.md unter keph:/docs/ aus den Vorlagen unter
// k-playbook:/docs/ (project.DocsReadmes) — ohne Pfad alle, mit Pfad die eine;
// dieselbe Fachlogik wie das MCP-Werkzeug k_playbook_docs_readme. --check
// schreibt nichts und meldet je Vorlage missing, differs oder unchanged. Eine
// README mit failed endet nach der Ausgabe mit Exit 1.
func runDocsReadme(args []string) error {
	const usage = "docs readme [<pfad>] [--check] [--json]"
	var asJSON, check bool
	var positional []string
	for _, arg := range args {
		switch {
		case arg == "--json":
			asJSON = true
		case arg == "--check":
			check = true
		case arg == "-h" || arg == "--help" || arg == "help":
			printDocsUsage(os.Stdout)
			return nil
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unbekannte Option %s — erwartet wird %s", arg, usage)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) > 1 {
		return fmt.Errorf("höchstens ein Pfad — erwartet wird %s", usage)
	}
	dir := ""
	if len(positional) == 1 {
		cleaned, err := project.CleanDocsDir(positional[0])
		if err != nil {
			return docError(err)
		}
		dir = cleaned
	}

	projectDir, err := todoProjectDir()
	if err != nil {
		return err
	}
	readmes, err := openDocsReadmes(projectDir)
	if err != nil {
		return docError(err)
	}
	ctx := context.Background()
	options := project.DocsReadmeOptions{Check: check}
	var result project.DocsReadmeResult
	if dir == "" {
		result, err = readmes.All(ctx, options)
		if err != nil {
			return docError(err)
		}
	} else {
		result = readmes.PublishOne(ctx, dir, options)
	}
	if asJSON {
		if err := printDocsJSON(result); err != nil {
			return err
		}
	} else {
		printDocsReadme(os.Stdout, result)
	}
	if failed := result.Failed(); failed > 0 {
		return fmt.Errorf("%d README nicht geschrieben", failed)
	}
	return nil
}

// printDocsReadme schreibt die Antwort von docs readme ohne --json: je README
// Zustand, Verweis und Revision, bei failed Code und Meldung.
func printDocsReadme(out io.Writer, result project.DocsReadmeResult) {
	for _, item := range result.Readmes {
		text := fmt.Sprintf("%s\t%s\t%d", item.Status, item.Ref, item.Revision)
		if item.Code != "" {
			text += fmt.Sprintf("\t%s: %s", item.Code, item.Message)
		}
		fmt.Fprintln(out, text)
	}
	if line := result.Rebuild.Summary(); line != "" {
		fmt.Fprintln(out, line)
	}
	if result.Hint != "" {
		fmt.Fprintf(out, "Nichts zu tun: %s.\n", result.Hint)
	}
	if result.Check {
		fmt.Fprintln(out, "Geprüft, nichts geschrieben.")
	}
}

// printDocsExclude schreibt die Antwort von docs exclude add ohne --json.
func printDocsExclude(out io.Writer, result project.DocsExcludeResult) {
	if len(result.Added) > 0 {
		fmt.Fprintf(out, "Eingetragen in %s: %s\n", project.DisplayPath(result.Config), strings.Join(result.Added, ", "))
	} else {
		fmt.Fprintf(out, "Nichts neu; %s unverändert.\n", project.DisplayPath(result.Config))
	}
	for _, problem := range result.Rejected {
		fmt.Fprintf(out, "Verworfen: %s — %s\n", displayDocsPattern(problem.Pattern), problem.Reason)
	}
	list := "—"
	if len(result.Exclude) > 0 {
		list = strings.Join(result.Exclude, ", ")
	}
	fmt.Fprintf(out, "docs.exclude: %s\n", list)
}

// displayDocsPattern zeigt ein verworfenes Muster in einer Zeile: Trägt es ein
// Steuerzeichen, etwa einen Zeilenumbruch, erscheint es in Anführungszeichen
// mit Escapes, statt die Ausgabe umzubrechen.
func displayDocsPattern(pattern string) string {
	if strings.ContainsFunc(pattern, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) {
		return strconv.Quote(pattern)
	}
	return pattern
}

func printDocsJSON(result any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}

// printDocsCheckout schreibt die Antwort von checkout ohne --json.
func printDocsCheckout(out io.Writer, result project.DocsCheckoutResult) {
	if result.State == project.DocsStateExisting {
		existing := result.Existing
		fmt.Fprintf(out, "Arbeitsverzeichnis liegt schon da: %s\n", project.DisplayPath(result.Dir))
		fmt.Fprintf(out, "  seit %s (vor %d Minuten), %d Dateien, Merkdatei %s\n",
			existing.Since, existing.AgeMinutes, existing.Files, map[bool]string{true: "vorhanden", false: "fehlt"}[existing.Record])
		printDocsStand(out, existing.Stand)
		fmt.Fprintf(out, "Nichts geholt, nichts überschrieben. Weitermachen oder verwerfen: k-playbook docs checkout %s --discard\n", result.Producer)
		return
	}
	if result.Discarded {
		fmt.Fprintln(out, "Vorhandenes Arbeitsverzeichnis verworfen.")
	}
	fmt.Fprintf(out, "Geholt: %d Dokumente aus %s nach %s\n", len(result.Docs), result.Ref, project.DisplayPath(result.Dir))
	for _, doc := range result.Docs {
		fmt.Fprintf(out, "  %s\t%d\n", doc.Path, doc.Revision)
	}
}

// printDocsPublish schreibt die Antwort von publish ohne --json: je Dokument
// Zustand, Verweis und Revision, dazu Code und Meldung bei conflict und
// failed.
func printDocsPublish(out io.Writer, result project.DocsPublishResult) {
	line := func(item project.DocsPublishItem) {
		text := fmt.Sprintf("%s\t%s\t%d", item.Status, item.Ref, item.Revision)
		if item.Code != "" {
			text += fmt.Sprintf("\t%s: %s", item.Code, item.Message)
		}
		fmt.Fprintln(out, text)
	}
	for _, item := range result.Docs {
		line(item)
	}
	line(result.Readme)
	if line := result.Rebuild.Summary(); line != "" {
		fmt.Fprintln(out, line)
	}
	if result.Check {
		for _, problem := range result.Problems {
			fmt.Fprintf(out, "Abgelehnt: %s\n", strings.ReplaceAll(problem, "\n", " "))
		}
		if len(result.HintsChanged) > 0 {
			fmt.Fprintf(out, "hints geändert (bräuchte --allow-hints): %s\n", strings.Join(result.HintsChanged, ", "))
		}
		printDocsStand(out, result.Stand)
		fmt.Fprintln(out, "Geprüft, nichts geschrieben.")
		return
	}
	if len(result.HintsChanged) > 0 {
		fmt.Fprintf(out, "hints geändert (allow_hints): %s\n", strings.Join(result.HintsChanged, ", "))
	}
	printDocsStand(out, result.Stand)
	if result.Cleaned {
		fmt.Fprintf(out, "Veröffentlicht nach %s; Arbeitsverzeichnis und Merkdatei entfernt.\n", result.Ref)
		return
	}
	fmt.Fprintf(out, "Offen: %s — Arbeitsverzeichnis %s und Merkdatei bleiben; ein zweites publish nach der Klärung schreibt nur den Rest.\n",
		strings.Join(result.Open, ", "), project.DisplayPath(result.Dir))
}

// docsStandMaxFiles begrenzt die Dateien, die die Zeile zum Stand nennt;
// --json trägt alle.
const docsStandMaxFiles = 20

// printDocsStand schreibt den Vergleich des Quellcodes mit dem beim checkout
// in einer Zeile: kein Vergleich mit Grund, unverändert oder abweichend mit
// den betroffenen Dateien, dazu, was der Vergleich nicht prüfen konnte.
func printDocsStand(out io.Writer, stand *project.DocsStandCheck) {
	if stand == nil {
		return
	}
	if !stand.Compared {
		fmt.Fprintf(out, "Stand: %s\n", stand.Message)
		return
	}
	point := func(p *project.DocsStandPoint) string {
		commit := p.Commit
		if len(commit) > 12 {
			commit = commit[:12]
		}
		return p.Branch + "@" + commit
	}
	text := "Stand: unverändert seit dem checkout (" + point(stand.Current) + ")"
	if stand.Changed {
		text = "Stand: abweichend seit dem checkout — " + point(stand.Recorded) + " → " + point(stand.Current)
		if files := stand.Files; len(files) > 0 {
			more := ""
			if len(files) > docsStandMaxFiles {
				more = fmt.Sprintf(" … und %d weitere", len(files)-docsStandMaxFiles)
				files = files[:docsStandMaxFiles]
			}
			text += "; Dateien: " + strings.Join(files, ", ") + more
		}
	}
	if len(stand.Incomplete) > 0 {
		text += " — unvollständig geprüft: " + strings.Join(stand.Incomplete, ", ")
	}
	fmt.Fprintln(out, text)
}

func printDocsUsage(out io.Writer) {
	fmt.Fprintf(out, `k-playbook docs — erzeugte Doku auschecken und veröffentlichen, Scope und Doku-Aufträge

Aufruf:
  k-playbook docs checkout <erzeuger> [--discard] [--json]
  k-playbook docs publish <erzeuger> [--allow-hints] [--check] [--json]
  k-playbook docs readme [<pfad>] [--check] [--json]
  k-playbook docs exclude add <muster>… [--json]
  k-playbook docs include add <pfad>… [--json]
  k-playbook docs scope [<pfad>] [--check <pfad>…] [--json]
  k-playbook docs orders <code|tools> [--json]
  k-playbook docs order add <code|tools> --pfad <pfad>… --anlass <satz> --sitzung <kennung> [--title <titel>] [--json]
  k-playbook docs orders split --json   (Eingabe als JSON von stdin)

Erzeuger: %s. Jeder hat ein Verzeichnis keph:/docs/generated/<erzeuger>/ in
der Projekt-Collection.

  checkout  Holt alle .md des Verzeichnisses außer README.md und index.md
            (auf jeder Ebene; die index.md schreibt Kephalaion selbst),
            rekursiv, nach .k-playbook/work/docs/<erzeuger>/ und schreibt
            daneben die Merkdatei <erzeuger>.checkout.json (Revision,
            Inhalts-Hash und hints je Dokument). /work kommt in .k-playbook/.gitignore. Liegt
            Arbeitsverzeichnis oder Merkdatei schon da, wird nichts geholt und
            nichts überschrieben: die Ausgabe nennt Alter und Anzahl Dateien
            und vergleicht den Quellcode mit dem Stand beim checkout (unten).
            --discard verwirft beides und holt neu.
            Die Merkdatei hält den Stand des Quellcodes in project.repoRoot
            fest: Branch, Commit und je geänderter oder unverfolgter Datei aus
            git status den Pfad und die Prüfsumme ihres Inhalts, höchstens
            500. checkout bei vorhandenem Arbeitsverzeichnis, publish und
            publish --check vergleichen damit (--json: stand bzw.
            existing.stand mit compared, changed, files, recorded, current,
            incomplete — dirty_truncated oder commit_unknown — und message).
            Eine Abweichung wird gemeldet, nicht verhindert; ohne git oder
            bei einer Merkdatei ohne Stand gibt es keinen Vergleich.
  publish   Gleicht das Arbeitsverzeichnis an der Merkdatei ab: neu → anlegen,
            geändert → schreiben mit der Revision beim checkout, gelöscht →
            löschen mit dieser Revision, unverändert → nichts. Vorher wird
            geprüft: nur .md, keine README.md, je Dokument Frontmatter mit
            title und description; hints unverändert — sonst, und wenn ein
            Dokument mit hints gelöscht oder neu angelegt wird, nur mit
            --allow-hints (nach Bestätigung durch den Nutzer). Eine Ablehnung
            schreibt nichts. Eine index.md wird übergangen, nicht abgelehnt:
            weder geschrieben noch gelöscht, auch wenn die Merkdatei eines
            älteren checkout sie führt. Was inzwischen in Kephalaion geändert ist, wird
            als conflict gemeldet, nicht geschrieben. Danach schreibt publish
            die README.md des Verzeichnisses aus ihrer Vorlage, wenn sie
            fehlt oder abweicht (wie docs readme). Arbeitsverzeichnis und
            Merkdatei werden nur entfernt, wenn nichts in Konflikt oder
            fehlgeschlagen ist; ein zweites publish schreibt dann nur noch
            den Rest. Fehlt nur die Vorlage der README (template_missing),
            wird trotzdem aufgeräumt; der Aufruf endet mit Exit 1.
            --check ist der Prüfmodus: schreibt nichts — weder nach
            Kephalaion noch ins Arbeitsverzeichnis noch in die Merkdatei —
            und nennt je Dokument den geplanten Vorgang oder conflict, wo
            publish absehbar einen bekäme (die Revision in Kephalaion weicht
            ab, das Dokument fehlt oder ist schon angelegt; eine Vorhersage,
            kein Ausschluss), alle Ablehnungen und geänderten hints gesammelt,
            die README wie docs readme --check und den Stand. Ein lokal
            unverändertes Dokument bleibt unchanged, auch wenn es in
            Kephalaion neuer ist. Endet mit Exit 0; --json trägt check,
            problems und hintsChanged.

  readme    Schreibt die README.md unter keph:/docs/ aus den Vorlagen
            k-playbook:/docs/<pfad>/README.md, die mit dem Hub ausgeliefert
            werden: je Verzeichnis mit Vorlage die README, die fehlt oder
            inhaltlich abweicht — anlegen, sonst schreiben mit ihrer Revision,
            sonst nichts. Eine von Hand geänderte README wird überschrieben.
            Ohne <pfad> alle Vorlagen, mit <pfad> die eine: relativ zu docs/
            (generated/code) oder als Verweis (keph:/docs/generated/code/).
            Verzeichnisse ohne Vorlage und docs/README.md ganz oben fasst es
            nicht an. --check schreibt nichts und meldet je Vorlage missing,
            differs oder unchanged.

  exclude add
            Trägt Muster in den Block docs.exclude von .k-playbook/K-PLAYBOOK.yaml
            ein und legt ihn an, wenn er fehlt; außerhalb des Blocks bleibt die
            Datei unverändert. Die Muster gelten wie in einer .gitignore,
            relativ zu project.repo_root; ein Pfad außerhalb davon steht als
            project:/<pfad> ab project.dir und wirkt nur unter einem Pfad aus
            docs.include. Ein absolutes Muster, eines, das
            mit .. aus project.repo_root (bei project:/ aus project.dir) führt,
            ein project:/-Muster unter keinem Pfad aus docs.include oder eines
            mit Zeilenumbruch oder anderem Steuerzeichen wird nicht eingetragen, sondern
            mit Grund gemeldet (Exit 1 nach der Ausgabe); eines, das schon
            dasteht, wird übersprungen. Ist nichts neu, bleibt die Datei
            unberührt. Die Docs-Erzeuger lesen die Liste aus
            environment.docs.exclude (k-playbook briefing --part environment).
            --json: config, exclude (die Liste danach), added, rejected
            (pattern, reason) und changed. Nach -- zählt alles als Muster.

  include add
            Trägt Pfade (Dateien oder Verzeichnisse, relativ zu project.dir,
            auch außerhalb von project.repo_root) in den Block docs.include
            ein: zusätzliche Wurzeln für den Scan beider Erzeuger, mit denselben
            Ausschlüssen; ein versteckter Pfad kommt nur, wenn der Eintrag ihn
            selbst nennt. Eingefügt werden nur die neuen Zeilen wie bei exclude
            add. Verworfen mit Grund (Exit 1 nach der Ausgabe): absolut, mit ..
            aus project.dir, Glob-Muster, !, in /.k-playbook/, keph-backup/ oder
            .git/, das ganze Projektverzeichnis, project.repo_root selbst oder
            ein Pfad, der es enthält. Einen Pfad, den es nicht gibt, trägt es
            ein und nennt ihn (missing). Gelesen wird die Liste aus
            environment.docs.include. --json: config, include, added, rejected,
            missing, changed. Nach -- zählt alles als Pfad.

  scope     Rechnet den Scope der Erzeuger, die den Code durchsuchen (/k-docs-code,
            /k-docs-tools), nach den Regeln in
            k-playbook:/commands/_docs/scope.md — ohne Kephalaion, nur lokal:
            SCAN_ROOT (project.repoRoot), den Stand (Branch, Commit, ob
            git status --porcelain leer ist), die Wurzeln aus docs.include
            (include: path, abs, exists, inRepoRoot, problems, und liegt eine
            in einem anderen Repo als SCAN_ROOT, repo mit root, branch, commit,
            clean — nur zur Anzeige, beschrieben wird dort der Arbeitsbaum;
            Zeile „Einbezogen“), die Kandidaten für Skriptorte (candidates,
            rein lokal aus git ls-files: outside — Eintrag der obersten Ebene
            von project.dir außerhalb von project.repo_root, nicht versteckt,
            nicht unter docs.include, mit Skriptdateien —, inside — ein
            Verzeichnis scripts, bin, tools, hack oder smoke im Scan —, je mit
            path ab project.dir und count; Skriptdatei: Endung .sh, .bash, .py,
            .ts, .js, .mjs, Shebang oder Makefile, justfile, Taskfile.yml/.yaml;
            ohne git keine, candidateProblems sagt warum; Zeile „Kandidaten“),
            die wirksamen Ausschlüsse nach
            Herkunft (immer: /k-playbook/ und /.k-playbook/ nur direkt unter
            project.dir, keph-backup/ und .git/ auf jeder Ebene; versteckt — unter einer
            Wurzel aus docs.include nur unterhalb von ihr; weitere feste; jede .gitignore unter
            SCAN_ROOT und für eine Wurzel aus docs.include die darunter und von ihr
            aufwärts bis zur Wurzel ihres Repos, höchstens bis project.dir — außerhalb
            von project.repo_root als project:/<pfad> —, zusammen höchstens 200 — greift die Grenze, nennt die Ausgabe sie und
            --json trägt gitignoreTruncated mit der Zahl der nicht gelesenen;
            docs.exclude samt verworfenen Einträgen). Ein <pfad> vor
            --check ergänzt den Scope um genau einen Pfad (EXTRA_PATH, relativ zu
            project.dir): Er muss existieren und in project.dir liegen, nicht in
            einem immer ausgeschlossenen Verzeichnis; ein versteckter Pfad oder
            einer, den docs.exclude ausnimmt, kommt dadurch in den Scan.
            --check meldet je Pfad (relativ zu SCAN_ROOT, absolut oder als
            project:/<pfad> ab project.dir), ob er
            ausgeschlossen ist: Grund always, hidden, further, gitignore, config
            oder outside (außerhalb von SCAN_ROOT und unter keinem Pfad aus
            docs.include) und das Muster; dazu, ob es ihn gibt (exists, sonst
            „fehlt“), und bei doppelt vorangestelltem Repo-Verzeichnis den
            berichtigten Pfad (suggest). Fehlerhafter Zusatzpfad: invalid_input.
            --json: scanRoot, projectDir, stand, extra, include, candidates,
            candidateProblems, exclude, checks.

  orders    Liest die offenen Doku-Aufträge eines Erzeugers aus keph:/queue/docs/
            und bewertet sie: je Auftrag roh oder zerlegt, wartend (Restzeit)
            oder reif. Für code dazu der Lauf (full: ein roher Auftrag mit
            pfade . nimmt alle rohen auf, auch die wartenden; partial: nur reife;
            resume: nur offene zerlegte; none), rawOrders (zusammengelegt:
            abhängige Pfade — gleich oder darin — gelten als ein Auftrag mit
            vereinigten Pfaden, gesammelten Anlässen und dem ältesten
            entstanden), splitOrders, waiting und nothingToDo. Die Wartezeit
            (2 Stunden seit der letzten Änderung, ohne lesbare Änderung seit
            dem Anlegen, gerechnet mit der Uhr des Programms) steht nur im
            Programm; ohne beide Zeitpunkte ist ein Auftrag reif und steht
            unter problems. Ein Auftrag ohne gültigen Pfad trägt incomplete
            und steht unter problems, ebenso weggelassene ungültige Pfade und
            berichtigte (Repo-Verzeichnis doppelt vorangestellt). Für tools
            nur die Liste.
            Braucht Kephalaion (kephalaion_unavailable).

  order add Reiht einen rohen Auftrag ein oder ergänzt den offenen derselben
            Sitzung (--sitzung ist die Kennung aus dem Briefing): created,
            extended (Pfade vereinigt, Anlass als Zeile im Rumpf), covered (ein
            offener Auftrag deckt schon, nichts geschrieben) oder skipped mit
            Grund — no_generated_docs (noch keine erzeugte Doku) oder
            kephalaion_unavailable (nicht bereit; kein Fehler, Exit 0). --pfad
            nimmt mehrere Pfade (relativ zu project.repoRoot), . ist der volle
            Lauf von /k-docs: Für ihn gelten „Ein Auftrag je Sitzung“ und „Noch
            keine erzeugte Doku“ nicht; er umfasst die Pfade aus docs.include.
            Ein Pfad außerhalb von project.repoRoot steht als project:/<pfad> ab
            project.dir; liegt er doch in project.repoRoot, wird er nackt —
            außer project.repoRoot selbst, das so stehen bleibt. Ein
            doppelt vorangestelltes
            Repo-Verzeichnis wird berichtigt (corrected, from/to); Pfade, die
            es auch danach nicht gibt — project:/<pfad> außerhalb von
            project.repoRoot auch, wenn er unter keinem Pfad aus docs.include
            liegt —, nennt missing; angenommen werden sie
            trotzdem. --json: producer, status, ref, revision, pfade,
            corrected, missing, reason, message.

  orders split
            Liest von stdin, was die Sitzung zerlegt und der Nutzer bestätigt hat:
            {"sitzung": …, "documents": [{"dokument", "aktion" (neu, umschreiben,
            entfaellt), "pfade", "anlaesse": [{"datum", "anlass"}], "anlass",
            "entstanden", "abgelehnt"}], "raw": [<keph:-Verweis>…]}. Legt je
            Dokument einen zerlegten Auftrag an oder ergänzt den offenen
            (created, extended, skipped, failed), schließt danach die rohen
            Aufträge nach done/ — nur wenn jeder zerlegte steht, sonst bleiben sie
            offen (kept) — und schließt ein abgelehntes neu oder entfaellt gleich.
            Alles wird vorher geprüft (invalid_input); ein roher Auftrag, der noch
            wartet (Wartezeit nicht um), wird abgelehnt und
            nichts geschrieben, außer unter den rohen der Eingabe steht ein voller
            Lauf (pfade .), der alle aufnimmt. Ein failed endet nach der
            Ausgabe mit Exit 1. Ausgabe immer JSON: documents, raw, closedRaw.

Ausgabe von publish: je Dokument Zustand (created, written, deleted,
unchanged, conflict, failed), Verweis und Revision, durch Tabulatoren
getrennt. Bleibt etwas offen, endet der Aufruf mit Exit 1. docs readme
gibt je README dieselbe Zeile aus (created, written, unchanged, failed; mit
--check missing, differs, unchanged); --json: readmes (dir, ref, template,
status, revision, base, code, message), check, hint. Eine README mit failed
endet mit Exit 1.

Gesucht wird das Projekt ab dem Arbeitsverzeichnis aufwärts; gebraucht wird
eine bereite Kephalaion-Anbindung (k-playbook briefing, kephalaion.ok) und für
publish und readme ein Node ab v0.3.1; exclude add und include add brauchen keine. Dasselbe
wie die MCP-Werkzeuge k_playbook_docs_checkout, k_playbook_docs_publish,
k_playbook_docs_readme, k_playbook_docs_exclude_add, k_playbook_docs_include_add,
k_playbook_docs_scope, k_playbook_docs_orders, k_playbook_docs_order_add und
k_playbook_docs_orders_split. scope, exclude add und include add brauchen keine Anbindung.

Fehlercodes stehen in Klammern am Ende der Meldung. kephalaion_unavailable:
beim Hub ist nichts angekommen, nichts geschrieben. invalid_input: unbekannter
Erzeuger, Ablehnung im Arbeitsverzeichnis, exclude add ohne Muster oder
include add ohne Pfad. hints_changed: hints geändert
ohne --allow-hints. not_checked_out: publish ohne checkout. template_missing:
die Vorlage einer README fehlt auf dem Hub (Lieferumfang älter als das
Programm); nichts geschrieben. Bei einem Dokument mit outcome_unknown nicht
noch einmal veröffentlichen, sondern nachsehen.
`, strings.Join(project.DocsProducerNames(), ", "))
}
