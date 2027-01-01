package project

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kascada/k-playbook/installer/internal/worklock"
	"gopkg.in/yaml.v3"
)

type SplitValidateOptions struct {
	Ref           string `json:"ref"`
	Token         string `json:"token"`
	SinceRevision int64  `json:"since_revision"`
}

type SplitCommandResult struct {
	Command    string `json:"command"`
	ExitCode   int    `json:"exitCode"`
	DurationMS int64  `json:"durationMs"`
}

// The root is derived from the confirmed frame, never from validation input.
func splitExecutionRoot(projectDir, content string) (string, []string, error) {
	section, _, err := SplitFrame(content)
	if err != nil {
		return "", nil, err
	}
	_, body, _ := strings.Cut(section, "\n")
	var frame struct {
		Target   string   `yaml:"Target repo"`
		Commands []string `yaml:"Full validation commands"`
	}
	if err := yaml.Unmarshal([]byte(body), &frame); err != nil {
		return "", nil, err
	}
	root := projectDir
	if frame.Target != "" {
		target := frame.Target
		if strings.HasPrefix(target, "project:/") {
			root = filepath.Join(projectDir, strings.TrimPrefix(target, "project:/"))
		} else if filepath.IsAbs(target) {
			root = target
		} else {
			base := projectDir
			if config, err := ReadConfig(projectDir); err == nil {
				base = RepoRootDir(projectDir, config)
			}
			root = filepath.Join(base, target)
		}
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, err
	}
	top, err := splitGit(context.Background(), root, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", nil, err
	}
	top, err = filepath.EvalSymlinks(strings.TrimSpace(top))
	if err != nil || top != root {
		return "", nil, splitInvalid("Ausführungswurzel muss die Git-Wurzel sein")
	}
	return root, frame.Commands, nil
}

