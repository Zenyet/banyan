package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Every dialog has the window's close control, and it closes the dialog as
// Escape does.
func TestDialogClosesFromItsWindowButton(t *testing.T) {
	dismissed := false
	s := &Shell{content: func(*ui.Context) {}}
	s.Open(&Dialog{
		Title:     "A Dialog",
		Width:     400,
		OnDismiss: func() { dismissed = true },
		Body:      func(c *ui.Context, d *Dialog) { ui.Text(c, "Content") },
	})
	tt := ui.NewTester(s.view, 800, 600)
	tt.Frame()
	if !tt.HasText("A Dialog") {
		t.Fatalf("no dialog: %q", tt.Texts())
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(s.dialogs) != 0 {
		t.Fatal("the dialog stayed open")
	}
	if !dismissed {
		t.Fatal("OnDismiss did not run")
	}
}

func TestFittedHeightFollowsScrollContent(t *testing.T) {
	// The content fits the scroll's room: the window keeps its height.
	if got := fittedHeight(300, 200, 0, 580); got != 300 {
		t.Errorf("fits: %v, want 300", got)
	}
	// The content scrolls beyond the room: add what it scrolls.
	if got := fittedHeight(300, 200, 100, 580); got != 400 {
		t.Errorf("scrolls: %v, want 400", got)
	}
	// The scroll takes no more than its most.
	if got := fittedHeight(300, 200, 500, 580); got != 680 {
		t.Errorf("capped: %v, want 680", got)
	}
	// Without a scroll area the root's height is the answer.
	if got := fittedHeight(300, 0, 100, 580); got != 300 {
		t.Errorf("no scroll: %v, want 300", got)
	}
}
