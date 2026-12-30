package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRecentTurns(t *testing.T) {
	var data strings.Builder
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&data, "{\"type\":\"user\",\"message\":{\"role\":\"user\",\"content\":\"ask%d\"}}\n", i)
		fmt.Fprintf(&data, "{\"type\":\"assistant\",\"message\":{\"role\":\"assistant\",\"content\":\"answer%d\"}}\n", i)
	}
	for _, n := range []int{0, 1, 5} {
		b, e := cleanTranscript([]byte(data.String()), entry{Turns: n})
		must(t, e)
		s := string(b)
		if n == 0 {
			n = 3
		}
		if strings.Count(s, "\n") != n*2 || !strings.Contains(s, fmt.Sprintf("ask%d", 7-n)) || strings.Contains(s, fmt.Sprintf("answer%d", 6-n)) {
			t.Fatal(s)
		}
	}
}
func TestBudget(t *testing.T) {
	big := strings.Repeat("你好", 15000)
	got := recentText([][]visibleMessage{{{role: "user", text: "old"}}, {{role: "user", text: "Q" + big}, {role: "assistant", text: big + "A"}}})
	if len(got) != 2 || len(got[0].text)+len(got[1].text) > textBudget || !strings.HasPrefix(got[0].text, "Q") || !strings.HasSuffix(got[1].text, "A") || !utf8.ValidString(got[0].text+got[1].text) {
		t.Fatal("invalid truncation")
	}
}
