package main

import (
	"bufio"

	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const version = "1.7.0"
const uuid = `(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`

var id = regexp.MustCompile(uuid)
var local = regexp.MustCompile(strings.Replace(uuid, "^", "^local_", 1))
var input = bufio.NewScanner(os.Stdin)

func ask(prompt string) string {
	fmt.Print(prompt)
	if input.Scan() {
		return strings.TrimSpace(input.Text())
	}
	return ""
}

func discover() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	paths := []string{filepath.Join(config, "Claude", "claude-code-sessions")}
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		for _, p := range []string{"Claude-Data/claude_*/claude-code-sessions", "Packages/Claude_*/LocalCache/Roaming/Claude/claude-code-sessions"} {
			found, _ := filepath.Glob(filepath.Join(base, p))
			paths = append(paths, found...)
		}
	}
	var found []string
	for _, p := range paths {
		if f, e := os.Stat(p); e == nil && f.IsDir() {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf(tr("Use --root to specify the claude-code-sessions folder. Found %v", "请用 --root 指定 claude-code-sessions 目录，检测到 %v"), found)
	}
	return found[0], nil
}

type account struct {
	Key   string
	Files []string
}

func dirs(root string) ([]string, error) {
	list, e := os.ReadDir(root)
	if e != nil {
		return nil, e
	}
	var out []string
	for _, f := range list {
		if f.IsDir() && id.MatchString(f.Name()) {
			out = append(out, f.Name())
		}
	}
	return out, nil
}

func accounts(root string) ([]account, error) {
	users, e := dirs(root)
	if e != nil {
		return nil, e
	}
	var all []account
	for _, u := range users {
		orgs, e := dirs(filepath.Join(root, u))
		if e != nil {
			return nil, e
		}
		for _, org := range orgs {
			a := account{Key: u + "/" + org}
			list, e := os.ReadDir(filepath.Join(root, a.Key))
			if e != nil {
				return nil, e
			}
			for _, f := range list {
				if strings.HasSuffix(f.Name(), ".json") && local.MatchString(strings.TrimSuffix(f.Name(), ".json")) {
					a.Files = append(a.Files, f.Name())
				}
			}
			all = append(all, a)
		}
	}
	return all, nil
}
func pick(all []account, s string) (account, error) {
	var matches []account
	for i, a := range all {
		if fmt.Sprint(i+1) == s {
			return a, nil
		}
		parts := strings.Split(a.Key, "/")
		if len(s) >= 4 && (strings.HasPrefix(a.Key, s) || strings.HasPrefix(parts[1], s)) {
			matches = append(matches, a)
		}
	}
	if len(matches) != 1 {
		return account{}, errors.New(tr("Choose a unique account number or account/organization UUID", "请选择唯一的账号编号或账号/组织 UUID"))
	}
	return matches[0], nil
}

