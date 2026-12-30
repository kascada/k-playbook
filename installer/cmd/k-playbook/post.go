package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/project"
)

// runPost führt `k-playbook post` aus (Task 222), das Gegenstück der
// MCP-Werkzeuge k_playbook_post_*, mit derselben Fachlogik. Anders als über
// MCP verlangt send --von ki|mensch: Die Kommandozeile ruft auch eine KI über
// die Shell auf. Ohne Unterbefehl und mit --help gibt es nur die Kurzhilfe,
// ohne Daten anzufassen.
func runPost(args []string) error {
	if len(args) == 0 {
		printPostUsage(os.Stdout)
		return nil
	}
	switch args[0] {
	case "help", "-h", "--help":
		printPostUsage(os.Stdout)
		return nil
	case "send":
		return runPostSend(args[1:], os.Stdin)
	case "list":
		return runPostList(args[1:])
	case "read":
		return runPostTarget("read", args[1:])
	case "done":
		return runPostTarget("done", args[1:])
	case "delete":
		return runPostTarget("delete", args[1:])
	case "deliver":
		return runPostDeliver(args[1:])
	default:
		printPostUsage(os.Stderr)
		return fmt.Errorf("unbekannter Unterbefehl: post %s", args[0])
	}
}

const postSendCall = "post send --sorte nachricht|feedback [--an <user>] [--ziel <hub>:<collection>] --title <titel> " +
	"[--art fehler|wunsch] [--dringlichkeit hoch|mittel|niedrig] --von ki|mensch [--client <client>] " +
	"[--modell <modell>] [--sitzung <id>] (Text von stdin)"

func runPostSend(args []string, stdin io.Reader) error {
	opts := project.PostSendOptions{}
	targets := map[string]*string{
		"--sorte": &opts.Sorte, "--an": &opts.An, "--ziel": &opts.Ziel, "--title": &opts.Title, "--art": &opts.Art,
		"--dringlichkeit": &opts.Dringlichkeit, "--von": &opts.Von, "--client": &opts.Client,
		"--modell": &opts.Modell, "--sitzung": &opts.Sitzung,
	}
	for index := 0; index < len(args); index++ {
		if args[index] == "-h" || args[index] == "--help" {
			printPostUsage(os.Stdout)
			return nil
		}
		target, ok := targets[args[index]]
		if !ok {
			return fmt.Errorf("unbekanntes Argument: %s — erwartet wird %s", args[index], postSendCall)
		}
		value, err := feedbackFlagValue(args, &index)
		if err != nil {
			return err
		}
		*target = value
	}
	if strings.TrimSpace(opts.Von) == "" {
		return fmt.Errorf("--von ki|mensch ist Pflicht: %s", postSendCall)
	}
	body, err := io.ReadAll(stdin)
	if err != nil {
		return fmt.Errorf("Text von stdin lesen: %w", err)
	}
	opts.Body = string(body)
	projectDir, err := todoProjectDir()
	if err != nil {
		return err
	}
	sent, err := project.SendPost(context.Background(), projectDir, opts)
	if err != nil {
		return docError(err)
	}
	return printTodoJSON(sent)
}

func runPostList(args []string) error {
	opts := project.PostListOptions{}
	for _, arg := range args {
		switch arg {
		case "--all":
			opts.IncludeDone = true
		case "--ausgang":
			opts.Ausgang = true
		default:
			return fmt.Errorf("unbekanntes Argument: %s — erwartet wird post list [--all] [--ausgang]", arg)
		}
	}
	projectDir, err := todoProjectDir()
	if err != nil {
		return err
	}
	listing, err := project.ListPost(context.Background(), projectDir, opts)
	if err != nil {
		return docError(err)
	}
	return printTodoJSON(listing)
}

// runPostTarget führt read, done und delete aus: ein Ziel (Nummer oder
// keph:-Verweis), bei done und delete wahlweise --since.
func runPostTarget(action string, args []string) error {
	call := "post " + action + " <keph:-verweis|nummer>"
	if action != "read" {
		call += " [--since <revision>]"
	}
	target := ""
	var since int64
	for index := 0; index < len(args); index++ {
		switch {
		case args[index] == "--since" && action != "read":
			value, err := feedbackFlagValue(args, &index)
			if err != nil {
				return err
			}
			since, err = strconv.ParseInt(value, 10, 64)
			if err != nil || since < 1 {
				return fmt.Errorf("--since erwartet eine Revision, bekommen %q", value)
			}
		case strings.HasPrefix(args[index], "--") || target != "":
			return fmt.Errorf("unbekanntes Argument: %s — erwartet wird %s", args[index], call)
		default:
			target = args[index]
		}
	}
	if target == "" {
		return fmt.Errorf("erwartet wird %s", call)
	}
	projectDir, err := todoProjectDir()
	if err != nil {
		return err
	}
	ctx := context.Background()
	var result any
	switch action {
	case "read":
		result, err = project.ReadPost(ctx, projectDir, target)
	case "done":
		result, err = project.DonePost(ctx, projectDir, target, since)
	default:
		result, err = project.DeletePost(ctx, projectDir, target, since)
	}
	if err != nil {
		if change, ok := project.DocForeignChangeOf(err); ok {
			return fmt.Errorf("%w (%s; revision %d)", err, project.DocCodeForeignChange, change.Revision)
		}
		return docError(err)
	}
	return printTodoJSON(result)
}

const postDeliverCall = "post deliver [--config <hub-config>] [--dry-run]"

