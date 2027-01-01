package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func sessionLine(x entry) string {
	stamp := "—"
	if x.Active > 0 {
		stamp = time.UnixMilli(x.Active).Format("01-02 15:04")
	}
	if x.Archived {
		stamp += tr(" [archived]", " [归档]")
	}
	if x.Old.Name != "" {
		stamp += tr(" [overwrite]", " [覆盖]")
	}
	label := x.Label
	if label == "" {
		label = tr("Untitled", "无标题")
	}
	return stamp + "   " + label
}

type sessionPicker struct {
	data                    reviewData
	chosen                  map[string]string
	visible                 []int
	cursor                  int
	query                   string
	searching, onlySelected bool
	notice                  string
}

func newPicker(d reviewData) *sessionPicker {
	p := &sessionPicker{data: d, chosen: map[string]string{}}
	p.filter()
	return p
}

func (p *sessionPicker) appendQuery(text string) {
	if text != " " {
		text = clean(text)
	}
	for _, r := range text {
		if len(p.query)+utf8.RuneLen(r) > 256 {
			break
		}
		p.query += string(r)
	}
}

func (p *sessionPicker) filter() {
	p.visible = p.visible[:0]
	q := strings.ToLower(strings.TrimSpace(p.query))
	for i, x := range p.data.p.Items {
		if p.onlySelected && p.chosen[x.Name] != x.CLI {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(p.data.lines[i]+" "+x.Folder), q) {
			p.visible = append(p.visible, i)
		}
	}
	p.cursor = min(max(0, len(p.visible)-1), p.cursor)
}

func selectedItems(items []entry, chosen map[string]string) []entry {
	out := make([]entry, 0, len(chosen))
	for _, x := range items {
		if chosen[x.Name] == x.CLI {
			out = append(out, x)
		}
	}
	return out
}

func (m *screen) pickerKey(v tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := m.picker
	k := v.String()
	p.notice = ""
	if k == "ctrl+c" {
		return m, tea.Quit
	}
	if p.searching {
		switch k {
		case "esc":
			p.query = ""
			p.searching = false
		case "enter", "down":
			p.searching = false
		case "backspace":
			if p.query != "" {
				_, n := utf8.DecodeLastRuneInString(p.query)
				p.query = p.query[:len(p.query)-n]
			}
		case "ctrl+u":
			p.query = ""
		default:
			if k == "space" || k == " " {
				p.appendQuery(" ")
			} else {
				p.appendQuery(v.Text)
			}
		}
		p.cursor = 0
		p.filter()
		return m, nil
	}
	n := len(p.visible)
	switch k {
	case "q":
		return m, tea.Quit
	case "esc", "backspace":
		if p.query != "" || p.onlySelected {
			p.query = ""
			p.onlySelected = false
			p.filter()
			break
		}
		m.picking = false
		m.step = rangeStep
	case "/":
		p.searching = true
	case "tab":
		p.onlySelected = !p.onlySelected
		p.cursor = 0
		p.filter()
	case "up", "k":
		p.cursor--
	case "down", "j":
		p.cursor++
	case "pgup", "left":
		p.cursor -= m.height - 10
	case "pgdown", "right":
		p.cursor += m.height - 10
	case "home":
		p.cursor = 0
	case "end":
		p.cursor = n - 1
	case "space", " ":
		if n > 0 {
			x := p.data.p.Items[p.visible[p.cursor]]
			if p.chosen[x.Name] == x.CLI {
				delete(p.chosen, x.Name)
			} else {
				p.chosen[x.Name] = x.CLI
			}
			if p.onlySelected {
				p.filter()
				n = len(p.visible)
			}
		}
	case "enter":
		if len(p.chosen) == 0 {
			p.notice = tr("Press Space to select a session first.", "请先按空格勾选会话。")
			break
		}
		m.spec.Selected = make(map[string]string, len(p.chosen))
		for name, id := range p.chosen {
			m.spec.Selected[name] = id
		}
		d := p.data
		d.p.Items = selectedItems(p.data.p.Items, m.spec.Selected)
		d.lines = nil
		for _, x := range d.p.Items {
			d.lines = append(d.lines, sessionLine(x))
		}
		m.review = d
		m.picking = false
		m.pos[reviewStep] = 0
		m.offset = 0
	}
	p.cursor = max(0, min(p.cursor, n-1))
	return m, nil
}

