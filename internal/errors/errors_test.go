package errors

import (
	"fmt"
	"testing"
)

func TestExitCodes(t *testing.T) {
	cases := []struct {
		code Code
		want int
	}{
		{InvalidArguments, 2},
		{AuthRequired, 3},
		{AuthSessionExpired, 3},
		{ReadOnlyViolation, 4},
		{RateLimited, 5},
		{NetworkError, 5},
		{APIError, 6},
		{ValidationFailed, 7},
		{ConfirmationRequired, 10},
		{Unknown, 1},
	}
	for _, tc := range cases {
		err := New(tc.code, "msg", CatInternal, false, nil)
		if got := err.ExitCode(); got != tc.want {
			t.Fatalf("ExitCode(%s) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestFromErrorPreservesWrappedCodedError(t *testing.T) {
	base := New(ReadOnlyViolation, "blocked", CatSafety, false, nil)
	wrapped := fmt.Errorf("wrap: %w", base)
	got := FromError(wrapped)
	if got.Code != ReadOnlyViolation || got.ExitCode() != 4 {
		t.Fatalf("unexpected error: %+v", got)
	}
}
