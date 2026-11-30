package logging

import (
	"context"
	"log/slog"

	"github.com/rs/zerolog"
)

// River's warning attributes can include raw errors, job arguments or panic values.
// Keep its normal warning threshold, message and numeric job identifiers.
func RiverLogger(ctx context.Context) *slog.Logger {
	logger := From(ctx).Level(zerolog.WarnLevel).With().Str("source", "river").Logger()
	return slog.New(riverHandler{zerolog.NewSlogHandler(logger)})
}

type riverHandler struct{ slog.Handler }

func (h riverHandler) Handle(ctx context.Context, r slog.Record) error {
	safe := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		if safeRiverAttr(a) {
			safe.AddAttrs(a)
		}

		return true
	})
	return h.Handler.Handle(ctx, safe)
}

func (h riverHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	var safe []slog.Attr
	for _, a := range attrs {
		if safeRiverAttr(a) {
			safe = append(safe, a)
		}
	}

	return riverHandler{h.Handler.WithAttrs(safe)}
}

func (h riverHandler) WithGroup(name string) slog.Handler {
	return riverHandler{h.Handler.WithGroup(name)}
}

func safeRiverAttr(a slog.Attr) bool {
	return a.Value.Kind() == slog.KindInt64 && (a.Key == "job_id" || a.Key == "attempt")
}
