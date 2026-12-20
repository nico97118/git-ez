// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package cli implements the supported command grammar. Parsing never loads a
// model, reads Git configuration, or changes a repository.
package cli

import (
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/number"
	"github.com/nico97118/git-ez-go/internal/options"
)

type Action uint8

const (
	Run Action = iota
	Help
	Version
)

type Request struct {
	Action                Action
	Command, AuditCommand string
	Target                *string
	Continue, Interactive bool
	Check                 string
	Onto                  *string
	Rebase                options.Rebase
	Commit                options.Commit
	RerereAutoupdate      options.Toggle
	MergeFF               string
	RecordConflict        bool
	MessageFile           *string
	RunID, AuditPath      *string
	RunIDFile             string
	AuditOutput           string
	Conflict, View        string
	Latest                bool
	Offline, Global       bool
	Verbose               bool
	Quiet                 bool
	Format                string
	UI                    options.UIMode
}

func usage(message string) error { return failure.New(failure.Usage, message) }

type flagSpec struct {
	name, short string
	arity       int
}

const optionalValue = 2

var commands = []string{"rebase", "merge", "cherry-pick", "revert", "stash", "resolve", "setup", "probe", "audit", "completion", "man"}
var auditCommands = []string{"list", "show", "inspect", "export", "conflicts"}
var runPrefix = regexp.MustCompile(`^[0-9a-f]{8,32}$`)

func (r Request) continuationOption(name string) bool {
	switch name {
	case "check":
		return r.Command == "rebase"
	case "help", "continue", "assume-yes", "quiet", "verbose", "run-id-file", "ui", "record-conflict":
		return true
	}
	return false
}