func splitGit(ctx context.Context, root string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

// A private index includes dirty and untracked files without touching the real index.
func splitWorktree(ctx context.Context, root string) (string, error) {
	dir, err := os.MkdirTemp("", "k-playbook-split-index-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	index, err := splitGit(ctx, root, nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", err
	}
	index = strings.TrimSpace(index)
	if !filepath.IsAbs(index) {
		index = filepath.Join(root, index)
	}
	private := filepath.Join(dir, "index")
	if data, err := os.ReadFile(index); err == nil {
		if err := os.WriteFile(private, data, 0600); err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	env := []string{"GIT_INDEX_FILE=" + private}
	if _, err := splitGit(ctx, root, env, "rm", "--cached", "-r", "-f", "--ignore-unmatch", "--", ".k-playbook/work"); err != nil {
		return "", err
	}
	// A wildcard avoids Git's explicit-ignored-path check. Exclude runtime
	// files before staging so their clean filters and contents are never used.
	if _, err := splitGit(ctx, root, env, "add", "-A", "--", ".", ":(exclude).k-playbook/[w]ork/**"); err != nil {
		return "", err
	}
	tree, err := splitGit(ctx, root, env, "write-tree")
	return strings.TrimSpace(tree), err
}

func splitLastEvent(r *splitRun, kind string) SplitEventData {
	for i := len(r.events) - 1; i >= 0; i-- {
		if r.events[i].Type == kind {
			return r.events[i]
		}
	}
	return SplitEventData{}
}

func splitPathProblems(ctx context.Context, root, tree string, r *splitRun) ([]string, error) {
	baseline := splitLastEvent(r, "wave-baseline")
	if baseline.Tree == "" || baseline.Root != root {
		return nil, splitInvalid("Wellenbasis fehlt oder Wurzel geändert")
	}
	diff, err := splitGit(ctx, root, nil, "diff", "--no-renames", "--name-only", "-z", baseline.Tree, tree, "--")
	if err != nil {
		return nil, err
	}
	participants := map[string]bool{}
	claims := map[string][]string{}
	active := false
	for _, e := range r.events {
		if e.Type == "wave-baseline" {
			participants = map[string]bool{}
			claims = map[string][]string{}
			active = true
			continue
		}
		if !active {
			continue
		}
		if e.Type == "new-subtask" {
			delete(claims, e.Replaces)
		}
		if e.Type == "started" {
			participants[e.Subtask] = true
			delete(claims, e.Subtask)
		}
		if e.Type == "done" || e.Type == "failed" {
			claims[e.Subtask] = e.ChangedPaths
		}
	}
	changed := map[string]bool{}
	var problems []string
	for _, p := range strings.Split(diff, "\x00") {
		if p == "" {
			continue
		}
		changed[p] = true
		var owners []string
		for name, paths := range claims {
			for _, claim := range paths {
				if claim == p {
					owners = append(owners, name)
					break
				}
			}
		}
		if len(owners) != 1 {
			problems = append(problems, fmt.Sprintf("%s: Änderung nicht eindeutig zugeordnet (%d Angaben)", p, len(owners)))
			continue
		}
		owner := owners[0]
		inside := false
		for _, base := range r.tasks[owner].Paths {
			inside = inside || p == strings.TrimSuffix(base, "/") || strings.HasPrefix(p, strings.TrimSuffix(base, "/")+"/")
		}
		if !participants[owner] || !inside {
			problems = append(problems, p+": außerhalb des Pfadbesitzes von "+owner)
		}
	}
	for owner, paths := range claims {
		for _, p := range paths {
			if !changed[p] {
				problems = append(problems, p+": Änderungsangabe ohne Wellenänderung von "+owner)
			}
		}
	}
	return problems, nil
}

func SplitValidateVia(ctx context.Context, projectDir string, opts SplitValidateOptions, open func(string) (*UserDocs, error)) (SplitStatusResult, error) {
	u, err := open(projectDir)
	if err != nil {
		return SplitStatusResult{}, err
	}
	u.splitProjectDir = projectDir
	var result SplitStatusResult
	err = worklock.New(projectDir).WithHeldRefine(opts.Token, []string{u.expandUserRef(opts.Ref)}, func(holder worklock.HolderView, lease worklock.Result) error {
		running := lease.Holder != nil && lease.Holder.Orphaned != worklock.OrphanedYes
		u.splitRefineRunning = &running
		defer func() { u.splitRefineRunning = nil }()
		var e error
		result, e = u.splitValidate(ctx, projectDir, opts, &holder)
		return e
	})
	return result, err
}

func (u *UserDocs) splitValidate(ctx context.Context, projectDir string, opts SplitValidateOptions, holder *worklock.HolderView) (SplitStatusResult, error) {
	return u.splitValidateWithShell(ctx, projectDir, opts, holder, "/bin/sh")
}

func (u *UserDocs) splitValidateWithShell(ctx context.Context, projectDir string, opts SplitValidateOptions, holder *worklock.HolderView, shell string) (SplitStatusResult, error) {
	_, parent, all, r, err := u.splitLoad(ctx, opts.Ref)
	if err != nil {
		return SplitStatusResult{}, err
	}
	if opts.SinceRevision <= 0 {
		return SplitStatusResult{}, splitInvalid("since_revision erforderlich")
	}
	if _, err := u.readForEdit(ctx, "user/"+u.user+"/tasks/"+filepath.Base(opts.Ref), opts.Ref, opts.SinceRevision); err != nil {
		return SplitStatusResult{}, err
	}
	if parent.revision != opts.SinceRevision {
		return SplitStatusResult{}, splitInvalid("Revision beim Lesen geändert")
	}
	_, sum, err := SplitFrame(parent.content)
	if err != nil || sum != r.checksum {
		return SplitStatusResult{}, splitInvalid("Rahmen geändert, neue Bestätigung nötig")
	}
	status := r.status(opts.Ref, parent.revision, holder)
	for _, s := range status.Subtasks {
		if s.State == "running" || s.State == "unclear" || (s.State == "aborted" && r.tasks[s.Name].State == "running") {
			return SplitStatusResult{}, splitInvalid("Schreiber aktiv, abgebrochen oder unklar; erst Zustand klären")
		}
	}
	root, commands, err := splitExecutionRoot(projectDir, parent.content)
	if err != nil {
		return SplitStatusResult{}, err
	}
	before, err := splitWorktree(ctx, root)
	if err != nil {
		return SplitStatusResult{}, err
	}
	problems, err := splitPathProblems(ctx, root, before, r)
	if err != nil {
		return SplitStatusResult{}, err
	}
	digest := splitStateChecksum(parent, all)
	pathEvent := SplitEventData{Type: "paths-checked", Green: len(problems) == 0, Generation: r.generation, Checksum: digest, Tree: before, Root: root, Problems: problems}
	validation := SplitEventData{Type: "wave-validated", Generation: r.generation, Checksum: digest, Tree: before, Root: root}
	if len(problems) == 0 {
		// SplitFrame checks every command before any command in the list can run.
		logDir := filepath.Join(projectDir, ".k-playbook", "work")
		if mcpTargetViaSymlink(projectDir, filepath.Join(".k-playbook", "work")) {
			return SplitStatusResult{}, splitInvalid("Protokollpfad führt über Symlink")
		}
		if err := os.MkdirAll(logDir, 0700); err != nil {
			return SplitStatusResult{}, err
		}
		log, err := os.CreateTemp(logDir, "split-validation-*.log")
		if err != nil {
			return SplitStatusResult{}, err
		}
		validation.Log = filepath.ToSlash(filepath.Join(".k-playbook", "work", filepath.Base(log.Name())))
		validation.Green = true
		for _, command := range commands {
			fmt.Fprintf(log, "\n$ %s\n", command)
			start := time.Now()
			cmd := exec.CommandContext(ctx, shell, "-c", command)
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
			cmd.Stdout, cmd.Stderr = io.Writer(log), io.Writer(log)
			runErr := cmd.Run()
			exit := cmd.ProcessState
			code := -1
			if exit != nil {
				code = exit.ExitCode()
			}
			validation.Commands = append(validation.Commands, SplitCommandResult{Command: command, ExitCode: code, DurationMS: time.Since(start).Milliseconds()})
			if runErr != nil {
				fmt.Fprintln(log, runErr)
				validation.Green = false
				if cmd.Process == nil && ctx.Err() == nil {
					validation.Problems = append(validation.Problems, "Validierungsprozess konnte nicht starten")
				}
				break
			}
		}
		if ctx.Err() != nil {
			validation.Green = false
			validation.Problems = append(validation.Problems, "Validierung abgebrochen")
		}
		if err := log.Close(); err != nil {
			return SplitStatusResult{}, err
		}
		after, err := splitWorktree(context.WithoutCancel(ctx), root)
		if err != nil {
			return SplitStatusResult{}, err
		}
		if after != before {
			validation.Green = false
			validation.Problems = append(validation.Problems, "Arbeitsbaum während der Validierung geändert")
		}
	}
	// Even a cancelled validation records red evidence; it never leaves an older green current.
	body, err := splitAppendEvents(parent.content, []SplitEventData{pathEvent, validation})
	if err != nil {
		return SplitStatusResult{}, err
	}
	edited, err := u.edit(context.WithoutCancel(ctx), opts.Ref, docEditReplace, DocEditOptions{SinceRevision: opts.SinceRevision}, func(string) (string, error) { return body, nil })
	if err != nil {
		return SplitStatusResult{}, err
	}
	parent.content, parent.revision = body, edited.Revision
	r, err = splitReadRun(parent, all)
	if err != nil {
		return SplitStatusResult{}, err
	}
	return u.splitStatusLoaded(opts.Ref, parent, all, r, holder), nil
}
