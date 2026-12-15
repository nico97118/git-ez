// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package journal

import (
	"encoding/hex"
	"encoding/json"
	"os"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/validation"
)

const ExecutionReportName = "report.json"

// ArchiveIndex keeps local discovery independent of ZIP reads. It is
// omitted from portable archives and public CLI reports.
type ArchiveIndex struct {
	Branch  string `json:"branch"`
	Created string `json:"created_at"`
	Status  string `json:"status"`
	Count   int    `json:"conflict_count"`
}
type ExecutionReport struct {
	Index             *ArchiveIndex     `json:"archive_index,omitempty"`
	SchemaVersion     int               `json:"schema_version"`
	Worktree          string            `json:"worktree"`
	AuditPath         *string           `json:"audit_path"`
	ResultOID         *string           `json:"result_oid"`
	FinalValidation   validation.Status `json:"final_validation"`
	ActiveIntegration *bool             `json:"active_integration"`
	UnmergedPaths     *int              `json:"unmerged_paths"`
	Summary           Summary           `json:"execution_summary"`
}

func IsExecutionID(id string) bool {
	if len(id) != 32 {
		return false
	}
	decoded, err := hex.DecodeString(id)
	return err == nil && hex.EncodeToString(decoded) == id
}

func PublishExecutionReport(gitdir string, report ExecutionReport) error {
	return PublishExecutionReportAt(gitdir, report, nil)
}

// PublishExecutionReportAt refuses to switch an archived report into a
// directory other than the one in which its evidence was verified.
func PublishExecutionReportAt(gitdir string, report ExecutionReport, expected os.FileInfo) error {
	id := report.Summary.ExecutionID
	if !IsExecutionID(id) {
		return failure.New(failure.Audit, "Invalid execution report identifier")
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	j, err := openAuditDirectory(gitdir, id, report.AuditPath == nil)
	if err != nil {
		return err
	}
	defer j.Close()
	if expected != nil {
		held, err := j.root.Stat(".")
		if err != nil || !os.SameFile(held, expected) {
			return failure.New(failure.Audit, "Audit directory changed during finalization")
		}
	}
	return j.publishFile(ExecutionReportName, append(data, '\n'), false)
}
