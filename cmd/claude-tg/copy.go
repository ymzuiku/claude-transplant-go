package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func uuid4() string {
	var v [16]byte
	rand.Read(v[:])
	v[6] = v[6]&15 | 64
	v[8] = v[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", v[:4], v[4:6], v[6:8], v[8:10], v[10:])
}

func (p plan) cloneRecord(data []byte, x entry) ([]byte, error) {
	out, _, reason := convert(data, x.Name)
	if reason != "" {
		return nil, errors.New(reason)
	}
	var m map[string]json.RawMessage
	if e := json.Unmarshal(out, &m); e != nil {
		return nil, e
	}
	if x.Clean {
		m = cleanFields(m)
	}
	// Desktop can fall back to Manual when the mode is missing. Set the
	// requested default on new copies only, after the clean allowlist.
	if p.Copy {
		m["permissionMode"] = json.RawMessage(`"auto"`)
	}
	for k, v := range map[string]string{"sessionId": strings.TrimSuffix(x.Target, ".json"), "cliSessionId": x.NewCLI, "claudeTgSourceId": x.CLI} {
		m[k], _ = json.Marshal(v)
	}
	if _, ok := m["lastAssistantCliSessionId"]; ok {
		m["lastAssistantCliSessionId"] = m["cliSessionId"]
	}
	for _, k := range []string{"priorCliSessionIds", "bridgeSessionId", "startedFromEnvironmentId", "remoteSessionId", "pinCopyId"} {
		delete(m, k)
	}
	return json.Marshal(m)
}

// Rewrite routing fields only. User text and message UUIDs stay intact.
func cloneLog(b []byte, x entry) ([]byte, error) {
	var out bytes.Buffer
	for line := range bytes.Lines(b) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(line, &m) != nil || m == nil {
			return nil, fmt.Errorf(tr("Invalid transcript %s", "对话格式异常 %s"), x.CLI)
		}
		if string(m["type"]) == "\"bridge-session\"" {
			continue
		}
		for _, key := range []string{"sessionId", "cliSessionId", "session_id"} {
			if string(m[key]) == strconv.Quote(x.CLI) {
				m[key], _ = json.Marshal(x.NewCLI)
			}
		}
		delete(m, "bridgeSessionId")
		delete(m, "bridge_session_id")
		if e := json.NewEncoder(&out).Encode(m); e != nil {
			return nil, e
		}
	}
	return out.Bytes(), nil
}

func absent(r *os.Root, path string) error {
	_, e := r.Lstat(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	return fmt.Errorf(tr("Destination exists: %s", "目标已存在 %s"), path)
}

// Keep each copy's local project files separate. Publish Desktop metadata last.
func copyProject(pool string, x entry) error {
	base, e := os.OpenRoot(pool)
	if e != nil {
		return e
	}
	defer base.Close()
	r, e := base.OpenRoot(x.Project)
	if e != nil {
		return e
	}
	defer r.Close()
	tmp := ".claude-tg-" + x.NewCLI
	if e = r.Mkdir(tmp, 0700); e != nil {
		return e
	}
	defer r.RemoveAll(tmp)
	if e = absent(r, x.NewCLI); e != nil {
		return e
	}
	if e = absent(r, x.NewCLI+".jsonl"); e != nil {
		return e
	}
	log, e := read(r, x.CLI+".jsonl")
	if e != nil {
		return e
	}
	var transformed []byte
	if x.Clean {
		transformed, e = cleanTranscript(log, x)
	} else {
		transformed, e = cloneLog(log, x)
	}
	if e != nil {
		return e
	}
	if len(transformed) == 0 {
		return errors.New(tr("Empty transcript", "对话文件为空"))
	}
	if e = r.WriteFile(tmp+"/log", transformed, 0600); e != nil {
		return e
	}
	_, e = r.Lstat(x.CLI)
	side := e == nil
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	if side && !x.Clean {
		e = fs.WalkDir(r.FS(), x.CLI, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			dst := tmp + "/files" + strings.TrimPrefix(path, x.CLI)
			if d.IsDir() {
				return r.Mkdir(dst, 0700)
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf(tr("Unsupported link %s", "不支持链接 %s"), path)
			}
			b, err := read(r, path)
			if err != nil {
				return err
			}
			if strings.HasSuffix(path, ".jsonl") {
				b, err = cloneLog(b, x)
				if err != nil {
					return err
				}
			}
			return r.WriteFile(dst, b, 0600)
		})
		if e != nil {
			return e
		}
	}
	if e = check(r, x.CLI+".jsonl", hash(log)); e != nil {
		return e
	}
	if side && !x.Clean {
		if e = r.Rename(tmp+"/files", x.NewCLI); e != nil {
			return e
		}
	}
	if e = r.Link(tmp+"/log", x.NewCLI+".jsonl"); e != nil {
		return e
	}
	return nil
}

