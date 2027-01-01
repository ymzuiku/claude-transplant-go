package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGuide(t *testing.T) {
	oldInput, oldLang := input, chinese
	defer func() { input, chinese = oldInput, oldLang }()
	root := t.TempDir()
	r, e := os.OpenRoot(root)
	must(t, e)
	defer r.Close()
	a, b := uuid4(), uuid4()
	if a > b {
		a, b = b, a
	}
	src, dst := a+"/"+a, b+"/"+b
	for _, dir := range []string{src, dst, "projects/demo"} {
		must(t, r.MkdirAll(dir, 0700))
	}
	for i := 0; i < 12; i++ {
		localID, cli := uuid4(), uuid4()
		record := fmt.Sprintf(`{"sessionId":"local_%s","cliSessionId":"%s","lastActivityAt":%d}`, localID, cli, time.Now().Add(-time.Hour*time.Duration(1+i*24)).UnixMilli())
		must(t, r.WriteFile(src+"/local_"+localID+".json", []byte(record), 0600))
		must(t, r.WriteFile("projects/demo/"+cli+".jsonl", []byte("{}"), 0600))
	}
	all, e := accounts(root)
	must(t, e)
	for _, tc := range []struct {
		name, keys         string
		want               int
		copyMode, zh, stop bool
	}{
		{"default", "1\n2\n\n\n\n\nYES\n", 2, true, false, false},
		{"all", "1\n2\n1\n1\n2\nYES\n", 12, true, true, false},
		{"days", "1\n2\n1\n1\n1\n3\nYES\n", 3, true, true, false},
		{"overwrite", "1\n2\n1\n2\n3\n4\nYES\n", 4, true, true, false},
		{"full", "1\n2\n2\n1\n2\nYES\n", 12, true, true, false},
		{"full overwrite", "1\n2\n2\n2\n2\nYES\n", 12, true, true, false},
		{"move overwrite", "1\n2\n3\n2\n2\nYES\n", 12, false, true, false},
		{"move", "1\n2\n3\n1\n3\n4\nYES\n", 4, false, false, false},
		{"change", "1\n1\n2\n1\n1\n2\nr\n3\n0\n5\nYES\n", 5, true, true, false},
		{"cancel", "1\n2\n1\n1\n2\n\n", 12, true, true, true},
		{"quit", "q\n", 0, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input = bufio.NewScanner(strings.NewReader(tc.keys))
			chinese = tc.zh
			p, s, err := guide(r, all, identities{}, filepath.Join(root, "projects"), true, false, defaultTurns, false)
			if tc.stop {
				if err != cancelled {
					t.Fatal(err)
				}
				return
			}
			must(t, err)
			if p.Clean == strings.HasPrefix(tc.name, "full") {
				t.Fatal("wrong format")
			}
			if p.Replace != strings.Contains(tc.name, "overwrite") {
				t.Fatal("wrong replace mode")
			}
			if len(p.Items) != tc.want || s.Copy != tc.copyMode {
				t.Fatal(s, len(p.Items))
			}
		})
	}
	for _, name := range all[0].Files {
		file := src + "/" + name
		b, e := read(r, file)
		must(t, e)
		b = []byte(strings.Replace(string(b), "lastActivityAt\":", "lastActivityAt\":1,\"old\":", 1))
		must(t, r.WriteFile(file, b, 0600))
	}
	input = bufio.NewScanner(strings.NewReader("1\n2\n\n\n\n\n\nYES\n"))
	if _, _, e := guide(r, all, identities{}, filepath.Join(root, "projects"), true, false, defaultTurns, false); e != cancelled {
		t.Fatal("empty preview did not exit")
	}
	input = bufio.NewScanner(strings.NewReader("1\n2\n\n\n\n\n5\nYES\n"))
	p, _, e := guide(r, all, identities{}, filepath.Join(root, "projects"), true, false, defaultTurns, false)
	must(t, e)
	if len(p.Items) != 5 {
		t.Fatal("latest shortcut")
	}
	if _, e := r.Stat(state); !os.IsNotExist(e) {
		t.Fatal("preview wrote state")
	}
}
