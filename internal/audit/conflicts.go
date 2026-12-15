// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/review"
)

type fields = map[string]any

type conflictView struct {
	Version     int             `json:"schema_version"`
	RunID       string          `json:"run_id"`
	Operation   string          `json:"operation,omitempty"`
	Model       any             `json:"model,omitempty"`
	Threshold   any             `json:"min_confidence,omitempty"`
	Storage     journal.Storage `json:"storage"`
	Conflicts   []fields        `json:"conflicts"`
	Diagnostics []string        `json:"diagnostics"`
	Detail      *detail         `json:"detail,omitempty"`
}
type detail struct {
	Patch        *string  `json:"patch_text"`
	Selected     *string  `json:"selected_diff,omitempty"`
	Integration  *string  `json:"integration_diff,omitempty"`
	Reviews      []fields `json:"reviews"`
	Timeline     []action `json:"timeline"`
	Analyses     []fields `json:"analyses"`
	Arbitrations []fields `json:"arbitrations"`
	Validation   any      `json:"final_validation"`
}

// Conflicts uses the same offline reader for archives, worktrees and copied
// journals. Empty selector requests the per-run list.
func Conflicts(ctx context.Context, g git.Client, id, path *string, selector, view string, machine bool, out io.Writer) error {
	return withConflictSource(ctx, g, id, path, func(s conflictSource) error {
		return s.display(selector, view, machine, out)
	})
}

type conflictSource struct {
	root    source
	run     savedRun
	report  journal.ExecutionReport
	storage journal.Storage
}

func (s conflictSource) display(selector, view string, machine bool, out io.Writer) error {
	report := s.report
	v := conflictView{Version: 1, RunID: report.Summary.ExecutionID, Storage: s.storage, Conflicts: []fields{}, Diagnostics: []string{}}
	if v.Storage.Total == nil {
		v.Diagnostics = append(v.Diagnostics, "storage_incomplete")
	}
	if v.RunID != "" && report.AuditPath == nil {
		if selector != "" {
			return fmt.Errorf("No assisted conflicts in this report")
		}
		v.Diagnostics = append(v.Diagnostics, "no_assistance_journal")
	} else {
		if err := v.collect(s.root, s.run.data, selector, view); err != nil {
			return err
		}
	}
	if machine {
		return json.NewEncoder(out).Encode(v)
	}
	return v.render(out)
}

func archived(r journal.ExecutionReport) bool {
	return r.AuditPath != nil && filepath.Base(*r.AuditPath) == evidenceName
}

func withConflictSource(ctx context.Context, g git.Client, id, path *string, show func(conflictSource) error) error {
	fromDir := func(dir string, report journal.ExecutionReport) error {
		root, err := openRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		s := conflictSource{root: root, report: report, storage: journal.Measure(root)}
		if archived(report) {
			return withArchive(ctx, *report.AuditPath, func(a *archiveSource, run savedRun, inner journal.ExecutionReport) error {
				if inner.Summary.ExecutionID != report.Summary.ExecutionID || inner.AuditPath == nil {
					return fmt.Errorf("Detailed audit identifier mismatch")
				}
				s.root, s.run = a, run
				return show(s)
			})
		}
		if report.Summary.ExecutionID == "" || report.AuditPath != nil {
			s.run, err = readManifest(root, dir)
			if err != nil {
				return err
			}
			if expected := report.Summary.ExecutionID; expected != "" && s.run.data["id"] != expected {
				return fmt.Errorf("Detailed audit identifier mismatch")
			}
		}
		return show(s)
	}
	if path != nil {
		if filepath.Ext(*path) == ".audit" {
			return withArchive(ctx, *path, func(a *archiveSource, run savedRun, r journal.ExecutionReport) error {
				return show(conflictSource{a, run, r, journal.MeasureFS(a.FS())})
			})
		}
		dir, err := filepath.EvalSymlinks(*path)
		if err != nil {
			return err
		}
		root, err := openRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		report, err := readExecutionAt(root, dir, "")
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		return fromDir(dir, report)
	}
	gitdir, err := g.GitDir(ctx)
	if err != nil {
		return err
	}
	var report journal.ExecutionReport
	if id == nil {
		report, err = latestExecution(gitdir)
	} else if journal.IsExecutionID(*id) {
		report, err = loadExecution(gitdir, *id)
	} else {
		return fmt.Errorf("Use a full execution report ID")
	}
	if err != nil {
		return err
	}
	return fromDir(journal.AuditDir(gitdir, report.Summary.ExecutionID), report)
}

