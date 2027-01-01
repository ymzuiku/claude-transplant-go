package main

import (
	"bytes"
	tea "charm.land/bubbletea/v2"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestManualTransferAndArchive(t *testing.T) {
	root := t.TempDir()
	r, e := os.OpenRoot(root)
	must(t, e)
	defer r.Close()
	a, b := uuid4(), uuid4()
	if a > b {
		a, b = b, a
	}
	src, dst := a+"/"+a, b+"/"+b
	for _, dir := range []string{src, dst, state, "projects/demo"} {
		must(t, r.MkdirAll(dir, 0700))
	}
	pool := filepath.Join(root, "projects")
	add := func(i int, title string, archived bool) {
		id, c := uuid4(), uuid4()
		rec := fmt.Sprintf(`{"sessionId":"local_%s","cliSessionId":"%s","title":"%s","lastActivityAt":%d,"isArchived":%t}`, id, c, title, 1798251029764+i, archived)
		must(t, r.WriteFile(src+"/local_"+id+".json", []byte(rec), 0600))
		must(t, r.WriteFile("projects/demo/"+c+".jsonl", []byte(historyFixture), 0600))
	}
	add(1, "中文", false)
	add(2, "other", false)
	add(3, "new", false)
	add(4, "archive", true)
	preview := func(s selection) plan {
		all, e := accounts(root)
		must(t, e)
		p, e := selectPlan(r, all[0], all[1], pool, s)
		must(t, e)
		return p
	}
	for _, copyMode := range []bool{false, true} {
		p := preview(selection{Copy: copyMode, Limit: 1})
		if len(p.Items) != 1 || p.Items[0].Label != "new" {
			t.Fatal(p)
		}
	}
	all, e := accounts(root)
	must(t, e)
	m := newScreen(r, all, identities{}, pool, true, false, 3)
	sendKeys(m, tea.KeyEnter, tea.KeyEnter, tea.KeyEnter, tea.KeyEnter, tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeySpace, tea.KeyEnter)
	if !m.picking || len(m.picker.visible) != 4 || !m.picker.data.p.Items[0].Archived {
		t.Fatal("include archived", m.step, m.include)
	}
	sendKeys(m, tea.KeyEsc, tea.KeySpace, tea.KeyEnter, tea.KeyEnter)
	if !m.picking || len(m.picker.visible) != 3 || m.picker.notice == "" {
		t.Fatal("empty selection")
	}
	sendKeys(m, tea.KeySpace)
	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	m.Update(tea.PasteMsg{Content: "中文"})
	if len(m.picker.visible) != 1 {
		t.Fatal("search", m.picker.query)
	}
	sendKeys(m, tea.KeyEnter, tea.KeySpace, tea.KeyEsc, tea.KeyTab)
	if len(m.picker.visible) != 2 || m.View().Content == "" {
		t.Fatal("selected filter")
	}
	sendKeys(m, tea.KeyEnter, tea.KeyEsc, tea.KeyEnter)
	if m.picking || m.approved || len(m.review.p.Items) != 2 || m.review.p.Items[1].Label != "中文" {
		t.Fatal("preview")
	}
	add(5, "later", false)
	p := preview(m.spec)
	if diff := comparePlans(m.review.p, p); diff != (changes{}) {
		t.Fatal(diff)
	}
	must(t, transfer(r, m.review.p, m.spec, true))
	if got := preview(selection{Copy: true}); len(got.Items) != 2 {
		t.Fatal(got)
	}
	archived := preview(selection{Copy: true, IncludeArchived: true, Selected: map[string]string{}})
	if len(archived.Items) != 0 {
		t.Fatal("empty selection expanded")
	}
	archived = preview(selection{Copy: true, IncludeArchived: true})
	for _, x := range archived.Items {
		if x.Archived {
			archived.Items = []entry{x}
			must(t, apply(r, archived))
			// Unarchive just the source to check independent destination protection.
			file := src + "/" + x.Name
			data, err := read(r, file)
			must(t, err)
			must(t, r.WriteFile(file, bytes.Replace(data, []byte(`"isArchived":true`), []byte(`"isArchived":false`), 1), 0600))
			if p := preview(selection{Copy: true, Replace: true, IncludeArchived: true}); p.replacements() != 3 {
				t.Fatal(p)
			}
			if p := preview(selection{Copy: true, Replace: true}); p.replacements() != 2 {
				t.Fatal(p)
			}
			return
		}
	}
	t.Fatal("missing archived record")
}
