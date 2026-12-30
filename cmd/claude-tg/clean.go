package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const defaultTurns = 3
const textBudget = 48000

type visibleMessage struct{ role, text, cwd, stamp string }

// Keep the beginning of the request and end of the answer if a single turn
// exceeds the byte budget. Do not split a UTF-8 code point.
func fitText(s string, n int, tail bool) string {
	if len(s) <= n {
		return s
	}
	const mark = "[…] "
	if n <= len(mark) {
		return ""
	}
	n -= len(mark)
	if tail {
		start := len(s) - n
		for start < len(s) && !utf8.RuneStart(s[start]) {
			start++
		}
		return mark + s[start:]
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + mark
}

func recentText(turns [][]visibleMessage) []visibleMessage {
	if len(turns) == 0 {
		return nil
	}
	size := 0
	first := len(turns)
	for first > 0 {
		t := turns[first-1]
		total := 0
		for _, m := range t {
			total += len(m.text)
		}
		if total+size > textBudget {
			break
		}
		size += total
		first--
	}
	if first == len(turns) {
		t := turns[first-1]
		if len(t) == 1 {
			t[0].text = fitText(t[0].text, textBudget, t[0].role == "assistant")
			return t
		}
		a, b := t[0], t[len(t)-1]
		a.text = fitText(a.text, textBudget-min(textBudget/2, len(b.text)), false)
		b.text = fitText(b.text, textBudget-len(a.text), true)
		return []visibleMessage{a, b}
	}
	var kept []visibleMessage
	for _, t := range turns[first:] {
		kept = append(kept, t...)
	}
	return kept
}

// Build fresh messages from a small allowlist. Never copy unknown content
// blocks, signatures, tool transcripts or nested account metadata.
func cleanTranscript(data []byte, x entry) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	var parent *string
	var turns [][]visibleMessage
	limit := x.Turns
	if limit <= 0 {
		limit = defaultTurns
	}
	for line := range bytes.Lines(data) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row struct {
			Type, Timestamp, Cwd                                                                string
			IsSidechain, IsMeta, IsVisibleInTranscriptOnly, IsCompactSummary, IsApiErrorMessage bool
			Message                                                                             struct {
				Role    string
				Content json.RawMessage
			}
		}
		var kind struct{ Type string }
		if json.Unmarshal(line, &kind) != nil {
			return nil, fmt.Errorf(tr("Invalid transcript %s", "对话格式异常 %s"), x.CLI)
		}
		if kind.Type != "user" && kind.Type != "assistant" {
			continue
		}
		if json.Unmarshal(line, &row) != nil {
			return nil, fmt.Errorf(tr("Invalid message in %s", "消息格式异常 %s"), x.CLI)
		}
		if row.IsSidechain || row.IsMeta || row.IsCompactSummary || row.IsApiErrorMessage || row.IsVisibleInTranscriptOnly || row.Message.Role != row.Type {
			continue
		}
		var plain string
		var parts []string
		if json.Unmarshal(row.Message.Content, &plain) == nil {
			parts = append(parts, plain)
		} else {
			var blocks []struct {
				Type string
				Text string
			}
			if json.Unmarshal(row.Message.Content, &blocks) != nil {
				continue
			}
			for _, block := range blocks {
				if block.Type == "text" {
					parts = append(parts, block.Text)
				}
			}
		}
		text := strings.Join(parts, "\n")
		if strings.TrimSpace(text) == "" {
			continue
		}
		if row.Type == "user" || len(turns) == 0 {
			if len(turns) >= limit {
				turns[0] = nil
				turns = turns[1:]
			}
			turns = append(turns, nil)
		}
		i := len(turns) - 1
		turns[i] = append(turns[i], visibleMessage{row.Type, text, row.Cwd, row.Timestamp})
	}
	for _, m := range recentText(turns) {
		text := m.text
		var content any = text
		if m.role == "assistant" {
			content = []map[string]string{{"type": "text", "text": text}}
		}
		uid := uuid4()
		event := map[string]any{
			"type": m.role, "sessionId": x.NewCLI, "uuid": uid, "parentUuid": parent, "isSidechain": false,
			"message": map[string]any{"role": m.role, "content": content},
		}
		if m.stamp != "" {
			event["timestamp"] = m.stamp
		}
		if m.cwd != "" {
			event["cwd"] = m.cwd
		}
		if err := enc.Encode(event); err != nil {
			return nil, err
		}
		parent = &uid
	}
	if out.Len() == 0 {
		return nil, errors.New(tr("No transferable text. Source preserved.", "没有可迁移的对话文字，已保留源记录。"))
	}
	return out.Bytes(), nil
}

func cleanFields(m map[string]json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{"bridgeSessionIds": json.RawMessage("[]")}
	for _, k := range []string{"recordKind", "cwd", "originCwd", "folderPlace", "gitAnchors", "title", "titleSource", "createdAt", "lastActivityAt", "lastFocusedAt", "isArchived", "archiveSetAtMs", "isStarred", "completedTurns", "model", "effort"} {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	return out
}

func (s selection) describeMode() {
	if s.KeepThink {
		fmt.Println(tr("Mode: --keep-think. Original thinking may be unusable across organizations.", "模式：--keep-think，保留原推理块，跨组织可能无法使用。"))
	} else {
		fmt.Printf(tr("Mode: clean · latest %d turns per session · up to 48,000 UTF-8 bytes of text. No thinking, tools or attachments.\n", "模式：clean，每条会话保留最近 %d 轮，正文最多 48,000 字节，不带推理、工具记录或附件。\n"), s.turnLimit())
	}
}
