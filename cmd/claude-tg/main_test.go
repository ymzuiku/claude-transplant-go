package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func TestTransfer(t *testing.T) {
	for _, mode := range []string{"roundtrip", "changed", "collision", "missing", "duplicate", "task", "stale"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			r, e := os.OpenRoot(root)
			must(t, e)
			defer r.Close()
			a := "aaaaaaaa-0000-0000-0000-000000000000"
			b := "bbbbbbbb-0000-0000-0000-000000000000"
			key := a + "/" + a
			target := b + "/" + b
			for _, d := range []string{key, target, state, "projects/demo"} {
				must(t, r.MkdirAll(d, 0700))
			}
			name := "local_" + a + ".json"
			src := key + "/" + name
			dst := target + "/" + name
			raw := `{"sessionId":"local_` + a + `","cliSessionId":"` + b + `","error":"old","bridgeSessionIds":["old"],"number":9007199254740993}`
			if mode == "task" {
				raw = strings.Replace(raw, "{", `{"scheduledTaskId":"job",`, 1)
			}
			must(t, r.WriteFile(src, []byte(raw), 0600))
			if mode != "missing" {
				must(t, r.WriteFile("projects/demo/"+b+".jsonl", []byte("{}"), 0600))
			}
			if mode == "duplicate" {
				must(t, r.WriteFile(dst, []byte(raw), 0600))
			}
			all, e := accounts(root)
			must(t, e)
			p, e := selectPlan(r, all[0], all[1], filepath.Join(root, "projects"), selection{KeepThink: true})
			must(t, e)
			must(t, check(r, src, hash([]byte(raw))))
			if mode == "missing" || mode == "duplicate" || mode == "task" {
				if len(p.Items) != 0 {
					t.Fatal("expected skip")
				}
				return
			}
			if len(p.Items) != 1 {
				t.Fatal(p)
			}
			if mode == "collision" {
				out, _, _ := convert([]byte(raw), name)
				must(t, r.WriteFile(dst, out, 0600))
				if apply(r, p) == nil {
					t.Fatal("collision")
				}
				must(t, undo(r))
				must(t, check(r, dst, hash(out)))
				return
			}
			if mode == "stale" {
				must(t, r.WriteFile(src, []byte("changed"), 0600))
				if apply(r, p) == nil {
					t.Fatal("stale plan")
				}
				return
			}
			must(t, apply(r, p))
			if _, e = r.Stat(src); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("source retained")
			}
			out, e := read(r, dst)
			must(t, e)
			if strings.Contains(string(out), "old") || !strings.Contains(string(out), "9007199254740993") {
				t.Fatal(string(out))
			}
			if mode == "changed" {
				must(t, r.WriteFile(dst, []byte("new"), 0600))
				if undo(r) == nil {
					t.Fatal("unsafe undo")
				}
				must(t, check(r, dst, hash([]byte("new"))))
				return
			}
			must(t, undo(r))
			must(t, check(r, src, hash([]byte(raw))))
			if _, e = r.Stat(dst); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("destination retained")
			}
		})
	}
}
