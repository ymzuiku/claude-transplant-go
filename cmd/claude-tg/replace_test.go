package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceAndRestore(t *testing.T) {
	for _, mode := range []selection{{Copy: true, Replace: true}, {Copy: true, KeepThink: true, Replace: true}, {Replace: true}, {KeepThink: true, Replace: true}} {
		testReplacement(t, mode)
	}
}
func testReplacement(t *testing.T, spec selection) {
	root := t.TempDir()
	r, err := os.OpenRoot(root)
	must(t, err)
	defer r.Close()
	a, b := uuid4(), uuid4()
	if a > b {
		a, b = b, a
	}
	src, dst := a+"/"+a, b+"/"+b
	for _, d := range []string{src, dst, state, "projects/demo"} {
		must(t, r.MkdirAll(d, 0700))
	}
	add := func() {
		s, c := uuid4(), uuid4()
		rec := `{"sessionId":"local_` + s + `","cliSessionId":"` + c + `","title":"same","lastActivityAt":1798251029764}`
		must(t, r.WriteFile(src+"/local_"+s+".json", []byte(rec), 0600))
		must(t, r.WriteFile("projects/demo/"+c+".jsonl", []byte(historyFixture), 0600))
	}
	preview := func(spec selection) plan {
		all, e := accounts(root)
		must(t, e)
		p, e := selectPlan(r, all[0], all[1], filepath.Join(root, "projects"), spec)
		must(t, e)
		return p
	}
	add()
	prior := preview(selection{Copy: true, KeepThink: true})
	must(t, apply(r, prior))
	old := prior.Items[0]
	file := dst + "/" + old.Target
	data, e := read(r, file)
	must(t, e)
	var meta map[string]any
	must(t, json.Unmarshal(data, &meta))
	delete(meta, "claudeTgSourceId")
	meta["title"] = "changed"
	updated, e := json.Marshal(meta)
	must(t, e)
	must(t, r.WriteFile(file, updated, 0600))
	base := "projects/demo/" + old.NewCLI
	must(t, r.MkdirAll(base+"/subagents", 0700))
	must(t, r.WriteFile(base+"/subagents/demo", []byte("private"), 0600))
	must(t, r.WriteFile(base+".jsonl", []byte("new destination message"), 0600))
	add()
	skip := spec
	skip.Replace = false
	if len(preview(skip).Items) != 1 {
		t.Fatal("skip mode")
	}

	p := preview(spec)
	if p.replacements() != 1 || len(p.Items) != 2 {
		t.Fatal(p)
	}
	// Losing the old log after preview must stop the entire batch before placement.
	must(t, r.Rename(base+".jsonl", base+".saved"))
	if apply(r, p) == nil {
		t.Fatal("missing backup ignored")
	}
	all, e := accounts(root)
	must(t, e)
	if len(all[1].Files) != 1 {
		t.Fatal("partial transfer before backup")
	}
	must(t, r.Rename(base+".saved", base+".jsonl"))
	p = preview(spec)
	must(t, apply(r, p))
	all, e = accounts(root)
	must(t, e)
	expected := 0
	if spec.Copy {
		expected = 2
	}
	if len(all[1].Files) != 2 || len(all[0].Files) != expected {
		t.Fatal("wrong count")
	}
	if _, e = r.Stat(file); !os.IsNotExist(e) {
		t.Fatal("old record still visible")
	}
	for _, x := range p.Items {
		cli := x.NewCLI
		if cli == "" {
			cli = x.CLI
		}
		b, e := read(r, "projects/demo/"+cli+".jsonl")
		must(t, e)
		if strings.Contains(string(b), "SECRET") != spec.KeepThink {
			t.Fatal("not clean")
		}
	}
	if spec.Copy && preview(spec).replacements() != 2 {
		t.Fatal("receipt mismatch")
	}
	backups, e := filepath.Glob(filepath.Join(root, state, "*", "previous", old.NewCLI, old.NewCLI, "subagents", "demo"))
	must(t, e)
	if len(backups) != 1 {
		t.Fatal(backups)
	}
	saved := filepath.Dir(filepath.Dir(filepath.Dir(backups[0])))
	for file, want := range map[string]string{old.Target: string(updated), old.NewCLI + ".jsonl": "new destination message", old.NewCLI + "/subagents/demo": "private"} {
		b, e := os.ReadFile(filepath.Join(saved, file))
		must(t, e)
		if string(b) != want {
			t.Fatal("backup mismatch")
		}
	}
	must(t, undo(r))
	must(t, check(r, file, hash(updated)))
	must(t, check(r, base+".jsonl", hash([]byte("new destination message"))))
	all, e = accounts(root)
	must(t, e)
	if len(all[0].Files) != 2 || len(all[1].Files) != 1 || preview(spec).replacements() != 1 {
		t.Fatal("undo")
	}
}
