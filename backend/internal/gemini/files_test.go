package gemini

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestFileDurationSeconds(t *testing.T) {
	cases := []struct {
		raw  string
		want float64
	}{
		{"3600.5s", 3600.5},
		{"120s", 120},
		{"0s", 0},
		{"", 0},
		{"invalid", 0},
	}

	for _, tc := range cases {
		var f File
		f.VideoMetadata.VideoDuration = tc.raw
		if got := f.DurationSeconds(); got != tc.want {
			t.Errorf("DurationSeconds(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestUploadAndDeleteFile(t *testing.T) {
	t.Setenv("API_KEY", "test-key")

	t.Run("resumable upload active immediately", func(t *testing.T) {
		step := 0
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					step++
					switch step {
					case 1:
						if r.Header.Get("X-Goog-Upload-Command") != "start" {
							t.Fatalf("expected start command, got %q", r.Header.Get("X-Goog-Upload-Command"))
						}
						resp := jsonResponse(http.StatusOK, `{}`)
						resp.Header.Set("X-Goog-Upload-URL", "https://generativelanguage.googleapis.com/upload/session-123")
						return resp, nil
					case 2:
						if r.Header.Get("X-Goog-Upload-Command") != "upload, finalize" {
							t.Fatalf("expected upload, finalize command, got %q", r.Header.Get("X-Goog-Upload-Command"))
						}
						data, _ := io.ReadAll(r.Body)
						if string(data) != "video-bytes" {
							t.Fatalf("unexpected uploaded body %q", string(data))
						}
						return jsonResponse(http.StatusOK, `{"file":{"name":"files/abc","uri":"https://example/files/abc","mimeType":"video/mp4","state":"ACTIVE"}}`), nil
					case 3:
						if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/v1beta/files/abc") {
							t.Fatalf("unexpected getFile request: %s %s", r.Method, r.URL.Path)
						}
						return jsonResponse(http.StatusOK, `{"name":"files/abc","uri":"https://example/files/abc","mimeType":"video/mp4","state":"ACTIVE","videoMetadata":{"videoDuration":"95.5s"}}`), nil
					default:
						t.Fatalf("unexpected extra request %d", step)
						return nil, nil
					}
				}),
			},
		}

		f, err := c.UploadFile(context.Background(), strings.NewReader("video-bytes"), 11, "video/mp4", "sermon.mp4")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if f.Name != "files/abc" || f.DurationSeconds() != 95.5 {
			t.Fatalf("unexpected file metadata: %+v", f)
		}
	})

	t.Run("missing upload URL returns error", func(t *testing.T) {
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return jsonResponse(http.StatusInternalServerError, "no url"), nil
				}),
			},
		}
		if _, err := c.UploadFile(context.Background(), strings.NewReader("x"), 1, "video/mp4", "x.mp4"); err == nil {
			t.Fatal("expected error when upload URL header is missing")
		}
	})

	t.Run("failed state returns error", func(t *testing.T) {
		step := 0
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					step++
					if step == 1 {
						resp := jsonResponse(http.StatusOK, `{}`)
						resp.Header.Set("X-Goog-Upload-URL", "https://generativelanguage.googleapis.com/upload/session-123")
						return resp, nil
					}
					return jsonResponse(http.StatusOK, `{"file":{"name":"files/abc","state":"FAILED"}}`), nil
				}),
			},
		}
		if _, err := c.UploadFile(context.Background(), strings.NewReader("x"), 1, "video/mp4", "x.mp4"); err == nil {
			t.Fatal("expected error when state is FAILED")
		}
	})

	t.Run("delete file sends DELETE", func(t *testing.T) {
		var method, path string
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					method = r.Method
					path = r.URL.Path
					return jsonResponse(http.StatusOK, `{}`), nil
				}),
			},
		}
		if err := c.DeleteFile(context.Background(), "files/abc"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if method != http.MethodDelete || path != "/v1beta/files/abc" {
			t.Fatalf("got %s %s, want DELETE /v1beta/files/abc", method, path)
		}
	})
}