type entry struct {
	Archived                                          bool
	Label, Folder                                     string `json:"-"`
	Old                                               previous
	Turns                                             int
	Clean                                             bool
	Name, Before, After, CLI, Project, NewCLI, Target string
	Active                                            int64
}
type plan struct {
	Replace    bool
	Clean      bool
	Copy       bool
	Pool       string
	Excluded   int
	latest     int64
	quick      bool
	Unreadable int
	From, To   string
	Items      []entry
	Skips      map[string]int
}

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func read(r *os.Root, name string) ([]byte, error) {
	f, e := r.Lstat(name)
	if e != nil {
		return nil, e
	}
	if !f.Mode().IsRegular() {
		return nil, fmt.Errorf(tr("Not a regular file: %s", "非普通文件 %s"), name)
	}
	return r.ReadFile(name)
}
func convert(b []byte, name string) ([]byte, string, string) {
	var m map[string]json.RawMessage
	var v struct {
		SessionID, CliSessionID, ScheduledTaskID, NotifySessionID, ForkedFromSessionID, SSHRemoteTranscriptPath string
		SSHConfig                                                                                               any
	}
	if json.Unmarshal(b, &v) != nil || json.Unmarshal(b, &m) != nil || v.SessionID+".json" != name || !id.MatchString(v.CliSessionID) {
		return nil, "", tr("unsupported record format", "记录格式不支持")
	}
	if v.ScheduledTaskID != "" || v.NotifySessionID != "" || v.ForkedFromSessionID != "" || v.SSHConfig != nil || v.SSHRemoteTranscriptPath != "" {
		return nil, v.CliSessionID, tr("task, fork or remote session", "任务、分支或远程会话")
	}
	for _, k := range []string{"error", "errorAt", "priorErrorMark"} {
		delete(m, k)
	}
	m["bridgeSessionIds"] = json.RawMessage("[]")
	out, _ := json.Marshal(m)
	return out, v.CliSessionID, ""
}
func preview(r *os.Root, a, b account, pool string) (plan, error) {
	return selectPlan(r, a, b, pool, selection{})
}
func selectPlan(r *os.Root, a, b account, pool string, spec selection) (plan, error) {
	p := plan{Replace: spec.Replace, Clean: !spec.KeepThink, Copy: spec.Copy, Pool: pool, From: a.Key, To: b.Key, Skips: map[string]int{}}
	if a.Key == b.Key {
		return p, errors.New(tr("Source and destination must differ", "源和目标相同"))
	}
	projects, e := os.ReadDir(pool)
	if e != nil {
		return p, e
	}
	logs := map[string]int{}
	locations := map[string]string{}
	copied := map[string]bool{}
	for _, d := range projects {
		if !d.IsDir() {
			continue
		}
		files, e := os.ReadDir(filepath.Join(pool, d.Name()))
		if e != nil {
			return p, e
		}
		for _, f := range files {
			if f.Type().IsRegular() && strings.HasSuffix(f.Name(), ".jsonl") {
				logs[strings.TrimSuffix(f.Name(), ".jsonl")]++
				locations[strings.TrimSuffix(f.Name(), ".jsonl")] = d.Name()
			}
		}
	}
	idx := newIndex(a.Key)
	seen := map[string]bool{}
	for _, name := range b.Files {
		data, e := read(r, b.Key+"/"+name)
		if e != nil {
			return p, e
		}
		var v struct {
			CliSessionID, ClaudeTgSourceID string
			IsArchived                     bool
		}
		if json.Unmarshal(data, &v) != nil {
			seen[name] = true
			p.Unreadable++
			continue
		}
		seen[name] = true
		seen[v.CliSessionID] = true
		if spec.Replace {
			idx.counts[v.CliSessionID]++
			idx.markers[name] = v.ClaudeTgSourceID
			if _, _, reason := convert(data, name); reason == "" && (!v.IsArchived || spec.IncludeArchived) {
				idx.live[name] = previous{Name: name, CLI: v.CliSessionID, Hash: hash(data)}
			}
		}
		copied[v.ClaudeTgSourceID] = true
	}
	if e := receiptCopies(r, b.Key, seen, copied, idx); e != nil {
		return p, e
	}
	for _, name := range a.Files {
		data, e := read(r, a.Key+"/"+name)
		if e != nil {
			return p, e
		}
		var meta struct {
			Title, Cwd string
			IsArchived bool
		}
		if json.Unmarshal(data, &meta) != nil {
			p.Skips[tr("unsupported record format", "记录格式不支持")]++
			continue
		}
		if meta.IsArchived && !spec.IncludeArchived {
			p.Skips[tr("archived", "已归档")]++
			continue
		}
		out, s, reason := convert(data, name)
		switch {
		case reason != "":
			p.Skips[reason]++
		case seen[name] || seen[s]:
			p.Skips[tr("duplicates or conflicts", "重复或冲突")]++
		case logs[s] != 1:
			p.Skips[tr("missing or ambiguous transcript", "本地对话文件缺失或不唯一")]++
		default:
			seen[s] = true
			p.Items = append(p.Items, entry{Archived: meta.IsArchived, Label: clean(meta.Title), Folder: clean(meta.Cwd), Turns: spec.turnLimit(), Clean: p.Clean, Name: name, Before: hash(data), After: hash(out), CLI: s, Project: locations[s], Active: activity(data)})
		}
	}
	if spec.Replace {
		idx.matchCopies(&p, copied, logs, locations)
	}
	spec.filter(&p, copied)
	if spec.Selected != nil {
		p.Items = selectedItems(p.Items, spec.Selected)
	}
	return p, nil
}

