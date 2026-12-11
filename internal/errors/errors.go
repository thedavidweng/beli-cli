package errors

import (
	"errors"
	"fmt"
	"time"
)

type Code string

const (
	Unknown              Code = "UNKNOWN"
	InvalidArguments     Code = "INVALID_ARGUMENTS"
	AuthRequired         Code = "AUTH_REQUIRED"
	AuthSessionExpired   Code = "AUTH_SESSION_EXPIRED"
	ReadOnlyViolation    Code = "READ_ONLY_VIOLATION"
	ConfirmationRequired Code = "CONFIRMATION_REQUIRED"
	RateLimited          Code = "RATE_LIMITED"
	NetworkError         Code = "NETWORK_ERROR"
	APIError             Code = "API_ERROR"
	ValidationFailed     Code = "VALIDATION_FAILED"
)

type Category string

const (
	CatAuth       Category = "auth"
	CatSafety     Category = "safety"
	CatNetwork    Category = "network"
	CatAPI        Category = "api"
	CatValidation Category = "validation"
	CatInternal   Category = "internal"
)

type Error struct {
	Code         Code     `json:"code"`
	Message      string   `json:"message"`
	Category     Category `json:"category"`
	Retryable    bool     `json:"retryable"`
	RetryAfterMS int64    `json:"retry_after_ms,omitempty"`
	Err          error    `json:"-"`
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error {
	return e.Err
}

func New(code Code, message string, category Category, retryable bool, err error) *Error {
	return &Error{
		Code:      code,
		Message:   message,
		Category:  category,
		Retryable: retryable,
		Err:       err,
	}
}

func NewWithRetryAfter(code Code, message string, category Category, retryable bool, retryAfter time.Duration, err error) *Error {
	return &Error{
		Code:         code,
		Message:      message,
		Category:     category,
		Retryable:    retryable,
		RetryAfterMS: retryAfter.Milliseconds(),
		Err:          err,
	}
}

func FromError(err error) *Error {
	if err == nil {
		return nil
	}
	var coded *Error
	if errors.As(err, &coded) {
		return coded
	}
	return New(Unknown, err.Error(), CatInternal, false, err)
}

func (e *Error) ExitCode() int {
	switch e.Code {
	case InvalidArguments:
		return 2
	case AuthRequired, AuthSessionExpired:
		return 3
	case ReadOnlyViolation:
		return 4
	case RateLimited, NetworkError:
		return 5
	case APIError:
		return 6
	case ValidationFailed:
		return 7
	case ConfirmationRequired:
		return 10
	default:
		return 1
	}
}
