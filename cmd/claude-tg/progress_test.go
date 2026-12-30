package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestProgress(t *testing.T) {
	for _, terminal := range []bool{true, false} {
		var out bytes.Buffer
		p := startProgress(&out, terminal, true, 2)
		p.advance()
		p.advance()
		p.finish(true)
		for _, want := range []string{"0/2", "1/2", "50%", "2/2", "100%"} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("%s missing from %q", want, out.String())
			}
		}
		out.Reset()
		p = startProgress(&out, terminal, false, 2)
		p.advance()
		p.finish(false)
		if strings.Contains(out.String(), "100%") || !strings.Contains(out.String(), "1/2") {
			t.Fatal(out.String())
		}
	}
}
