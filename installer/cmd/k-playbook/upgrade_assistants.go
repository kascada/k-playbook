package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/kascada/k-playbook/installer/internal/procgroup"
	"github.com/kascada/k-playbook/installer/internal/version"
)

const (
	assistantQueryTimeout  = 15 * time.Second
	assistantUpdateTimeout = 3 * time.Minute
	openCodeReleaseURL     = "https://opencode.ai/update/api/latest/cli/npm"
	openCodeInstallerURL   = "https://opencode.ai/v2/install"
)

// Eigene Berichte: Ein CLI-Update bestätigt weder einen MCP-Reload noch einen Dienstneustart.
type assistantUpgradeReport struct {
	Status      string `json:"status"`
	Before      string `json:"before,omitempty"`
	Target      string `json:"target,omitempty"`
	After       string `json:"after,omitempty"`
	Error       string `json:"error,omitempty"`
	RestartHint bool   `json:"restartHint,omitempty"`
}

type assistantRelease struct {
	Version  string `json:"version"`
	Channel  string `json:"channel"`
	Active   bool   `json:"active"`
	Metadata struct {
		Package string `json:"package"`
	} `json:"metadata"`
}

var (
	assistantFind            = exec.LookPath
	assistantRun             = runAssistantCommand
	assistantFetch           = fetchAssistantResource
	assistantHome            = os.UserHomeDir
	assistantUpgradeOpenCode = upgradeOpenCodeCLI
	assistantUpgradeClaude   = upgradeClaudeCLI
)

var stableAssistantVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var claudeUpdatedLine = regexp.MustCompile(`(?m)^.*\bto version [0-9]+\.[0-9]+\.[0-9]+\s*$`)

func runAssistantCommand(ctx context.Context, binary, input string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := procgroup.Command(ctx, binary, args...)
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(os.Environ(), "CI=1", "NO_COLOR=1")
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	err := procgroup.Run(cmd)
	if ctx.Err() != nil {
		return output.String(), ctx.Err()
	}
	if err != nil {
		return output.String(), fmt.Errorf("%w: %s", err, firstLine(output.String(), 200))
	}
	return output.String(), nil
}

func fetchAssistantResource(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, assistantQueryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	const max = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(response.Body, max+1))
	if err == nil && len(data) > max {
		err = fmt.Errorf("Antwort größer als 1 MiB")
	}
	return data, err
}

func assistantFailed(name, step string, report assistantUpgradeReport, err error) (assistantUpgradeReport, []string) {
	report.Status, report.Error = "failed", step+": "+err.Error()
	return report, []string{name + ": " + report.Error + "; übriger Upgrade-Lauf geht weiter (ein begonnenes Update kann teilweise ausgeführt sein)."}
}

func assistantSkipped(name, reason string, report assistantUpgradeReport) (assistantUpgradeReport, []string) {
	report.Status = "skipped"
	return report, []string{name + ": übersprungen — " + reason + "."}
}

