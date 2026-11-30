package app

import (
	_ "embed"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Zenyet/banyan/internal/git"
	"github.com/Zenyet/banyan/internal/i18n"
	"github.com/Zenyet/banyan/internal/model"
	"github.com/Zenyet/banyan/internal/settings"
)

//go:embed banyan.png
var logoPNG []byte

var logo *ui.Bitmap

// welcome is the window shown when no repository is open, like JetBrains'
// welcome screen: open or clone a repository, reopen a recent one, or drop
// a folder onto the window.
var welcome *Shell

// welcomeClosedLast is set when the welcome window was the last window
// closed, which quits.
var welcomeClosedLast bool

// recentHead is the branch of a recent repository and how far it is from
// its upstream, read in the background after the list is drawn.
type recentHead struct {
	branch        string
	ahead, behind int
}

// recentHeads holds each recent repository's branch by path; made and
// written on the main thread only, through model.Post.
var recentHeads = map[string]*recentHeadState{}

// recentHeadState is what the welcome list knows of a recent repository's
// branch. The list is virtual, so a repository's branch is read when its
// row is first drawn, not for every recent repository at once.
type recentHeadState struct {
	head    recentHead
	ok      bool
	failed  bool
	loading bool
	// stale asks for another read the next time the row is drawn, after
	// the window came back to the front.
	stale bool
}

// recentHeadFor returns what is known of path's branch, starting a read in
// the background if nothing is known yet, or what is known is stale. A
// folder that is not a repository is tried once per activation.
func recentHeadFor(path string) *recentHeadState {
	st := recentHeads[path]
	if st == nil {
		st = &recentHeadState{}
		recentHeads[path] = st
	}
	if st.loading || (!st.stale && (st.ok || st.failed)) {
		return st
	}
	st.stale = false
	if _, _, remote := git.ParseLocation(path); remote {
		// Reading a remote repository's branch would connect, and perhaps
		// ask for a password, just to fill in the list.
		st.failed = true
		return st
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		st.failed = true
		return st
	}
	st.loading = true
	go func() {
		repo, err := git.Open(path)
		if err != nil {
			model.Post(func() { st.loading, st.failed = false, true })
			return
		}
		head := repo.HeadInfo()
		model.Post(func() {
			st.head = recentHead{branch: head.Branch, ahead: head.Ahead, behind: head.Behind}
			st.loading, st.ok, st.failed = false, true, false
		})
	}()
	return st
}

// refreshRecentHeads marks the branches known as stale, so that the rows in
// view read them again; the list may hold hundreds of repositories.
func refreshRecentHeads() {
	for _, st := range recentHeads {
		if !st.loading {
			st.stale = true
		}
	}
}

// openWelcome shows the welcome window, or brings it forward if it is
// open.
func openWelcome() {
	if welcome != nil {
		welcome.Win.Show()
		welcome.Win.Focus()
		return
	}
	if logo == nil {
		logo, _ = ui.DecodeBitmap(logoPNG)
	}
	s := newWindow(withSidebar(mygo.WindowOptions{Title: i18n.T("Welcome to Banyan"), Width: 860, Height: 540}), welcomeView)
	s.onClosed = func() {
		welcome = nil
		welcomeClosedLast = len(shells) == 0
	}
	welcome = s
	refreshRecentHeads()
}

// closeWelcome closes the welcome window once a repository opens.
func closeWelcome() {
	if welcome != nil {
		w := welcome
		welcome = nil
		w.onClosed = nil
		w.Win.Close()
	}
}

func welcomeView(s *Shell, c *ui.Context) {
	t := c.Theme()
	root := ui.Row(c.Key("welcome")).Fill()
	if files := root.DroppedFiles(); len(files) > 0 {
		openPath(s, files[0], true)
	}
	dragging := root.FileDragOver()
	root.Children(func() {
		sidebar(c, 280, func() {
			ui.Column(c.Key("actions")).Grow(1).Padding(0, 24, 24, 24).Gap(10).Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(4).Padding(0, 0, 20, 0).Children(func() {
					if logo != nil {
						ui.Image(c, logo).Size(88, 88)
					}
					ui.Text(c, i18n.T("Banyan")).FontSize(t.FontSize + 9).Bold()
					muted(c, i18n.Tf("Version {}", Version))
				})
				// Glass would show nothing through over the system's material,
				// which the window draws under the view: plain capsules here.
				open := ui.ButtonBase(c.Key("open")).FillWidth().Height(36).Radius(18).Center().Background(t.Accent).
					Label(i18n.T("Open Repository…"))
				if open.Hovered() {
					open.Background(t.AccentHover)
				}
				open.Children(func() {
					ui.Text(c, i18n.T("Open Repository…")).FontWeight(600).TextColor(t.AccentText)
				})
				if open.Clicked() {
					promptOpenRepo(s)
				}
				clone := selectedPill(ui.ButtonBase(c.Key("clone")).FillWidth().Height(36).Radius(18).Center(), t).
					Label(i18n.T("Clone Repository…"))
				clone.Children(func() { ui.Text(c, i18n.T("Clone Repository…")).FontWeight(500) })
				if clone.Clicked() {
					openClone(s)
				}
				ssh := selectedPill(ui.ButtonBase(c.Key("ssh")).FillWidth().Height(36).Radius(18).Center(), t).
					Label(i18n.T("Open Repository over SSH…"))
				ssh.Children(func() { ui.Text(c, i18n.T("Open Repository over SSH…")).FontWeight(500) })
				if ssh.Clicked() {
					openSSHRepo(s)
				}
				ui.Spacer(c)
				if ghostButton(c.Key("settings"), "settings", i18n.T("Settings")).Radius(14).Clicked() {
					openSettings()
				}
			})
		})
		ui.Column(c.Key("recent")).Grow(1).MinWidth(0).FillHeight().Background(t.Background).Children(func() {
			paneTitle(c, i18n.T("Recent Repositories"))
			recent := settings.Get().Recent
			ui.Column(c).Grow(1).MinHeight(0).Padding(0, 16, 12, 16).Children(func() {
				if len(recent) == 0 {
					ui.Column(c).Grow(1).Center().Gap(12).Margin(12).Radius(14).Border(2, t.Border).BorderStyle(ui.BorderDashed).TextColor(t.TextMuted).Children(func() {
						ui.Icon(c, icon("folder-open")).FontSize(28)
						ui.Text(c, i18n.T("Drag a repository folder here to open it"))
						ui.Text(c, i18n.T("or choose Open Repository…, Clone Repository… or Open Repository over SSH…")).FontSize(t.FontSize - 1)
					})
				} else {
					ui.List(c.Key("recent-list"), nil, len(recent), func(ix int) {
						recentRow(s, c, ix, recent[ix])
					}).Grow(1)
				}
				muted(c, i18n.T("Tip: drop a folder anywhere on this window to open it.")).Padding(8, 12, 0, 12)
			})
		})
	})
	if dragging {
		ui.Column(c.Key("drop")).Absolute().Top(12).Left(12).Right(12).Bottom(12).Center().Gap(8).Radius(16).
			Border(2, t.Accent).BorderStyle(ui.BorderDashed).Background(t.Background.Alpha(0.92)).PassThrough().Children(func() {
			ui.Icon(c, icon("folder-open")).FontSize(28).TextColor(t.Accent)
			ui.Text(c, i18n.T("Drop to open the repository")).FontSize(t.FontSize + 3).Bold()
		})
	}
}

