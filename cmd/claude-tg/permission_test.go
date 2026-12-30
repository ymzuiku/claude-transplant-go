package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCopyAutoPermission(t *testing.T) {
	for _, mode := range []string{"", "default", "auto", "plan", "acceptEdits", "bypassPermissions"} {
		for _, clean := range []bool{false, true} {
			for _, replace := range []bool{false, true} {
				src, cli := uuid4(), uuid4()
				orig := map[string]string{"sessionId": "local_" + src, "cliSessionId": cli}
				if mode != "" {
					orig["permissionMode"] = mode
				}
				b, e := json.Marshal(orig)
				must(t, e)
				before := bytes.Clone(b)
				x := entry{Name: "local_" + src + ".json", Clean: clean, Target: "local_" + uuid4() + ".json", NewCLI: uuid4(), CLI: cli}
				p := plan{Copy: true, Replace: replace, Clean: clean}
				out, e := p.cloneRecord(b, x)
				must(t, e)
				var v struct{ PermissionMode string }
				must(t, json.Unmarshal(out, &v))
				if v.PermissionMode != "auto" || !bytes.Equal(b, before) {
					t.Fatal(mode, clean, replace)
				}
			}
		}
	}
}