func pick(m fields, names ...string) fields {
	out := fields{}
	for _, name := range names {
		if value, ok := m[name]; ok {
			out[name] = value
		}
	}
	return out
}

func (v *conflictView) collect(root source, run fields, selector, view string) error {
	v.RunID = text(run["id"])
	v.Operation = text(run["operation"])
	v.Model = run["model"]
	v.Threshold = run["min_confidence"]
	for _, raw := range array(run["conflicts"]) {
		c := object(raw)
		if selector != "" && selector != text(c["id"]) && selector != text(c["number"]) {
			continue
		}
		v.Conflicts = append(v.Conflicts, pick(c, "id", "number", "path", "stop_id", "head", "replay_oid", "status", "application", "stages", "marker_size", "worktree_present", "initial_sha256", "evidence", "review_id", "index_entry", "index_verified", "integration", "integrated_at", "commit_oid", "raw_commit_oid", "integrated_entry", "comparison", "integration_diagnostic"))
	}
	if selector == "" {
		return nil
	}
	if len(v.Conflicts) != 1 {
		return fmt.Errorf("Expected one conflict matching %q, found %d", selector, len(v.Conflicts))
	}
	c := v.Conflicts[0]
	d := &detail{Reviews: []fields{}, Timeline: []action{}, Analyses: []fields{}, Arbitrations: []fields{}, Validation: pick(object(run["validation"]), "command", "status", "returncode", "diagnostics_incomplete")}
	v.Detail = d
	stop, ok := c["stop_id"].(string)
	cid, valid := c["id"].(string)
	if !ok || !valid || stop == "" || cid == "" {
		v.Diagnostics = append(v.Diagnostics, "missing_conflict_identity")
		return nil
	}
	linked := map[string]bool{}
	history := reviewHistory{preview: true}
	for _, item := range array(run["reviews"]) {
		a := object(item)
		if a["stop_id"] != stop || !slices.Contains(array(a["conflict_ids"]), any(cid)) {
			continue
		}
		record := pick(a, "id", "attempt", "status", "decision", "application", "origin", "parent_review_id", "parent_artifacts", "edited_path", "feedback_from_review_id", "paths", "inherited_paths", "error", "started_at", "decided_at", "staged_at")
		check := pick(object(a["validation"]), "status", "returncode", "command", "diagnostics_incomplete")
		record["validation"] = check
		if s, ok := a["session"].(string); ok {
			linked[s] = true
		}
		record["assessment_status"] = "no_decision"
		evidence := group(root, a, "proposals.jsonl")
		messages := history.messages(evidence)
		maps.Copy(record, pick(messages, "feedback", "feedback_truncated", "feedback_incomplete", "user_feedback"))
		if messages["diagnostic_unavailable"] == true {
			check["diagnostics_incomplete"] = true
			v.Diagnostics = append(v.Diagnostics, "validation_diagnostic_unavailable")
		}
		if messages["feedback_incomplete"] == true && messages["feedback"] == nil {
			v.Diagnostics = append(v.Diagnostics, "review_feedback_unavailable")
		}
		decision, err := evidence.decision()
		if err != nil {
			v.Diagnostics = append(v.Diagnostics, "proposal_decision_unavailable")
		}
		if a["origin"] == "user_edit" {
			record["assessment_status"] = "not_evaluated"
		} else if why, _ := decision["rationale"].(string); why != "" {
			record["proposal"] = pick(decision, "rationale", "confidence")
			record["assessment_status"] = "proposal_only"
			for _, entry := range array(decision["conflicts"]) {
				if local := object(entry); local["conflict_id"] == cid {
					record["assessment_status"] = "reported"
					if score, ok := local["confidence"].(json.Number); ok {
						n, _ := score.Float64()
						if threshold, ok := v.Threshold.(json.Number); ok {
							limit, _ := threshold.Float64()
							if n < limit {
								record["below_auto_threshold"] = true
							}
						}
					}
					record["assessment"] = local
				}
			}
		}
		if view != "timeline" && a["application"] != "staged" {
			if _, ok := a["artifacts"].(string); ok {
				raw, err := evidence.read("files.json", metadataLimit)
				if err != nil {
					v.Diagnostics = append(v.Diagnostics, "proposal_evidence_unavailable")
				}
				var files []fields
				if err == nil && json.Unmarshal(raw, &files) == nil {
					for _, file := range files {
						patch := object(file["patch"])
						if text(file["path"]) != text(c["path"]) || patch["base"] != "conflict" {
							continue
						}
						if delta, ok := proposalPatch(evidence, patch); ok {
							record["patch_text"] = delta
						} else {
							v.Diagnostics = append(v.Diagnostics, "proposal_evidence_unavailable")
						}
					}
				}
			}
		}
		d.Reviews = append(d.Reviews, record)
	}
	if view != "timeline" {
		v.readPatches(root, run, c)
	}
	if view != "diff" {
		for _, item := range array(run["arbitrations"]) {
			if a := object(item); a["stop_id"] == stop {
				d.Arbitrations = append(d.Arbitrations, a)
			}
		}
		const name = "analysis.jsonl"
		if _, err := read(root, name, 0); !os.IsNotExist(err) {
			err = scanRecords(root, name, func(a fields) {
				if a["stop_id"] == stop {
					d.Analyses = append(d.Analyses, a)
				}
			})
			if err != nil {
				v.Diagnostics = append(v.Diagnostics, "analysis_incomplete")
			}
		}
		for _, item := range array(run["sessions"]) {
			session := object(item)
			name := text(session["artifacts"])
			if session["stop_id"] != stop {
				continue
			}
			delete(linked, name)
			actions, err := timeline(root, session, text(c["path"]))
			d.Timeline = append(d.Timeline, actions...)
			if err != nil {
				v.Diagnostics = append(v.Diagnostics, "timeline_incomplete")
			}
		}
		if len(linked) > 0 {
			v.Diagnostics = append(v.Diagnostics, "missing_session")
		}
	}
	return nil
}