func prepareCopies(r *os.Root, p *plan) error {
	for i := range p.Items {
		x := &p.Items[i]
		x.NewCLI = uuid4()
		x.Target = "local_" + uuid4() + ".json"
		b, e := read(r, p.From+"/"+x.Name)
		if e != nil {
			return e
		}
		if hash(b) != x.Before {
			return errors.New(tr("Source record changed", "源记录已变化"))
		}
		out, e := p.cloneRecord(b, *x)
		if e != nil {
			return e
		}
		x.After = hash(out)
	}
	return nil
}

// Undo only removes unchanged sidebar metadata. Keep the independent transcript
// and any later work available for recovery, including after another move.
func undoCopy(r *os.Root, p plan, x entry, backup string) error {
	if !id.MatchString(x.NewCLI) || !strings.HasSuffix(x.Target, ".json") || !local.MatchString(strings.TrimSuffix(x.Target, ".json")) || strings.EqualFold(x.Target, x.Name) {
		return errors.New(tr("Invalid copy manifest", "副本清单无效"))
	}
	if _, e := r.Stat(backup + ".placed"); errors.Is(e, os.ErrNotExist) {
		return nil
	} else if e != nil {
		return e
	}
	dst := p.To + "/" + x.Target
	err := check(r, dst, x.After)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if p.Replace && x.Old.Name != "" {
		if e := restorePrevious(r, p, x, filepath.Dir(backup)); e != nil {
			return e
		}
	}
	if err != nil {
		return nil
	}
	if e := check(r, backup, x.After); e != nil {
		return e
	}
	return r.Remove(dst)
}

func placeCopy(r *os.Root, p plan, x entry, b []byte, backup string) error {
	if hash(b) != x.Before {
		return errors.New(tr("Source record changed", "源记录已变化"))
	}
	out, e := p.cloneRecord(b, x)
	if e != nil {
		return e
	}
	if hash(out) != x.After {
		return errors.New(tr("Copy verification failed", "副本校验失败"))
	}
	dst := p.To + "/" + x.Target
	if e = absent(r, dst); e != nil {
		return e
	}
	if p.Copy {
		if e = publish(r, backup, out); e != nil {
			return e
		}
	}
	if e = copyProject(filepath.Clean(p.Pool), x); e != nil {
		return e
	}
	if e = check(r, p.From+"/"+x.Name, x.Before); e != nil {
		return e
	}
	if e = publish(r, dst, out); e != nil {
		return e
	}
	return publish(r, backup+".placed", nil)
}

// Desktop may discard custom metadata. Only count a placement while its
// session ID or filename is still present in this destination.
func receiptCopies(r *os.Root, destination string, seen, copied map[string]bool, idx *replaceIndex) error {
	f, e := r.Open(state)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	defer f.Close()
	dirs, e := f.ReadDir(-1)
	if e != nil {
		return e
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := state + "/" + d.Name() + "/"
		if _, e := r.Stat(dir + "undone"); e == nil {
			continue
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		data, e := read(r, dir+"plan.json")
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		var prior plan
		if json.Unmarshal(data, &prior) != nil {
			return errors.New(tr("Invalid backup manifest", "备份清单无效"))
		}
		if (!prior.Copy && !prior.Clean) || prior.To != destination {
			continue
		}
		for _, x := range prior.Items {
			if !(seen[x.Target] || seen[x.NewCLI]) || !id.MatchString(x.CLI) || !local.MatchString(strings.TrimSuffix(x.Name, ".json")) {
				continue
			}
			if _, e := r.Stat(dir + x.Name + ".placed"); e == nil {
				copied[x.CLI] = true
				idx.record(prior, x)
			} else if !errors.Is(e, os.ErrNotExist) {
				return e
			}
		}
	}
	return nil
}
