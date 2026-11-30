package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestClientGetAPIKey(t *testing.T) {
	t.Run("explicit apiKey field takes precedence", func(t *testing.T) {
		t.Setenv("API_KEY", "env-key")
		c := &Client{apiKey: "explicit-key"}
		got, err := c.getAPIKey()
		if err != nil || got != "explicit-key" {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, "explicit-key")
		}
	})

	t.Run("falls back to API_KEY then GEMINI_API_KEY", func(t *testing.T) {
		t.Setenv("API_KEY", "primary-key")
		t.Setenv("GEMINI_API_KEY", "secondary-key")
		c := NewClient()
		got, err := c.getAPIKey()
		if err != nil || got != "primary-key" {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, "primary-key")
		}

		t.Setenv("API_KEY", "")
		got, err = c.getAPIKey()
		if err != nil || got != "secondary-key" {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, "secondary-key")
		}
	})

	t.Run("errors when no key is set", func(t *testing.T) {
		t.Setenv("API_KEY", "")
		t.Setenv("GEMINI_API_KEY", "")
		c := NewClient()
		if _, err := c.getAPIKey(); err == nil {
			t.Fatal("expected error when no API key is configured")
		}
	})
}

func TestModelsToTry(t *testing.T) {
	c := NewClient()

	t.Setenv("GEMINI_MODEL", "")
	got := c.modelsToTry()
	want := []string{"gemini-flash-lite-latest", "gemini-3.6-flash", "gemini-3.5-flash-lite"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}

	t.Setenv("GEMINI_MODEL", "gemini-3.6-flash")
	got = c.modelsToTry()
	wantDedup := []string{"gemini-3.6-flash", "gemini-3.5-flash-lite"}
	if strings.Join(got, ",") != strings.Join(wantDedup, ",") {
		t.Fatalf("got %v, want %v", got, wantDedup)
	}
}

func TestGenerateContent(t *testing.T) {
	t.Setenv("API_KEY", "test-key")
	t.Setenv("GEMINI_MODEL", "primary-model")

	t.Run("filters out thought parts and returns text", func(t *testing.T) {
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.Header.Get("x-goog-api-key") != "test-key" {
						t.Fatalf("missing API key header: %q", r.Header.Get("x-goog-api-key"))
					}
					return jsonResponse(http.StatusOK, `{
						"candidates": [{
							"finishReason": "STOP",
							"content": {
								"parts": [
									{"text": "internal thought", "thought": true},
									{"text": "hello "},
									{"text": "world"}
								]
							}
						}]
					}`), nil
				}),
			},
		}

		got, err := c.GenerateContent(context.Background(), map[string]any{"contents": []any{}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "hello world" {
			t.Fatalf("got %q, want %q", got, "hello world")
		}
	})

	t.Run("fails over immediately on 503 and 429", func(t *testing.T) {
		var seen []string
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					seen = append(seen, r.URL.Path)
					switch len(seen) {
					case 1:
						return jsonResponse(http.StatusServiceUnavailable, "overloaded"), nil
					case 2:
						return jsonResponse(http.StatusTooManyRequests, "rate limited"), nil
					default:
						return jsonResponse(http.StatusOK, `{
							"candidates": [{"finishReason": "STOP", "content": {"parts": [{"text": "ok"}]}}]
						}`), nil
					}
				}),
			},
		}

		got, err := c.GenerateContent(context.Background(), map[string]any{"k": "v"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "ok" {
			t.Fatalf("got %q, want ok", got)
		}
		if len(seen) != 3 {
			t.Fatalf("expected 3 requests across 3 models, got %d (%v)", len(seen), seen)
		}
	})

	t.Run("returns error on blocked prompt", func(t *testing.T) {
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return jsonResponse(http.StatusOK, `{"promptFeedback":{"blockReason":"SAFETY"}}`), nil
				}),
			},
		}

		_, err := c.GenerateContent(context.Background(), map[string]any{})
		if err == nil || !strings.Contains(err.Error(), "SAFETY") {
			t.Fatalf("expected SAFETY block error, got %v", err)
		}
	})

	t.Run("returns error on empty candidates or 400", func(t *testing.T) {
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return jsonResponse(http.StatusOK, `{"candidates": []}`), nil
				}),
			},
		}
		if _, err := c.GenerateContent(context.Background(), map[string]any{}); err == nil {
			t.Fatal("expected error for empty candidates")
		}

		c.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusBadRequest, `bad request`), nil
		})
		if _, err := c.GenerateContent(context.Background(), map[string]any{}); err == nil {
			t.Fatal("expected error for 400 status")
		}
	})

	t.Run("propagates transport error after retries", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					if calls == 1 {
						cancel() // avoid 300ms wait on second attempt
					}
					return nil, errors.New("network down")
				}),
			},
		}
		if _, err := c.GenerateContent(ctx, map[string]any{}); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestEmbedText(t *testing.T) {
	t.Setenv("API_KEY", "test-key")

	t.Run("success", func(t *testing.T) {
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					body, _ := io.ReadAll(r.Body)
					r.Body = io.NopCloser(bytes.NewReader(body))
					var req map[string]any
					if err := json.Unmarshal(body, &req); err != nil {
						t.Fatalf("invalid request json: %v", err)
					}
					if req["outputDimensionality"] != float64(768) {
						t.Fatalf("unexpected dimensions: %v", req["outputDimensionality"])
					}
					return jsonResponse(http.StatusOK, `{"embedding":{"values":[0.1,0.2,0.3]}}`), nil
				}),
			},
		}

		vec, err := c.EmbedText(context.Background(), "In the beginning", 768)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(vec) != 3 || vec[0] != 0.1 || vec[2] != 0.3 {
			t.Fatalf("unexpected vector: %v", vec)
		}
	})

	t.Run("non-200 status and bad JSON", func(t *testing.T) {
		c := &Client{
			httpClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return jsonResponse(http.StatusBadGateway, `upstream error`), nil
				}),
			},
		}
		if _, err := c.EmbedText(context.Background(), "hi", 768); err == nil {
			t.Fatal("expected error on 502")
		}

		c.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, `not-json`), nil
		})
		if _, err := c.EmbedText(context.Background(), "hi", 768); err == nil {
			t.Fatal("expected error on invalid JSON")
		}
	})
}
