package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

func (s selection) turnLimit() int {
	if s.Turns <= 0 {
		return defaultTurns
	}
	return s.Turns
}

type selection struct {
	IncludeArchived bool
	Selected        map[string]string
	Manual          bool
	Replace         bool
	Turns           int
	KeepThink       bool
	Copy            bool
	Since           int64
	Limit           int
}

func options(copyMode bool, days, limit int, now time.Time) (selection, error) {
	s := selection{Copy: copyMode, Limit: limit}
	if days < 0 || days > 100000 || limit < 0 {
		return s, errors.New(tr("Use positive counts, up to 100000 days", "天数和条数必须为正整数，天数最多 100000"))
	}
	if days > 0 {
		s.Since = now.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	}
	if s.Copy && days == 0 && limit == 0 {
		s.Limit = 10
	}
	return s, nil
}

func activity(b []byte) int64 {
	var v struct{ LastActivityAt, CreatedAt json.RawMessage }
	if json.Unmarshal(b, &v) != nil {
		return 0
	}
	for _, raw := range []json.RawMessage{v.LastActivityAt, v.CreatedAt} {
		text := strings.Trim(string(raw), "\"")
		var n float64
		if json.Unmarshal([]byte(text), &n) == nil && n > 0 {
			if n < 1e11 {
				n *= 1000
			}
			return int64(n)
		}
		if t, e := time.Parse(time.RFC3339Nano, text); e == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func (s selection) filter(p *plan, copied map[string]bool) {

	sort.SliceStable(p.Items, func(i, j int) bool { return p.Items[i].Active > p.Items[j].Active })
	kept := p.Items[:0]
	selected := 0
	for i, x := range p.Items {
		if x.Active > 0 && (s.Replace || !copied[x.CLI]) {
			if p.latest == 0 {
				p.latest = x.Active
			}
			if i < 5 {
				p.quick = true
			}
		}
		if (s.Since != 0 || s.Limit != 0) && (x.Active <= 0 || x.Active < s.Since) || s.Limit > 0 && selected >= s.Limit {
			p.Excluded++
			continue
		}
		selected++
		if !s.Replace && copied[x.CLI] {
			p.Skips[tr("already copied", "目标已有副本")]++
			continue
		}
		kept = append(kept, x)
	}
	p.Items = kept
}

func (s selection) describe(p plan) {
	s.describeMode()
	if s.IncludeArchived {
		fmt.Println(tr("Including archived sessions", "包含已归档会话"))
	}
	if !s.Replace {
		fmt.Println(tr("Existing copies: skip", "已有会话：跳过"))
	}
	if s.Since != 0 {
		fmt.Printf(tr("Active since %s\n", "活动时间从 %s 起\n"), time.UnixMilli(s.Since).Format("2006-01-02 15:04 MST"))
	}
	if s.Limit > 0 {
		fmt.Printf(tr("Latest %d sessions at most\n", "最多选取最近 %d 条\n"), s.Limit)
	}
	if p.Excluded > 0 {
		fmt.Printf(tr("Outside the filter: %d\n", "筛选范围外 %d 条\n"), p.Excluded)
	}
	if len(p.Items) > 0 && (s.Since != 0 || s.Limit > 0) {
		stamp := func(i int) string { return time.UnixMilli(p.Items[i].Active).Format("2006-01-02 15:04") }
		fmt.Printf(tr("Activity: %s to %s\n", "选中会话的活动时间：%s 至 %s\n"), stamp(len(p.Items)-1), stamp(0))
	}
}
