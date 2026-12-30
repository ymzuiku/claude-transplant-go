package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const historyFixture = `{"type":"user","message":{"role":"user","content":"hello"},"uuid":"OLD"}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"SECRET","signature":"SECRET"},{"type":"redacted_thinking","data":"SECRET"},{"type":"tool_use","input":"SECRET"},{"type":"text","text":"answer","extra":"SECRET"}],"usage":{"data":"SECRET"}}}
{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"SECRET"},{"type":"image","data":"SECRET"}]}}
{"type":"user","isMeta":true,"message":{"role":"user","content":"SECRET"}}
{"type":"system","data":"SECRET"}
{"type":"bridge-session","bridgeSessionId":"SECRET"}
{"type":"assistant","isSidechain":true,"message":{"role":"assistant","content":"SECRET"}}`

func TestCleanTransfer(t *testing.T) {
	for _, copying := range []bool{true, false} {
		root := t.TempDir()
		r, e := os.OpenRoot(root)
		must(t, e)
		defer r.Close()
		a, b, c := uuid4(), uuid4(), uuid4()
		if a > b {
			a, b = b, a
		}
		src, dst := a+"/"+a, b+"/"+b
		project := "projects/demo/"
		name := "local_" + a + ".json"
		for _, dir := range []string{src, dst, state, project + c + "/subagents"} {
			must(t, r.MkdirAll(dir, 0700))
		}
		raw := `{"sessionId":"local_` + a + `","cliSessionId":"` + c + `","title":"keep title","lastActivityAt":1798251029764,"postTurnSummary":"SECRET","sessionSettings":{"x":"SECRET"},"bridgeSessionIds":["SECRET"]}`
		must(t, r.WriteFile(src+"/"+name, []byte(raw), 0600))
		must(t, r.WriteFile(project+c+".jsonl", []byte(historyFixture), 0600))
		must(t, r.WriteFile(project+c+"/subagents/test.jsonl", []byte(historyFixture), 0600))
		all, e := accounts(root)
		must(t, e)
		plan, e := selectPlan(r, all[0], all[1], filepath.Join(root, "projects"), selection{Copy: copying})
		must(t, e)
		if !plan.Clean || len(plan.Items) != 1 {
			t.Fatal(plan)
		}
		must(t, apply(r, plan))
		all, e = accounts(root)
		must(t, e)
		if (len(all[0].Files) == 1) != copying || len(all[1].Files) != 1 {
			t.Fatal(all)
		}
		data, e := read(r, dst+"/"+all[1].Files[0])
		must(t, e)
		var record struct{ CliSessionID, Title, PermissionMode string }
		must(t, json.Unmarshal(data, &record))
		if copying && record.PermissionMode != "auto" || !copying && record.PermissionMode != "" {
			t.Fatal("unexpected permission mode", record.PermissionMode)
		}
		if strings.Contains(string(data), "SECRET") || record.Title != "keep title" || record.CliSessionID == c {
			t.Fatal("invalid metadata")
		}
		path := project + record.CliSessionID
		if _, e := r.Stat(path); !os.IsNotExist(e) {
			t.Fatal("sidecars copied")
		}
		out, e := read(r, path+".jsonl")
		must(t, e)
		if bytes.Contains(out, []byte("SECRET")) || !bytes.Contains(out, []byte("answer")) || !bytes.Contains(out, []byte("hello")) {
			t.Fatal(string(out))
		}
		lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
		if len(lines) != 2 {
			t.Fatal(string(out))
		}
		prev := ""
		for _, line := range lines {
			var v struct{ UUID, ParentUUID, SessionID string }
			must(t, json.Unmarshal(line, &v))
			if v.ParentUUID != prev || v.SessionID != record.CliSessionID || !id.MatchString(v.UUID) {
				t.Fatal(v)
			}
			prev = v.UUID
		}
		must(t, undo(r))
		must(t, check(r, src+"/"+name, hash([]byte(raw))))
		must(t, check(r, project+c+".jsonl", hash([]byte(historyFixture))))
		all, e = accounts(root)
		must(t, e)
		if len(all[1].Files) != 0 {
			t.Fatal("undo")
		}
	}
}

func TestHistoryModes(t *testing.T) {
	out, e := cloneLog([]byte(historyFixture), entry{})
	must(t, e)
	if !bytes.Contains(out, []byte("thinking")) || bytes.Contains(out, []byte("bridge-session")) {
		t.Fatal("keep-think")
	}
	for _, data := range []string{"bad", `{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking"}]}}`} {
		if _, e = cleanTranscript([]byte(data), entry{}); e == nil {
			t.Fatal("empty clean session")
		}
	}
}
