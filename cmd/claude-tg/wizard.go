package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

var chinese bool

func tr(en, zh string) string {
	if chinese {
		return zh
	}
	return en
}

func usage() {
	fmt.Println(tr(`claude-tg  |  Local Claude Code sessions

  claude-tg                   Interactive guide in English
  claude-tg --zh              Interactive guide in Chinese
  claude-tg accounts [--all]  List accounts, optionally including empty folders and IDs
  claude-tg name ID LABEL     Set a local label (use - to remove)
  claude-tg move [options]    Move sessions, or use --copy to keep the originals
  claude-tg undo              Undo the last batch (copies keep their transcript files)

Transfer options
  --from ID --to ID           Account numbers or UUIDs
  --copy                      Copy with independent IDs (latest 10 if no filter)
  --replace                   Copy new sessions and overwrite verified copies after backup
  --clean                     Text only, with new session IDs (default)
  --turns N                   Last N turns per clean session (default 3, 48,000 text bytes max)
  --keep-think                Preserve thinking and original history format
  --include-archived          Include archived sessions (skipped by default)
  --days N                    Last N × 24 hours of activity
  --limit N                   Latest N eligible sessions, optionally within --days
  --dry-run                   Preview only
  --yes                       Skip confirmation for non-interactive operations

General options
  --zh                        Use Chinese, including --zh --help
  --root PATH                 Directory containing claude-code-sessions data
  --projects PATH             Path to Claude Code projects
  --help, -h                  Show this help
  --version                   Print version

Use ↑ ↓ to select, Enter to confirm, Esc to go back, and ← → to adjust the range.
The guide defaults to copying the last 2 days. A direct move without filters moves all eligible sessions.
  claude-tg --from 1 --to 4 --copy --days 2 --dry-run`,
		`claude-tg  |  Claude Code 本地会话

  claude-tg                   英文交互向导
  claude-tg --zh              中文交互向导
  claude-tg accounts [--all]  查看账号，加 --all 显示空目录和完整编号
  claude-tg name 编号 备注    设置本机备注，使用 - 删除备注
  claude-tg move [选项]       移动会话，加 --copy 保留原会话
  claude-tg undo              撤销上次操作，复制的对话文件会保留

迁移选项
  --from 编号 --to 编号       来源和接收账号，可用 UUID
  --copy                      独立复制，命令行未指定范围时默认最新 10 条
  --replace                   复制新会话，并在备份后覆盖已有副本
  --clean                     仅迁移对话文字，生成新会话 ID（默认）
  --turns N                   clean 每条会话最近 N 轮（默认 3，正文最多 48,000 字节）
  --keep-think                保留推理块和原历史格式
  --include-archived          包含已归档的会话（默认跳过）
  --days N                    过去 N × 24 小时内有活动的会话
  --limit N                   最新 N 条，可与 --days 组合
  --dry-run                   仅预览
  --yes                       非交互操作跳过确认

通用选项
  --zh                        使用中文，可与 --help 组合
  --root 路径                 指定 claude-code-sessions 目录
  --projects 路径             指定 Claude Code 的 projects 目录
  --help, -h                  显示帮助
  --version                   显示版本

↑ ↓ 选择，Enter 确认，Esc 返回，← → 调整范围。
向导默认复制最近 2 天。直接执行移动命令且未指定范围时会移动全部符合条件的会话。
  claude-tg --zh --from 1 --to 4 --copy --days 2 --dry-run`))
}

var cancelled = errors.New("cancelled")

func answer(prompt, defaultValue string) (string, error) {
	fmt.Print(prompt)
	if !input.Scan() {
		return "", cancelled
	}
	s := strings.TrimSpace(input.Text())
	if strings.EqualFold(s, "q") {
		return "", cancelled
	}
	if s == "" {
		return defaultValue, nil
	}
	return s, nil
}

func number(prompt string, def, max int) (int, error) {
	for {
		v, err := answer(prompt, strconv.Itoa(def))
		if err != nil {
			return 0, err
		}
		n, e := strconv.Atoi(v)
		if e == nil && n > 0 && n <= max {
			return n, nil
		}
		fmt.Printf(tr("Enter a number from 1 to %d.\n", "请输入 1 到 %d 之间的数字。\n"), max)
	}
}

