package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Replacements require a matching source, receipt and live pair of Desktop/CLI IDs.
// A source marker or a title alone is insufficient.
type previous struct {
	Name, CLI, Project, Hash string
	Modified                 bool
}
type replaceIndex struct {
	from    string
	live    map[string]previous
	matches map[string][]previous
	markers map[string]string
	counts  map[string]int
}

func newIndex(from string) *replaceIndex {
	return &replaceIndex{from: from, live: map[string]previous{}, matches: map[string][]previous{}, markers: map[string]string{}, counts: map[string]int{}}
}

func (idx *replaceIndex) record(prior plan, x entry) {
	if !prior.Copy || prior.From != idx.from {
		return
	}
	old, ok := idx.live[x.Target]
	if marker := idx.markers[x.Target]; marker != "" && marker != x.CLI {
		return
	}
	if !ok || old.CLI != x.NewCLI || old.CLI == x.CLI || idx.counts[old.CLI] != 1 {
		return
	}
	old.Modified = old.Hash != x.After
	idx.matches[x.CLI] = append(idx.matches[x.CLI], old)
}

func (idx *replaceIndex) matchCopies(p *plan, copied map[string]bool, logs map[string]int, locations map[string]string) {
	kept := p.Items[:0]
	for _, x := range p.Items {
		matches := idx.matches[x.CLI]
		if len(matches) == 0 {
			if copied[x.CLI] {
				p.Skips[tr("unverified existing copy", "无法核实的旧副本")]++
			} else {
				kept = append(kept, x)
			}
			continue
		}
		if len(matches) != 1 || logs[matches[0].CLI] != 1 {
			p.Skips[tr("ambiguous copy or missing transcript", "旧副本不唯一或缺少对话文件")]++
			continue
		}
		x.Old = matches[0]
		x.Old.Project = locations[x.Old.CLI]
		kept = append(kept, x)
	}
	p.Items = kept
}

func (p plan) replacements() int {
	n := 0
	for _, x := range p.Items {
		if x.Old.Name != "" {
			n++
		}
	}
	return n
}
func describeReplacement(p plan) {
	changed := 0
	for _, x := range p.Items {
		if x.Old.Modified {
			changed++
		}
	}
	fmt.Printf(tr("New: %d · Replace: %d (%d records changed). Back up first. Destination edits are not merged.\n", "新增 %d 条，覆盖 %d 条（其中 %d 条记录有变化）。先备份，目标端新增内容不合并。\n"), len(p.Items)-p.replacements(), p.replacements(), changed)
}

func backupFile(src, dst *os.Root, from, to string) error {
	info, e := src.Lstat(from)
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf(tr("Cannot back up link or special file %s", "无法备份链接或特殊文件 %s"), from)
	}
	in, e := src.Open(from)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := dst.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(out, h), in)
	if e == nil {
		e = out.Sync()
	}
	if e = errors.Join(e, out.Close()); e != nil {
		return e
	}
	after, e := src.Lstat(from)
	if e != nil {
		return e
	}
	if !os.SameFile(info, after) || n != info.Size() || after.Size() != n || !after.ModTime().Equal(info.ModTime()) {
		return errors.New(tr("File changed during backup", "备份时文件发生变化"))
	}
	verified, e := dst.Open(to)
	if e != nil {
		return e
	}
	defer verified.Close()
	h2 := sha256.New()
	if _, e = io.Copy(h2, verified); e != nil {
		return e
	}
	if !bytes.Equal(h.Sum(nil), h2.Sum(nil)) {
		return errors.New(tr("Backup verification failed", "备份校验失败"))
	}
	return nil
}
func backupBatch(r *os.Root, p plan, dir string) error {
	pool, e := os.OpenRoot(p.Pool)
	if e != nil {
		return e
	}
	defer pool.Close()
	if e = r.Mkdir(dir+"/previous", 0700); e != nil {
		return e
	}
	prog := startProgressLabel(os.Stderr, isTerminal(), tr("Backup", "备份中"), p.replacements())
	ok := false
	defer func() { prog.finish(ok) }()
	for _, x := range p.Items {
		o := x.Old
		if o.Name == "" {
			continue
		}
		if !validOld(o, x) {
			return errors.New(tr("Invalid previous copy", "旧副本标识无效"))
		}
		dest := dir + "/previous/" + o.CLI
		if e = r.Mkdir(dest, 0700); e != nil {
			return e
		}
		if e = backupFile(r, r, p.To+"/"+o.Name, dest+"/"+o.Name); e != nil {
			return e
		}
		if e = check(r, dest+"/"+o.Name, o.Hash); e != nil {
			return e
		}
		base := filepath.ToSlash(filepath.Join(o.Project, o.CLI))
		if e = backupFile(pool, r, base+".jsonl", dest+"/"+o.CLI+".jsonl"); e != nil {
			return e
		}
		if _, e = pool.Lstat(base); e == nil {
			e = fs.WalkDir(pool.FS(), base, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				to := dest + "/" + o.CLI + strings.TrimPrefix(path, base)
				if d.IsDir() {
					return r.Mkdir(to, 0700)
				}
				return backupFile(pool, r, path, to)
			})
			if e != nil {
				return e
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		prog.advance()
	}
	ok = true
	return nil
}

func validOld(o previous, x entry) bool {
	return id.MatchString(o.CLI) && o.CLI != x.CLI && o.CLI != x.NewCLI && strings.HasSuffix(o.Name, ".json") && local.MatchString(strings.TrimSuffix(o.Name, ".json")) && !strings.EqualFold(o.Name, x.Target) && !strings.EqualFold(o.Name, x.Name)
}

func restorePrevious(r *os.Root, p plan, x entry, dir string) error {
	o := x.Old
	if !validOld(o, x) {
		return errors.New(tr("Invalid replacement manifest", "替换清单无效"))
	}
	dst := p.To + "/" + o.Name
	if e := check(r, dst, o.Hash); !errors.Is(e, os.ErrNotExist) {
		return e
	}
	saved := dir + "/previous/" + o.CLI + "/" + o.Name
	data, e := read(r, saved)
	if e != nil {
		return e
	}
	if hash(data) != o.Hash {
		return errors.New(tr("Previous backup changed", "旧副本备份发生变化"))
	}
	return publish(r, dst, data)
}

func retirePrevious(r *os.Root, p plan, x entry, backup string) error {
	old := p.To + "/" + x.Old.Name
	if e := check(r, old, x.Old.Hash); e != nil {
		return e
	}
	return r.Rename(old, backup+".retired")
}
