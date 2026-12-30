package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIdentities(t *testing.T) {
	home := t.TempDir()
	a := "aaaaaaaa-0000-0000-0000-000000000000"
	b := "bbbbbbbb-0000-0000-0000-000000000000"
	all := []account{{Key: a + "/" + a}, {Key: a + "/" + b}, {Key: b + "/" + a}, {Key: b + "/" + b}}
	must(t, os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"lastKnownAccountUuid":"`+b+`","lastActiveOrgUuid":"`+b+`"}`), 0600))
	must(t, os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"oauthAccount":{"accountUuid":"`+a+`","organizationUuid":"`+a+`","emailAddress":"me@example.org","organizationName":"Example"}}`), 0600))
	root := filepath.Join(home, "claude-code-sessions")
	x := identitiesFor(home, root, home, all)
	if x.cli != all[0].Key || x.desktop != all[3].Key || !strings.Contains(x.describe(x.cli), "me@example.org") || !strings.Contains(x.describe(x.cli), "Example") || strings.Contains(x.describe(x.desktop), "Example") {
		t.Fatal(x)
	}
	fourth, e := pick(all, "4")
	must(t, e)
	must(t, setLabel(home, fourth.Key, "测试"))
	x = identitiesFor(home, root, home, all)
	if !strings.Contains(x.describe(x.desktop), "测试") || strings.Contains(x.describe(x.cli), "测试") {
		t.Fatal(x)
	}
	must(t, setLabel(home, fourth.Key, "-"))
}