func proposalPatch(evidence evidenceGroup, patch fields) (string, bool) {
	name, _ := patch["file"].(string)
	if name == "" || filepath.Ext(name) != ".diff" {
		return "", false
	}
	var raw []byte
	var err error
	switch patch["scope"] {
	case "proposal":
		if filepath.Base(name) != name {
			return "", false
		}
		raw, err = evidence.read(name, 64<<20)
	case "run":
		if name != "conflicts/"+filepath.Base(name) {
			return "", false
		}
		raw, err = read(evidence.root, name, 64<<20)
	default:
		return "", false
	}
	if err != nil || patch["sha256"] != fmt.Sprintf("%x", sha256.Sum256(raw)) {
		return "", false
	}
	return string(raw), true
}

func (v *conflictView) readPatches(root source, run, c fields) {
	number, err := strconv.Atoi(text(c["number"]))
	if err != nil || number < 1 {
		v.Diagnostics = append(v.Diagnostics, "invalid_conflict_number")
		return
	}
	evidence := object(c["evidence"])
	readPatch := func(prefix string, reference any, hash any) *string {
		name := fmt.Sprintf("conflicts/%s-%04d.diff", prefix, number)
		if reference == name {
			raw, e := read(root, name, 64<<20)
			if e == nil && ((prefix != "conflict" && hash == nil) || hash == fmt.Sprintf("%x", sha256.Sum256(raw))) {
				s := string(raw)
				return &s
			}
		}
		v.Diagnostics = append(v.Diagnostics, prefix+"_evidence_unavailable")
		return nil
	}
	v.Detail.Patch = readPatch("conflict", evidence["file"], evidence["sha256"])
	if evidence["redacted"] == true {
		v.Diagnostics = append(v.Diagnostics, "filtered_evidence")
	}
	for _, item := range array(run["conflicts"]) {
		raw := object(item)
		if raw["id"] != text(c["id"]) {
			continue
		}
		if name := raw["selected_diff"]; name != nil {
			v.Detail.Selected = readPatch("selected", name, raw["selected_sha256"])
		}
		if name := raw["integration_diff"]; name != nil {
			v.Detail.Integration = readPatch("integration", name, nil)
		}
	}
}