const state = ".claude-tg"

// Publish a complete file without replacing an existing destination.
func publish(r *os.Root, path string, data []byte) error {
	tmp := state + "/tmp-" + fmt.Sprint(time.Now().UnixNano())
	f, e := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer r.Remove(tmp)
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	return r.Link(tmp, path)
}
func check(r *os.Root, path, want string) error {
	b, e := read(r, path)
	if e != nil {
		return e
	}
	if hash(b) != want {
		return fmt.Errorf(tr("Stopped because the file changed: %s", "文件已变化，已停止 %s"), path)
	}
	return nil
}
func apply(r *os.Root, p plan) (err error) {
	if p.Copy || p.Clean {
		if e := prepareCopies(r, &p); e != nil {
			return e
		}
	}
	dir := state + "/" + time.Now().UTC().Format("20060102T150405.000000000")
	if e := r.Mkdir(dir, 0700); e != nil {
		return e
	}
	if p.Replace && p.replacements() > 0 {
		fmt.Println(tr("Backup folder:", "备份目录："), filepath.Join(r.Name(), dir, "previous"))
		if e := backupBatch(r, p, dir); e != nil {
			return e
		}
	}
	progress := consoleProgress(p)
	defer func() { progress.finish(err == nil && progress.count == progress.total) }()
	data, _ := json.Marshal(p)
	if e := publish(r, dir+"/plan.json", data); e != nil {
		return e
	}
	for _, x := range p.Items {
		src, dst, backup := p.From+"/"+x.Name, p.To+"/"+x.Name, dir+"/"+x.Name
		b, e := read(r, src)
		if e != nil {
			return e
		}
		if x.Old.Name != "" && p.Replace {
			if e = check(r, p.To+"/"+x.Old.Name, x.Old.Hash); e != nil {
				return e
			}
		}
		if p.Copy || p.Clean {
			if !p.Copy {
				if e = publish(r, backup, b); e != nil {
					return e
				}
			}
			if e = placeCopy(r, p, x, b, backup); e != nil {
				return e
			}
			if p.Replace && x.Old.Name != "" {
				if e = check(r, p.To+"/"+x.Target, x.After); e != nil {
					return e
				}
				if e = retirePrevious(r, p, x, backup); e != nil {
					return e
				}
			}
			if !p.Copy {
				if e = check(r, p.To+"/"+x.Target, x.After); e != nil {
					return e
				}
				if e = check(r, src, x.Before); e != nil {
					return e
				}
				if e = r.Remove(src); e != nil {
					return e
				}
			}
			progress.advance()
			continue
		}
		out, _, _ := convert(b, x.Name)
		if hash(b) != x.Before || hash(out) != x.After {
			return fmt.Errorf(tr("Source changed after preview: %s", "预览后源记录已变化 %s"), src)
		}
		if e = publish(r, backup, b); e != nil {
			return e
		}
		if e = publish(r, dst, out); e != nil {
			return e
		}
		// Only marked destinations belong to us. A collision must never be undone.
		if e = publish(r, backup+".placed", nil); e != nil {
			return e
		}
		if e = check(r, dst, x.After); e != nil {
			return e
		}
		if p.Replace && x.Old.Name != "" {
			if e = retirePrevious(r, p, x, backup); e != nil {
				return e
			}
		}
		if e = check(r, src, x.Before); e != nil {
			return e
		}
		if e = r.Remove(src); e != nil {
			return e
		}
		progress.advance()
	}
	return nil
}
func undo(r *os.Root) error {
	f, e := r.Open(state)
	if e != nil {
		return e
	}
	defer f.Close()
	list, e := f.ReadDir(-1)
	if e != nil {
		return e
	}
	dir := ""
	for _, d := range list {
		path := state + "/" + d.Name()
		if !d.IsDir() || path <= dir {
			continue
		}
		if _, e = r.Stat(path + "/plan.json"); e != nil {
			continue
		}
		if _, e = r.Stat(path + "/undone"); errors.Is(e, os.ErrNotExist) {
			dir = path
		}
	}
	if dir == "" {
		return errors.New(tr("Nothing to undo", "没有可撤销的迁移"))
	}
	data, e := read(r, dir+"/plan.json")
	if e != nil {
		return e
	}
	var p plan
	valid := func(k string) bool {
		parts := strings.Split(k, "/")
		return len(parts) == 2 && id.MatchString(parts[0]) && id.MatchString(parts[1])
	}
	if json.Unmarshal(data, &p) != nil || !valid(p.From) || !valid(p.To) || strings.EqualFold(p.From, p.To) {
		return errors.New(tr("Invalid backup manifest", "备份清单无效"))
	}
	for _, x := range p.Items {
		if !strings.HasSuffix(x.Name, ".json") || !local.MatchString(strings.TrimSuffix(x.Name, ".json")) {
			return errors.New(tr("Invalid record name", "记录名称无效"))
		}
		src, dst, backup := p.From+"/"+x.Name, p.To+"/"+x.Name, dir+"/"+x.Name
		if p.Copy {
			if e = undoCopy(r, p, x, backup); e != nil {
				return e
			}
			continue
		}
		if p.Clean {
			if !strings.HasSuffix(x.Target, ".json") || !local.MatchString(strings.TrimSuffix(x.Target, ".json")) || strings.EqualFold(x.Name, x.Target) {
				return errors.New(tr("Invalid clean destination", "清理模式目标无效"))
			}
			dst = p.To + "/" + x.Target
		}
		if _, e = r.Stat(backup + ".placed"); errors.Is(e, os.ErrNotExist) {
			continue
		} else if e != nil {
			return e
		}
		if e = check(r, backup, x.Before); e != nil {
			return e
		}
		if e = check(r, dst, x.After); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if e = check(r, src, x.Before); errors.Is(e, os.ErrNotExist) {
			b, e := read(r, backup)
			if e != nil {
				return e
			}
			if e = publish(r, src, b); e != nil {
				return e
			}
		} else if e != nil {
			return e
		}
		if e = check(r, src, x.Before); e != nil {
			return e
		}
		if p.Replace && x.Old.Name != "" {
			if e = restorePrevious(r, p, x, dir); e != nil {
				return e
			}
		}
		if e = check(r, dst, x.After); e == nil {
			if e = r.Remove(dst); e != nil {
				return e
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	return publish(r, dir+"/undone", nil)
}

func run() error {
	args := []string{}
	chinese = false
	for _, a := range os.Args[1:] {
		if a == "--zh" {
			chinese = true
		} else {
			args = append(args, a)
		}
	}
	wizard := len(args) == 0
	implicit := len(args) > 0 && strings.HasPrefix(args[0], "-")

	cmd := "move"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = args[0]
		args = args[1:]
	}
	fs := flag.NewFlagSet("claude-tg", flag.ContinueOnError)
	root := fs.String("root", "", tr("Session root", "claude-code-sessions 目录"))
	home, _ := os.UserHomeDir()
	pool := fs.String("projects", filepath.Join(home, ".claude", "projects"), tr("Projects folder", "本地对话目录"))
	from := fs.String("from", "", tr("Source ID", "源编号或 UUID"))
	to := fs.String("to", "", tr("Destination ID", "目标编号或 UUID"))
	turns := fs.Int("turns", defaultTurns, tr("Recent turns per clean session", "每条会话保留的最近轮数"))
	keep := fs.Bool("keep-think", false, tr("Preserve original thinking blocks", "保留原推理块"))
	cleanMode := fs.Bool("clean", false, tr("Text only (default)", "仅对话文字（默认）"))
	replace := fs.Bool("replace", false, tr("Replace verified copies", "替换已有副本"))
	copyMode := fs.Bool("copy", false, tr("Keep originals", "独立复制，保留源记录。未指定范围时最多复制最新 10 条"))
	days := fs.Int("days", 0, tr("Activity in the last N days", "仅选择过去 N × 24 小时内活动的会话"))
	limit := fs.Int("limit", 0, tr("Latest N sessions", "仅选择最新 N 条会话"))
	dry := fs.Bool("dry-run", false, tr("Preview only", "只预览"))
	yes := fs.Bool("yes", false, tr("Skip confirmation", "确认已完全退出 Claude Desktop 和 CLI，执行迁移或撤销"))
	includeArchived := fs.Bool("include-archived", false, tr("Include archived sessions", "包含已归档的会话"))
	details := fs.Bool("all", false, tr("Show details", "显示空目录、完整 UUID 和数据路径"))
	ver := fs.Bool("version", false, tr("Show version", "显示版本"))
	fs.Usage = usage
	fs.SetOutput(io.Discard)
	if cmd == "help" {
		fs.Usage()
		return nil
	}
	if e := fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return nil
		}
		if chinese {
			return errors.New("参数无效，请运行 claude-tg --zh --help 查看用法")
		}
		return e
	}
	if implicit && fs.NArg() == 0 {
		wizard = true
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "include-archived" && f.Name != "root" && f.Name != "projects" && f.Name != "all" && f.Name != "turns" && f.Name != "keep-think" && f.Name != "clean" {
				wizard = false
			}
		})
	}
	if *ver {
		fmt.Println("claude-tg", version)
		return nil
	}
	if cmd == "name" && fs.NArg() != 2 {
		return errors.New(tr("Usage: claude-tg name ID LABEL", "用法：claude-tg name 编号 备注"))
	}
	if (cmd != "name" && fs.NArg() != 0) || (cmd != "name" && cmd != "accounts" && cmd != "move" && cmd != "undo") || (*dry && *yes) || (cmd == "undo" && (*dry || *from != "" || *to != "")) {
		return errors.New(tr("Invalid arguments. See claude-tg --help", "参数无效，请查看 claude-tg --help"))
	}

	if *replace && cmd != "move" {
		return errors.New(tr("Use --replace only for transfers", "--replace 仅适用于迁移"))
	}
	if *turns < 1 {
		return errors.New(tr("--turns requires a positive integer", "--turns 需要正整数"))
	}
	invalid := *keep && *cleanMode
	if invalid {
		return errors.New(tr("Choose either --clean or --keep-think", "--clean 与 --keep-think 不能同时使用"))
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "turns" && (*keep || cmd != "move") {
			invalid = true
		}
		if f.Name == "days" && *days <= 0 || f.Name == "limit" && *limit <= 0 || cmd != "move" && (f.Name == "keep-think" || f.Name == "clean" || f.Name == "copy" || f.Name == "days" || f.Name == "limit") {
			invalid = true
		}
	})
	if invalid {
		return errors.New(tr("Use --turns only with clean transfers. Use positive --days and --limit for transfers only.", "--turns 仅用于 clean 迁移，--days 和 --limit 仅用于迁移并需要正整数"))
	}
	spec, err := options(*copyMode || *replace, *days, *limit, time.Now())
	if *replace {
		spec.Copy = true
		spec.Replace = true
	}
	spec.KeepThink = *keep
	spec.Turns = *turns
	spec.IncludeArchived = *includeArchived
	if err != nil {
		return err
	}
	action := tr("Move", "移动")
	if spec.Copy {
		action = tr("Copy", "复制")
	}
	var e error
	if *root == "" {
		*root, e = discover()
		if e != nil {
			return e
		}
	}
	r, e := os.OpenRoot(*root)
	if e != nil {
		return e
	}
	defer r.Close()
	if *details {
		fmt.Println(*root)
	}
	var p plan
	if cmd != "undo" {
		all, e := accounts(*root)
		if e != nil {
			return e
		}

		config, _ := os.UserConfigDir()
		if cmd == "name" {
			a, e := pick(all, fs.Arg(0))
			if e != nil {
				return e
			}
			if e = setLabel(config, a.Key, fs.Arg(1)); e != nil {
				return e
			}
			fmt.Println(tr("Local label updated.", "已更新本机备注。"))
		}
		people := identitiesFor(home, *root, config, all)
		info, err := os.Stdout.Stat()
		if !wizard || !interactive() {
			people.show(all, *details, err == nil && info.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == "")
		}
		if cmd == "name" {
			return nil
		}
		if cmd == "accounts" {
			return nil
		}
		if wizard {
			launch := guide
			if interactive() {
				launch = terminalGuide
			}
			p, spec, e = launch(r, all, people, *pool, *details, *keep, *turns, *includeArchived)
			if errors.Is(e, cancelled) {
				fmt.Println(tr("Cancelled.", "已取消"))
				return nil
			}
			if e != nil {
				return e
			}
		} else {
			if *yes && (*from == "" || *to == "") {
				return errors.New(tr("Specify both --from and --to with --yes", "--yes 需要明确 --from 和 --to"))
			}
			if *from == "" {
				*from, e = accountPrompt(all, people, *details, "")
				if e != nil {
					return e
				}
			}
			a, e := pick(all, *from)
			if e != nil {
				return e
			}
			if *to == "" {
				*to, e = accountPrompt(all, people, *details, a.Key)
				if e != nil {
					return e
				}
			}
			b, e := pick(all, *to)
			if e != nil {
				return e
			}
			p, e = selectPlan(r, a, b, *pool, spec)
			if e != nil {
				return e
			}
			num := func(k string) int {
				for i, v := range all {
					if v.Key == k {
						return i + 1
					}
				}
				return 0
			}
			fmt.Printf(tr("\nFrom [%d] %s\nTo   [%d] %s\n", "\n来源账号 [%d] %s\n接收账号 [%d] %s\n"), num(p.From), people.describe(p.From), num(p.To), people.describe(p.To))
			spec.describe(p)
			if spec.Replace {
				describeReplacement(p)
			} else if spec.Copy {
				fmt.Println(tr("Independent copy. Originals stay in place.", "独立复制，原账号保留全部会话。"))
			} else {
				fmt.Println(tr("Moved records will be removed from the source.", "移动成功后会移除源账号中的对应记录。"))
			}
			fmt.Printf(tr("%s %d sessions\n", "可%s %d 条会话\n"), action, len(p.Items))
			if *dry {
				fmt.Println(tr("Preview only. No sessions were changed.", "仅预览，未修改任何会话。"))
			}
			if p.Unreadable > 0 {
				fmt.Printf(tr("Unreadable destination records (filename checks only): %d\n", "目标有 %d 条不可解析，保留原文件，仅按文件名检查这些记录的冲突。\n"), p.Unreadable)
			}
			for k, n := range p.Skips {
				fmt.Printf(tr("Skipped %d · %s\n", "跳过 %d 条 · %s\n"), n, k)
			}
			if len(b.Files) == 0 {
				fmt.Println(tr("Warning: verify the empty destination folder belongs to this account.", "注意：空目录可能是切换账号时产生的无效组合，请核对目标。"))
			}
			if *dry || len(p.Items) == 0 {
				return nil
			}
		}
	} else {
		fmt.Println(tr("Undo last batch. For copies only sidebar entries are removed.", "撤销最近一次移动或复制（复制仅撤回侧边栏记录）"))
	}
	if (cmd == "undo" || !wizard) && !*yes && !confirmChoice(tr("Quit Desktop and CLI, verify sharing permissions and type YES to confirm > ", "请完全退出 Claude Desktop 和 CLI，核对账号及数据共享权限，输入 YES 确认 > ")) {
		fmt.Println(tr("Cancelled.", "已取消"))
		return nil
	}
	if e = r.MkdirAll(state, 0700); e != nil {
		return e
	}
	if cmd == "undo" {
		if e = r.Mkdir(state+"/lock", 0700); e != nil {
			return fmt.Errorf(tr("Cannot acquire transfer lock: %w", "无法获取迁移锁 %w"), e)
		}
		defer r.Remove(state + "/lock")
		e = undo(r)
	} else {
		e = transfer(r, p, spec, *yes)
		if errors.Is(e, cancelled) {
			fmt.Println(tr("Cancelled.", "已取消"))
			return nil
		}
	}
	if e != nil {
		return e
	}
	fmt.Println(tr("Done. Reopen Claude Desktop. Backups:", "完成，请重新打开 Claude Desktop。备份位于"), filepath.Join(*root, state))
	return nil
}
func main() {
	if e := run(); e != nil {
		if errors.Is(e, cancelled) {
			fmt.Println(tr("Cancelled.", "已取消"))
			return
		}
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
