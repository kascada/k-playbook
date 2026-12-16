package project

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

// Die Hub-CLI hinter PostHub (Task 223): jeder Aufruf ist ein
// `kephalaion hub …` bzw. `kephalaion config export` am Hub, als Admin auf
// allen Collections. Gelesen wird nur JSON (und das YAML des Exports), nie
// Tabellentext. Exit-Codes von `hub doc put --create`: 3 unbekannte
// Collection, 4 Name belegt; `hub doc list --json` meldet eine unbekannte
// Collection ebenfalls mit 3.

// PostHubCallTimeout ist die Zeitgrenze je Aufruf der Hub-CLI.
const PostHubCallTimeout = time.Minute

// Exit-Codes der Hub-CLI.
const (
	postHubExitUnknownCollection = 3
	postHubExitNameTaken         = 4
)

// KephalaionPostHub ist PostHub über das Programm kephalaion. Config ist
// der Ort der config des Hubs (--config); leer heißt, kephalaion sucht sie
// selbst (KEPHALAION_CONFIG, config des Users, globale).
type KephalaionPostHub struct {
	Binary string
	Config string
}

// NewKephalaionPostHub sucht kephalaion wie die übrigen Zugriffe.
func NewKephalaionPostHub(config string) (*KephalaionPostHub, error) {
	binary, ok := kephalaion.FindBinary()
	if !ok {
		return nil, fmt.Errorf("kephalaion nicht gefunden (PATH, ~/.local/bin, %s); der Zusteller braucht die Hub-CLI",
			kephalaion.GlobalBinary)
	}
	return &KephalaionPostHub{Binary: binary, Config: config}, nil
}

// postHubExitError ist ein Aufruf, der mit einem Exit-Code ungleich 0 endete.
type postHubExitError struct {
	code    int
	call    string
	message string
}

func (e *postHubExitError) Error() string {
	if e.message == "" {
		return fmt.Sprintf("%s endete mit Exit %d", e.call, e.code)
	}
	return fmt.Sprintf("%s (Exit %d): %s", e.call, e.code, e.message)
}

// run ruft kephalaion mit args auf, stdin als Eingabe, und liefert stdout.
func (h *KephalaionPostHub) run(ctx context.Context, stdin string, args ...string) ([]byte, error) {
	if h.Config != "" {
		args = append(args, "--config", h.Config)
	}
	runCtx, cancel := context.WithTimeout(ctx, PostHubCallTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, h.Binary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	call := "kephalaion " + strings.Join(args[:min(len(args), 3)], " ")
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return stdout.Bytes(), &postHubExitError{code: exitErr.ExitCode(), call: call,
				message: oneLine(firstNonEmpty(stderr.String(), stdout.String()))}
		}
		return nil, fmt.Errorf("%s: %w", call, err)
	}
	return stdout.Bytes(), nil
}

// firstNonEmpty ist der erste nicht leere Text.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// exitCode ist der Exit-Code eines gescheiterten Aufrufs, sonst -1.
func exitCode(err error) int {
	var e *postHubExitError
	if errors.As(err, &e) {
		return e.code
	}
	return -1
}

// Alias liest settings.hub.alias aus `kephalaion config export`.
func (h *KephalaionPostHub) Alias(ctx context.Context) (string, error) {
	out, err := h.run(ctx, "", "config", "export")
	if err != nil {
		return "", err
	}
	var export struct {
		Settings struct {
			Hub struct {
				Alias string `yaml:"alias"`
			} `yaml:"hub"`
		} `yaml:"settings"`
	}
	if err := yaml.Unmarshal(out, &export); err != nil {
		return "", fmt.Errorf("kephalaion config export ist kein lesbares YAML: %w", err)
	}
	return export.Settings.Hub.Alias, nil
}

