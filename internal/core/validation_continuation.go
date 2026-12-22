package core

import "context"

// ValidationContinuation carries fetched, timeout-only NZBs from a capped
// validation pass. Its payload is read-only and local to the caller's retry chain.
type ValidationContinuation struct {
	Cause error
	NZBs  map[string][]byte
}

func (e *ValidationContinuation) Error() string { return e.Cause.Error() }
func (e *ValidationContinuation) Unwrap() error { return e.Cause }

type validationContinuationKey struct{}

type validationPass struct {
	previous *ValidationContinuation
	final    bool
}

// WithValidationPass keeps continuation data scoped to one Resolve call.
func WithValidationPass(ctx context.Context, previous *ValidationContinuation, final bool) context.Context {
	return context.WithValue(ctx, validationContinuationKey{}, validationPass{previous, final})
}

func ValidationPass(ctx context.Context) (*ValidationContinuation, bool) {
	p, _ := ctx.Value(validationContinuationKey{}).(validationPass)
	return p.previous, p.final
}