func chooseScope(copyMode bool, now time.Time) (selection, error) {
	fmt.Println(tr(`
3/4  Which sessions?
  1  Recent days (default: 2 days)
  2  All eligible sessions
  3  Latest N sessions
  4  Select sessions manually`, `
3/4  选择会话范围
  1  按天数（默认最近 2 天）
  2  全部符合条件的会话
  3  最新若干条
  4  手动多选`))
	mode, e := number(tr("Range [1] > ", "选择范围 [1] > "), 1, 4)
	if e != nil {
		return selection{}, e
	}
	switch mode {
	case 4:
		return selection{Copy: copyMode, Manual: true}, nil
	case 1:
		days, e := number(tr("Days [2] > ", "最近几天 [2] > "), 2, 100000)
		if e != nil {
			return selection{}, e
		}
		return options(copyMode, days, 0, now)
	case 2:
		return selection{Copy: copyMode}, nil
	default:
		limit, e := number(tr("How many [5] > ", "最新几条 [5] > "), 5, 1000000)
		if e != nil {
			return selection{}, e
		}
		return options(copyMode, 0, limit, now)
	}
}

func guide(r *os.Root, all []account, people identities, pool string, details bool, keep bool, turns int, include bool) (plan, selection, error) {
	var p plan
	var spec selection
	visible, nonempty := 0, 0
	for _, a := range all {
		if len(a.Files) > 0 {
			nonempty++
		}
		if details || len(a.Files) > 0 {
			visible++
		}
	}
	if visible < 2 || nonempty == 0 {
		return p, spec, errors.New(tr("Create sessions in two Desktop accounts or use --all to show empty folders.", "请先在两个桌面版账号中创建会话，或使用 --all 显示空目录。"))
	}
	fmt.Println(tr("Quit Claude Desktop and CLI before previewing to avoid changes during confirmation.", "请在预览前退出 Claude 桌面版和命令行，以免确认时会话发生变化。"))
	fmt.Println(tr("\nPress Enter for a default, or q to quit.", "\n按回车使用默认值，输入 q 退出。"))
restart:
	for {
		fmt.Println(tr("\n1/4  Choose accounts", "\n1/4  选择账号"))
		choose := func(prompt string, exclude int) (int, error) {
			for {
				i, e := number(prompt, 0, len(all))
				if e != nil {
					return 0, e
				}
				if !details && len(all[i-1].Files) == 0 {
					fmt.Println(tr("Choose a listed account. Use --all for empty folders.", "请选择列表中的账号，使用 --all 可显示空目录。"))
					continue
				}
				if i == exclude {
					fmt.Println(tr("Choose a different account.", "请选择另一个账号。"))
					continue
				}
				if len(all[i-1].Files) == 0 && exclude == 0 {
					fmt.Println(tr("This account has no sessions.", "这个账号没有会话。"))
					continue
				}
				return i, nil
			}
		}
		src, e := choose(tr("From account > ", "来源账号编号 > "), 0)
		if e != nil {
			return p, spec, e
		}
		dst, e := choose(tr("To account > ", "接收账号编号 > "), src)
		if e != nil {
			return p, spec, e
		}
		a, b := all[src-1], all[dst-1]
		fmt.Println(tr("\n2/4  Choose action\n  1  Copy as plain text\n  2  Copy full history\n  3  Move", "\n2/4  选择操作\n  1  复制并且清理成普通文本\n  2  复制\n  3  移动"))
		defaultAction := 1
		if keep {
			defaultAction = 2
		}
		action, e := number(fmt.Sprintf(tr("Action [%d] > ", "选择操作 [%d] > "), defaultAction), defaultAction, 3)
		if e != nil {
			return p, spec, e
		}
		fmt.Println(tr("\nExisting copies\n  1  Skip\n  2  Back up and overwrite", "\n已有的会话怎么处理？\n  1  跳过\n  2  备份后覆盖"))
		conflict, e := number(tr("Choice [1] > ", "选择处理方式 [1] > "), 1, 2)
		if e != nil {
			return p, spec, e
		}
		quick := false
		for {
			if quick {
				spec = selection{Copy: action != 3, Limit: 5}
				quick = false
			} else {
				spec, e = chooseScope(action != 3, time.Now())
				if e != nil {
					return p, spec, e
				}
			}
			spec.Replace = conflict == 2
			spec.KeepThink = action == 2 || action == 3 && keep
			spec.Turns = turns
			spec.IncludeArchived = include
			p, e = selectPlan(r, a, b, pool, spec)
			if e != nil {
				return p, spec, e
			}
			if spec.Manual && len(p.Items) > 0 {
				spec.Selected, e = selectNumbers(p.Items)
				if e != nil {
					return p, spec, e
				}
				p.Items = selectedItems(p.Items, spec.Selected)
			}
			fmt.Println(tr("\n4/4  Preview", "\n4/4  确认预览"))
			fmt.Printf(tr("From [%d] %s\nTo   [%d] %s\n", "来源 [%d] %s\n接收 [%d] %s\n"), src, people.describe(a.Key), dst, people.describe(b.Key))
			if len(b.Files) == 0 {
				fmt.Println(tr("Warning: empty folders can be invalid account combinations. Verify the destination.", "注意：空目录可能是无效的账号组合，请核对接收账号。"))
			}
			if err := showPreview(r, p, spec); err != nil {
				return p, spec, err
			}
			if len(p.Items) == 0 {
				fmt.Println(tr("No matching sessions. Nothing was changed.", "没有符合条件的会话，未做任何更改。"))
				if p.latest > 0 {
					fmt.Printf(tr("Latest available activity: %s\n", "最近一条可用会话的活动时间：%s\n"), time.UnixMilli(p.latest).Format("2006-01-02 15:04 MST"))
				}
				for {
					prompt := tr("r: change range · b: restart · Enter: exit > ", "r 重选范围，b 重新开始，回车退出 > ")
					if p.quick {
						prompt = tr("5: preview latest 5 · ", "5 预览最新 5 条，") + prompt
					}
					key, err := answer(prompt, "")
					if err != nil || key == "" {
						return p, spec, cancelled
					}
					if key == "5" && p.quick {
						quick = true
						break
					}
					if key == "r" {
						break
					}
					if key == "b" {
						people.show(all, details, false)
						continue restart
					}
				}
				continue
			}
			fmt.Println(tr("Quit Claude Desktop and CLI first. Verify the destination has permission to access these sessions.", "请先退出 Claude 桌面版和命令行，确认接收账号有权访问这些会话。"))
			for {
				s, err := answer(tr("YES to apply · r to change range · b to restart · Enter to cancel > ", "输入 YES 执行，r 重选范围，b 重新开始，回车取消 > "), "")
				if err != nil || s == "" {
					return p, spec, cancelled
				}
				if s == "YES" {
					return p, spec, nil
				}
				if s == "r" {
					break
				}
				if s == "b" {
					people.show(all, details, false)
					continue restart
				}
			}
		}
	}
}

