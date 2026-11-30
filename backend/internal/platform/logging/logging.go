package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync/atomic"

	"github.com/rs/zerolog"
	"github.com/segmentio/ksuid"
	"go.opentelemetry.io/otel/trace"
)

type contextKey struct{}

type scope struct {
	base      zerolog.Logger
	logger    zerolog.Logger
	requestID string
}

var fallback atomic.Pointer[scope]

func init() {
	fallback.Store(newScope(New(os.Stdout, "backend"), ksuid.New().String()))
}

// UseProcessLogger also routes library callbacks with no request context to the process file.
func UseProcessLogger(logger zerolog.Logger) func() {
	process := newScope(logger, ksuid.New().String())
	previous := fallback.Swap(process)
	return func() {
		fallback.CompareAndSwap(process, previous)
	}
}

func New(writer io.Writer, process string) zerolog.Logger {
	return zerolog.New(zerolog.SyncWriter(writer)).
		With().
		Timestamp().
		Str("process", process).
		Logger()
}

func WithLogger(ctx context.Context, logger zerolog.Logger) context.Context {
	return context.WithValue(ctx, contextKey{}, newScope(logger, ksuid.New().String()))
}

func NewRequest(ctx context.Context) context.Context {
	return WithRequestID(ctx, ksuid.New().String())
}

// WithRequestID restores correlation from a trusted persisted job, never raw HTTP input.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	if _, err := ksuid.Parse(requestID); err != nil {
		requestID = ksuid.New().String()
	}

	return context.WithValue(ctx, contextKey{}, newScope(current(ctx).base, requestID))
}

func RequestID(ctx context.Context) string {
	return current(ctx).requestID
}

// ContextRequestID is empty for work started outside an application request or job context.
func ContextRequestID(ctx context.Context) string {
	if attached, ok := ctx.Value(contextKey{}).(*scope); ok {
		return attached.requestID
	}

	return ""
}

func From(ctx context.Context) *zerolog.Logger {
	logger := &current(ctx).logger
	span := trace.SpanContextFromContext(ctx)
	if span.IsValid() {
		scoped := logger.With().Str("trace_id", span.TraceID().String()).Str("span_id", span.SpanID().String()).Logger()
		return &scoped
	}

	return logger
}

func Info(ctx context.Context) *zerolog.Event {
	return From(ctx).Info()
}

func Warn(ctx context.Context) *zerolog.Event {
	return From(ctx).Warn()
}

// Error adds safe diagnostic fields when an underlying error is available.
func Error(ctx context.Context, err error) *zerolog.Event {
	event := From(ctx).Error()
	if err == nil {
		return event
	}

	event.Str("error_type", fmt.Sprintf("%T", err))
	var databaseError interface {
		SQLState() string
	}
	if errors.As(err, &databaseError) {
		event.Str("sql_state", databaseError.SQLState())
	}

	if errors.Is(err, context.Canceled) {
		event.Str("error_code", "context_canceled")
	} else if errors.Is(err, context.DeadlineExceeded) {
		event.Str("error_code", "deadline_exceeded")
	}

	return event
}

func current(ctx context.Context) *scope {
	if attached, ok := ctx.Value(contextKey{}).(*scope); ok {
		return attached
	}

	return fallback.Load()
}

func newScope(base zerolog.Logger, requestID string) *scope {
	return &scope{
		base:      base,
		logger:    base.With().Str("request_id", requestID).Logger(),
		requestID: requestID,
	}
}
