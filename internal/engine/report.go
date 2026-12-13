// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

func (s *session) resolveAttempt(stop resolver.Stop, attempt int) (resolver.Decision, error) {
	done := s.engine.Report.Begin(s.ctx, fmt.Sprintf("Resolution attempt %d · Preparing proposal", attempt))
	defer done()
	var arbitrationErr error
	arbitrate := stop.Arbitrate
	stop.Arbitrate = func(ctx context.Context, request resolver.ArbitrationRequest, canContinue bool) (resolver.ArbitrationResponse, error) {
		if arbitrationErr != nil {
			return resolver.ArbitrationResponse{}, arbitrationErr
		}
		response, err := arbitrate(ctx, request, canContinue)
		arbitrationErr = err
		return response, err
	}
	decision, err := s.engine.Resolver.Resolve(s.ctx, stop)
	if arbitrationErr != nil && !failure.IsKind(err, failure.Arbitration) && !failure.IsKind(err, failure.ArbitrationProtocol) {
		return resolver.Decision{}, errors.Join(arbitrationErr, err)
	}
	if err == nil && decision.Conflicts != nil {
		err = decision.ValidateFor(stop.Conflicts)
	}
	return decision, err
}
