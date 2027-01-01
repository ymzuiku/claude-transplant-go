package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

func interactive() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

const (
	sourceStep = iota
	targetStep
	actionStep
	duplicateStep
	rangeStep
	reviewStep
)

type option struct {
	label, hint string
	id          int
}
type reviewData struct {
	p     plan
	lines []string
	err   error
}
type screen struct {
	include                               bool
	picker                                *sessionPicker
	picking                               bool
	root                                  *os.Root
	all                                   []account
	people                                identities
	pool                                  string
	details, keep                         bool
	turns, days, limit                    int
	step, src, dst, width, height, offset int
	pos                                   [6]int
	typed                                 string
	spec                                  selection
	review                                reviewData
	loading, approved, quitPending        bool
	single                                bool
	prompt                                string
	choices                               []option
}

func newScreen(r *os.Root, all []account, people identities, pool string, details, keep bool, turns int) *screen {
	m := &screen{root: r, all: all, people: people, pool: pool, details: details, keep: keep, turns: turns, days: 2, limit: 5, src: -1, dst: -1, width: 80, height: 24}
	if keep {
		m.pos[actionStep] = 1
	}
	return m
}

func (m *screen) accountsForStep() []option {
	var opts []option
	for i, a := range m.all {
		if m.step == targetStep && i == m.src {
			continue
		}
		if len(a.Files) == 0 && (!m.details || m.step == sourceStep) {
			continue
		}
		tag := fmt.Sprintf(tr("%d sessions", "%d 条会话"), len(a.Files))
		if a.Key == m.people.desktop {
			tag += tr("   ·   Desktop", "   ·   桌面版上次使用")
		}
		if a.Key == m.people.cli {
			tag += tr("   ·   CLI", "   ·   当前命令行")
		}
		if len(a.Files) == 0 {
			tag += tr("   ·   Verify empty folder", "   ·   请核实空目录")
		}
		opts = append(opts, option{fmt.Sprintf("[%d]  %s", i+1, m.people.describe(a.Key)), tag, i})
	}
	return opts
}
func (m *screen) actions() []option {
	move := tr("Clean text · remove source entries after verification", "普通文本 · 校验后移除源记录")
	if m.keep {
		move = tr("Full history · remove source entries after verification", "完整历史 · 校验后移除源记录")
	}
	return []option{
		{tr("Copy as plain text", "复制并且清理成普通文本"), fmt.Sprintf(tr("Latest %d turns · no thinking, tools or attachments", "最近 %d 轮 · 不含推理、工具记录和附件"), m.turns), 0},
		{tr("Copy", "复制"), tr("Full history and companion files · thinking may be unavailable", "完整历史及关联文件 · 跨组织可能无法使用原推理"), 1},
		{tr("Move", "移动"), move, 2},
	}
}
func (m *screen) rangeName() string {
	switch m.pos[rangeStep] {
	case 0:
		return fmt.Sprintf(tr("Last %d days", "最近 %d 天"), m.days)
	case 3:
		return tr("Manual selection", "手动多选")
	case 1:
		return fmt.Sprintf(tr("Latest %d sessions", "最新 %d 条"), m.limit)
	}
	return tr("All eligible sessions", "全部符合条件的会话")
}
func (m *screen) menu() (string, []option) {
	if m.single {
		return m.prompt, m.choices
	}
	switch m.step {
	case sourceStep:
		return tr("Where are the sessions now?", "从哪个账号读取会话？"), m.accountsForStep()
	case targetStep:
		return tr("Choose a destination", "复制或移动到哪个账号？"), m.accountsForStep()
	case actionStep:
		return tr("Choose an action", "选择操作"), m.actions()
	case duplicateStep:
		return tr("Existing sessions", "已有的会话怎么处理？"), []option{
			{tr("Skip existing copies", "跳过已有会话"), tr("Keep both sides unchanged for duplicates", "两边已有的会话保持原样"), 0},
			{tr("Back up and overwrite", "备份后覆盖"), tr("Verified copies only · destination edits are not merged", "仅覆盖核实过的副本 · 目标端新增内容不合并"), 1}}
	case rangeStep:
		return tr("Choose sessions", "选择会话范围"), []option{
			{fmt.Sprintf(tr("Last  ‹ %d ›  days", "最近  ‹ %d ›  天"), m.days), tr("Rolling 24-hour periods", "每一天按过去 24 小时计算"), 0},
			{fmt.Sprintf(tr("Latest  ‹ %d ›  sessions", "最新  ‹ %d ›  条"), m.limit), tr("Most recent eligible sessions first", "从最近活跃的会话开始"), 1},
			{tr("All eligible sessions", "全部符合条件的会话"), tr("No time or count limit", "不限时间和条数"), 2},
			{tr("Select sessions manually", "手动多选"), tr("Search and select individual sessions", "搜索标题或项目，逐条勾选"), 3}}
	}
	opts := []option{{tr("Change range", "重新选择范围"), "", 0}}
	if m.spec.Manual && m.picker != nil {
		opts[0].label = tr("Edit selection", "修改勾选")
	}
	if len(m.review.p.Items) > 0 {
		label := fmt.Sprintf(tr("Start copying %d sessions", "开始复制 %d 条"), len(m.review.p.Items))
		if !m.spec.Copy {
			label = fmt.Sprintf(tr("Move %d sessions and remove source entries", "移动 %d 条并移除源记录"), len(m.review.p.Items))
		}
		if m.review.p.replacements() > 0 {
			label += tr(" · overwrite", " · 包含覆盖")
		}
		opts = append(opts, option{label, "", 1})
	} else if m.review.p.quick {
		opts = append(opts, option{tr("Preview latest 5", "预览最新 5 条"), "", 2})
	}
	return tr("Review before applying", "核对预览"), opts
}

