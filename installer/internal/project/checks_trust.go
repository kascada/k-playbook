package project

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Check trust comes from the user's local configuration, never project YAML,
// an MCP argument, or a marker a checkout can ship.
func checkTrustLocation(projectDir string) (root, path, identity string, err error) {
	root, err = filepath.EvalSymlinks(projectDir)
	if err != nil {
		return
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return
	}
	info, e := os.Stat(root)
	if e != nil {
		err = e
		return
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		err = fmt.Errorf("Arbeitsbaumidentität nicht verfügbar")
		return
	}
	home, e := os.UserHomeDir()
	if e != nil {
		err = e
		return
	}
	// Do not honor a project-controlled XDG_CONFIG_HOME for trust decisions.
	if !filepath.IsAbs(home) {
		err = fmt.Errorf("kein absolutes Home-Verzeichnis")
		return
	}
	// Resolve every existing component, including links inside the home folder.
	dir := filepath.Join(home, ".config", "k-playbook", "checks-trust")
	clean, e := resolveCheckPath(dir)
	if e != nil {
		err = e
		return
	}
	if rel, e := filepath.Rel(root, clean); e != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		err = fmt.Errorf("Freigabedatei muss außerhalb des Arbeitsbaums liegen")
		return
	}
	path = filepath.Join(clean, fmt.Sprintf("%x.json", sha256.Sum256([]byte(root))))
	identity = fmt.Sprintf("%s\n%d:%d\n", root, stat.Dev, stat.Ino)
	return
}

func resolveCheckPath(path string) (string, error) {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		parent, err := resolveCheckPath(filepath.Dir(path))
		return filepath.Join(parent, filepath.Base(path)), err
	} else if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

// SetChecksTrust is only exposed by the human-operated CLI.
func SetChecksTrust(projectDir string, allow bool) (string, error) {
	root, path, identity, err := checkTrustLocation(projectDir)
	if err != nil {
		return root, err
	}
	if !allow {
		err = os.Remove(path)
		if os.IsNotExist(err) {
			err = nil
		}
		return root, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return root, err
	}
	if err = ensureCheckRunKey(path + ".key"); err != nil {
		return root, err
	}
	return root, writeCheckFile(path, []byte(identity))
}

// Keep the signing key separate from the grant. Revoking the grant must not
// make historical runs unreadable, and concurrent grants must not rotate it.
func ensureCheckRunKey(path string) error {
	if key, err := readCheckLocalFile(path); err == nil {
		if len(key) != sha256.Size {
			return fmt.Errorf("ungültiger lokaler Check-Herkunftsschlüssel: %s", path)
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	key := make([]byte, sha256.Size)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".checks-key-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(key)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	if cerr != nil {
		return cerr
	}
	if err := os.Link(f.Name(), path); err != nil && !os.IsExist(err) {
		return err
	}
	return nil
}

func readCheckLocalFile(path string) ([]byte, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || int(stat.Uid) != os.Getuid() || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return nil, fmt.Errorf("ungültige lokale Check-Datei: %s", path)
	}
	return io.ReadAll(io.LimitReader(f, 4096))
}

func checkRunKey(work string) ([]byte, string, error) {
	projectDir := filepath.Dir(filepath.Dir(filepath.Dir(work)))
	_, path, identity, err := checkTrustLocation(projectDir)
	if err != nil {
		return nil, "", err
	}
	key, err := readCheckLocalFile(path + ".key")
	if err != nil || len(key) != sha256.Size {
		return nil, "", fmt.Errorf("lokaler Herkunftsschlüssel fehlt oder ist ungültig — Arbeitsbaum im Terminal erneut freigeben")
	}
	return key, identity, nil
}

// CheckTrustError checks the same local gate without changing any grant.
func CheckTrustError(projectDir string) error {
	_, err := trustedChecks(projectDir)
	return err
}

func trustedChecks(projectDir string) (string, error) {
	root, path, identity, err := checkTrustLocation(projectDir)
	if err != nil {
		return root, err
	}
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return root, err
	}
	if err == nil && info.Mode().IsRegular() && info.Mode().Perm() == 0600 {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if ok && int(stat.Uid) == os.Getuid() {
			data, err := os.ReadFile(path)
			if err != nil {
				return root, err
			}
			if string(data) == identity {
				return root, nil
			}
		}
	}
	return root, fmt.Errorf("Arbeitsbaum nicht für Checks freigegeben: %s — nach Prüfung im Terminal `k-playbook checks trust %q` ausführen", root, root)
}
