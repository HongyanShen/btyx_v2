package telemetry

import (
	"context"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// The River LISTEN connection uses native pgx and bypasses database/sql instrumentation.
type ListenerTracer struct{}

func (ListenerTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	ctx, span := otel.Tracer("yanxuan/pgx").Start(ctx, "postgresql listener", trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("db.system.name", "postgresql")))
	if text := traceSQL(data.SQL); text != "" {
		span.SetAttributes(attribute.String("db.query.text", text))
	}

	return ctx
}

func (ListenerTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	Finish(trace.SpanFromContext(ctx), data.Err)
}
