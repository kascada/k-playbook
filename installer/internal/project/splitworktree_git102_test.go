package project

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitWorktreeGit102(t *testing.T) {
	for _, mode := range []string{"unborn-ignored", "unborn-visible", "tracked-ignored", "tracked-visible"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			git := func(args ...string) string {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = root
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %v: %s", args, err, out)
				}
				return string(out)
			}
			write := func(path, content string) {
				t.Helper()
				name := filepath.Join(root, path)
				if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			git("init", "-q")
			tracked := strings.HasPrefix(mode, "tracked")
			if tracked {
				write(".k-playbook/work/nested/log", "committed log")
				write("changed", "committed")
				write("deleted", "delete me")
				git("add", ".")
				git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "initial")
				write("changed", "staged")
				git("add", "changed")
				if err := os.Remove(filepath.Join(root, "deleted")); err != nil {
					t.Fatal(err)
				}
			}
			ignore := "ignored-file\n"
			if strings.HasSuffix(mode, "-ignored") {
				ignore += ".k-playbook/work/\n"
			}
			write(".gitignore", ignore)
			write("ignored-file", "not part of snapshot")
			write("changed", "working tree")
			write("new file\nwith newline", "untracked")
			write(".k-playbook/work/nested/log", "current log")
			write(".k-playbook/work/new-log", "new log")
			write(".k-playbook/work-other/keep", "keep sibling")
			indexPath := filepath.Join(root, ".git", "index")
			beforeIndex, indexErr := os.ReadFile(indexPath)
			if indexErr != nil && !os.IsNotExist(indexErr) {
				t.Fatal(indexErr)
			}
			beforeStatus := git("status", "--porcelain=v1", "-z", "--untracked-files=all")
			// Check every user file, including ignored logs, not just Git's visible paths.
			files := map[string][]byte{}
			if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if path == filepath.Join(root, ".git") {
					return filepath.SkipDir
				}
				if entry.IsDir() {
					return nil
				}
				data, err := os.ReadFile(path)
				files[path] = data
				return err
			}); err != nil {
				t.Fatal(err)
			}
			tree, err := splitWorktree(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			paths := git("ls-tree", "-r", "--name-only", "-z", tree)
			wantPaths := []string{".gitignore", ".k-playbook/work-other/keep", "changed", "new file\nwith newline"}
			if paths != strings.Join(wantPaths, "\x00")+"\x00" {
				t.Fatalf("snapshot paths: %q", paths)
			}
			for path, want := range map[string]string{"changed": "working tree", "new file\nwith newline": "untracked", ".gitignore": ignore} {
				if got := git("show", tree+":"+path); got != want {
					t.Fatalf("%s: %q != %q", path, got, want)
				}
			}
			afterIndex, afterErr := os.ReadFile(indexPath)
			if os.IsNotExist(indexErr) != os.IsNotExist(afterErr) || (afterErr != nil && !os.IsNotExist(afterErr)) || !bytes.Equal(beforeIndex, afterIndex) {
				t.Fatalf("real index changed: %v -> %v", indexErr, afterErr)
			}
			if got := git("status", "--porcelain=v1", "-z", "--untracked-files=all"); got != beforeStatus {
				t.Fatal("Git status changed")
			}
			for path, want := range files {
				got, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("user file changed: %s (%v)", path, err)
				}
			}
			write(".k-playbook/work/nested/log", "later log")
			if next, err := splitWorktree(context.Background(), root); err != nil || next != tree {
				t.Fatalf("logs changed snapshot: %s %v", next, err)
			}
		})
	}
}

func TestSplitWorktreeGit102SkipsRuntimeCleanFilter(t *testing.T) {
	for _, tracked := range []bool{false, true} {
		t.Run(map[bool]string{false: "untracked", true: "tracked"}[tracked], func(t *testing.T) {
			root := t.TempDir()
			git := func(args ...string) string {
				t.Helper()
				out, err := splitGit(context.Background(), root, nil, args...)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			git("init", "-q")
			runtime := filepath.Join(root, ".k-playbook/work/log")
			if err := os.MkdirAll(filepath.Dir(runtime), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(runtime, []byte("runtime before"), 0600); err != nil {
				t.Fatal(err)
			}
			if tracked {
				git("add", ".")
			}
			if err := os.WriteFile(runtime, []byte("runtime after"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".gitattributes"), []byte(".k-playbook/work/** filter=reject-runtime\n"), 0600); err != nil {
				t.Fatal(err)
			}
			git("config", "filter.reject-runtime.clean", "false")
			git("config", "filter.reject-runtime.required", "true")
			indexPath := filepath.Join(root, ".git/index")
			beforeIndex, indexErr := os.ReadFile(indexPath)
			if indexErr != nil && !os.IsNotExist(indexErr) {
				t.Fatal(indexErr)
			}
			runtimeBlob := strings.TrimSpace(git("hash-object", "--no-filters", runtime))
			if _, err := splitGit(context.Background(), root, nil, "cat-file", "-e", runtimeBlob); err == nil {
				t.Fatal("runtime blob already exists before snapshot")
			}
			tree, err := splitWorktree(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := splitGit(context.Background(), root, nil, "cat-file", "-e", runtimeBlob); err == nil {
				t.Fatal("snapshot wrote excluded runtime blob")
			}
			if got := git("ls-tree", "-r", "--name-only", tree); got != ".gitattributes\n" {
				t.Fatalf("unexpected snapshot paths: %q", got)
			}
			afterIndex, afterErr := os.ReadFile(indexPath)
			if os.IsNotExist(indexErr) != os.IsNotExist(afterErr) || (afterErr != nil && !os.IsNotExist(afterErr)) || !bytes.Equal(beforeIndex, afterIndex) {
				t.Fatal("runtime exclusion changed the real index")
			}
			if got, err := os.ReadFile(runtime); err != nil || string(got) != "runtime after" {
				t.Fatal("runtime file changed", err)
			}
			// Prove that the required filter really rejects these runtime files.
			if _, err := splitGit(context.Background(), root, nil, "hash-object", "--path=.k-playbook/work/log", runtime); err == nil {
				t.Fatal("runtime clean filter did not reject the file")
			}
		})
	}
}

func TestSplitWaveGit102IgnoredRuntimeDirectory(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["true"]`)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".k-playbook/work/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".k-playbook/work"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".k-playbook/work/log"), []byte("runtime"), 0600); err != nil {
		t.Fatal(err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	splitValidateTest(t, u, ref, root, h, context.Background())
	_, _, _, run, err := u.splitLoad(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if !splitLastEvent(run, "wave-validated").Green {
		t.Fatal("ignored runtime directory blocked wave validation")
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"})
}

func TestSplitWorktreeGit102PropagatesGitError(t *testing.T) {
	if _, err := splitWorktree(context.Background(), t.TempDir()); err == nil {
		t.Fatal("non-repository error was swallowed")
	}
}
