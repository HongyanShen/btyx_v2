package tos

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
	sdk "github.com/volcengine/ve-tos-golang-sdk/v2/tos"
)

func TestVideoCopyCompletesUploadOfVerifiedSource(t *testing.T) {
	for _, rejectPart := range []bool{false, true} {
		t.Run(fmt.Sprintf("reject_copy_%t", rejectPart), func(t *testing.T) {
			var calls []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				switch {
				case r.Method == http.MethodPost && q.Has("uploads"):
					calls = append(calls, "start")
					if r.Header.Get("Content-Type") != "video/mp4" || r.Header.Get("X-Tos-Acl") != "private" {
						t.Error("unexpected video metadata")
					}

					fmt.Fprint(w, `{"UploadID":"test-upload"}`)
				case r.Method == http.MethodPut && q.Get("partNumber") == "1":
					calls = append(calls, "copy")
					if r.Header.Get("X-Tos-Copy-Source-If-Match") != "verified-etag" || q.Get("uploadId") != "test-upload" {
						t.Error("source ETag or upload ID missing")
					}

					if rejectPart {
						w.WriteHeader(http.StatusPreconditionFailed)
						fmt.Fprint(w, `{"Code":"PreconditionFailed"}`)
						return
					}

					fmt.Fprint(w, `{"ETag":"part-etag"}`)
				case r.Method == http.MethodPost && q.Get("uploadId") == "test-upload":
					calls = append(calls, "complete")
					if r.Header.Get("X-Tos-Forbid-Overwrite") != "true" {
						t.Error("overwrite protection missing")
					}

					w.Header().Set("X-Tos-Version-Id", "new-version")
					fmt.Fprint(w, `{"ETag":"final-etag"}`)
				case r.Method == http.MethodDelete && q.Get("uploadId") == "test-upload":
					calls = append(calls, "abort")
					w.WriteHeader(http.StatusNoContent)
				default:
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, `{"Code":"unexpected request"}`)
				}
			}))
			defer server.Close()
			client, err := sdk.NewClientV2(server.URL, sdk.WithRegion("cn-beijing"), sdk.WithCustomDomain(true), sdk.WithMaxRetryCount(0))
			if err != nil {
				t.Fatal(err)
			}

			gateway := &Gateway{client: client}
			got, err := gateway.Copy(t.Context(), objectstore.CopyRequest{
				Source: objectstore.Reference{
					Bucket: "dev-bucket",
					Key:    "uploads/test.mp4",
				},
				Destination: objectstore.Reference{
					Bucket: "dev-bucket",
					Key:    "objects/test.mp4",
				},
				SourceETag: "verified-etag",
				FileName:   "test.mp4",
				MediaType:  enum.FileMP4,
			})
			expected := []string{"start", "copy", "complete"}
			if rejectPart {
				expected[2] = "abort"
				if err == nil {
					t.Fatal("changed source was accepted")
				}
			} else if err != nil || got.ETag != "final-etag" || got.VersionID != "new-version" {
				t.Fatalf("missing finished object metadata: %+v, %v", got, err)
			}

			if !slices.Equal(calls, expected) {
				t.Fatalf("storage calls %v, want %v", calls, expected)
			}
		})
	}
}
