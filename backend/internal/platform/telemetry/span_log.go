package telemetry

import (
	"context"
	"strings"

	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// RecordOnly sends spans to the local processor while preserving the OTLP sampling decision.
type logSampler struct{ sdk.Sampler }

func (s logSampler) ShouldSample(p sdk.SamplingParameters) sdk.SamplingResult {
	result := s.Sampler.ShouldSample(p)
	parent := trace.SpanContextFromContext(p.ParentContext)
	rootSQL := !parent.IsValid() && (strings.HasPrefix(p.Name, "sql.") || strings.HasPrefix(p.Name, "postgresql "))
	if result.Decision == sdk.Drop || rootSQL {
		result.Decision = sdk.RecordOnly
	}

	return result
}

type spanLog struct{ logger zerolog.Logger }

func (l *spanLog) OnStart(parent context.Context, span sdk.ReadWriteSpan) {
	if id := logging.ContextRequestID(parent); id != "" {
		span.SetAttributes(attribute.String("request_id", id))
	}
}

func (l *spanLog) OnEnd(span sdk.ReadOnlySpan) {
	kind := "trace"
	level := zerolog.InfoLevel
	if span.Status().Code == codes.Error {
		level = zerolog.ErrorLevel
	}

	for _, a := range span.Attributes() {
		switch a.Key {
		case "db.system.name":
			kind = "sql"
			if a.Value.AsString() == "redis" {
				kind = "redis"
			}
		case "http.request.method":
			if span.SpanKind() == trace.SpanKindClient {
				kind = "http_client"
			}
		case "error.type":
			level = zerolog.ErrorLevel
		}
	}

	event := l.logger.WithLevel(level).Str("kind", kind).
		Str("trace_id", span.SpanContext().TraceID().String()).Str("span_id", span.SpanContext().SpanID().String()).
		Time("start_time", span.StartTime()).
		Str("duration", span.EndTime().Sub(span.StartTime()).String())
	if parent := span.Parent(); parent.IsValid() {
		event.Str("parent_span_id", parent.SpanID().String())
	}

	for _, a := range span.Attributes() {
		event.Interface(string(a.Key), a.Value.AsInterface())
	}

	var events *zerolog.Array
	for _, e := range span.Events() {
		// SDK exception events can carry raw errors and stack traces.
		if e.Name == "exception" {
			continue
		}

		if events == nil {
			events = zerolog.Arr()
		}

		detail := zerolog.Dict().Str("name", e.Name).Time("time", e.Time)
		for _, a := range e.Attributes {
			detail.Interface(string(a.Key), a.Value.AsInterface())
		}

		events.Dict(detail)
	}

	if events != nil {
		event.Array("events", events)
	}

	event.Msg(span.Name())
}

func (l *spanLog) ForceFlush(context.Context) error {
	return nil
}

func (l *spanLog) Shutdown(context.Context) error {
	return nil
}