func (m *screen) Init() tea.Cmd { return nil }
func (m *screen) scan() tea.Cmd {
	m.step = reviewStep
	m.loading = true
	m.offset = 0
	m.pos[reviewStep] = 0
	m.review = reviewData{}
	m.picker = nil
	s := selection{IncludeArchived: m.include, Manual: m.pos[rangeStep] == 3, Copy: m.pos[actionStep] != 2, KeepThink: m.pos[actionStep] == 1 || m.pos[actionStep] == 2 && m.keep, Replace: m.pos[duplicateStep] == 1, Turns: m.turns}
	switch m.pos[rangeStep] {
	case 0:
		s.Since = time.Now().Add(-time.Duration(m.days) * 24 * time.Hour).UnixMilli()
	case 1:
		s.Limit = m.limit
	}
	m.spec = s
	a, b := m.all[m.src], m.all[m.dst]
	return func() tea.Msg {
		p, e := selectPlan(m.root, a, b, m.pool, s)
		res := reviewData{p: p, err: e}
		if e != nil {
			return res
		}
		for _, x := range p.Items {
			res.lines = append(res.lines, sessionLine(x))
		}
		if p.latest > 0 && len(p.Items) == 0 {
			res.lines = append(res.lines, tr("Latest activity: ", "最近活动：")+time.UnixMilli(p.latest).Format("2006-01-02 15:04"))
		}
		var skips []string
		for k, n := range p.Skips {
			skips = append(skips, fmt.Sprintf("· %d  %s", n, k))
		}
		sort.Strings(skips)
		if p.Excluded > 0 {
			skips = append(skips, fmt.Sprintf(tr("%d outside range", "范围外 %d 条"), p.Excluded))
		}
		res.lines = append(res.lines, skips...)
		return res
	}
}
func (m *screen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
	case reviewData:
		m.review = v
		m.loading = false
		if m.spec.Manual && len(v.p.Items) > 0 && v.err == nil {
			m.picker = newPicker(v)
			m.picking = true
		}
		if m.quitPending {
			return m, tea.Quit
		}
	case tea.PasteMsg:
		if m.picking && m.picker.searching {
			m.picker.appendQuery(v.Content)
			m.picker.cursor = 0
			m.picker.filter()
		}
	case tea.KeyPressMsg:
		k := v.String()
		if m.picking && m.height >= 14 && m.width >= 32 {
			return m.pickerKey(v)
		}
		if k == "ctrl+c" || k == "q" {
			if m.loading {
				m.quitPending = true
				return m, nil
			}
			return m, tea.Quit
		}
		if (m.height < 14 || m.width < 32) && k == "esc" {
			return m, tea.Quit
		}
		if m.loading || m.height < 14 || m.width < 32 {
			return m, nil
		}
		_, opts := m.menu()
		if len(opts) == 0 {
			return m, tea.Quit
		}
		i := &m.pos[m.step]
		if m.step == rangeStep && (k == "space" || k == " ") {
			m.include = !m.include
			return m, nil
		}
		if m.step == rangeStep && *i < 2 {
			value := &m.days
			if *i == 1 {
				value = &m.limit
			}
			switch {
			case k == "left" || k == "right":
				delta := 1
				if k == "left" {
					delta = -1
				}
				*value = max(1, min(100000, *value+delta))
				m.typed = ""
				return m, nil
			case len(k) == 1 && k[0] >= '0' && k[0] <= '9':
				if len(m.typed) < 6 {
					m.typed += k
				}
				n, _ := strconv.Atoi(m.typed)
				*value = max(1, min(n, 100000))
				return m, nil
			case k == "backspace":
				if len(m.typed) > 0 {
					m.typed = m.typed[:len(m.typed)-1]
				} else {
					m.typed = strconv.Itoa(*value / 10)
				}
				n, _ := strconv.Atoi(m.typed)
				*value = max(1, n)
				return m, nil
			}
		}
		m.typed = ""
		switch k {
		case "esc", "backspace":
			if m.single || m.step == 0 {
				return m, tea.Quit
			}
			if m.step == reviewStep && m.spec.Manual && m.picker != nil {
				m.picking = true
				return m, nil
			}
			m.step--
		case "up", "k":
			*i = (*i + len(opts) - 1) % len(opts)
		case "down", "j", "tab":
			*i = (*i + 1) % len(opts)
		case "pgdown", "right", "pgup", "left":
			if m.step == reviewStep {
				d := m.pageSize()
				if k == "pgup" || k == "left" {
					d = -d
				}
				if d < 0 || m.offset+d < len(m.review.lines) {
					m.offset = max(0, m.offset+d)
				}
			}
		case "enter":
			if m.single {
				m.approved = true
				return m, tea.Quit
			}
			switch m.step {
			case sourceStep:
				if m.src != opts[*i].id {
					m.pos[targetStep] = 0
					m.dst = -1
				}
				m.src = opts[*i].id
				m.step++
			case targetStep:
				m.dst = opts[*i].id
				m.step++
			case actionStep, duplicateStep:
				m.step++
			case rangeStep:
				return m, m.scan()
			case reviewStep:
				switch opts[*i].id {
				case 0:
					if m.spec.Manual && m.picker != nil {
						m.picking = true
						return m, nil
					}
					m.step = rangeStep
				case 2:
					m.pos[rangeStep] = 1
					m.limit = 5
					return m, m.scan()
				case 1:
					m.approved = true
					return m, tea.Quit
				}
			}
		}
	}
	return m, nil
}

