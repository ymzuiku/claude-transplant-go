package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

type progress struct {
	mu           sync.Mutex
	out          io.Writer
	interactive  bool
	start        time.Time
	action       string
	count, total int
	stop         chan struct{}
	stopped      chan struct{}
}

func startProgress(out io.Writer, interactive, copying bool, total int) *progress {
	action := tr("Moving", "移动中")
	if copying {
		action = tr("Copying", "复制中")
	}
	return startProgressLabel(out, interactive, action, total)
}
func startProgressLabel(out io.Writer, interactive bool, action string, total int) *progress {
	p := &progress{out: out, interactive: interactive, start: time.Now(), action: action, total: total, stop: make(chan struct{}), stopped: make(chan struct{})}
	p.render(action)
	if interactive {
		go func() {
			defer close(p.stopped)
			tick := time.NewTicker(time.Second)
			defer tick.Stop()
			for {
				select {
				case <-p.stop:
					return
				case <-tick.C:
					p.mu.Lock()
					if p.count < p.total {
						p.render(p.action)
					}
					p.mu.Unlock()
				}
			}
		}()
	}
	return p
}

func (p *progress) render(label string) {
	percent := 100 * p.count / max(1, p.total)
	filled := percent / 5
	bar := strings.Repeat("#", filled) + strings.Repeat("-", 20-filled)
	elapsed := int(time.Since(p.start).Seconds())
	line := fmt.Sprintf("%s [%s] %d/%d  %3d%%  %02d:%02d", label, bar, p.count, p.total, percent, elapsed/60, elapsed%60)
	if p.interactive {
		fmt.Fprintf(p.out, "\r%s    ", line)
	} else {
		fmt.Fprintln(p.out, line)
	}
}

func (p *progress) advance() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count++
	if p.count < p.total {
		p.render(p.action)
	}
}

func (p *progress) finish(ok bool) {
	if p.interactive {
		close(p.stop)
		<-p.stopped
	}
	status := tr("Stopped", "已停止")
	if ok {
		status = tr("Complete", "已完成")
	}
	p.render(status)
	if p.interactive {
		fmt.Fprintln(p.out)
	}
}

func isTerminal() bool {
	info, e := os.Stderr.Stat()
	return e == nil && info.Mode()&os.ModeCharDevice != 0
}
func consoleProgress(p plan) *progress {
	if p.Replace {
		return startProgressLabel(os.Stderr, isTerminal(), tr("Copying", "复制中"), len(p.Items))
	}
	info, e := os.Stderr.Stat()
	return startProgress(os.Stderr, e == nil && info.Mode()&os.ModeCharDevice != 0, p.Copy, len(p.Items))
}
