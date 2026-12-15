package grpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// DomainError carries a category and an internal cause; its cause is never sent to peers.
type DomainError struct {
	Code  codes.Code
	Cause error
}

func (e *DomainError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return e.Code.String()
}

func (e *DomainError) Unwrap() error { return e.Cause }

// MapError deliberately discards messages and details, including existing status details.
// Applications needing public validation details should define a separate reviewed mapper.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	code := codes.Internal
	var domain *DomainError
	switch {
	case errors.Is(err, context.Canceled):
		code = codes.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		code = codes.DeadlineExceeded
	case errors.As(err, &domain) && domain != nil:
		code = domain.Code
	default:
		if s, ok := status.FromError(err); ok {
			code = s.Code()
		}
	}
	switch code {
	case codes.InvalidArgument, codes.Unauthenticated, codes.PermissionDenied,
		codes.NotFound, codes.AlreadyExists, codes.FailedPrecondition,
		codes.ResourceExhausted, codes.DeadlineExceeded, codes.Canceled,
		codes.Unavailable, codes.Aborted, codes.OutOfRange, codes.Unimplemented:
		return status.Error(code, code.String())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
