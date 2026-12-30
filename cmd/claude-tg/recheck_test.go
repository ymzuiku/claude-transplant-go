package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewChanges(t *testing.T) {
	oldInput := input
	defer func() { input = oldInput }()
	for _, mode := range []string{"stats", "cancel", "confirm", "automatic", "gone"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			r, e := os.OpenRoot(root)
			must(t, e)
			defer r.Close()
			a, b, cli := uuid4(), uuid4(), uuid4()
			if a > b {
				a, b = b, a
			}
			src, dst := a+"/"+a, b+"/"+b
			for _, dir := range []string{src, dst, state, "projects/demo"} {
				must(t, r.MkdirAll(dir, 0700))
			}
			name := "local_" + a + ".json"
			record := func(title string) []byte {
				return []byte(fmt.Sprintf(`{"sessionId":"local_%s","cliSessionId":"%s","title":"%s","lastActivityAt":1798251029764}`, a, cli, title))
			}
			must(t, r.WriteFile(src+"/"+name, record("before"), 0600))
			must(t, r.WriteFile("projects/demo/"+cli+".jsonl", []byte(`{"type":"user","message":{"role":"user","content":"hello"}}`), 0600))
			all, e := accounts(root)
			must(t, e)
			spec := selection{Copy: true, Limit: 5}
			p, e := selectPlan(r, all[0], all[1], filepath.Join(root, "projects"), spec)
			must(t, e)
			if len(p.Items) != 1 {
				t.Fatal(p)
			}
			switch mode {
			case "stats":
				must(t, r.WriteFile(src+"/local_"+uuid4()+".json", []byte(`{"type":"user","message":{"role":"user","content":"hello"}}`), 0600))
			case "gone":
				must(t, r.Remove(src+"/"+name))
			default:
				must(t, r.WriteFile(src+"/"+name, record("changed"), 0600))
			}
			keys := "\n"
			if mode == "confirm" || mode == "automatic" {
				keys = "YES\n"
			}
			input = bufio.NewScanner(strings.NewReader(keys))
			err := transfer(r, p, spec, mode == "automatic")
			after, e := accounts(root)
			must(t, e)
			if mode == "confirm" || mode == "stats" {
				must(t, err)
				if len(after[1].Files) != 1 {
					t.Fatal("expected one copy")
				}
			} else {
				if err == nil || len(after[1].Files) != 0 {
					t.Fatal("unexpected transfer")
				}
				if mode != "automatic" && !errors.Is(err, cancelled) {
					t.Fatal(err)
				}
			}
			if _, e := r.Stat(state + "/lock"); !os.IsNotExist(e) {
				t.Fatal("lock retained")
			}
		})
	}
}
