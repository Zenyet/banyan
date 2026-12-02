package model

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zenyet/banyan/internal/git"
)

func TestConflictEventCarriesTheNewConflicts(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "test.js"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	// The model's merge needs an identity, which the commits above pass
	// per command; CI has no global one.
	run("config", "user.name", "t")
	run("config", "user.email", "t@t")
	run("config", "commit.gpgsign", "false")
	write("update\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	run("checkout", "-q", "-b", "side")
	write("update\nside\n")
	run("commit", "-q", "-am", "side")
	run("checkout", "-q", "main")
	write("update\nmain\n")
	run("commit", "-q", "-am", "main")

	repo, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := New(repo)
	defer m.Close()

	changed := make(chan struct{}, 4)
	conflicts := make(chan struct{}, 1)
	var seen int
	var seenOp bool
	m.Subscribe(func(e Event) {
		switch e.Kind {
		case Changed:
			select {
			case changed <- struct{}{}:
			default:
			}
		case Conflicts:
			seen = len(m.Conflicts())
			seenOp = m.Operation != nil
			conflicts <- struct{}{}
		}
	})
	// Refresh once after subscribing, so its Changed event cannot have come
	// before the subscription, and the model is done reading the clean
	// repository before the merge.
	m.Refresh()
	select {
	case <-changed:
	case <-time.After(30 * time.Second):
		t.Fatal("no refresh")
	}

	Run(m, "Merge side", func(r *git.Repo) (string, error) { return r.Merge("side") })
	select {
	case <-conflicts:
	case <-time.After(30 * time.Second):
		t.Fatal("no conflicts event")
	}
	if seen != 1 {
		t.Errorf("the Conflicts event saw %d conflicts, want 1", seen)
	}
	if !seenOp {
		t.Error("the Conflicts event saw no operation")
	}
}