func (v conflictView) render(out io.Writer) error {
	r := report{out: out}
	r.line("Run %s · %s", v.RunID, v.Operation)
	for _, c := range v.Conflicts {
		r.line("#%s  %s  ·  stop %s  ·  %s  ·  %s", text(c["number"]), text(c["path"]), text(c["stop_id"]), text(c["status"]), text(c["id"]))
	}
	if d := v.Detail; d != nil {
		c := v.Conflicts[0]
		if d.Patch != nil {
			title := map[string]string{"markers": "Observed conflict", "stages": "Stage comparison (ours to theirs)", "resolution": "Observed conflict → selected proposal"}[text(object(c["evidence"])["kind"])]
			r.line("\n%s\n%s", title, *d.Patch)
		}
		if d.Selected != nil {
			r.line("Selected proposal\n%s", *d.Selected)
		}
		for _, a := range d.Analyses {
			r.line("Analysis %s · %s", text(a["decision"]), text(a["analysis"]))
			if a["terminal_user_instruction"] != "" && a["terminal_user_instruction"] != nil {
				r.line("User instruction · %s", text(a["terminal_user_instruction"]))
			}
		}
		for _, a := range d.Arbitrations {
			r.line("Arbitration %s · %s", text(a["request"]), text(a["response"]))
		}
		for _, a := range d.Reviews {
			r.line("\nAttempt %s · %s · %s · %s", text(a["attempt"]), text(a["decision"]), text(a["application"]), text(a["assessment_status"]))
			if patch, ok := a["patch_text"].(string); ok {
				r.line("Observed conflict → attempt %s\n%s", text(a["attempt"]), patch)
			}
			if p := object(a["proposal"]); len(p) > 0 {
				r.line("%s · proposal confidence %s · auto threshold %s\n%s", text(v.Model), text(p["confidence"]), text(v.Threshold), text(p["rationale"]))
			}
			if f := object(a["assessment"]); len(f) > 0 {
				if a["below_auto_threshold"] == true {
					r.line("File confidence is below the automatic proposal threshold.")
				}
				r.line("File strategy %s · confidence %s\n%s\nRisks %s", text(f["strategy"]), text(f["confidence"]), text(f["rationale"]), text(f["risks"]))
			}
			for _, k := range []string{"edited_path", "parent_review_id", "feedback", "user_feedback", "error"} {
				if s, ok := a[k].(string); ok && s != "" {
					r.line("%s · %s", k, s)
				}
			}
			if a["feedback_truncated"] == true {
				r.line("[Feedback preview truncated]")
			}
			if paths := array(a["inherited_paths"]); len(paths) > 0 {
				r.line("Unchanged additions from rejected proposal · %s", text(paths))
			}
			if check := object(a["validation"]); len(check) > 0 {
				r.line("Review check · %s", text(check))
			}
		}
		for _, a := range d.Timeline {
			r.line("%s  %s %s%s · %s · %s", a.At, a.Name, a.Path, a.Command, a.Scope, a.Status)
			if a.CommandResult != nil {
				r.line("  Exit code %s", text(a.CommandResult["exit_code"]))
			}
		}
		r.line("\nIndex verified %s · Git outcome %s · index vs commit %s", text(c["index_verified"]), text(c["integration"]), text(c["comparison"]))
		if oid := c["commit_oid"]; oid != nil {
			r.line("Commit %s", text(oid))
		}
		if d.Integration != nil {
			r.line("Index to commit\n%s", *d.Integration)
		}
		if c["integration_diagnostic"] != nil {
			r.line("Warning · %s", text(c["integration_diagnostic"]))
		}
		r.line("Final check · %s", text(object(d.Validation)["status"]))
		if command := object(d.Validation)["command"]; command != nil {
			r.line("Command · %s", text(command))
		}
	}
	for _, diag := range v.Diagnostics {
		if diag == "conflict_evidence_unavailable" {
			r.line("Initial conflict unavailable or damaged.")
		} else {
			r.line("Notice · %s", diag)
		}
	}
	if v.Storage.Total != nil {
		r.line("Audit size %d bytes · %d files", *v.Storage.Total, v.Storage.Files)
		if size := v.Storage.Categories["archive"]; size > 0 {
			r.line("Compressed evidence %d B", size)
		} else {
			r.line("Conflict files %d B · proposals %d B · agent events %d B", v.Storage.Categories["conflicts"], v.Storage.Categories["proposals"], v.Storage.Categories["events"])
		}
	}
	return r.err
}

