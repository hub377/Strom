package ai

import (
	"context"
	"errors"

	"strom/internal/mind"
)

// mindModelError is a model failure that may pass (server down, timeout,
// rate limit, budget): it matches mind.ErrModelFailed, so Mind retries the
// file later, and mind.ErrNoModel, so callers that only know that keep
// working (WP G).
type mindModelError struct{ err error }

func (e *mindModelError) Error() string { return e.err.Error() }
func (e *mindModelError) Unwrap() error { return e.err }
func (e *mindModelError) Is(target error) bool {
	return target == mind.ErrModelFailed || target == mind.ErrNoModel
}

// modelFailed reports whether err says that a configured model was asked and
// did not answer (as opposed to: no model configured, privacy, models off).
func modelFailed(err error) bool {
	var ce *ChainError
	if errors.As(err, &ce) {
		return ce.Failed
	}
	return errors.Is(err, context.DeadlineExceeded)
}