func (m *screen) pickerView() tea.View {
	p := m.picker
	width := min(104, m.width-4)
	rows := m.height - 10
	accent := lipgloss.NewStyle().Foreground(lipgloss.Color("#28BCA0")).Bold(true)
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	var lines []string
	line := func(s string) { lines = append(lines, "  "+ansi.Truncate(s, width, "…")) }
	n := len(p.visible)
	line(accent.Render(fmt.Sprintf(tr("Select sessions   ·   %d selected   ·   %d shown", "手动多选   ·   已选 %d 条   ·   当前显示 %d 条"), len(p.chosen), n)))
	line(fmt.Sprintf("[%d] → [%d]   %s", m.src+1, m.dst+1, m.actions()[m.pos[actionStep]].label))
	search := tr("/ Search title or project", "/ 搜索标题或项目")
	if p.query != "" || p.searching {
		search = "/ " + p.query
		if p.searching {
			search += "▏"
		}
	}
	if p.onlySelected {
		search = tr("[Selected only] ", "[仅看已选] ") + search
	}
	line(search)
	line(dim.Render(strings.Repeat("─", width)))
	start := max(0, min(p.cursor-rows/2, n-rows))
	end := min(start+rows, n)
	for i := start; i < start+rows; i++ {
		if i >= end {
			if n == 0 && i == 0 {
				line(tr("No matches. Esc resets filters.", "没有匹配项，Esc 清除筛选。"))
			} else {
				line("")
			}
			continue
		}
		ix := p.visible[i]
		x := p.data.p.Items[ix]
		mark := "[ ] "
		if p.chosen[x.Name] == x.CLI {
			mark = "[✓] "
		}
		text := mark + p.data.lines[ix]
		if i == p.cursor {
			line(accent.Render("❯ " + text))
		} else {
			line("  " + text)
		}
	}
	if n > 0 {
		x := p.data.p.Items[p.visible[p.cursor]]
		folder := x.Folder
		if folder == "" {
			folder = x.Project
		}
		line(dim.Render(fmt.Sprintf("%d/%d   %s   ·   %s", p.cursor+1, n, x.CLI[:min(8, len(x.CLI))], folder)))
	} else {
		line("")
	}
	line(dim.Render(strings.Repeat("─", width)))
	if p.notice != "" {
		line(p.notice)
	} else if p.searching {
		line(tr("Enter  finish search   Esc  clear", "Enter 完成搜索   Esc 清空搜索"))
	} else {
		line(tr("↑ ↓ move    ← → page    Space select    Enter preview", "↑ ↓ 移动   ← → 翻页   空格 勾选   Enter 预览"))
	}
	line(tr("/ search   Tab selected only   Esc back   q quit", "/ 搜索   Tab 仅看已选   Esc 返回   q 退出"))
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}

func selectNumbers(items []entry) (map[string]string, error) {
	for i, x := range items {
		fmt.Printf("%d  %s\n", i+1, sessionLine(x))
	}
	for {
		raw, e := answer(tr("Select numbers separated by commas (q to quit) > ", "输入编号，用逗号分隔（q 退出）> "), "")
		if e != nil {
			return nil, e
		}
		chosen := map[string]string{}
		for _, s := range strings.Split(strings.ReplaceAll(raw, "，", ","), ",") {
			n, e := strconv.Atoi(strings.TrimSpace(s))
			if e != nil || n < 1 || n > len(items) {
				chosen = nil
				break
			}
			x := items[n-1]
			chosen[x.Name] = x.CLI
		}
		if len(chosen) > 0 {
			return chosen, nil
		}
		fmt.Println(tr("Choose at least one valid session.", "请至少选择一条有效会话。"))
	}
}