func (m *screen) pageSize() int { return min(10, max(1, m.height-17)) }
func (m *screen) View() tea.View {
	if m.picking && m.width >= 32 && m.height >= 14 {
		return m.pickerView()
	}
	width := max(10, min(m.width-4, 88))
	accent := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#28BCA0"))
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	warn := lipgloss.NewStyle().Foreground(lipgloss.Color("#E39B41"))
	bold := lipgloss.NewStyle().Bold(true)
	var lines []string
	line := func(s string) { lines = append(lines, "  "+ansi.Truncate(s, width, "…")) }
	title, opts := m.menu()
	compact := m.height < 21
	header := "claude-tg"
	if !m.single {
		header += "   " + strings.Repeat("● ", m.step+1) + strings.Repeat("○ ", 5-m.step)
	}
	line(accent.Render(header))
	if !m.single && m.step > 0 {
		short := func(i int) string {
			return fmt.Sprintf("[%d] %s", i+1, strings.Split(m.people.describe(m.all[i].Key), "  ·")[0])
		}
		route := ansi.Truncate(short(m.src), max(5, width/2-3), "…") + "  →  "
		if m.step > 1 {
			route += short(m.dst)
		}
		line(muted.Render(route))
		if m.step > actionStep {
			label := []string{tr("Plain text", "普通文本复制"), tr("Full copy", "完整复制"), tr("Move · clean", "移动 · 普通文本")}[m.pos[actionStep]]
			if m.pos[actionStep] == 2 && m.keep {
				label = tr("Move · full", "移动 · 完整历史")
			}
			if m.step > duplicateStep {
				if m.pos[duplicateStep] == 1 {
					label += tr(" · overwrite", " · 备份后覆盖")
				} else {
					label += tr(" · skip duplicates", " · 跳过已有")
				}
			}
			if m.step > rangeStep {
				label += " · " + m.rangeName()
			}
			line(label)
		}
	}
	if m.height >= 17 {
		line(muted.Render(strings.Repeat("─", width)))
	}
	line(bold.Render(title))
	if m.loading {
		if m.quitPending {
			line(tr("Cancelling…", "正在取消…"))
		} else {
			line(tr("Checking sessions…", "正在核对会话…"))
		}
	} else {
		if m.step == reviewStep {
			p := m.review.p
			if m.review.err != nil {
				line(warn.Render(m.review.err.Error()))
			} else {
				count := len(p.Items)
				if count == 0 {
					line(warn.Render(tr("No matches. Nothing changed.", "没有符合条件的会话，未做更改。")))
				} else {
					line(accent.Render(fmt.Sprintf(tr("%d selected   ·   %d new   ·   %d overwrite", "已选 %d 条   ·   新增 %d 条   ·   覆盖 %d 条"), count, count-p.replacements(), p.replacements())))
				}
				if p.replacements() > 0 {
					line(warn.Render(tr("Existing copies will be backed up. Destination edits will not merge.", "先备份再覆盖，目标端新增内容不会合并。")))
				}
				if p.Unreadable > 0 {
					line(warn.Render(fmt.Sprintf(tr("%d unreadable destination records · filename checks only", "目标有 %d 条记录无法解析，仅按文件名检查"), p.Unreadable)))
				}
				end := min(len(m.review.lines), m.offset+m.pageSize())
				for _, s := range m.review.lines[m.offset:end] {
					line(muted.Render(s))
				}
				if end < len(m.review.lines) || m.offset > 0 {
					line(muted.Render(fmt.Sprintf(tr("← →  Browse   %d–%d / %d", "← →  翻页   %d–%d / %d"), m.offset+1, end, len(m.review.lines))))
				}
				line(warn.Render(tr("Quit Desktop and CLI first. Verify sharing permissions.", "请先退出 Claude 桌面版和命令行，确认目标账号有权访问。")))
			}
		}
		if !compact {
			line("")
		}
		cursor := m.pos[m.step]
		rows := max(1, (m.height-len(lines)-3)/2)
		if m.step >= actionStep || m.single && len(opts) <= 2 {
			rows = len(opts)
		}
		first := max(0, min(cursor-rows/2, len(opts)-rows))
		for j := first; j < min(len(opts), first+rows); j++ {
			opt := opts[j]
			if j == cursor {
				line(accent.Render("❯ " + opt.label))
			} else {
				line("  " + opt.label)
			}
			if opt.hint != "" && (!compact || j == cursor || m.step < actionStep) {
				line(muted.Render("  " + opt.hint))
			}
		}
	}
	if !compact {
		line("")
	}
	if m.step == rangeStep && !m.single {
		check := "[ ]"
		if m.include {
			check = "[✓]"
		}
		line(bold.Render(check + tr(" Include archived  ·  Space", " 包含已归档的会话  ·  空格切换")))
	}
	if m.step == rangeStep && !m.single && m.pos[rangeStep] < 2 {
		line(muted.Render(tr("← → adjust   ·   type a number", "← → 调整   ·   也可直接输入数字")))
	}
	footer := tr("↑ ↓ select   Enter confirm   Esc back   q quit", "↑ ↓ 选择   Enter 确认   Esc 返回   q 退出")
	if m.single {
		footer = tr("↑ ↓ select   Enter confirm   Esc cancel", "↑ ↓ 选择   Enter 确认   Esc 取消")
	}
	line(muted.Render(footer))
	if m.height < 14 || m.width < 32 {
		lines = []string{tr("Enlarge terminal · q quits", "请放大窗口 · q 退出")}
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = !m.single
	return v
}

func runScreen(m *screen) error {
	_, err := tea.NewProgram(m).Run()
	if err != nil {
		return err
	}
	if !m.approved {
		return cancelled
	}
	return nil
}
func terminalGuide(r *os.Root, all []account, people identities, pool string, details, keep bool, turns int, include bool) (plan, selection, error) {
	m := newScreen(r, all, people, pool, details, keep, turns)
	m.include = include
	opts := m.accountsForStep()
	if len(opts) == 0 || len(opts) < 2 && !details || len(all) < 2 {
		return plan{}, selection{}, errors.New(tr("Create sessions in both accounts or use --all.", "请先在两个账号中创建会话，或使用 --all 查看空目录。"))
	}
	err := runScreen(m)
	if err == nil {
		fmt.Printf(tr("From [%d] → [%d] · %d sessions\n", "来源 [%d] → 接收 [%d] · %d 条会话\n"), m.src+1, m.dst+1, len(m.review.p.Items))
		m.spec.describeMode()
		if m.spec.Replace {
			describeReplacement(m.review.p)
		}
	}
	return m.review.p, m.spec, err
}
func confirmChoice(prompt string) bool {
	if !interactive() {
		return ask(prompt) == "YES"
	}
	m := &screen{single: true, width: 80, height: 18, prompt: tr("Quit Claude and confirm the operation above", "请退出 Claude 并核对以上操作"), choices: []option{{tr("Cancel", "取消"), "", 0}, {tr("Confirm and apply", "确认执行"), "", 1}}}
	return runScreen(m) == nil && m.pos[0] == 1
}

func accountPrompt(all []account, people identities, details bool, source string) (string, error) {
	title := tr("Source account", "来源账号")
	if source != "" {
		title = tr("Destination account", "接收账号")
	}
	if !interactive() {
		return ask(title + " > "), nil
	}
	m := newScreen(nil, all, people, "", details, false, defaultTurns)
	if source != "" {
		m.step = targetStep
		for i, a := range all {
			if a.Key == source {
				m.src = i
			}
		}
	}
	m.choices = m.accountsForStep()
	m.single = true
	m.step = 0
	m.prompt = title
	if len(m.choices) == 0 {
		return "", errors.New(tr("No available account", "没有可选账号"))
	}
	if err := runScreen(m); err != nil {
		return "", err
	}
	return all[m.choices[m.pos[0]].id].Key, nil
}