// BrowseConflicts pins the source for the lifetime of the picker, including
// the ZIP handle and decoded manifest. Quit exits both pickers.
func BrowseConflicts(ctx context.Context, g git.Client, id, path *string, in io.Reader, out io.Writer, show func(func(io.Writer) error) error) (bool, error) {
	quit := false
	err := withConflictSource(ctx, g, id, path, func(s conflictSource) error {
		report := s.report
		if report.Summary.ExecutionID != "" && report.AuditPath == nil {
			_, err := fmt.Fprintln(out, "No assisted conflicts.")
			return err
		}
		run := s.run
		conflicts := array(run.data["conflicts"])
		if len(conflicts) == 0 {
			_, err := fmt.Fprintln(out, "No assisted conflicts.")
			return err
		}
		labels := make([]string, 0, len(conflicts))
		scores := map[string]string{}
		for _, item := range array(run.data["reviews"]) {
			a := object(item)
			if a["origin"] == "user_edit" || a["application"] != "staged" {
				continue
			}
			decision, _ := group(s.root, a, "proposals.jsonl").decision()
			for _, entry := range array(decision["conflicts"]) {
				f := object(entry)
				if score, ok := f["confidence"].(json.Number); ok {
					scores[text(f["conflict_id"])] = score.String()
				}
			}
		}
		for _, entry := range conflicts {
			c := object(entry)
			score := scores[text(c["id"])]
			if score == "" {
				score = "—"
			}
			outcome := c["integration"]
			if outcome == nil {
				outcome = c["application"]
			}
			if outcome == nil {
				outcome = c["status"]
			}
			label := fmt.Sprintf("#%s · stop %s · %s · confidence %s · %s", text(c["number"]), text(c["round"]), text(c["path"]), score, text(outcome))
			labels = append(labels, review.SafeText(strings.ReplaceAll(label, "\n", `\n`)))
		}
		selected := 0
		title := fmt.Sprintf("Select a conflict · %.8s · %s", text(run.data["id"]), text(run.data["operation"]))
		for {
			i, action, err := review.Select(ctx, in, out, review.SafeText(title), labels, selected,
				review.Shortcut{Key: "d", Action: "diff"}, review.Shortcut{Key: "t", Action: "timeline"}, review.Shortcut{Key: "esc", Action: "back"})
			if err != nil {
				return err
			}
			if action == "back" || action == "quit" {
				quit = action == "quit"
				return nil
			}
			selected = i
			if err := show(func(w io.Writer) error { return s.display(text(object(conflicts[i])["number"]), action, false, w) }); err != nil {
				return err
			}
		}
	})
	return quit, err
}
