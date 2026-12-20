// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package agent is the sole production Genkit boundary. Git orchestration and
// the resolver protocol remain in framework-independent packages.
package agent

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"
	"sync"

	"github.com/firebase/genkit/go/ai"
	aix "github.com/firebase/genkit/go/ai/exp"
	"github.com/firebase/genkit/go/ai/tool"
	"github.com/firebase/genkit/go/core/tracing"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/middleware"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/terminal"
)

type Adapter struct {
	Config config.Config
	Report *terminal.Reporter
}

func New(c config.Config) *Adapter { return &Adapter{Config: c} }

var _ resolver.Resolver = (*Adapter)(nil)

type session struct {
	report       *terminal.Reporter
	initialFiles map[string]*git.Fingerprint
	config       config.Config
	stop         resolver.Stop
	g            git.Client
	modelCalls
	toolMu               sync.Mutex
	executed             int
	finish               *resolver.Decision
	analysis             *resolver.Analysis
	analysisOnly         bool
	batched              bool
	control              string
	permanent            string
	arbitrationDecisions []resolver.ArbitrationDecision
	closeTransport       func()
}

func fail(message string) error { return failure.New(failure.Execution, message) }
func (s *session) guard(ctx context.Context) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := s.failure(); e != nil {
		return e
	}
	value, e := s.controlState(ctx)
	if e != nil {
		return e
	}
	if value != s.control {
		return s.abort(fail("Agent changed Git control state or input references"))
	}
	return nil
}
func (a *Adapter) Resolve(ctx context.Context, stop resolver.Stop) (decision resolver.Decision, err error) {
	return a.run(ctx, stop, nil)
}

func (a *Adapter) Analyze(ctx context.Context, stop resolver.Stop) (analysis resolver.Analysis, err error) {
	_, err = a.run(ctx, stop, &analysis)
	return analysis, err
}

