package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"baituber.cn/yanxuan/v2/internal/platform/config"
	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
)

func TestShutdownFlushesLocalAndOTLPExports(t *testing.T) {
	var received atomic.Bool
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Path != "/v1/traces" || r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-protobuf" || !bytes.Contains(body, []byte("export-test-span")) {
			t.Error("unexpected OTLP export")
		}

		received.Store(true)
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	defer collector.Close()
	directory := t.TempDir()
	previous := otel.GetTracerProvider()
	defer otel.SetTracerProvider(previous)
	ctx, closeTrace, err := Open(context.Background(), config.Config{
		TraceEndpoint:    collector.URL + "/v1/traces",
		TraceSampleRatio: 1,
		Logging: config.Logging{
			Directory:  directory,
			MaxSizeMB:  1,
			MaxBackups: 1,
			MaxAgeDays: 1,
		},
	}, "export-test")
	if err != nil {
		t.Fatal(err)
	}

	logging.Info(ctx).Msg("application log")
	_, span := otel.Tracer("test").Start(ctx, "export-test-span")
	span.End()
	closeTrace()
	local, err := os.ReadFile(filepath.Join(directory, "export-test.log"))
	if err != nil || !bytes.Contains(local, []byte("application log")) || !bytes.Contains(local, []byte(span.SpanContext().TraceID().String())) || !received.Load() {
		t.Fatalf("missing local or remote export: %v", err)
	}
}

func TestProcessFileContainsApplicationSQLAndHTTPWithRemoteSamplingOff(t *testing.T) {
	directory := t.TempDir()
	previous := otel.GetTracerProvider()
	defer otel.SetTracerProvider(previous)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	settings := config.Logging{
		Directory:  directory,
		MaxSizeMB:  1,
		MaxBackups: 1,
		MaxAgeDays: 1,
	}
	for _, process := range []string{"admin", "miniapi"} {
		ctx, closeLogs, err := Open(context.Background(), config.Config{Logging: settings}, process)
		if err != nil {
			t.Fatal(err)
		}

		ctx, request := otel.Tracer("test").Start(logging.NewRequest(ctx), "request")
		if request.SpanContext().IsSampled() {
			t.Fatal("remote sampling unexpectedly enabled")
		}

		logging.Info(ctx).Msg("application event")
		listener := ListenerTracer{}
		query := listener.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: "SELECT $1, 'private-value'"})
		listener.TraceQueryEnd(query, nil, pgx.TraceQueryEndData{})
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/private-value?token=private-value", nil)
		if err != nil {
			t.Fatal(err)
		}

		resp, err := (&http.Client{Transport: Transport("wechat")}).Do(req)
		if err != nil {
			t.Fatal(err)
		}

		_ = resp.Body.Close()
		request.End()
		closeLogs()
		data, err := os.ReadFile(filepath.Join(directory, process+".log"))
		if err != nil || bytes.Contains(data, []byte("private-value")) {
			t.Fatalf("missing log or unredacted private data: %v", err)
		}

		found := map[string]bool{}
		for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
			var row map[string]any
			if err := json.Unmarshal(line, &row); err != nil {
				t.Fatal(err)
			}

			if row["process"] != process || row["request_id"] != logging.RequestID(ctx) || row["trace_id"] != request.SpanContext().TraceID().String() {
				t.Fatal("incorrect process or correlation")
			}

			switch row["kind"] {
			case "sql":
				found["sql"] = row["db.query.text"] == "SELECT $1, ?"
			case "http_client":
				found["http"] = row["http.response.status_code"] == float64(502) && row["level"] == "error"
			default:
				if row["message"] == "application event" {
					found["app"] = true
				}
			}
		}

		if !found["sql"] || !found["http"] || !found["app"] {
			t.Fatalf("missing events in %s: %v", process, found)
		}
	}

	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected one file per process, got %d: %v", len(entries), err)
	}
}
