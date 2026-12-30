package main

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sendKeys(m *screen, keys ...rune) {
	for _, k := range keys {
		key := tea.KeyPressMsg{Code: k}
		if k >= '0' && k <= '9' {
			key.Text = string(k)
		}
		_, cmd := m.Update(key)
		if cmd != nil {
			m.Update(cmd())
		}
	}
}
func TestArrowGuide(t *testing.T) {
	root := t.TempDir()
	r, e := os.OpenRoot(root)
	must(t, e)
	defer r.Close()
	a, b := uuid4(), uuid4()
	if a > b {
		a, b = b, a
	}
	for _, d := range []string{a + "/" + a, b + "/" + b, "projects/demo"} {
		must(t, r.MkdirAll(d, 0700))
	}
	for i := 0; i < 12; i++ {
		s, cli := uuid4(), uuid4()
		rec := fmt.Sprintf(`{"sessionId":"local_%s","cliSessionId":"%s","title":"Demo %d","lastActivityAt":%d}`, s, cli, i, time.Now().UnixMilli())
		must(t, r.WriteFile(a+"/"+a+"/local_"+s+".json", []byte(rec), 0600))
		must(t, r.WriteFile("projects/demo/"+cli+".jsonl", []byte(historyFixture), 0600))
	}
	all, e := accounts(root)
	must(t, e)
	for act := 0; act < 3; act++ {
		for dup := 0; dup < 2; dup++ {
			m := newScreen(r, all, identities{}, filepath.Join(root, "projects"), true, false, 3)
			sendKeys(m, tea.KeyEnter, tea.KeyEnter)
			for i := 0; i < act; i++ {
				sendKeys(m, tea.KeyDown)
			}
			sendKeys(m, tea.KeyEnter, tea.KeyEsc)
			if m.step != actionStep || m.pos[actionStep] != act {
				t.Fatal("back")
			}
			sendKeys(m, tea.KeyEnter)
			if dup == 1 {
				sendKeys(m, tea.KeyDown)
			}
			sendKeys(m, tea.KeyEnter, tea.KeyDown, '1', '1', tea.KeyRight, tea.KeyEnter)
			if m.step != reviewStep || len(m.review.p.Items) != 12 || m.spec.Copy != (act != 2) || m.spec.KeepThink != (act == 1) || m.spec.Replace != (dup == 1) {
				t.Fatal(m.step, m.spec, m.review.err, len(m.review.p.Items))
			}
			sendKeys(m, tea.KeyRight)
			if m.offset == 0 {
				t.Fatal("page")
			}
			for _, size := range [][2]int{{88, 25}, {60, 18}, {45, 14}, {100, 40}} {
				m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				view := m.View().Content
				if strings.Count(view, "\n") >= m.height {
					t.Fatal("too tall", view)
				}
				for _, s := range strings.Split(view, "\n") {
					if ansi.StringWidth(s) > m.width {
						t.Fatal("too wide", s)
					}
				}
			}
			sendKeys(m, tea.KeyEnter, tea.KeyEnter)
			if m.approved || m.step != reviewStep {
				t.Fatal("enter guard")
			}
			sendKeys(m, tea.KeyDown, tea.KeyEnter)
			if !m.approved {
				t.Fatal("apply")
			}
		}
	}
	if _, e := r.Stat(state); !os.IsNotExist(e) {
		t.Fatal("preview touched disk")
	}
}

func TestArrowEmpty(t *testing.T) {
	m := newScreen(nil, []account{{Key: "a/a"}, {Key: "b/b"}}, identities{}, "", true, false, 3)
	m.step = reviewStep
	m.src = 0
	m.dst = 1
	m.Update(reviewData{p: plan{quick: true}})
	sendKeys(m, tea.KeyEsc)
	if m.step != rangeStep {
		t.Fatal("empty back")
	}
	sendKeys(m, tea.KeyLeft)
	if m.days != 1 {
		t.Fatal("days")
	}
	sendKeys(m, tea.KeyEsc, tea.KeyEsc, tea.KeyEsc, tea.KeyEsc)
	if m.step != sourceStep || m.approved {
		t.Fatal("restart")
	}
}