// Collections liest `hub collection list --json`.
func (h *KephalaionPostHub) Collections(ctx context.Context) ([]PostHubCollection, error) {
	out, err := h.run(ctx, "", "hub", "collection", "list", "--json")
	if err != nil {
		return nil, err
	}
	var list []PostHubCollection
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("hub collection list --json: %w", err)
	}
	return list, nil
}

// Accounts liest `hub account list --user <user> --json`.
func (h *KephalaionPostHub) Accounts(ctx context.Context, user string) ([]PostHubAccount, error) {
	if err := kephalaion.CheckName("User", user); err != nil {
		return nil, err
	}
	out, err := h.run(ctx, "", "hub", "account", "list", "--user", user, "--json")
	if err != nil {
		return nil, err
	}
	var list []PostHubAccount
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("hub account list --json: %w", err)
	}
	return list, nil
}

// List liest `hub doc list <collection> <dir> --json --frontmatter`, mit
// recursive dazu --recursive. Die Werte des Frontmatters kommen als Text;
// Zahlen bleiben dabei Ziffer für Ziffer erhalten.
func (h *KephalaionPostHub) List(ctx context.Context, collection, dir string, recursive bool) ([]PostHubEntry, error) {
	if err := kephalaion.CheckName("Collection", collection); err != nil {
		return nil, err
	}
	args := []string{"hub", "doc", "list", collection, dir, "--json", "--frontmatter"}
	if recursive {
		args = append(args, "--recursive")
	}
	out, err := h.run(ctx, "", args...)
	if exitCode(err) == postHubExitUnknownCollection {
		return nil, fmt.Errorf("%w: %s", ErrPostHubUnknownCollection, collection)
	}
	if err != nil {
		return nil, err
	}
	return parsePostHubList(out)
}

// parsePostHubList zerlegt die Antwort von `hub doc list --json`.
func parsePostHubList(out []byte) ([]PostHubEntry, error) {
	var listing struct {
		Entries []struct {
			Kind        string                     `json:"kind"`
			Name        string                     `json:"name"`
			Frontmatter map[string]json.RawMessage `json:"frontmatter"`
		} `json:"entries"`
	}
	decoder := json.NewDecoder(bytes.NewReader(out))
	decoder.UseNumber()
	if err := decoder.Decode(&listing); err != nil {
		return nil, fmt.Errorf("hub doc list --json: %w", err)
	}
	entries := make([]PostHubEntry, 0, len(listing.Entries))
	for _, raw := range listing.Entries {
		entry := PostHubEntry{Kind: raw.Kind, Name: raw.Name}
		if len(raw.Frontmatter) > 0 {
			entry.Frontmatter = map[string]string{}
			for key, value := range raw.Frontmatter {
				entry.Frontmatter[key] = frontmatterText(value)
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// frontmatterText ist ein Wert des Frontmatters als Text: ein String ohne
// Anführungszeichen, eine Zahl in ihrer Schreibweise, sonst das JSON.
func frontmatterText(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return strings.TrimSpace(string(raw))
}

// Get liest `hub doc get`.
func (h *KephalaionPostHub) Get(ctx context.Context, collection, name string) (string, error) {
	out, err := h.run(ctx, "", "hub", "doc", "get", collection, name)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// Create schreibt mit `hub doc put --create`, den Inhalt über stdin.
func (h *KephalaionPostHub) Create(ctx context.Context, collection, name, content string) error {
	_, err := h.run(ctx, content, "hub", "doc", "put", collection, name, "--create")
	switch exitCode(err) {
	case postHubExitNameTaken:
		return fmt.Errorf("%w: %s", ErrPostHubNameTaken, name)
	case postHubExitUnknownCollection:
		return fmt.Errorf("%w: %s", ErrPostHubUnknownCollection, collection)
	}
	return err
}

// Remove löscht mit `hub doc rm`.
func (h *KephalaionPostHub) Remove(ctx context.Context, collection, name string) error {
	_, err := h.run(ctx, "", "hub", "doc", "rm", collection, name)
	return err
}