func upgradeOpenCodeCLI(ctx context.Context) (assistantUpgradeReport, []string) {
	r := assistantUpgradeReport{}
	binary, err := assistantFind("opencode")
	if err != nil {
		return assistantSkipped("OpenCode CLI", "nicht im PATH; wird nicht installiert", r)
	}
	home, err := assistantHome()
	if err != nil {
		return assistantFailed("OpenCode CLI", "Installation erkennen", r, err)
	}
	// Nur der unverlinkte Zielpfad des offiziellen curl-Installers ist eindeutig.
	// Paketmanager und eigene Wrapper werden nicht in eine curl-Installation umgewandelt.
	target := filepath.Join(home, ".opencode", "bin", "opencode")
	info, err := os.Lstat(binary)
	if err != nil {
		return assistantFailed("OpenCode CLI", "Installation erkennen", r, err)
	}
	if filepath.Clean(binary) != target || !info.Mode().IsRegular() {
		return assistantSkipped("OpenCode CLI", "unklare oder paketverwaltete Installation; kein belegter geeigneter Herstellerweg", r)
	}
	output, err := assistantRun(ctx, binary, "", assistantQueryTimeout, "--version")
	if err != nil {
		return assistantFailed("OpenCode CLI", "CLI-Version abfragen", r, err)
	}
	r.Before = strings.TrimPrefix(strings.TrimSpace(output), "v")
	if !stableAssistantVersion.MatchString(r.Before) {
		return assistantSkipped("OpenCode CLI", "lokale Version nicht als stabile Version erkennbar", r)
	}
	data, err := assistantFetch(ctx, openCodeReleaseURL)
	if err != nil {
		return assistantFailed("OpenCode CLI", "offizielles Release abfragen", r, err)
	}
	var latest assistantRelease
	if err := json.Unmarshal(data, &latest); err != nil {
		return assistantFailed("OpenCode CLI", "Release-Antwort lesen", r, err)
	}
	r.Target = latest.Version
	if !latest.Active || latest.Channel != "latest" || latest.Metadata.Package != "@opencode/cli" || !stableAssistantVersion.MatchString(r.Target) {
		return assistantSkipped("OpenCode CLI", "kein aktives stabiles Release der offiziellen V2-Distribution", r)
	}
	if version.Compare(r.Before, r.Target) != version.Older {
		return assistantSkipped("OpenCode CLI", "lokale Version gleich oder neuer ("+r.Before+", Release "+r.Target+")", r)
	}
	if strings.Split(r.Before, ".")[0] != "2" || strings.Split(r.Target, ".")[0] != "2" {
		return assistantSkipped("OpenCode CLI", "Migration bzw. Eignung des Herstellerwegs außerhalb V2 muss zuerst geprüft werden", r)
	}
	// Der offizielle V2-Installer bindet --version und schreibt genau ~/.opencode/bin.
	// Keine Shell-Konfiguration, keine Paketmanager, keine Rechteerhöhung.
	script, err := assistantFetch(ctx, openCodeInstallerURL)
	if err != nil {
		return assistantFailed("OpenCode CLI", "Hersteller-Installer laden", r, err)
	}
	_, err = assistantRun(ctx, "bash", string(script), assistantUpdateTimeout, "-s", "--", "--version", r.Target, "--no-modify-path")
	if err != nil {
		return assistantFailed("OpenCode CLI", "Update auf "+r.Target, r, err)
	}
	output, err = assistantRun(ctx, binary, "", assistantQueryTimeout, "--version")
	if err != nil {
		return assistantFailed("OpenCode CLI", "CLI-Version nachprüfen", r, err)
	}
	r.After = strings.TrimPrefix(strings.TrimSpace(output), "v")
	if r.After != r.Target {
		return assistantFailed("OpenCode CLI", "CLI-Version nachprüfen", r, fmt.Errorf("erwartet %s, gemeldet %s", r.Target, r.After))
	}
	r.Status, r.RestartHint = "updated", true
	return r, []string{"OpenCode CLI: " + r.Before + " → " + r.After + " aktualisiert. Assistenten-Hinweis: laufende Sitzungen und ein noch alter OpenCode-Dienst verwenden die neue Version erst nach eigenem Neustart; kein automatischer Neustart. Ein MCP-Reload aktualisiert den Dienst nicht."}
}

func upgradeClaudeCLI(ctx context.Context) (assistantUpgradeReport, []string) {
	r := assistantUpgradeReport{}
	binary, err := assistantFind("claude")
	if err != nil {
		return assistantSkipped("Claude Code", "nicht im PATH; wird nicht installiert", r)
	}
	home, err := assistantHome()
	if err != nil {
		return assistantFailed("Claude Code", "Installation erkennen", r, err)
	}
	info, err := os.Lstat(binary)
	if err != nil {
		return assistantFailed("Claude Code", "Installation erkennen", r, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return assistantSkipped("Claude Code", "kein nativer Hersteller-Launcher (Symlink); Installation bleibt unberührt", r)
	}
	resolved, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return assistantFailed("Claude Code", "Installation erkennen", r, err)
	}
	versions := filepath.Join(home, ".local", "share", "claude", "versions")
	if filepath.Clean(binary) != filepath.Join(home, ".local", "bin", "claude") || filepath.Dir(resolved) != versions || !stableAssistantVersion.MatchString(filepath.Base(resolved)) {
		return assistantSkipped("Claude Code", "paketverwaltete oder unklare Installation; nur den nativen Hersteller-Launcher aktualisieren", r)
	}
	output, err := assistantRun(ctx, binary, "", assistantUpdateTimeout, "update")
	if err != nil {
		return assistantFailed("Claude Code", "claude update", r, err)
	}
	if claudeUpdatedLine.MatchString(output) {
		r.Status, r.RestartHint = "updated", true
		return r, []string{"Claude Code: claude update meldet ein ausgeführtes Update. Assistenten-Hinweis: laufende Claude-Code-Sitzungen verwenden die neue Version erst nach eigenem Neustart; kein automatischer Neustart."}
	}
	r.Status = "unchanged"
	return r, []string{"Claude Code: claude update erfolgreich, kein ausgeführtes Update gemeldet (Hersteller-Kanal und Update-Sperren bleiben unverändert).", "Claude Code: " + firstLine(output, 300)}
}
