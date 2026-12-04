// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package journal

import (
	"encoding/hex"
	"encoding/json"

	"github.com/nico97118/git-ez-go/internal/failure"
)

const ExecutionReportName = "report.json"

type ExecutionReport struct {
	SchemaVersion     int     `json:"schema_version"`
	Worktree          string  `json:"worktree"`
	AuditPath         *string `json:"audit_path"`
	ResultOID         *string `json:"result_oid"`
	FinalValidation   string  `json:"final_validation"`
	ActiveIntegration *bool   `json:"active_integration"`
	UnmergedPaths     *int    `json:"unmerged_paths"`
	Summary           Summary `json:"execution_summary"`
}

func IsExecutionID(id string) bool {
	if len(id) != 32 {
		return false
	}
	decoded, err := hex.DecodeString(id)
	return err == nil && hex.EncodeToString(decoded) == id
}

func PublishExecutionReport(gitdir string, report ExecutionReport) error {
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
	return j.publishFile(ExecutionReportName, append(data, '\n'), false)
}