func recentRow(s *Shell, c *ui.Context, ix int, path string) {
	t := c.Theme()
	_, _, remote := git.ParseLocation(path)
	exists := true
	if !remote {
		info, err := os.Stat(path)
		exists = err == nil && info.IsDir()
	}
	name := locationName(path)
	row := ui.Row(c.Key(path)).PaddingX(12).PaddingY(8).Gap(12).Radius(10)
	hovered := row.Hovered()
	if hovered {
		row.Background(hoverBG(t))
	}
	if exists {
		row.Cursor(ui.CursorPointer)
		if row.Clicked() {
			openLocation(s, path, true)
		}
	}
	row.Children(func() {
		color := laneColor(ix)
		initial := ""
		if r := []rune(name); len(r) > 0 {
			initial = strings.ToUpper(string(r[0]))
		}
		ui.Box(c).Size(34, 34).Radius(9).Center().Background(color.Alpha(0.18)).Children(func() {
			ui.Text(c, initial).Bold().TextColor(color)
		})
		col := ui.Column(c).Grow(1).Shrink(1).MinWidth(0)
		if !exists {
			col.Opacity(0.5)
		}
		col.Children(func() {
			ui.Text(c, name).FontWeight(600).SingleLine()
			where := locationWhere(path)
			if !exists {
				where = i18n.Tf("{} (not found)", where)
			}
			muted(c, where).SingleLine()
		})
		if exists {
			if st := recentHeadFor(path); st.ok {
				recentHeadCell(c, st.head)
			}
		}
		if remote {
			if host, _, ok := git.ParseLocation(path); ok {
				ui.Icon(c, icon("server")).FontSize(t.FontSize + 1).TextColor(t.TextMuted).Shrink(0).Tooltip(host)
			}
		}
		remove := iconButton(c.Key("remove"), "x", i18n.T("Remove from Recent"))
		if !hovered {
			remove.Invisible()
		}
		if remove.Clicked() {
			settings.RemoveRecent(path)
		}
	})
}

// locationName is the folder name of a location, local or remote.
func locationName(location string) string {
	if host, p, ok := git.ParseLocation(location); ok {
		p = strings.TrimSuffix(p, "/")
		if p == "" {
			return host
		}
		return p[strings.LastIndex(p, "/")+1:]
	}
	return filepath.Base(location)
}

// locationWhere names a location in the interface: a path with ~ for the
// home folder, or user@host:path for a repository over SSH.
func locationWhere(location string) string {
	if host, p, ok := git.ParseLocation(location); ok {
		return host + ":" + p
	}
	return tilde(location)
}

// recentHeadCell shows how far a recent repository's branch is from its
// upstream, then the branch name.
func recentHeadCell(c *ui.Context, head recentHead) {
	t := c.Theme()
	ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
		if head.ahead > 0 || head.behind > 0 {
			var tip []string
			if head.ahead > 0 {
				tip = append(tip, i18n.Tf("Ahead by {}", head.ahead))
			}
			if head.behind > 0 {
				tip = append(tip, i18n.Tf("Behind by {}", head.behind))
			}
			count := func(n int, name string) {
				ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, strconv.Itoa(n)).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
					ui.Icon(c, icon(name)).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
				})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Tooltip(strings.Join(tip, "\n")).Children(func() {
				if head.ahead > 0 {
					count(head.ahead, "arrow-up")
				}
				if head.behind > 0 {
					count(head.behind, "arrow-down")
				}
			})
		}
		if head.branch != "" {
			pill := ui.Row(c).Height(22).PaddingX(8).Radius(11).Border(1, t.Border).Gap(4).AlignItems(ui.Center).MaxWidth(200)
			pill.Children(func() {
				ui.Icon(c, icon("git-branch")).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
				ui.Text(c, head.branch).FontSize(t.FontSize - 1).SingleLine().Shrink(1)
			})
		}
	})
}
