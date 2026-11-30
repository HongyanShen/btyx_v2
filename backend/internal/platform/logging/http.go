package logging

import (
	"bytes"
	"context"
	"log"
)

// net/http diagnostics may contain raw URLs, headers or panic values.
func HTTPServerErrors(ctx context.Context) *log.Logger {
	return log.New(serverErrors{ctx: ctx}, "", 0)
}

type serverErrors struct{ ctx context.Context }

func (w serverErrors) Write(data []byte) (int, error) {
	message := "HTTP server error"
	switch {
	case bytes.HasPrefix(data, []byte("http: TLS handshake error")):
		message = "HTTP TLS handshake failed"
	case bytes.HasPrefix(data, []byte("http: panic serving")):
		message = "HTTP connection panic"
	case bytes.HasPrefix(data, []byte("http: Accept error")):
		message = "HTTP accept failed"
	}

	Error(w.ctx, nil).Str("source", "net/http").Msg(message)
	return len(data), nil
}
