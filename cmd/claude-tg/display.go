package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

type identities struct {
	cli, desktop         string
	emails, orgs, labels map[string]string
}

func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s))
}

func loadJSON(file string, v any) bool {
	b, e := os.ReadFile(file)
	return e == nil && json.Unmarshal(b, v) == nil
}

func identitiesFor(home, root, config string, all []account) identities {
	x := identities{emails: map[string]string{}, orgs: map[string]string{}, labels: map[string]string{}}
	parent := filepath.Dir(filepath.Clean(root))
	var desk struct{ LastKnownAccountUUID, LastActiveOrgUUID string }
	if loadJSON(filepath.Join(parent, "config.json"), &desk) {
		x.desktop = desk.LastKnownAccountUUID + "/" + desk.LastActiveOrgUUID
	}
	for _, a := range all {
		user, _, _ := strings.Cut(a.Key, "/")
		if config != "" {
			if b, e := os.ReadFile(labelPath(config, a.Key)); e == nil {
				x.labels[a.Key] = clean(string(b))
			}
		}
		if x.emails[user] != "" {
			continue
		}
		folder := filepath.Join(parent, "local-agent-mode-sessions", a.Key)
		for _, dir := range []string{folder, filepath.Join(folder, "agent")} {
			files, _ := os.ReadDir(dir)
			for i := len(files) - 1; i >= 0; i-- {
				f := files[i]
				if !f.Type().IsRegular() || !strings.HasPrefix(f.Name(), "local_") || !strings.HasSuffix(f.Name(), ".json") {
					continue
				}
				var v struct{ EmailAddress string }
				if loadJSON(filepath.Join(dir, f.Name()), &v) && clean(v.EmailAddress) != "" {
					x.emails[user] = clean(v.EmailAddress)
					break
				}
			}
		}
	}
	current := filepath.Join(home, ".claude.json")
	var paths []string
	for _, pattern := range []string{".claude.json.backup*", ".claude*/.claude.json", ".claude-switch/accounts/*/.claude.json", ".claude/backups/.claude.json.backup*"} {
		matches, _ := filepath.Glob(filepath.Join(home, pattern))
		paths = append(paths, matches...)
	}
	for _, path := range append(paths, current) {
		var data struct {
			OauthAccount struct{ AccountUUID, OrganizationUUID, EmailAddress, OrganizationName string }
		}
		if !loadJSON(path, &data) {
			continue
		}
		a := data.OauthAccount
		if !id.MatchString(a.AccountUUID) || !id.MatchString(a.OrganizationUUID) {
			continue
		}
		if path == current {
			x.cli = a.AccountUUID + "/" + a.OrganizationUUID
		}
		if s := clean(a.EmailAddress); s != "" {
			x.emails[a.AccountUUID] = s
		}
		if s := clean(a.OrganizationName); s != "" {
			x.orgs[a.OrganizationUUID] = s
		}
	}
	return x
}

func labelPath(config, key string) string {
	return filepath.Join(config, "claude-tg", "labels", strings.ReplaceAll(key, "/", "_")+".txt")
}

func setLabel(config, key, name string) error {
	if config == "" {
		return errors.New(tr("User configuration folder not found", "找不到用户配置目录"))
	}
	file := labelPath(config, key)
	if name == "-" {
		return os.Remove(file)
	}
	name = clean(name)
	if name == "" {
		return errors.New(tr("Enter a label", "请输入备注名称"))
	}
	if e := os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		return e
	}
	return os.WriteFile(file, []byte(name), 0600)
}

func (x identities) describe(key string) string {
	user, org, _ := strings.Cut(key, "/")
	title := x.emails[user]
	if name := x.labels[key]; name != "" {
		if title != "" {
			title = name + " · " + title
		} else {
			title = name
		}
	}
	if title == "" {
		title = tr("Unknown email", "邮箱未知")
	}
	group := x.orgs[org]
	if group == "" && title == tr("Unknown email", "邮箱未知") {
		return tr("Email and organization unavailable", "本机未找到邮箱和组织名")
	}
	if group == "" {
		group = tr("Unknown", "名称未知")
	}
	return title + tr("  ·  Organization: ", "  ·  组织：") + group
}

func (x identities) show(all []account, details, color bool) {
	fmt.Println(tr("Local Claude Code sessions", "Claude Code 本地会话"))
	hidden := 0
	for i, a := range all {
		if len(a.Files) == 0 && !details {
			hidden++
			continue
		}
		row := fmt.Sprintf(tr("[%d]  %d sessions", "[%d]  %d 条会话"), i+1, len(a.Files))
		if a.Key == x.desktop {
			row += tr("  [Last used in Desktop]", "  【桌面版上次使用】")
		}
		if a.Key == x.cli {
			row += tr("  [Current CLI]", "  【当前命令行】")
		}
		if color && (a.Key == x.desktop || a.Key == x.cli) {
			row = "\x1b[1;36m" + row + "\x1b[0m"
		}
		fmt.Printf("\n%s\n     %s\n", row, x.describe(a.Key))
		if x.emails[strings.Split(a.Key, "/")[0]] == "" && x.labels[a.Key] == "" && !details {
			fmt.Printf(tr("     Add a label: claude-tg name %d \"My account\"\n", "     添加备注：claude-tg name %d \"自定义名称\"\n"), i+1)
		}
		if details {
			fmt.Println("    ", a.Key)
		}
	}
	if len(all) == 0 {
		fmt.Println(tr("No local account folders found.", "未发现本地账号目录。"))
	}
	if hidden > 0 {
		fmt.Printf(tr("\n%d empty folders hidden. Original numbers preserved. Show all with claude-tg accounts --all.\n", "\n已隐藏 %d 个空目录，保留原编号。运行 claude-tg accounts --all 查看全部。\n"), hidden)
	}
}