// Arity 0 is a switch and 1 requires a single value.
func specs(command, subcommand string) []flagSpec {
	s := []flagSpec{{"help", "h", 0}}
	if command == "" {
		return append(s, flagSpec{"version", "", 0})
	}
	if command == "audit" {
		if subcommand == "export" {
			return append(s, flagSpec{"output", "o", 1}, flagSpec{"latest", "", 0})
		}
		if subcommand == "" || subcommand == "list" || subcommand == "conflicts" {
			s = append(s, flagSpec{"ui", "", 1})
		}
		if subcommand == "conflicts" {
			s = append(s, flagSpec{"view", "", 1})
		}
		if subcommand == "" || subcommand == "list" || subcommand == "conflicts" || subcommand == "show" {
			s = append(s, flagSpec{"format", "", 1})
		}
		if subcommand == "" || subcommand == "conflicts" || subcommand == "show" || subcommand == "inspect" {
			return append(s, flagSpec{"path", "", 1}, flagSpec{"latest", "", 0})
		}
		return s
	}
	if command == "completion" || command == "man" || command == "stash" {
		return s
	}
	if command == "setup" {
		return append(s, flagSpec{"global", "", 0}, flagSpec{"ui", "", 1})
	}
	if command == "probe" {
		return append(s, flagSpec{"offline", "", 0}, flagSpec{"format", "", 1})
	}
	s = append(s, flagSpec{"quiet", "q", 0}, flagSpec{"verbose", "v", 0}, flagSpec{"assume-yes", "y", 0}, flagSpec{"check", "", 1}, flagSpec{"ui", "", 1}, flagSpec{"run-id-file", "", 1})
	if command == "resolve" || command == "stash-pop" {
		return s
	}
	s = append(s, flagSpec{"continue", "", 0}, flagSpec{"gpg-sign", "S", optionalValue}, flagSpec{"no-gpg-sign", "", 0}, flagSpec{"signoff", "", 0}, flagSpec{"no-signoff", "", 0}, flagSpec{"rerere-autoupdate", "", 0}, flagSpec{"no-rerere-autoupdate", "", 0})
	if command == "rebase" {
		s = append(s, flagSpec{"onto", "", 1}, flagSpec{"empty", "", 1}, flagSpec{"force-rebase", "f", 0}, flagSpec{"no-ff", "", 0}, flagSpec{"ff", "", 0})
		for _, name := range []string{"keep-base", "fork-point", "autosquash", "keep-empty", "reapply-cherry-picks"} {
			s = append(s, flagSpec{name, "", 0}, flagSpec{"no-" + name, "", 0})
		}
	} else if command == "merge" {
		s = append(s, flagSpec{"record-conflict", "", 0})
		s = append(s, flagSpec{"ff", "", 0}, flagSpec{"no-ff", "", 0}, flagSpec{"ff-only", "", 0}, flagSpec{"message", "m", 1}, flagSpec{"file", "F", 1}, flagSpec{"log", "", 1}, flagSpec{"no-log", "", 0}, flagSpec{"cleanup", "", 1}, flagSpec{"verify-signatures", "", 0}, flagSpec{"no-verify-signatures", "", 0})
	}
	return s
}
func isOption(s string) bool {
	return len(s) > 1 && s[0] == '-' && !regexp.MustCompile(`^-(?:[0-9]+|[0-9]*\.[0-9]+)$`).MatchString(number.DecimalASCII(s))
}
func longFlag(name string, spec []flagSpec) (flagSpec, error) {
	for _, s := range spec {
		if name == s.name {
			return s, nil
		}
	}
	matches := []flagSpec{}
	for _, s := range spec {
		// Require full names for options that select a write destination.
		if s.name != "run-id-file" && s.name != "global" && strings.HasPrefix(s.name, name) {
			matches = append(matches, s)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return flagSpec{}, usage("Ambiguous option --" + name)
	}
	return flagSpec{}, nil
}
func Parse(args []string) (Request, error) {
	return parse(args, nil)
}

// When completing a prefix, leave the current command context unnormalized
// and skip the checks that require a complete invocation.
func parse(args []string, optionsEnded *bool) (Request, error) {
	r := Request{UI: options.UIAuto}
	var unknown, paragraphs []string
	literal := false
	apply := func(name, value string) error {
		enable := options.Enabled
		if strings.HasPrefix(name, "no-") {
			enable = options.Disabled
		}
		switch name {
		case "help":
			r.Action = Help
		case "version":
			r.Action = Version
		case "assume-yes":
			r.Interactive = false
		case "ui":
			switch options.UIMode(value) {
			case options.UIAuto, options.UIPlain, options.UIRich:
				r.UI = options.UIMode(value)
			default:
				return usage("--ui must be auto, plain, or rich")
			}
		case "continue":
			r.Continue = true
		case "record-conflict":
			r.RecordConflict = true
		case "check":
			if strings.TrimSpace(value) == "" {
				return usage("--check requires a non-empty shell command")
			}
			r.Check = value
		case "onto":
			r.Onto = &value
		case "empty":
			if value != "drop" && value != "keep" && value != "stop" {
				return usage("--empty must be drop, keep or stop")
			}
			r.Rebase.Empty = value
		case "gpg-sign":
			r.Commit.Signing = options.Signing{Policy: options.Enabled, Key: value}
		case "no-gpg-sign":
			r.Commit.Signing = options.Signing{Policy: options.Disabled}
		case "signoff", "no-signoff":
			r.Commit.Signoff = enable
		case "rerere-autoupdate", "no-rerere-autoupdate":
			r.RerereAutoupdate = enable
		case "keep-base", "no-keep-base":
			r.Rebase.KeepBase = enable
		case "fork-point", "no-fork-point":
			r.Rebase.ForkPoint = enable
		case "autosquash", "no-autosquash":
			r.Rebase.Autosquash = enable
		case "keep-empty", "no-keep-empty":
			r.Rebase.KeepEmpty = enable
		case "reapply-cherry-picks", "no-reapply-cherry-picks":
			r.Rebase.ReapplyCherryPicks = enable
		case "force-rebase":
			r.Rebase.ForceRebase = options.Enabled
		case "ff", "no-ff", "ff-only":
			if r.Command == "rebase" {
				r.Rebase.ForceRebase = options.Disabled
				if name == "no-ff" {
					r.Rebase.ForceRebase = options.Enabled
				}
			} else {
				r.MergeFF = name
			}
		case "message":
			if r.MessageFile != nil {
				return usage("--message and --file are mutually exclusive")
			}
			paragraphs = append(paragraphs, value)
		case "file":
			if len(paragraphs) > 0 {
				return usage("--message and --file are mutually exclusive")
			}
			value = pathArgument(value)
			r.MessageFile = &value
		case "log":
			n, e := number.Integer(value)
			if e != nil {
				return usage("--log requires an integer")
			}
			r.Commit.Log = n
		case "no-log":
			r.Commit.Log = big.NewInt(0)
		case "cleanup":
			switch value {
			case "strip", "whitespace", "verbatim", "scissors", "default":
			default:
				return usage("Invalid merge cleanup mode")
			}
			r.Commit.Cleanup = value
		case "verify-signatures", "no-verify-signatures":
			r.Commit.VerifySignatures = enable
		case "view":
			if value != "summary" && value != "timeline" && value != "diff" {
				return usage("--view must be summary, timeline or diff")
			}
			r.View = value
		case "latest":
			r.Latest = true
		case "run-id-file":
			if value == "" || value == "-" {
				return usage("--run-id-file requires a file path")
			}
			r.RunIDFile = value
		case "output":
			if value == "" || filepath.Ext(value) != ".audit" {
				return usage("--output requires a path ending in .audit")
			}
			r.AuditOutput = pathArgument(value)
		case "path":
			value = pathArgument(value)
			r.AuditPath = &value
		case "global":
			r.Global = true
		case "offline":
			r.Offline = true
		case "format":
			if value != "text" && value != "json" {
				return usage("--format must be text or json")
			}
			r.Format = value
		case "verbose":
			r.Verbose = true
			r.Quiet = false
		case "quiet":
			r.Quiet = true
			r.Verbose = false
		default:
			return usage("Unsupported option")
		}
		return nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !literal && arg == "--" {
			literal = true
			continue
		}
		available := specs(r.Command, r.AuditCommand)
		if !literal && isOption(arg) {
			if strings.HasPrefix(arg, "--") {
				name, value, attached := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
				flag, e := longFlag(name, available)
				if e != nil {
					return r, e
				}
				if flag.name == "" {
					if r.Command == "audit" && name == "verbose" {
						return r, usage("Use git ez audit inspect to read the detailed journal")
					}
					if name == "check" {
						return r, usage("--check is only supported for conflict resolution commands")
					}
					unknown = append(unknown, arg)
					continue
				}
				if flag.arity == 0 && attached {
					return r, usage("Option --" + name + " takes no value")
				}
				if !attached {
					switch {
					case name == "log":
						value = "20"
					case name == "gpg-sign":
						// A bare signing option uses the default key.
					case flag.arity > 0:
						if i+1 < len(args) && !isOption(args[i+1]) {
							i++
							value = args[i]
						} else if flag.arity == 1 {
							return r, usage("Option --" + name + " requires a value")
						}
					}
				}
				if e = apply(flag.name, value); e != nil {
					return r, e
				}
			} else {
				type shortAction struct{ name, value string }
				var actions []shortAction
				cluster := arg[1:]
				bad := false
				for j := 0; j < len(cluster); j++ {
					var flag flagSpec
					for _, s := range available {
						if s.short == string(cluster[j]) {
							flag = s
							break
						}
					}
					if flag.name == "" {
						if j == 0 {
							unknown = append(unknown, arg)
							bad = true
							break
						}
						return r, usage("Unsupported short option in " + arg)
					}
					value := ""
					if flag.arity > 0 {
						value = cluster[j+1:]
						if value == "" && arg != "-S" && i+1 < len(args) && !isOption(args[i+1]) {
							i++
							value = args[i]
						} else if value == "" && flag.arity == 1 {
							return r, usage("Option -" + flag.short + " requires a value")
						}
						j = len(cluster)
					}
					actions = append(actions, shortAction{flag.name, value})
				}
				if bad {
					continue
				}
				for _, a := range actions {
					if e := apply(a.name, a.value); e != nil {
						return r, e
					}
					if r.Action != Run {
						return r, nil
					}
				}
			}
			if r.Action != Run {
				return r, nil
			}
			continue
		}
		if r.Command == "" {
			if !slices.Contains(commands, arg) {
				return r, usage("Unsupported command: " + arg)
			}
			r.Command = arg
			r.Interactive = arg == "rebase" || arg == "merge" || arg == "cherry-pick" || arg == "revert" || arg == "resolve"
			literal = false
			continue
		}
		if r.Command == "stash" {
			if arg != "pop" {
				return r, usage("stash requires the pop subcommand")
			}
			r.Command = "stash-pop"
			r.Interactive = true
			literal = false
			continue
		}
		if r.Command == "audit" {
			switch {
			case r.AuditCommand == "" && r.RunID == nil && runPrefix.MatchString(arg):
				value := arg
				r.RunID = &value
			case r.AuditCommand == "" && slices.Contains(auditCommands, arg):
				if r.RunID != nil && arg == "list" {
					return r, usage("audit list cannot select one run")
				}
				r.AuditCommand = arg
			case r.AuditCommand == "conflicts" && r.Conflict == "" && arg != "":
				r.Conflict = arg
			case runPrefix.MatchString(arg):
				return r, usage("Place the run ID before the command: git ez audit <run-id> " + r.AuditCommand)
			default:
				return r, usage("Expected audit [run-id] command [arguments], got " + arg)
			}
			literal = false
		} else if r.Command == "resolve" || r.Command == "probe" || r.Command == "setup" {
			unknown = append(unknown, arg)
		} else if r.Target == nil {
			value := arg
			r.Target = &value
		} else {
			unknown = append(unknown, arg)
		}
	}
	if r.Command == "" && optionsEnded == nil {
		return r, usage("A command is required")
	}
	if len(unknown) > 0 {
		return r, usage("Unsupported arguments: " + strings.Join(unknown, " "))
	}
	if optionsEnded != nil {
		*optionsEnded = literal
		return r, nil
	}
	if r.Command == "completion" {
		if r.Target == nil || !slices.Contains(completionShells, *r.Target) {
			return r, usage("completion requires one of: " + strings.Join(completionShells, ", "))
		}
		return r, nil
	}
	if r.Command == "man" {
		if r.Target != nil {
			return r, usage("man takes no arguments")
		}
		return r, nil
	}
	if r.Command == "audit" {
		return r.prepareAudit()
	}
	if r.Command == "stash" {
		return r, usage("stash requires the pop subcommand")
	}
	if r.Command == "setup" || r.Command == "probe" || r.Command == "resolve" || r.Command == "stash-pop" {
		return r, nil
	}
	if r.Continue {
		if r.Target != nil {
			return r, usage("--continue cannot be combined with a target")
		}
		if r.Check != "" && !r.continuationOption("check") {
			return r, usage("--check with --continue is only supported for rebase")
		}
		if r.Onto != nil || r.Rebase.Present() || r.Commit.Present() || r.MergeFF != "" || r.RerereAutoupdate.Present() || r.MessageFile != nil || len(paragraphs) > 0 {
			return r, usage("--continue only accepts --assume-yes, --quiet, --verbose, --run-id-file, --ui, rebase's --check and merge's --record-conflict")
		}
	} else if r.Target == nil {
		return r, usage("A target or --continue is required")
	}
	if r.MessageFile != nil && *r.MessageFile == "-" {
		return r, usage("--file requires a message file; standard input is unsupported")
	}
	if len(paragraphs) > 0 {
		message := strings.Join(paragraphs, "\n\n")
		r.Commit.Message = &message
	}
	if err := r.Commit.Validate(); err != nil {
		return r, err
	}
	return r, r.Rebase.Validate()
}

func (r Request) prepareAudit() (Request, error) {
	if r.AuditCommand == "" && (r.RunID != nil || r.Latest || r.AuditPath != nil || r.Format != "") {
		r.AuditCommand = "show"
	}
	if r.View != "" && r.Conflict == "" {
		return r, usage("--view requires a conflict number or ID")
	}
	if r.AuditCommand == "list" && (r.Latest || r.AuditPath != nil) {
		return r, usage("audit list does not accept an execution selector")
	}
	if r.AuditCommand == "export" && (r.AuditPath != nil || r.Format != "") {
		return r, usage("audit export requires a local execution")
	}
	if r.AuditCommand == "inspect" && r.Format != "" {
		return r, usage("audit inspect only supports text")
	}
	if r.Latest && (r.RunID != nil || r.AuditPath != nil) {
		return r, usage("--latest cannot be combined with --path or a run identifier")
	}
	if r.AuditCommand == "show" && r.AuditPath != nil && r.Format == "json" && filepath.Ext(*r.AuditPath) != ".audit" {
		return r, usage("--path requires text audit output")
	}
	if r.AuditPath != nil && r.RunID != nil {
		return r, usage("--path and a run identifier are mutually exclusive")
	}
	return r, nil
}

// ReadMessageFile pins the message after worktree discovery and before
// configuration or any change to the repository.
func (r *Request) ReadMessageFile() error {
	if r.MessageFile == nil {
		return nil
	}
	b, err := os.ReadFile(*r.MessageFile)
	if err != nil {
		return failure.Wrap(failure.Precondition, "Cannot read merge message file", err)
	}
	if !utf8.Valid(b) {
		return usage("Merge message file must be UTF-8")
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	r.Commit.Message = &text
	return r.Commit.Validate()
}

func pathArgument(value string) string {
	prefix := ""
	if strings.HasPrefix(value, "/") {
		prefix = "/"
	}
	if strings.HasPrefix(value, "//") && !strings.HasPrefix(value, "///") {
		prefix = "//"
	}
	var parts []string
	for _, p := range strings.Split(value, "/") {
		if p != "" && p != "." {
			parts = append(parts, p)
		}
	}
	v := prefix + strings.Join(parts, "/")
	if v == "" {
		return "."
	}
	return v
}
func (r Request) String() string {
	if r.Command == "stash-pop" {
		return "git ez stash pop"
	}
	return fmt.Sprintf("git ez %s", r.Command)
}

// ContinuationArgs preserves reusable options, excluding the previous run's output file.
func (q Request) ContinuationArgs() []string {
	args := []string{q.Command, "--continue"}
	if q.Command == "merge" && q.RecordConflict {
		args = append(args, "--record-conflict")
	}
	if q.Quiet {
		args = append(args, "--quiet")
	} else if q.Verbose {
		args = append(args, "--verbose")
	}
	if !q.Interactive {
		args = append(args, "--assume-yes")
	}
	if q.Check != "" && q.continuationOption("check") {
		args = append(args, "--check="+q.Check)
	}
	if q.UI == options.UIPlain || q.UI == options.UIRich {
		args = append(args, "--ui="+string(q.UI))
	}
	return args
}
