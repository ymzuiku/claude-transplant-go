package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type changes struct{ added, removed, updated int }

// Compare the approved records by identity. Ordering and statistics about
// skipped records do not change what will be written.
func comparePlans(old, next plan) changes {
	prior := make(map[string]entry, len(old.Items))
	for _, x := range old.Items {
		prior[x.Name] = x
	}
	var c changes
	for _, x := range next.Items {
		prev, ok := prior[x.Name]
		if !ok {
			c.added++
		} else if prev != x {
			c.updated++
		}
		delete(prior, x.Name)
	}
	c.removed = len(prior)
	return c
}

func transfer(r *os.Root, approved plan, spec selection, automatic bool) error {
	for {
		if e := r.Mkdir(state+"/lock", 0700); e != nil {
			return fmt.Errorf(tr("Cannot acquire transfer lock: %w", "无法获取迁移锁 %w"), e)
		}
		fresh, all, applied, err := checkAndApply(r, approved, spec)
		unlockErr := r.Remove(state + "/lock")
		if err != nil || unlockErr != nil {
			return errors.Join(err, unlockErr)
		}
		if applied {
			return nil
		}

		diff := comparePlans(approved, fresh)
		fmt.Printf(tr("\nPreview changed. No sessions written. Added %d, removed %d, updated %d.\n", "\n预览已变化，尚未写入会话。新增 %d 条，移出范围 %d 条，记录更新 %d 条。\n"), diff.added, diff.removed, diff.updated)
		if approved.Unreadable != fresh.Unreadable {
			fmt.Printf(tr("Unreadable destination records: %d → %d\n", "目标无法解析的记录：%d → %d 条\n"), approved.Unreadable, fresh.Unreadable)
		}
		if automatic {
			return errors.New(tr("Preview changed. Review the transfer without --yes.", "预览发生变化，请去掉 --yes 后核对。"))
		}
		if len(fresh.Items) == 0 {
			fmt.Println(tr("No eligible sessions remain.", "当前没有可操作的会话。"))
			return cancelled
		}
		home, _ := os.UserHomeDir()
		config, _ := os.UserConfigDir()
		people := identitiesFor(home, r.Name(), config, all)
		number := func(key string) int {
			for i, a := range all {
				if a.Key == key {
					return i + 1
				}
			}
			return 0
		}
		fmt.Printf(tr("From [%d] %s\nTo   [%d] %s\n", "来源 [%d] %s\n接收 [%d] %s\n"), number(fresh.From), people.describe(fresh.From), number(fresh.To), people.describe(fresh.To))
		if err := showPreview(r, fresh, spec); err != nil {
			return err
		}
		if strings.TrimSpace(ask(tr("Quit Claude Desktop and CLI. Type YES to confirm this new preview or Enter to cancel > ", "请退出 Claude 桌面版和命令行。输入 YES 确认新预览，回车取消 > "))) != "YES" {
			return cancelled
		}
		approved = fresh
	}
}

// Caller holds the transfer lock. Release it before waiting for user input.
func checkAndApply(r *os.Root, p plan, spec selection) (plan, []account, bool, error) {
	fmt.Fprintln(os.Stderr, tr("Checking selected sessions…", "正在核对选中的会话…"))
	current, err := accounts(r.Name())
	if err != nil {
		return plan{}, nil, false, err
	}
	a, err := pick(current, p.From)
	if err != nil {
		return plan{}, nil, false, err
	}
	b, err := pick(current, p.To)
	if err != nil {
		return plan{}, nil, false, err
	}
	fresh, err := selectPlan(r, a, b, p.Pool, spec)
	if err != nil {
		return plan{}, nil, false, err
	}
	if comparePlans(p, fresh) != (changes{}) || fresh.Unreadable != p.Unreadable || fresh.Replace != p.Replace || fresh.Copy != p.Copy {
		return fresh, current, false, nil
	}
	return fresh, current, true, apply(r, fresh)
}
