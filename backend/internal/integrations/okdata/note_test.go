package okdata

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

func TestNoteRetriesTemporaryLookupFailures(t *testing.T) {
	const noteID = "6b02fb8b000000002a00c82e"
	const target = "https://www.xiaohongshu.com/discovery/item/" + noteID
	const success = `{"code":"ok","data":{"item":{"id":"` + noteID + `","author":{"id":"writer"}}}}`
	const transient = `{"code":"fetch_failed","retry":"yes"}`
	for _, tc := range []struct {
		name       string
		replies    []string
		wantParams []string
		wantOK     bool
	}{
		{"retry ID", []string{transient, success}, []string{"id", "id"}, true},
		{"URL fallback", []string{transient, transient, success}, []string{"id", "id", "url"}, true},
		{"URL returns wrong note", []string{transient, transient, strings.Replace(success, noteID, "different-id", 1)}, []string{"id", "id", "url"}, false},
		{"all attempts fail", []string{transient, transient, transient}, []string{"id", "id", "url"}, false},
		{"permanent failure", []string{`{"code":"unauthorized"}`}, []string{"id"}, false},
		{"provider requested a longer delay", []string{`{"code":"fetch_failed","retry":"yes","retry_after_seconds":60}`}, []string{"id"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := transport
			t.Cleanup(func() { transport = previous })
			var params []string
			var keys []string
			send := func(req *http.Request) (*http.Response, error) {
				if req.URL.Host == "xhslink.cn" {
					return &http.Response{
						StatusCode: http.StatusFound,
						Header:     http.Header{"Location": {target + "?xsec_token=private-fixture#section"}},
						Body:       http.NoBody,
					}, nil
				}

				if req.URL.Host != "api.okdata.online" || req.URL.Path != "/v1/xiaohongshu/notes/get" || len(params) >= len(tc.replies) {
					t.Fatal("unexpected lookup")
				}

				q := req.URL.Query()
				if q.Get("id") == noteID && len(q) == 1 {
					params = append(params, "id")
				} else if q.Get("url") == target && len(q) == 1 {
					params = append(params, "url")
				} else {
					t.Fatal("unexpected note query")
				}

				keys = append(keys, req.Header.Get("Idempotency-Key"))
				body := tc.replies[len(params)-1]
				status := http.StatusBadGateway
				if strings.Contains(body, `"code":"ok"`) {
					status = http.StatusOK
				}

				return &http.Response{
					StatusCode: status,
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			}
			transport = &http.Client{
				CheckRedirect: previous.CheckRedirect,
				Transport:     accountTransport(send),
			}
			post, err := (Client{Key: "test"}).Post(context.Background(), enum.PlatformXiaohongshu, "https://xhslink.cn/o/share")
			if (err == nil) != tc.wantOK || !slices.Equal(params, tc.wantParams) || (tc.wantOK && post.Author.ID != "writer") {
				t.Fatalf("calls %v, error %v", params, err)
			}

			if keys[0] == "" || len(keys) > 1 && keys[0] != keys[1] || len(keys) > 2 && keys[2] == keys[0] {
				t.Fatal("expected one idempotency key per distinct query")
			}
		})
	}
}

func TestPostResolvesNoteShortLinkBeforeLookup(t *testing.T) {
	const id = "6b02fb8b000000002a00c82e"
	const target = "https://www.xiaohongshu.com/discovery/item/" + id + "?xsec_token=test"
	for _, tc := range []struct {
		name     string
		location string
		author   string
		resultID string
		wantAPI  bool
		wantOK   bool
	}{
		{"note", target, "author", id, true, true},
		{"missing author", target, "", id, true, false},
		{"wrong note", target, "author", "another", true, false},
		{"login", "https://www.xiaohongshu.com/login", "", "", false, false},
		{"foreign redirect", "https://example.org/discovery/item/" + id, "", "", false, false},
		{"invalid note ID", "https://www.xiaohongshu.com/discovery/item/short", "", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := transport
			t.Cleanup(func() { transport = previous })
			shortCalls, apiCalls := 0, 0
			send := func(req *http.Request) (*http.Response, error) {
				switch req.URL.Host {
				case "xhslink.cn":
					shortCalls++
					if req.Header.Get("Authorization") != "" || req.Method != http.MethodGet {
						t.Fatal("unexpected share request")
					}

					return &http.Response{
						StatusCode: http.StatusFound,
						Header:     http.Header{"Location": {tc.location}},
						Body:       http.NoBody,
					}, nil
				case "api.okdata.online":
					apiCalls++
					if req.URL.Path != "/v1/xiaohongshu/notes/get" || req.URL.RawQuery != "id="+id {
						t.Fatal("expected lookup with the extracted ID only")
					}

					body := `{"code":"ok","data":{"item":{"id":"` + tc.resultID + `","author":{"id":"` + tc.author + `"}}}}`
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(body)),
					}, nil
				default:
					t.Fatal("unexpected destination")
					return nil, nil
				}
			}
			transport = &http.Client{
				CheckRedirect: previous.CheckRedirect,
				Transport:     accountTransport(send),
			}
			post, err := (Client{Key: "test"}).Post(context.Background(), enum.PlatformXiaohongshu, "https://xhslink.cn/o/sample")
			if shortCalls != 1 || (apiCalls == 1) != tc.wantAPI || (err == nil) != tc.wantOK {
				t.Fatalf("short calls %d, API calls %d, error %v", shortCalls, apiCalls, err)
			}

			if tc.wantOK && (post.ID != id || post.Author.ID != tc.author) {
				t.Fatal("expected verified note and author")
			}
		})
	}
}
