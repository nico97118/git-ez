// SPDX-License-Identifier: GPL-3.0-only
// Package validation describes configured check results independently of Git and storage.
package validation

type Status string

const (
	NotRequested Status = "not_requested"
	NotReached   Status = "not_reached"
	Running      Status = "running"
	NotStarted   Status = "not_started"
	Interrupted  Status = "interrupted"
	TimedOut     Status = "timed_out"
	Failed       Status = "failed"
	Passed       Status = "passed"
)

func Initial(requested bool) Status {
	if requested {
		return NotReached
	}
	return NotRequested
}

type Result struct {
	Command                []string `json:"command"`
	Status                 Status   `json:"status"`
	ReturnCode             *int     `json:"returncode,omitempty"`
	StdoutAvailable        bool     `json:"stdout_available"`
	StderrAvailable        bool     `json:"stderr_available"`
	StdoutPreview          string   `json:"stdout_preview,omitempty"`
	StderrPreview          string   `json:"stderr_preview,omitempty"`
	StdoutPreviewTruncated bool     `json:"stdout_preview_truncated"`
	StderrPreviewTruncated bool     `json:"stderr_preview_truncated"`
	StdoutTruncated        bool     `json:"stdout_truncated"`
	StderrTruncated        bool     `json:"stderr_truncated"`
	Incomplete             bool     `json:"diagnostics_incomplete,omitempty"`
	Warnings               []string `json:"diagnostic_warnings,omitempty"`
	ProposalUnchanged      *bool    `json:"proposal_unchanged,omitempty"`
}

func (v *Result) Stream(name string) (bool, string) {
	if name == "stdout" {
		return v.StdoutAvailable, v.StdoutPreview
	}
	return v.StderrAvailable, v.StderrPreview
}

// Failed reports an unsuccessful check, including a failed launch.
func (v *Result) Failed() bool {
	if v == nil {
		return false
	}
	switch v.Status {
	case Failed, TimedOut, Interrupted, NotStarted:
		return true
	}
	return false
}

// Diagnostic is the filtered check message and, for an automatic retry, the
// instruction sent with it. Keep the two parts together without copying the
// message into the next review or reconstructing it from process output.
type Diagnostic struct {
	Instruction string `json:"instruction,omitempty"`
	Message     string `json:"message"`
}

func (d Diagnostic) Feedback() string { return d.Instruction + d.Message }
