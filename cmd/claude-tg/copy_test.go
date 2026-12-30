package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecent(t *testing.T) {
	now := time.Date(2026, 12, 30, 7, 0, 0, 0, time.UTC)
	s, e := options(true, 2, 2, now)
	must(t, e)
	if s.Since != now.Add(-48*time.Hour).UnixMilli() {
		t.Fatal(s)
	}
	p := plan{Items: []entry{{Active: s.Since - 1}, {Active: s.Since}, {Active: s.Since + 90}, {Active: s.Since + 30}, {}}, Skips: map[string]int{}}
	s.filter(&p, nil)
	if len(p.Items) != 2 || p.Items[0].Active != s.Since+90 || p.Items[1].Active != s.Since+30 {
		t.Fatal(p)
	}
	if activity([]byte(`{"createdAt":"2026-12-30T07:00:00Z"}`)) != now.UnixMilli() {
		t.Fatal("fallback")
	}
	def, e := options(true, 0, 0, now)
	must(t, e)
	if def.Limit != 10 {
		t.Fatal(def)
	}
}

func TestIndependentCopy(t *testing.T) {
	root := t.TempDir()
	r, e := os.OpenRoot(root)
	must(t, e)
	defer r.Close()
	a, b, c := uuid4(), uuid4(), uuid4()
	if a > b {
		a, b = b, a
	}
	src, dst := a+"/"+a, b+"/"+b
	name := "local_" + a + ".json"
	project := "projects/demo/"
	for _, dir := range []string{src, dst, state, project + c + "/subagents"} {
		must(t, r.MkdirAll(dir, 0700))
	}
	raw := `{"sessionId":"local_` + a + `","cliSessionId":"` + c + `","lastActivityAt":1798251029764,"bridgeSessionIds":["old"]}`
	line := `{"type":"user","sessionId":"` + c + `","text":"` + c + `"}`
	log := line + "\n" + `{"type":"bridge-session","bridgeSessionId":"old"}`
	must(t, r.WriteFile(src+"/"+name, []byte(raw), 0600))
	must(t, r.WriteFile(project+c+".jsonl", []byte(log), 0600))
	must(t, r.WriteFile(project+c+"/subagents/test.jsonl", []byte(line), 0600))
	must(t, r.WriteFile(project+c+"/blob", []byte("data"), 0600))
	previewCopy := func() plan {
		all, e := accounts(root)
		must(t, e)
		p, e := selectPlan(r, all[0], all[1], filepath.Join(root, "projects"), selection{Copy: true, Limit: 1, KeepThink: true})
		must(t, e)
		return p
	}
	p := previewCopy()
	if len(p.Items) != 1 {
		t.Fatal(p)
	}
	must(t, apply(r, p))
	all, e := accounts(root)
	must(t, e)
	if len(all[1].Files) != 1 || all[1].Files[0] == name {
		t.Fatal(all)
	}
	file := dst + "/" + all[1].Files[0]
	data, e := read(r, file)
	must(t, e)
	var record struct{ CliSessionID, SessionID, PermissionMode string }
	must(t, json.Unmarshal(data, &record))
	n := record.CliSessionID
	if record.PermissionMode != "auto" || n == c || !id.MatchString(n) || record.SessionID+".json" != all[1].Files[0] {
		t.Fatal(record)
	}
	for _, f := range []string{project + n + ".jsonl", project + n + "/subagents/test.jsonl"} {
		out, e := read(r, f)
		must(t, e)
		if strings.Contains(string(out), "bridge-session") || !strings.Contains(string(out), n) || !strings.Contains(string(out), c) {
			t.Fatal(string(out))
		}
	}
	must(t, check(r, project+n+"/blob", hash([]byte("data"))))
	if len(previewCopy().Items) != 0 {
		t.Fatal("duplicate")
	}
	var edited map[string]json.RawMessage
	must(t, json.Unmarshal(data, &edited))
	delete(edited, "claudeTgSourceId")
	stripped, e := json.Marshal(edited)
	must(t, e)
	must(t, r.WriteFile(file, stripped, 0600))
	if len(previewCopy().Items) != 0 {
		t.Fatal("duplicate after metadata rewrite")
	}
	must(t, r.WriteFile(project+n+".jsonl", []byte("new"), 0600))
	must(t, check(r, project+c+".jsonl", hash([]byte(log))))
	must(t, r.WriteFile(file, []byte("changed"), 0600))
	if undo(r) == nil {
		t.Fatal("changed copy removed")
	}
	must(t, r.WriteFile(file, data, 0600))
	must(t, undo(r))
	if len(previewCopy().Items) != 1 {
		t.Fatal("undo prevented re-copy")
	}
	must(t, check(r, src+"/"+name, hash([]byte(raw))))
	must(t, check(r, project+n+".jsonl", hash([]byte("new"))))
	if _, e := r.Stat(file); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