// runPostDeliver ist der Zusteller am Hub (Task 223): ein Durchlauf über alle
// Collections über die Hub-CLI von Kephalaion. Je Zustellung, Rücksendung
// und Ablage eine Zeile auf stdout, dazu „doppelt:“ je Zustellung oder
// Rücksendung, die das Ziel schon trug, je Fehler eine auf stderr —
// das Journal des Timers. Die Schlusszeile kommt nur, wenn der Lauf etwas
// getan hat; ein Fehler bei einer Sendung macht den Lauf am Ende
// fehlgeschlagen (Exit 1).
func runPostDeliver(args []string) error {
	opts := project.PostDeliverOptions{Log: os.Stdout, Errors: os.Stderr}
	config := ""
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "-h", "--help":
			printPostUsage(os.Stdout)
			return nil
		case "--dry-run":
			opts.DryRun = true
		case "--config":
			value, err := feedbackFlagValue(args, &index)
			if err != nil {
				return err
			}
			config = value
		default:
			return fmt.Errorf("unbekanntes Argument: %s — erwartet wird %s", args[index], postDeliverCall)
		}
	}
	hub, err := project.NewKephalaionPostHub(config)
	if err != nil {
		return err
	}
	report, err := project.DeliverPost(context.Background(), hub, opts)
	if err != nil {
		return err
	}
	if report.Busy() || opts.DryRun {
		fmt.Fprintln(os.Stdout, report.Summary())
	}
	if report.Failed > 0 {
		return fmt.Errorf("%d Sendungen nicht zugestellt (Fehler oben); sie bleiben im Ausgang", report.Failed)
	}
	return nil
}

func printPostUsage(out io.Writer) {
	fmt.Fprint(out, `k-playbook post — Post: Nachrichten an Personen, Meldungen an Projekte

Eine Nachricht geht an einen User einer Collection, eine Meldung (feedback)
an das Projekt einer Collection. Liegt das Ziel in der eigenen Collection,
kommt die Sendung sofort an: eine Nachricht in user/<an>/inbox/, eine Meldung
in feedback/, je mit der nächsten Nummer. Liegt es in einer anderen, wartet
sie als queue/post/<id>.md im eigenen Ausgang, bis der Zusteller am Hub sie
abholt. Ausgang und Eingang werden nur über diesen Weg, die MCP-Werkzeuge
k_playbook_post_* oder /k-post gelesen und geschrieben. Ein Eingang ist für
jeden sichtbar, der die Collection lesen darf. Eine fremde Sendung ablegen
oder löschen braucht die Rechte read und supersede auf die Collection, eine
eigene und das Senden in den Eingang eines anderen Users read und write
(oder jeweils read und einen Verzeichnis-Scope über dem Ziel); wer supersede
hat, kann damit auch fremde Eingänge ändern.
Jede Ausgabe außer der von deliver ist JSON auf stdout, Fehler stehen mit
ihrem Code auf stderr.

Unterbefehle:
  send --sorte nachricht|feedback [--an <user>] [--ziel <hub>:<collection>]
       --title <titel> [--art fehler|wunsch] [--dringlichkeit hoch|mittel|niedrig]
       --von ki|mensch [--client <client>] [--modell <modell>] [--sitzung <id>]
       (Text von stdin)
            Sendet. --an ist bei nachricht Pflicht, --art und --dringlichkeit
            bei feedback. Ohne --ziel die eigene Collection. Bei --von ki sind
            --client, --modell und --sitzung Pflicht. Antwort: ref, id,
            zugestellt (true, wenn direkt), number, name, revision, post.
  list [--all] [--ausgang]
            Listet den eigenen Eingang ohne Text, neue zuerst (items, unread);
            --all nimmt inbox/done/ mit. --ausgang listet statt dessen, was im
            Ausgang queue/post/ der eigenen Collection auf den Zusteller
            wartet.
  read <keph:-verweis|nummer>
            Liest eine Nachricht samt Text: Nummer im eigenen Eingang, Verweis
            im eigenen Eingang oder im Ausgang.
  done <keph:-verweis|nummer> [--since <revision>]
            Legt eine Nachricht nach inbox/done/ ab.
  delete <keph:-verweis|nummer> [--since <revision>]
            Löscht eine Nachricht im eigenen Eingang oder zieht eine Sendung
            aus dem Ausgang zurück.
            done und delete prüfen vorab die Rechte (forbidden mit Abhilfe);
            mit --since wird nichts geschrieben, wenn die Nachricht
            inzwischen eine andere Revision hat (foreign_change).
  deliver [--config <hub-config>] [--dry-run]
            Der Zusteller, nur am Hub: holt die Post aus queue/post/ aller
            Collections über die Hub-CLI von Kephalaion (als Admin) und legt
            sie in user/<an>/inbox/ bzw. feedback/ der Ziel-Collection ab,
            mit zugestellt im Umschlag. Unzustellbares geht mit Grund in
            unzustellbar an den Eingang des Absenders zurück; was sich nicht
            zurücksenden lässt, liegt danach in queue/post/unzustellbar/.
            Braucht die Einstellung alias des Hubs (kephalaion config set
            hub alias <alias>). --config ist der Ort der config des Hubs,
            --dry-run zeigt nur, was geschähe. Ausgabe: je Vorgang eine
            Zeile auf stdout, je Fehler eine auf stderr (kein JSON).

Ohne Unterbefehl und mit --help steht hier nur diese Übersicht: der Aufruf
liest und schreibt dabei nichts.
`)
}
