// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"syscall"

	"github.com/nico97118/git-ez-go/internal/journal"
)

var packable = regexp.MustCompile(`^(run\.json|(sessions|events|proposals|analysis)\.jsonl|validation\.(stdout|stderr)|conflicts/(conflict|selected|integration)-[0-9]+\.diff|artifacts/[a-f0-9]{64})$`)

type snapshot struct {
	info os.FileInfo
	sum  [32]byte
}
type packing struct {
	root  *os.Root
	temp  string
	files map[string]snapshot
	dirs  map[string]os.FileInfo
}

// Publish writes the external report last. Only a published reference
// authorizes readers to switch from loose evidence to the archive.
func Publish(ctx context.Context, gitdir string, r journal.ExecutionReport, warnings io.Writer) error {
	if r.AuditPath == nil {
		return journal.PublishExecutionReport(gitdir, r)
	}
	id := r.Summary.ExecutionID
	if !journal.IsExecutionID(id) {
		return fmt.Errorf("Invalid audit identifier")
	}
	dir := journal.AuditDir(gitdir, id)
	root, err := openAuditPath(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	held, err := root.Stat(".")
	if err != nil {
		return err
	}
	publish := func() error { return journal.PublishExecutionReportAt(gitdir, r, held) }
	run, err := readManifest(root, dir)
	if err == nil && (run.data["status"] == "interrupted" || run.data["status"] == "running") {
		return publish()
	}
	if err == nil && (run.data["id"] != id || run.data["layout"] != "jsonl-v1" || run.data["finished_at"] == nil) {
		err = fmt.Errorf("Incomplete audit")
	}
	pack := &packing{temp: ".packing-" + journal.ID(), files: map[string]snapshot{}, dirs: map[string]os.FileInfo{}}
	var archive os.FileInfo
	if err == nil {
		archive, err = pack.create(ctx, root, r)
	}
	if err != nil || !same(root, evidenceName, archive) {
		fmt.Fprintln(warnings, "git-ez: warning: could not archive audit, retaining working evidence")
		return publish()
	}
	name := filepath.Join(dir, evidenceName)
	r.AuditPath = &name
	r.Index = &journal.ArchiveIndex{Branch: text(run.data["branch"]), Created: text(run.data["created_at"]), Status: text(run.data["status"]), Count: len(array(run.data["conflicts"]))}

	if err = publish(); err != nil {
		return err
	}
	// Keep the loose files if the publication marker is missing or changed.
	published, err := readExecutionAt(root, dir, id)
	if err != nil || !archived(published) || published.Index == nil {
		return fmt.Errorf("Archived report unavailable after publication")
	}
	if err = pack.cleanup(ctx, root, archive); err != nil {
		fmt.Fprintln(warnings, "git-ez: warning: archived audit retained additional working evidence")
	}
	return nil
}

func (p *packing) create(ctx context.Context, root *os.Root, r journal.ExecutionReport) (os.FileInfo, error) {
	p.root = root
	name := "run.json"
	r.AuditPath = &name
	f, err := root.OpenFile(p.temp, os.O_CREATE|os.O_EXCL|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	held, err := f.Stat()
	if err != nil {
		return nil, err
	}
	defer func() {
		if current, e := root.Lstat(p.temp); e == nil && os.SameFile(current, held) {
			root.Remove(p.temp)
		}
	}()
	if err = writeArchive(ctx, f, root, r, p); err != nil {
		return nil, err
	}
	if err = f.Sync(); err != nil {
		return nil, err
	}
	if err = verifyArchive(ctx, f, r.Summary.ExecutionID, p); err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	if !same(root, p.temp, info) || !same(root, ".", p.dirs["."]) || !same(root, "run.json", p.files["run.json"].info) {
		return nil, fmt.Errorf("Replaced archive or directory")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = root.Link(p.temp, evidenceName); err != nil {
		return nil, err
	}
	if !same(root, evidenceName, info) {
		return nil, fmt.Errorf("Replaced audit archive")
	}
	d, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return info, d.Sync()
}

func same(root *os.Root, name string, held os.FileInfo) bool {
	info, err := root.Lstat(name)
	return err == nil && held != nil && os.SameFile(info, held) && (info.IsDir() || info.Size() == held.Size() && info.ModTime() == held.ModTime())
}

// Read every entry through EOF for CRC and size verification. During
// publication, also match the digest of each original file as it was read.
func verifyArchive(ctx context.Context, f *os.File, id string, p *packing) error {
	return visitArchive(ctx, f, evidenceName, func(a *archiveSource, run savedRun, r journal.ExecutionReport) error {
		if r.Summary.ExecutionID != id || run.data["id"] != id {
			return fmt.Errorf("Mismatched archive")
		}
		if p != nil && len(a.names) != len(p.files)+1 {
			return fmt.Errorf("Incomplete archive")
		}
		for _, name := range a.names {
			if name == journal.ExecutionReportName {
				continue
			}
			in, err := a.open(name)
			if err != nil {
				return err
			}
			h := sha256.New()
			_, err = io.Copy(h, in)
			in.Close()
			if err != nil {
				return err
			}
			if p != nil && [32]byte(h.Sum(nil)) != p.files[name].sum {
				return fmt.Errorf("Archive digest mismatch")
			}
		}
		if p != nil {
			return p.checkReferences(ctx, p.root, run.data)
		}
		return ctx.Err()
	})
}

func copyVerified(ctx context.Context, root *os.Root, dst *os.File, id string) error {
	src, err := openArtifact(root, evidenceName)
	if err != nil {
		return err
	}
	defer src.Close()
	if _, err = io.Copy(dst, io.LimitReader(archiveFile{src, ctx}, archiveLimit+1)); err != nil {
		return err
	}
	return verifyArchive(ctx, dst, id, nil)
}

// Never remove a tree recursively. Unrecognized or replaced files survive.
func (p *packing) cleanup(ctx context.Context, root *os.Root, archive os.FileInfo) error {
	children := map[string]*os.Root{".": root}
	for name, held := range p.dirs {
		if name == "." {
			continue
		}
		d, err := root.OpenRoot(name)
		if err != nil {
			return err
		}
		defer d.Close()
		if !same(d, ".", held) || !same(root, name, held) {
			return fmt.Errorf("Changed evidence directory")
		}
		children[name] = d
	}
	for name, snap := range p.files {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir, leaf := children[path.Dir(name)], path.Base(name)
		if dir == nil || !same(dir, leaf, snap.info) {
			return fmt.Errorf("Changed evidence")
		}
		in, err := openArtifact(dir, leaf)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, io.LimitReader(in, snap.info.Size()+1))
		in.Close()
		if err != nil || [32]byte(h.Sum(nil)) != snap.sum || !same(dir, leaf, snap.info) || !same(root, evidenceName, archive) {
			return fmt.Errorf("Changed audit during cleanup")
		}
		if err = dir.Remove(leaf); err != nil {
			return err
		}
	}
	for name, held := range p.dirs {
		if name != "." && same(root, name, held) {
			if err := root.Remove(name); err != nil {
				return err
			}
		}
	}
	return nil
}

// Validate references against the copied files before adopting a snapshot.
// Read ranges from the loose files so verification remains linear even for
// a late session in a long Deflate stream.
func (p *packing) checkReferences(ctx context.Context, root *os.Root, run fields) error {
	matches := func(name, hash any) bool {
		snap, ok := p.files[text(name)]
		return ok && hash == fmt.Sprintf("%x", snap.sum)
	}
	for _, raw := range array(run["conflicts"]) {
		c := object(raw)
		if ev := object(c["evidence"]); len(ev) > 0 && !matches(ev["file"], ev["sha256"]) {
			return fmt.Errorf("Invalid conflict evidence")
		}
		if c["selected_diff"] != nil && !matches(c["selected_diff"], c["selected_sha256"]) {
			return fmt.Errorf("Invalid selected diff")
		}
		if ref, ok := c["integration_diff"].(string); ok {
			if _, exists := p.files[ref]; !exists {
				return fmt.Errorf("Missing integration diff")
			}
		}
	}
	shared := map[journal.RecordRange]bool{}
	for kind, log := range map[string]string{"sessions": "sessions.jsonl", "reviews": "proposals.jsonl"} {
		for _, raw := range array(run[kind]) {
			if err := ctx.Err(); err != nil {
				return err
			}
			item := object(raw)
			if item["artifacts"] == nil && item["record"] == nil {
				continue
			}
			g := group(root, item, log)
			if g.err != nil || g.record == nil {
				return fmt.Errorf("Invalid %s record", kind)
			}
			for _, hash := range g.record.Blobs {
				if !matches("artifacts/"+hash, hash) {
					return fmt.Errorf("Invalid artifact")
				}
			}
			for name, ref := range g.record.Shared {
				if !shared[ref] {
					if _, err := g.read(name, metadataLimit); err != nil {
						return err
					}
					shared[ref] = true
				}
			}
			if ref := g.record.Events; ref != nil {
				if err := section(root, "events.jsonl", *ref, archiveLimit, func(io.Reader) error { return nil }); err != nil {
					return err
				}
			}
			if kind == "reviews" {
				if err := checkProposal(g, matches); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func checkProposal(g evidenceGroup, matches func(any, any) bool) error {
	raw, err := g.read("files.json", metadataLimit)
	if os.IsNotExist(err) {
		return nil
	}
	var files []fields
	if err != nil || json.Unmarshal(raw, &files) != nil {
		return fmt.Errorf("Invalid proposal file list")
	}
	for _, file := range files {
		if name, ok := file["artifact"].(string); ok && g.record.Blobs[name] == "" {
			return fmt.Errorf("Missing proposal artifact")
		}
		patch := object(file["patch"])
		if len(patch) == 0 {
			continue
		}
		switch patch["scope"] {
		case "proposal":
			if hash := g.record.Blobs[text(patch["file"])]; hash != "" && hash == patch["sha256"] {
				continue
			}
		case "run":
			if matches(patch["file"], patch["sha256"]) {
				continue
			}
		}
		return fmt.Errorf("Invalid proposal patch")
	}
	return nil
}