func showPreview(r *os.Root, p plan, spec selection) error {
	if spec.Manual {
		fmt.Println(tr("Manual selection", "手动多选"))
	} else if spec.Since == 0 && spec.Limit == 0 {
		fmt.Println(tr("Range: ALL eligible sessions", "范围：全部符合条件的会话"))
	}
	spec.describe(p)
	if spec.Replace {
		describeReplacement(p)
	}
	if spec.Copy {
		fmt.Printf(tr("Copy %d sessions. Originals stay in place.\n", "将复制 %d 条，原会话全部保留。\n"), len(p.Items))
	} else {
		fmt.Printf(tr("Move %d sessions. These will be removed from the source.\n", "将移动 %d 条，移除来源账号中的对应记录。\n"), len(p.Items))
	}
	if p.Unreadable > 0 {
		fmt.Printf(tr("Unreadable destination records (filename checks only): %d\n", "接收账号中有 %d 条记录无法解析，仅按文件名检查冲突。\n"), p.Unreadable)
	}
	for reason, n := range p.Skips {
		fmt.Printf(tr("Skipped %d · %s\n", "跳过 %d 条 · %s\n"), n, reason)
	}
	for i, x := range p.Items {
		if i == 5 {
			fmt.Printf(tr("  … and %d more\n", "  … 另有 %d 条\n"), len(p.Items)-5)
			break
		}
		data, err := read(r, p.From+"/"+x.Name)
		if err != nil {
			return err
		}
		var v struct{ Title string }
		json.Unmarshal(data, &v)
		title := []rune(clean(v.Title))
		if len(title) > 55 {
			title = append(title[:55], '…')
		}
		date := "—"
		if x.Active > 0 {
			date = time.UnixMilli(x.Active).Format("2006-01-02 15:04")
		}
		fmt.Printf("  %s  %s\n", date, string(title))
	}

	return nil
}