func (a *Adapter) run(ctx context.Context, stop resolver.Stop, analysis *resolver.Analysis) (decision resolver.Decision, err error) {
	if err = a.Config.Validate(); err != nil {
		return decision, err
	}
	if len(stop.Conflicts) == 0 {
		return decision, fail("Resolver requires an admitted conflict stop")
	}
	if stop.ArtifactDirectory == "" {
		return decision, fail("An engine-owned evidence directory is required")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	j, e := journal.Session(stop.ArtifactDirectory, a.Config.ResolvedAPIKey(environmentLookup(environmentFor(stop))))
	if e != nil {
		return decision, e
	}
	defer j.Close()
	s := &session{
		analysisOnly: analysis != nil, report: a.Report, config: a.Config, stop: stop,
		g:                    git.Client{Dir: stop.Worktree, Env: environmentFor(stop)},
		arbitrationDecisions: append([]resolver.ArbitrationDecision(nil), stop.ArbitrationDecisions...),
		modelCalls: modelCalls{
			sessionEvidence: newSessionEvidence(j),
			recovery:        newContextRecovery(a.Config.ModelContextTokens, a.Config.ModelMaxOutputTokens),
		},
	}
	defer func() { err = s.finalize(ctx, err) }()
	if stop.Retain != nil {
		if e = stop.Retain(resolver.Evidence{Runtime: "genkit", Directory: j.Directory, Status: "running"}); e != nil {
			return decision, e
		}
	}
	count, saveErr := j.JSONEvidence("config.json", a.Config.Redacted())
	if saveErr != nil {
		return decision, saveErr
	}
	s.bytes += count
	phasePolicy := promptInstructions(stop.Operation, analysis != nil)
	if e = s.retain("instructions.txt", []byte(phasePolicy)); e != nil {
		return decision, e
	}

	s.control, err = s.controlState(ctx)
	if err != nil {
		return decision, err
	}
	s.initialFiles, err = s.fileState(ctx)
	if err != nil {
		return decision, err
	}
	b, e := s.prepareMission(phasePolicy)
	if e != nil {
		return decision, e
	}

	if err = s.generate(ctx, b); err != nil {
		return decision, err
	}
	if err = s.failure(); err != nil {
		return decision, err
	}
	if s.lengthLimited && s.analysis == nil && s.finish == nil {
		return decision, journal.Attribute(fail("Model response cut short by a length limit"), "provider", "response_truncated", "resolution")
	}
	if analysis != nil {
		if s.analysis == nil {
			return decision, journal.Attribute(fail("Model stopped without a valid conflict analysis"), "resolution", "no_valid_analysis", "resolution")
		}
		*analysis = *s.analysis
		return decision, s.guard(ctx)
	}
	if s.finish == nil {
		return decision, journal.Attribute(fail("Model stopped without a verified finish call"), "resolution", "no_verified_proposal", "resolution")
	}
	if err = s.verifyProposal(ctx); err != nil {
		return decision, err
	}
	return *s.finish, nil
}

func (s *session) generate(ctx context.Context, mission []byte) error {
	if metrics := journal.ExecutionFrom(ctx); metrics != nil {
		ctx = tracing.WithInstrumentation(ctx, executionInstrumentation{metrics})
	}
	ctx = tracing.WithInstrumentation(ctx, aix.Observer{ModelDone: func(_ context.Context, c *aix.ModelCall) {
		event := map[string]any{"model": c.Model, "failed": c.Err != nil}
		if c.Err != nil {
			event["error_type"] = fmt.Sprintf("%T", c.Err)
		}
		_ = s.record("model_result", event)
	}})
	g, ref, e := s.model(ctx)
	if e != nil {
		return e
	}
	artifact := genkit.DefineTool(g, "read_artifact", "Read a bounded byte window of retained local agent evidence by artifact name and offset.", func(tc *ai.ToolContext, in artifactInput) (string, error) { return s.readArtifact(in) })
	var registered []ai.ToolRef
	if s.analysisOnly {
		registered = s.analysisTools(g, artifact)
	} else {
		registered = s.resolutionTools(g, artifact)
	}
	var response *ai.ModelResponse
	var wall *contextWallRejection
	var history []*ai.Message
	for {
		// Pass text literally. Only recovery resends the previous history.
		options := []ai.GenerateOption{ai.WithModel(ref)}
		if len(history) > 0 {
			// A previous recovery may already have appended the note; resend
			// the history as is in that case.
			if last := history[len(history)-1]; last == nil || last.Role != ai.RoleUser || last.Text() != contextWallRecoveryNote {
				history = append(history, ai.NewUserMessage(ai.NewTextPart(contextWallRecoveryNote)))
			}
			options = append(options, ai.WithMessages(history...))
		} else {
			options = append(options,
				ai.WithSystemParts(ai.NewTextPart(s.permanent)),
				ai.WithPromptParts(ai.NewTextPart(string(mission))),
			)
		}
		options = append(options,
			ai.WithTools(registered...),
			ai.WithMaxTurns(s.config.AgentMaxTurns+1),
			ai.WithUse(
				&middleware.Filesystem{RootDir: s.stop.Worktree, AllowWriteAccess: !s.analysisOnly},
				&middleware.SoftToolErrors{},
				s.recovery.compression(ref),
				s,
			),
		)

		journal.ExecutionFrom(ctx).Generation()
		response, e = genkit.Generate(ctx, g, options...)
		history = response.History()
		if e == nil {
			break
		}
		var retry bool
		wall, retry = s.recovery.next(len(history) > 0)
		if !retry {
			break
		}
		s.report.Info("git-ez: Request rejected (HTTP %d). Compressing context and retrying (recovery %d of %d)", wall.status, s.recovery.wallAttempts, maxContextWallAttempts)
		if err := s.record("context_recovery", map[string]any{"attempt": s.recovery.wallAttempts, "status_code": wall.status, "detail": wall.message, "last_input_tokens": s.recovery.lastInput.Load(), "threshold": s.recovery.trigger}); err != nil {
			return err
		}
	}
	if fatal := s.failure(); failure.ResolutionStop(fatal) {
		return fatal
	}
	for i, message := range history {
		if metadata, ok := message.Metadata["contextCompression"]; ok {
			if save := s.record("context_compression", map[string]any{"message_index": i, "metadata": metadata}); save != nil {
				return save
			}
		}
	}

	if e != nil {
		if wall != nil {
			// Keep the provider's error body in local evidence only.
			detail := fmt.Sprintf("HTTP %d · configured context: %d tokens", wall.status, s.recovery.window)
			if last := s.recovery.lastInput.Load(); last > 0 {
				detail += fmt.Sprintf(" · last reported input: %d tokens", last)
			}
			s.report.Info("git-ez: %s", detail)
			return s.recovery.contextWallFailure(wall)
		}
		return providerFailure(e, s.lastStatus)
	}
	return nil
}

func (s *session) resolutionTools(g *genkit.Genkit, artifact ai.ToolRef) []ai.ToolRef {
	finish := genkit.DefineTool(g, "finish", "Finish ALL conflicts alone after actual edits. Explain checks and uncertainties; the engine owns staging and Git continuation.", func(tc *ai.ToolContext, d resolver.Decision) (string, error) {
		if e := d.ValidateFor(s.stop.Conflicts); e != nil {
			return "", tool.Fail(tc, e)
		}
		if e := s.verifyProposal(tc); e != nil {
			if failure.IsKind(e, failure.FileSize) {
				return "", s.abort(e)
			}
			return "", tool.Fail(tc, e)
		}
		changed, e := s.fileState(tc)
		if e != nil {
			return "", s.abort(e)
		}
		if maps.EqualFunc(changed, s.initialFiles, git.SameFingerprint) {
			return "", tool.Fail(tc, fail("Edit the worktree before finishing"))
		}
		s.finish = &d
		if e = s.record("decision", d); e != nil {
			return "", e
		}
		return "Verified proposal. Git continuation belongs to the engine.", nil
	})
	execute := genkit.DefineTool(g, "execute", "Run a diagnostic shell command at the worktree root. No Git lifecycle changes. This is a policy-controlled host process, not an OS sandbox.", func(tc *ai.ToolContext, in shellInput) (shellResult, error) { return s.shell(tc, in) })
	arbitrate := genkit.DefineTool(g, "request_arbitration", "Request a required human decision. Call alone whenever branch intentions cannot legitimately be reconciled.", func(tc *ai.ToolContext, r resolver.ArbitrationRequest) (resolver.ArbitrationResponse, error) {
		if e := r.Validate(); e != nil {
			return resolver.ArbitrationResponse{}, s.abort(failure.Wrap(failure.ArbitrationProtocol, "Invalid human arbitration request", e))
		}
		if s.stop.Arbitrate == nil {
			return resolver.ArbitrationResponse{}, s.abort(failure.New(failure.Arbitration, "Human arbitration required"))
		}
		recordErr := s.record("arbitration_requested", map[string]any{"origin": "resolution", "request": r})
		if recordErr != nil {
			return resolver.ArbitrationResponse{}, s.abort(failure.Wrap(failure.ArbitrationProtocol, "Cannot record arbitration request", recordErr))
		}
		answer, err := s.stop.Arbitrate(tc, r, s.budget.canContinue())
		if err != nil {
			if journal.Classify(err).Category == "interruption" {
				err = errors.Join(err, s.record("arbitration_abandoned", nil))
			}
			return resolver.ArbitrationResponse{}, s.abort(err)
		}
		decision := resolver.ArbitrationDecision{Question: r.Question, ArbitrationResponse: answer}
		s.arbitrationDecisions = append(s.arbitrationDecisions, decision)
		if err := s.record("arbitration_answered", decision); err != nil {
			return resolver.ArbitrationResponse{}, s.abort(failure.Wrap(failure.ArbitrationProtocol, "Cannot record arbitration answer", err))
		}
		return answer, nil
	})
	return []ai.ToolRef{finish, execute, artifact, arbitrate}
}

func safeInitEnvironment() error {
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(key, "GENKIT_") {
			continue
		}
		switch key {
		case "GENKIT_ENV":
			if value != "" && value != "prod" {
				return fail("Genkit development environment is forbidden in production")
			}
		case "GENKIT_REFLECTION_ENABLED":
			if value != "" && value != "false" {
				return fail("Genkit reflection is forbidden in production")
			}
		case "GENKIT_TELEMETRY_SERVER": // inert in production, explicitly tested
		default:
			if value != "" {
				return fail("Unsupported inherited Genkit runtime setting")
			}
		}
	}
	return nil
}
