package project

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Capture only the first stdout line for display; the log is never truncated.
type checkSummary struct {
	line string
	done bool
}

func (s *checkSummary) Write(p []byte) (int, error) {
	if !s.done {
		head, _, found := strings.Cut(string(p), "\n")
		remaining := 4096 - len(s.line)
		if len(head) > remaining {
			head = head[:remaining]
			found = true
		}
		s.line += head
		s.done = found
	}
	return len(p), nil
}

// Walk from the project directory without following directory or file links.
// Compare the opened object to the catalog entry before passing its fd to exec.
func openShellCheck(root string, c CheckDefinition) (*os.File, error) {
	if c.shellInfo == nil || !filepath.IsLocal(c.Path) || filepath.Clean(c.Path) != c.Path {
		return nil, fmt.Errorf("kein geprüfter Shell-Check-Pfad")
	}
	flags := unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK
	fd, err := unix.Open(root, flags|unix.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(c.Path, string(filepath.Separator))
	for i, part := range parts {
		mode := flags
		if i < len(parts)-1 {
			mode |= unix.O_DIRECTORY
		}
		next, err := unix.Openat(fd, part, mode, 0)
		_ = unix.Close(fd)
		if err != nil {
			return nil, err
		}
		fd = next
	}
	file := os.NewFile(uintptr(fd), c.Path)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || !os.SameFile(info, c.shellInfo) {
		file.Close()
		return nil, fmt.Errorf("Shell-Check hat sich seit der Katalogprüfung geändert: %s", c.Path)
	}
	return file, nil
}

func checkShellPlatform(platform string, checks []CheckDefinition) error {
	if platform != "linux" {
		for _, c := range checks {
			if c.Kind == CheckShell {
				return fmt.Errorf("Shell-Checks benötigen Linux mit /proc für den Start der geprüften Datei; Plattform %s wird nicht unterstützt (Auswahl enthält %s)", platform, c.Path)
			}
		}
	}
	return nil
}

func executeShellCheck(ctx context.Context, root, dir string, index int, result *CheckResult, timeout time.Duration) error {
	logname := fmt.Sprintf("%03d.log", index+1)
	log, err := os.OpenFile(filepath.Join(dir, logname), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	start := time.Now()
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	summary := &checkSummary{}
	if runtime.GOOS != "linux" {
		err = fmt.Errorf("Shell-Checks sind auf dieser Plattform ohne dateigebundenen Start deaktiviert")
	} else {
		var file *os.File
		file, err = openShellCheck(root, result.CheckDefinition)
		if err == nil {
			defer file.Close()
			err = runShellCheck(limited, root, file, log, summary)
		}
	}
	if err != nil {
		_, _ = fmt.Fprintln(log, err)
	}
	if closeErr := log.Close(); closeErr != nil {
		return closeErr
	}
	now := time.Now()
	result.At = &now
	result.DurationMS = now.Sub(start).Milliseconds()
	result.Log = logname
	result.Summary = strings.TrimSpace(summary.line)
	result.Status = CheckError
	switch {
	case ctx.Err() != nil:
		result.Status = CheckUnknown
		result.Summary = "Shell-Phase abgebrochen"
	case limited.Err() == context.DeadlineExceeded:
		result.Summary = "Zeitlimit überschritten"
	case err == nil:
		result.Status = CheckOK
	default:
		if exit, ok := err.(*exec.ExitError); ok {
			switch exit.ExitCode() {
			case 1:
				result.Status = CheckWarn
			case 2:
				result.Status = CheckError
			case 3:
				result.Status = CheckUnknown
			}
		}
		if result.Summary == "" {
			result.Summary = err.Error()
		}
	}
	return nil
}

func runShellCheck(ctx context.Context, root string, file *os.File, log io.Writer, summary *checkSummary) error {
	// Linux resolves this path in the child, where fd 3 is the verified file.
	// A shebang interpreter receives the descriptor path as the script name.
	// Keep the fd open for that interpreter; never retry by catalog path.
	cmd := exec.CommandContext(ctx, "/proc/self/fd/3")
	cmd.ExtraFiles = []*os.File{file}
	cmd.Dir = root
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	cmd.Stdout = io.MultiWriter(log, summary)
	cmd.Stderr = log
	return cmd.Run()
}
