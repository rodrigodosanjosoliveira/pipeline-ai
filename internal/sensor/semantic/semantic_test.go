package semantic_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic"
)

func TestEvalNoul_HappyPath(t *testing.T) {
	tests := []struct {
		name           string
		serverResponse string
		req            semantic.EvalRequest
		wantDecision   bool
		wantConfidence float64
		wantReason     string
	}{
		{
			name:           "positive decision with high confidence",
			serverResponse: `{"decision": true, "confidence": 0.95, "reason": "All checks passed"}`,
			req: semantic.EvalRequest{
				State:     "active",
				Question:  "Is this safe?",
				Threshold: 0.8,
			},
			wantDecision:   true,
			wantConfidence: 0.95,
			wantReason:     "All checks passed",
		},
		{
			name:           "negative decision with high confidence",
			serverResponse: `{"decision": false, "confidence": 0.89, "reason": "Safety violation detected"}`,
			req: semantic.EvalRequest{
				State:     "active",
				Question:  "Does it violate rules?",
				Threshold: 0.7,
			},
			wantDecision:   false,
			wantConfidence: 0.89,
			wantReason:     "Safety violation detected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedHeader http.Header
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				capturedHeader = r.Header.Clone()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(tt.serverResponse))
			}))
			defer server.Close()

			apiKey := "test-secret-key-abc"
			client := semantic.NewClient(semantic.ClientConfig{
				Endpoint:     server.URL,
				APIKey:       apiKey,
				Timeout:      2 * time.Second,
				MaxBodyBytes: 1048576,
			})

			ctx := context.Background()
			decision, err := client.EvalNoul(ctx, tt.req)
			if err != nil {
				t.Fatalf("EvalNoul returned unexpected error: %v", err)
			}
			if decision == nil {
				t.Fatal("expected non-nil decision, got nil")
			}
			if decision.Decision != tt.wantDecision {
				t.Errorf("expected Decision=%v, got %v", tt.wantDecision, decision.Decision)
			}
			if decision.Confidence != tt.wantConfidence {
				t.Errorf("expected Confidence=%v, got %v", tt.wantConfidence, decision.Confidence)
			}
			if decision.Reason != tt.wantReason {
				t.Errorf("expected Reason=%q, got %q", tt.wantReason, decision.Reason)
			}

			// Verify Authorization header is sent
			authHeader := capturedHeader.Get("Authorization")
			if !strings.Contains(authHeader, apiKey) {
				t.Errorf("expected Authorization header to contain API key, got: %q", authHeader)
			}
		})
	}
}

func TestEvalNoul_ConfidenceThreshold(t *testing.T) {
	tests := []struct {
		name           string
		serverResponse string
		req            semantic.EvalRequest
		wantErr        error
	}{
		{
			name:           "confidence equal to threshold succeeds",
			serverResponse: `{"decision": true, "confidence": 0.80, "reason": "Exact match"}`,
			req: semantic.EvalRequest{
				State:     "active",
				Question:  "Valid?",
				Threshold: 0.80,
			},
			wantErr: nil,
		},
		{
			name:           "confidence above threshold succeeds",
			serverResponse: `{"decision": true, "confidence": 0.90, "reason": "High confidence"}`,
			req: semantic.EvalRequest{
				State:     "active",
				Question:  "Valid?",
				Threshold: 0.80,
			},
			wantErr: nil,
		},
		{
			name:           "confidence below threshold fails with ErrInsufficientConfidence",
			serverResponse: `{"decision": true, "confidence": 0.65, "reason": "Low confidence"}`,
			req: semantic.EvalRequest{
				State:     "active",
				Question:  "Valid?",
				Threshold: 0.80,
			},
			wantErr: semantic.ErrInsufficientConfidence,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(tt.serverResponse))
			}))
			defer server.Close()

			client := semantic.NewClient(semantic.ClientConfig{
				Endpoint:     server.URL,
				APIKey:       "key-123",
				Timeout:      2 * time.Second,
				MaxBodyBytes: 1048576,
			})

			_, err := client.EvalNoul(context.Background(), tt.req)
			if tt.wantErr == nil && err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) && !strings.Contains(err.Error(), tt.wantErr.Error()) {
					t.Fatalf("expected error %v, got: %v", tt.wantErr, err)
				}
			}
		})
	}
}

func TestEvalNoul_Validation(t *testing.T) {
	tests := []struct {
		name    string
		req     semantic.EvalRequest
		wantErr bool
	}{
		{
			name: "empty state returns error",
			req: semantic.EvalRequest{
				State:     "",
				Question:  "Valid?",
				Threshold: 0.8,
			},
			wantErr: true,
		},
		{
			name: "empty question returns error",
			req: semantic.EvalRequest{
				State:     "active",
				Question:  "",
				Threshold: 0.8,
			},
			wantErr: true,
		},
		{
			name: "both state and question empty returns error",
			req: semantic.EvalRequest{
				State:     "",
				Question:  "",
				Threshold: 0.8,
			},
			wantErr: true,
		},
		{
			name: "negative threshold returns error",
			req: semantic.EvalRequest{
				State:     "active",
				Question:  "Valid?",
				Threshold: -0.1,
			},
			wantErr: true,
		},
		{
			name: "threshold above 1.0 returns error",
			req: semantic.EvalRequest{
				State:     "active",
				Question:  "Valid?",
				Threshold: 1.05,
			},
			wantErr: true,
		},
	}

	client := semantic.NewClient(semantic.ClientConfig{
		Endpoint:     "http://localhost:9999",
		APIKey:       "key-123",
		Timeout:      2 * time.Second,
		MaxBodyBytes: 1048576,
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.EvalNoul(context.Background(), tt.req)
			if (err != nil) != tt.wantErr {
				t.Errorf("EvalNoul() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && err != nil && !errors.Is(err, semantic.ErrInvalidRequest) && !strings.Contains(err.Error(), "invalid request") {
				t.Errorf("expected ErrInvalidRequest, got: %v", err)
			}
		})
	}
}

func TestEvalNoul_Security_TokenRedaction(t *testing.T) {
	// SEC-01: Request errors MUST NOT leak the authentication token
	secretKey := "super-secret-jev-api-token-987654321"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate server error
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`internal server crash`))
	}))
	defer server.Close()

	client := semantic.NewClient(semantic.ClientConfig{
		Endpoint:     server.URL,
		APIKey:       secretKey,
		Timeout:      2 * time.Second,
		MaxBodyBytes: 1048576,
	})

	req := semantic.EvalRequest{
		State:     "active",
		Question:  "Is this safe?",
		Threshold: 0.8,
	}

	_, err := client.EvalNoul(context.Background(), req)
	if err == nil {
		t.Fatal("expected error from 500 response, got nil")
	}

	if strings.Contains(err.Error(), secretKey) {
		t.Fatalf("SEC-01 VIOLATION: error message leaked secret APIKey: %s", err.Error())
	}
}

func TestEvalNoul_Security_MaxBodyBytes(t *testing.T) {
	// SEC-02: Malicious oversized payload must be rejected by MaxBodyBytes
	maxAllowed := int64(512)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// Send 100KB payload, exceeding the 512-byte limit
		junk := strings.Repeat("A", 100*1024)
		_, _ = io.WriteString(w, `{"decision": true, "reason": "`+junk+`"}`)
	}))
	defer server.Close()

	client := semantic.NewClient(semantic.ClientConfig{
		Endpoint:     server.URL,
		APIKey:       "key-test",
		Timeout:      2 * time.Second,
		MaxBodyBytes: maxAllowed,
	})

	req := semantic.EvalRequest{
		State:     "active",
		Question:  "Is this safe?",
		Threshold: 0.8,
	}

	_, err := client.EvalNoul(context.Background(), req)
	if err == nil {
		t.Fatal("expected error due to response exceeding MaxBodyBytes, got nil")
	}

	if !errors.Is(err, semantic.ErrResponseTooLarge) && !strings.Contains(strings.ToLower(err.Error()), "body") && !strings.Contains(strings.ToLower(err.Error()), "exceed") {
		t.Errorf("expected ErrResponseTooLarge or payload size limit error, got: %v", err)
	}
}

func TestEvalNoul_Security_ContextTimeout(t *testing.T) {
	// SEC-03: Context timeout and cancellation
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"decision": true, "confidence": 0.9, "reason": "ok"}`))
	}))
	defer server.Close()

	client := semantic.NewClient(semantic.ClientConfig{
		Endpoint:     server.URL,
		APIKey:       "key-test",
		Timeout:      2 * time.Second,
		MaxBodyBytes: 1048576,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	req := semantic.EvalRequest{
		State:     "active",
		Question:  "Is this safe?",
		Threshold: 0.8,
	}

	_, err := client.EvalNoul(ctx, req)
	if err == nil {
		t.Fatal("expected context timeout error, got nil")
	}

	if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("expected context.DeadlineExceeded, got: %v", err)
	}
}

func TestEvalNoul_HTTPErrors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantErr    error
	}{
		{
			name:       "401 Unauthorized returns ErrUnauthorized",
			statusCode: http.StatusUnauthorized,
			body:       `{"error": "unauthorized"}`,
			wantErr:    semantic.ErrUnauthorized,
		},
		{
			name:       "500 Internal Server Error returns ErrServerFailure",
			statusCode: http.StatusInternalServerError,
			body:       `{"error": "internal error"}`,
			wantErr:    semantic.ErrServerFailure,
		},
		{
			name:       "200 OK with malformed json returns error",
			statusCode: http.StatusOK,
			body:       `{"decision": true, confidence: invalid-json`,
			wantErr:    nil, // Should return a parse error
		},
		{
			name:       "200 OK with empty body returns error",
			statusCode: http.StatusOK,
			body:       ``,
			wantErr:    nil, // Should return a parse error
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			client := semantic.NewClient(semantic.ClientConfig{
				Endpoint:     server.URL,
				APIKey:       "key-test",
				Timeout:      2 * time.Second,
				MaxBodyBytes: 1048576,
			})

			req := semantic.EvalRequest{
				State:     "active",
				Question:  "Is this safe?",
				Threshold: 0.8,
			}

			_, err := client.EvalNoul(context.Background(), req)
			if err == nil {
				t.Fatalf("expected error for status %d, got nil", tt.statusCode)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) && !strings.Contains(err.Error(), tt.wantErr.Error()) {
				t.Errorf("expected error %v, got: %v", tt.wantErr, err)
			}
		})
	}
}

func TestClient_Availability(t *testing.T) {
	t.Run("IsConfigured", func(t *testing.T) {
		tests := []struct {
			name     string
			cfg      semantic.ClientConfig
			wantConf bool
		}{
			{
				name:     "empty config returns false",
				cfg:      semantic.ClientConfig{},
				wantConf: false,
			},
			{
				name: "endpoint only returns false",
				cfg: semantic.ClientConfig{
					Endpoint: "https://api.jev.ai",
				},
				wantConf: false,
			},
			{
				name: "api key only returns false",
				cfg: semantic.ClientConfig{
					APIKey: "secret-key",
				},
				wantConf: false,
			},
			{
				name: "endpoint and api key returns true",
				cfg: semantic.ClientConfig{
					Endpoint: "https://api.jev.ai",
					APIKey:   "secret-key",
				},
				wantConf: true,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				c := semantic.NewClient(tt.cfg)
				if got := c.IsConfigured(); got != tt.wantConf {
					t.Errorf("IsConfigured() = %v, want %v", got, tt.wantConf)
				}
			})
		}
	})

	t.Run("CheckAvailable", func(t *testing.T) {
		// Healthy server
		serverOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer serverOK.Close()

		clientOK := semantic.NewClient(semantic.ClientConfig{
			Endpoint: serverOK.URL,
			APIKey:   "key",
			Timeout:  1 * time.Second,
		})
		if !clientOK.CheckAvailable(context.Background()) {
			t.Errorf("CheckAvailable() = false for healthy server, want true")
		}

		// Unavailable server / 503
		serverFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer serverFail.Close()

		clientFail := semantic.NewClient(semantic.ClientConfig{
			Endpoint: serverFail.URL,
			APIKey:   "key",
			Timeout:  1 * time.Second,
		})
		if clientFail.CheckAvailable(context.Background()) {
			t.Errorf("CheckAvailable() = true for 503 server, want false")
		}
	})
}

func TestParseNoulResponse(t *testing.T) {
	tests := []struct {
		name           string
		input          []byte
		wantDecision   bool
		wantConfidence float64
		wantReason     string
		wantErr        bool
	}{
		{
			name:           "valid positive payload",
			input:          []byte(`{"decision": true, "confidence": 0.95, "reason": "Valid pattern"}`),
			wantDecision:   true,
			wantConfidence: 0.95,
			wantReason:     "Valid pattern",
			wantErr:        false,
		},
		{
			name:           "valid negative payload",
			input:          []byte(`{"decision": false, "confidence": 0.12, "reason": "Anomaly detected"}`),
			wantDecision:   false,
			wantConfidence: 0.12,
			wantReason:     "Anomaly detected",
			wantErr:        false,
		},
		{
			name:    "empty input returns error",
			input:   []byte(``),
			wantErr: true,
		},
		{
			name:    "malformed json returns error",
			input:   []byte(`{"decision": `),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dec, err := semantic.ParseNoulResponse(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseNoulResponse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if dec == nil {
					t.Fatal("expected non-nil decision, got nil")
				}
				if dec.Decision != tt.wantDecision {
					t.Errorf("expected Decision=%v, got %v", tt.wantDecision, dec.Decision)
				}
				if dec.Confidence != tt.wantConfidence {
					t.Errorf("expected Confidence=%v, got %v", tt.wantConfidence, dec.Confidence)
				}
				if dec.Reason != tt.wantReason {
					t.Errorf("expected Reason=%q, got %q", tt.wantReason, dec.Reason)
				}
			}
		})
	}
}

func TestParseChoiceResponse(t *testing.T) {
	tests := []struct {
		name           string
		input          []byte
		wantSelected   string
		wantConfidence float64
		wantReason     string
		wantErr        bool
	}{
		{
			name:           "valid choice payload with options and reason",
			input:          []byte(`{"selected": "bugfix", "confidence": 0.91, "options": {"feature": 0.05, "bugfix": 0.91, "refactor": 0.04}, "reason": "Fixes panic on nil pointer"}`),
			wantSelected:   "bugfix",
			wantConfidence: 0.91,
			wantReason:     "Fixes panic on nil pointer",
			wantErr:        false,
		},
		{
			name:    "empty input returns error",
			input:   []byte(``),
			wantErr: true,
		},
		{
			name:    "malformed json returns error",
			input:   []byte(`{"selected": "bugfix", "confidence": `),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dec, err := semantic.ParseChoiceResponse(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseChoiceResponse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if dec == nil {
					t.Fatal("expected non-nil ChoiceDecision, got nil")
				}
				if dec.Selected != tt.wantSelected {
					t.Errorf("expected Selected=%q, got %q", tt.wantSelected, dec.Selected)
				}
				if dec.Confidence != tt.wantConfidence {
					t.Errorf("expected Confidence=%v, got %v", tt.wantConfidence, dec.Confidence)
				}
				if dec.Reason != tt.wantReason {
					t.Errorf("expected Reason=%q, got %q", tt.wantReason, dec.Reason)
				}
			}
		})
	}
}

func TestParseScoreResponse(t *testing.T) {
	tests := []struct {
		name         string
		input        []byte
		wantScore    float64
		wantMaxScore float64
		wantReason   string
		wantErr      bool
	}{
		{
			name:         "valid score payload",
			input:        []byte(`{"score": 8.5, "max_score": 10.0, "reason": "Clean architecture and full test coverage"}`),
			wantScore:    8.5,
			wantMaxScore: 10.0,
			wantReason:   "Clean architecture and full test coverage",
			wantErr:      false,
		},
		{
			name:    "empty input returns error",
			input:   []byte(`   `),
			wantErr: true,
		},
		{
			name:    "malformed json returns error",
			input:   []byte(`{"score": "not-a-number"}`),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dec, err := semantic.ParseScoreResponse(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseScoreResponse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if dec == nil {
					t.Fatal("expected non-nil ScoreDecision, got nil")
				}
				if dec.Score != tt.wantScore {
					t.Errorf("expected Score=%v, got %v", tt.wantScore, dec.Score)
				}
				if dec.MaxScore != tt.wantMaxScore {
					t.Errorf("expected MaxScore=%v, got %v", tt.wantMaxScore, dec.MaxScore)
				}
				if dec.Reason != tt.wantReason {
					t.Errorf("expected Reason=%q, got %q", tt.wantReason, dec.Reason)
				}
			}
		})
	}
}

func TestEvalChoice(t *testing.T) {
	tests := []struct {
		name           string
		serverStatus   int
		serverResponse string
		req            semantic.EvalRequest
		maxBodyBytes   int64
		wantSelected   string
		wantConfidence float64
		wantErr        error
	}{
		{
			name:           "happy path selects valid option above threshold",
			serverStatus:   http.StatusOK,
			serverResponse: `{"selected": "refactor", "confidence": 0.88, "options": {"feature": 0.05, "bugfix": 0.07, "refactor": 0.88}, "reason": "Code restructuring only"}`,
			req: semantic.EvalRequest{
				State:     "diff content",
				Question:  "Classify change type",
				Threshold: 0.80,
				Mode:      "choice",
				Choices:   []string{"feature", "bugfix", "refactor"},
			},
			wantSelected:   "refactor",
			wantConfidence: 0.88,
			wantErr:        nil,
		},
		{
			name:           "SEC-01 fewer than 2 choices returns ErrInvalidRequest",
			serverStatus:   http.StatusOK,
			serverResponse: `{"selected": "feature", "confidence": 0.99}`,
			req: semantic.EvalRequest{
				State:     "diff content",
				Question:  "Classify change type",
				Threshold: 0.80,
				Choices:   []string{"feature"},
			},
			wantErr: semantic.ErrInvalidRequest,
		},
		{
			name:           "SEC-01 empty choices returns ErrInvalidRequest",
			serverStatus:   http.StatusOK,
			serverResponse: `{"selected": "feature", "confidence": 0.99}`,
			req: semantic.EvalRequest{
				State:     "diff content",
				Question:  "Classify change type",
				Threshold: 0.80,
				Choices:   nil,
			},
			wantErr: semantic.ErrInvalidRequest,
		},
		{
			name:           "SEC-01 hallucinated option not in Choices returns ErrInvalidChoice",
			serverStatus:   http.StatusOK,
			serverResponse: `{"selected": "hotfix", "confidence": 0.95, "reason": "Invented category"}`,
			req: semantic.EvalRequest{
				State:     "diff content",
				Question:  "Classify change type",
				Threshold: 0.80,
				Choices:   []string{"feature", "bugfix", "refactor"},
			},
			wantErr: semantic.ErrInvalidChoice,
		},
		{
			name:           "SEC-01 empty selected option returns ErrInvalidChoice",
			serverStatus:   http.StatusOK,
			serverResponse: `{"selected": "", "confidence": 0.95, "reason": "No option selected"}`,
			req: semantic.EvalRequest{
				State:     "diff content",
				Question:  "Classify change type",
				Threshold: 0.80,
				Choices:   []string{"feature", "bugfix"},
			},
			wantErr: semantic.ErrInvalidChoice,
		},
		{
			name:           "SEC-01 confidence below threshold returns ErrInsufficientConfidence",
			serverStatus:   http.StatusOK,
			serverResponse: `{"selected": "feature", "confidence": 0.70, "reason": "Uncertain"}`,
			req: semantic.EvalRequest{
				State:     "diff content",
				Question:  "Classify change type",
				Threshold: 0.85,
				Choices:   []string{"feature", "bugfix"},
			},
			wantErr: semantic.ErrInsufficientConfidence,
		},
		{
			name:           "SEC-03 response exceeding MaxBodyBytes returns ErrResponseTooLarge",
			serverStatus:   http.StatusOK,
			serverResponse: `{"selected": "feature", "confidence": 0.95, "reason": "` + strings.Repeat("X", 1024) + `"}`,
			req: semantic.EvalRequest{
				State:     "diff content",
				Question:  "Classify change type",
				Threshold: 0.80,
				Choices:   []string{"feature", "bugfix"},
			},
			maxBodyBytes: 128,
			wantErr:      semantic.ErrResponseTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.serverStatus)
				_, _ = w.Write([]byte(tt.serverResponse))
			}))
			defer server.Close()

			maxBytes := tt.maxBodyBytes
			if maxBytes == 0 {
				maxBytes = 1048576
			}
			secretKey := "secret-choice-api-key-999"
			client := semantic.NewClient(semantic.ClientConfig{
				Endpoint:     server.URL,
				APIKey:       secretKey,
				Timeout:      2 * time.Second,
				MaxBodyBytes: maxBytes,
			})

			dec, err := client.EvalChoice(context.Background(), tt.req)
			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got: %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("EvalChoice unexpected error: %v", err)
			}
			if dec.Selected != tt.wantSelected {
				t.Errorf("Selected = %q, want %q", dec.Selected, tt.wantSelected)
			}
			if dec.Confidence != tt.wantConfidence {
				t.Errorf("Confidence = %v, want %v", dec.Confidence, tt.wantConfidence)
			}
		})
	}

	t.Run("SEC-03 token redaction on error in EvalChoice", func(t *testing.T) {
		secretKey := "choice-secret-token-777"
		client := semantic.NewClient(semantic.ClientConfig{
			Endpoint: "http://127.0.0.1:0/" + secretKey,
			APIKey:   secretKey,
			Timeout:  100 * time.Millisecond,
		})
		_, err := client.EvalChoice(context.Background(), semantic.EvalRequest{
			State:     "state",
			Question:  "question?",
			Threshold: 0.8,
			Choices:   []string{"a", "b"},
		})
		if err == nil {
			t.Fatal("expected network error, got nil")
		}
		if strings.Contains(err.Error(), secretKey) {
			t.Fatalf("SEC-03 violation: EvalChoice error leaked secret APIKey: %v", err)
		}
	})
}

func TestEvalScore(t *testing.T) {
	tests := []struct {
		name           string
		serverStatus   int
		serverResponse string
		req            semantic.EvalRequest
		maxBodyBytes   int64
		wantScore      float64
		wantMaxScore   float64
		wantErr        error
	}{
		{
			name:           "happy path normalized ratio meets threshold",
			serverStatus:   http.StatusOK,
			serverResponse: `{"score": 8.5, "max_score": 10.0, "reason": "Well tested"}`,
			req: semantic.EvalRequest{
				State:     "code",
				Question:  "Rate quality",
				Threshold: 0.80,
				Mode:      "score",
				MaxScore:  10.0,
			},
			wantScore:    8.5,
			wantMaxScore: 10.0,
			wantErr:      nil,
		},
		{
			name:           "SEC-02 negative score returns ErrInvalidScore",
			serverStatus:   http.StatusOK,
			serverResponse: `{"score": -1.0, "max_score": 10.0, "reason": "Negative"}`,
			req: semantic.EvalRequest{
				State:     "code",
				Question:  "Rate quality",
				Threshold: 0.50,
				MaxScore:  10.0,
			},
			wantErr: semantic.ErrInvalidScore,
		},
		{
			name:           "SEC-02 non-positive max_score returns ErrInvalidScore",
			serverStatus:   http.StatusOK,
			serverResponse: `{"score": 5.0, "max_score": 0.0, "reason": "Zero max"}`,
			req: semantic.EvalRequest{
				State:     "code",
				Question:  "Rate quality",
				Threshold: 0.50,
				MaxScore:  0.0,
			},
			wantErr: semantic.ErrInvalidScore,
		},
		{
			name:           "SEC-02 score greater than max_score returns ErrInvalidScore",
			serverStatus:   http.StatusOK,
			serverResponse: `{"score": 12.0, "max_score": 10.0, "reason": "Overflow"}`,
			req: semantic.EvalRequest{
				State:     "code",
				Question:  "Rate quality",
				Threshold: 0.50,
				MaxScore:  10.0,
			},
			wantErr: semantic.ErrInvalidScore,
		},
		{
			name:           "SEC-02 normalized score below threshold returns ErrInsufficientConfidence",
			serverStatus:   http.StatusOK,
			serverResponse: `{"score": 7.0, "max_score": 10.0, "reason": "Below 0.8 threshold"}`,
			req: semantic.EvalRequest{
				State:     "code",
				Question:  "Rate quality",
				Threshold: 0.80,
				MaxScore:  10.0,
			},
			wantErr: semantic.ErrInsufficientConfidence,
		},
		{
			name:           "SEC-03 response exceeding MaxBodyBytes returns ErrResponseTooLarge",
			serverStatus:   http.StatusOK,
			serverResponse: `{"score": 9.0, "max_score": 10.0, "reason": "` + strings.Repeat("Y", 1024) + `"}`,
			req: semantic.EvalRequest{
				State:     "code",
				Question:  "Rate quality",
				Threshold: 0.80,
				MaxScore:  10.0,
			},
			maxBodyBytes: 128,
			wantErr:      semantic.ErrResponseTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.serverStatus)
				_, _ = w.Write([]byte(tt.serverResponse))
			}))
			defer server.Close()

			maxBytes := tt.maxBodyBytes
			if maxBytes == 0 {
				maxBytes = 1048576
			}
			client := semantic.NewClient(semantic.ClientConfig{
				Endpoint:     server.URL,
				APIKey:       "score-key-123",
				Timeout:      2 * time.Second,
				MaxBodyBytes: maxBytes,
			})

			dec, err := client.EvalScore(context.Background(), tt.req)
			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got: %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("EvalScore unexpected error: %v", err)
			}
			if dec.Score != tt.wantScore {
				t.Errorf("Score = %v, want %v", dec.Score, tt.wantScore)
			}
			if dec.MaxScore != tt.wantMaxScore {
				t.Errorf("MaxScore = %v, want %v", dec.MaxScore, tt.wantMaxScore)
			}
		})
	}

	t.Run("SEC-03 token redaction on error in EvalScore", func(t *testing.T) {
		secretKey := "score-secret-token-888"
		client := semantic.NewClient(semantic.ClientConfig{
			Endpoint: "http://127.0.0.1:0/" + secretKey,
			APIKey:   secretKey,
			Timeout:  100 * time.Millisecond,
		})
		_, err := client.EvalScore(context.Background(), semantic.EvalRequest{
			State:     "state",
			Question:  "question?",
			Threshold: 0.8,
			MaxScore:  10.0,
		})
		if err == nil {
			t.Fatal("expected network error, got nil")
		}
		if strings.Contains(err.Error(), secretKey) {
			t.Fatalf("SEC-03 violation: EvalScore error leaked secret APIKey: %v", err)
		}
	})
}

func TestGeminiProvider_EvalModesAndSecurity(t *testing.T) {
	apiKey := "gem-secret-123"

	t.Run("Headers and structured payload for Gemini REST generateContent", func(t *testing.T) {
		var capturedReq *http.Request
		var capturedBody []byte

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq = r
			bodyBytes, _ := io.ReadAll(r.Body)
			capturedBody = bodyBytes
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"decision\":true,\"confidence\":0.92,\"reason\":\"ok\"}"}]}}]}`))
		}))
		defer srv.Close()

		client := semantic.NewClient(semantic.ClientConfig{
			Provider:      semantic.ProviderGemini,
			Endpoint:      srv.URL,
			APIKey:        apiKey,
			Model:         semantic.DefaultGeminiModel,
			ThinkingLevel: semantic.DefaultGeminiThinkingLevel,
			Timeout:       2 * time.Second,
		})

		ctx := context.Background()
		_, err := client.EvalNoul(ctx, semantic.EvalRequest{
			State:     "func test() {}",
			Question:  "isValid?",
			Threshold: 0.8,
		})
		if err != nil {
			t.Fatalf("EvalNoul returned unexpected error: %v", err)
		}

		if capturedReq.Method != http.MethodPost {
			t.Errorf("HTTP method = %q, want %q", capturedReq.Method, http.MethodPost)
		}
		if capturedReq.Header.Get("x-goog-api-key") != apiKey {
			t.Errorf("x-goog-api-key header = %q, want %q", capturedReq.Header.Get("x-goog-api-key"), apiKey)
		}
		if authHeader := capturedReq.Header.Get("Authorization"); authHeader != "" {
			t.Errorf("Authorization header must not be present for Gemini provider, got %q", authHeader)
		}
		if strings.Contains(capturedReq.URL.RawQuery, "key=") {
			t.Errorf("URL query params must not contain 'key=', got %q", capturedReq.URL.RawQuery)
		}

		var payload map[string]any
		if err := json.Unmarshal(capturedBody, &payload); err != nil {
			t.Fatalf("request body is not valid JSON: %v", err)
		}

		if _, ok := payload["contents"]; !ok {
			t.Errorf("request payload missing 'contents' field: %s", string(capturedBody))
		}

		genCfg, ok := payload["generationConfig"].(map[string]any)
		if !ok {
			t.Fatalf("request payload missing 'generationConfig': %s", string(capturedBody))
		}

		if genCfg["responseMimeType"] != "application/json" {
			t.Errorf("generationConfig.responseMimeType = %v, want 'application/json'", genCfg["responseMimeType"])
		}
		if _, ok := genCfg["responseSchema"]; !ok {
			t.Errorf("generationConfig.responseSchema missing from payload: %v", genCfg)
		}

		thinkingCfg, ok := genCfg["thinkingConfig"].(map[string]any)
		if !ok {
			t.Fatalf("generationConfig.thinkingConfig missing from payload: %v", genCfg)
		}
		if thinkingCfg["thinkingLevel"] != "low" {
			t.Errorf("thinkingConfig.thinkingLevel = %v, want 'low'", thinkingCfg["thinkingLevel"])
		}
	})

	t.Run("EvalNoul decodes response fields", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"decision\":true,\"confidence\":0.92,\"reason\":\"ok\"}"}]}}]}`))
		}))
		defer srv.Close()

		client := semantic.NewClient(semantic.ClientConfig{
			Provider:      semantic.ProviderGemini,
			Endpoint:      srv.URL,
			APIKey:        apiKey,
			Model:         semantic.DefaultGeminiModel,
			ThinkingLevel: semantic.DefaultGeminiThinkingLevel,
			Timeout:       2 * time.Second,
		})

		dec, err := client.EvalNoul(context.Background(), semantic.EvalRequest{
			State:     "active",
			Question:  "ok?",
			Threshold: 0.8,
		})
		if err != nil {
			t.Fatalf("EvalNoul returned error: %v", err)
		}
		if !dec.Decision {
			t.Errorf("Decision = %v, want true", dec.Decision)
		}
		if dec.Confidence != 0.92 {
			t.Errorf("Confidence = %v, want 0.92", dec.Confidence)
		}
		if dec.Reason != "ok" {
			t.Errorf("Reason = %q, want 'ok'", dec.Reason)
		}
	})

	t.Run("EvalChoice succeeds on valid choice and rejects SEC-01 hallucinated option", func(t *testing.T) {
		var respText string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"candidates":[{"content":{"parts":[{"text":%q}]}}]}`, respText)))
		}))
		defer srv.Close()

		client := semantic.NewClient(semantic.ClientConfig{
			Provider:      semantic.ProviderGemini,
			Endpoint:      srv.URL,
			APIKey:        apiKey,
			Model:         semantic.DefaultGeminiModel,
			ThinkingLevel: semantic.DefaultGeminiThinkingLevel,
			Timeout:       2 * time.Second,
		})

		// 1. Success with valid option
		respText = `{"selected":"feat","confidence":0.95,"options":{"feat":0.95,"fix":0.05},"reason":"feature detected"}`
		dec, err := client.EvalChoice(context.Background(), semantic.EvalRequest{
			State:     "add new function",
			Question:  "type?",
			Threshold: 0.8,
			Choices:   []string{"feat", "fix"},
		})
		if err != nil {
			t.Fatalf("EvalChoice returned unexpected error: %v", err)
		}
		if dec.Selected != "feat" {
			t.Errorf("Selected = %q, want 'feat'", dec.Selected)
		}

		// 2. Hallucinated option outside Choices rejected with ErrInvalidChoice (SEC-01)
		respText = `{"selected":"refactor","confidence":0.98,"options":{"refactor":0.98},"reason":"refactor detected"}`
		_, err = client.EvalChoice(context.Background(), semantic.EvalRequest{
			State:     "add new function",
			Question:  "type?",
			Threshold: 0.8,
			Choices:   []string{"feat", "fix"},
		})
		if err == nil {
			t.Fatal("expected error for hallucinated option outside choices, got nil")
		}
		if !errors.Is(err, semantic.ErrInvalidChoice) {
			t.Errorf("expected ErrInvalidChoice, got: %v", err)
		}
	})

	t.Run("EvalScore succeeds and rejects SEC-02 out-of-bounds score", func(t *testing.T) {
		var respText string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"candidates":[{"content":{"parts":[{"text":%q}]}}]}`, respText)))
		}))
		defer srv.Close()

		client := semantic.NewClient(semantic.ClientConfig{
			Provider:      semantic.ProviderGemini,
			Endpoint:      srv.URL,
			APIKey:        apiKey,
			Model:         semantic.DefaultGeminiModel,
			ThinkingLevel: semantic.DefaultGeminiThinkingLevel,
			Timeout:       2 * time.Second,
		})

		// 1. Success with valid score
		respText = `{"score":8.5,"max_score":10.0,"reason":"good quality"}`
		dec, err := client.EvalScore(context.Background(), semantic.EvalRequest{
			State:     "clean code",
			Question:  "score?",
			Threshold: 0.8,
			MaxScore:  10.0,
		})
		if err != nil {
			t.Fatalf("EvalScore returned error: %v", err)
		}
		if dec.Score != 8.5 || dec.MaxScore != 10.0 {
			t.Errorf("Score/MaxScore = %v/%v, want 8.5/10.0", dec.Score, dec.MaxScore)
		}

		// 2. Out-of-bounds score (greater than MaxScore) rejected with ErrInvalidScore (SEC-02)
		respText = `{"score":15.0,"max_score":10.0,"reason":"score overflow"}`
		_, err = client.EvalScore(context.Background(), semantic.EvalRequest{
			State:     "code",
			Question:  "score?",
			Threshold: 0.8,
			MaxScore:  10.0,
		})
		if err == nil {
			t.Fatal("expected error for score > max_score, got nil")
		}
		if !errors.Is(err, semantic.ErrInvalidScore) {
			t.Errorf("expected ErrInvalidScore, got: %v", err)
		}

		// 3. Negative score rejected with ErrInvalidScore (SEC-02)
		respText = `{"score":-2.0,"max_score":10.0,"reason":"negative score"}`
		_, err = client.EvalScore(context.Background(), semantic.EvalRequest{
			State:     "code",
			Question:  "score?",
			Threshold: 0.8,
			MaxScore:  10.0,
		})
		if err == nil {
			t.Fatal("expected error for negative score, got nil")
		}
		if !errors.Is(err, semantic.ErrInvalidScore) {
			t.Errorf("expected ErrInvalidScore, got: %v", err)
		}
	})

	t.Run("SEC-03: apiKey redaction on error and MaxBodyBytes", func(t *testing.T) {
		// Redact HTTP error containing APIKey
		srvErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal error leaking " + apiKey))
		}))
		defer srvErr.Close()

		clientErr := semantic.NewClient(semantic.ClientConfig{
			Provider: semantic.ProviderGemini,
			Endpoint: srvErr.URL,
			APIKey:   apiKey,
			Timeout:  2 * time.Second,
		})

		_, err := clientErr.EvalNoul(context.Background(), semantic.EvalRequest{
			State:     "test",
			Question:  "ok?",
			Threshold: 0.8,
		})
		if err == nil {
			t.Fatal("expected server error for status 500")
		}
		if strings.Contains(err.Error(), apiKey) {
			t.Fatalf("SEC-03 violation: error exposed secret APIKey: %v", err)
		}

		// Exceeding MaxBodyBytes returns ErrResponseTooLarge
		srvLarge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"` + strings.Repeat("A", 1000) + `"}]}}]}`))
		}))
		defer srvLarge.Close()

		clientLarge := semantic.NewClient(semantic.ClientConfig{
			Provider:     semantic.ProviderGemini,
			Endpoint:     srvLarge.URL,
			APIKey:       apiKey,
			MaxBodyBytes: 100,
			Timeout:      2 * time.Second,
		})

		_, err = clientLarge.EvalNoul(context.Background(), semantic.EvalRequest{
			State:     "test",
			Question:  "ok?",
			Threshold: 0.8,
		})
		if err == nil {
			t.Fatal("expected ErrResponseTooLarge, got nil")
		}
		if !errors.Is(err, semantic.ErrResponseTooLarge) {
			t.Errorf("expected ErrResponseTooLarge, got: %v", err)
		}
	})

	t.Run("ParseGeminiResponse extracts candidates and rejects invalid payloads", func(t *testing.T) {
		t.Run("valid ParseGeminiResponse", func(t *testing.T) {
			validJSON := []byte(`{"candidates":[{"content":{"parts":[{"text":"{\"decision\":true}"}]}}]}`)
			partText, err := semantic.ParseGeminiResponse(validJSON)
			if err != nil {
				t.Fatalf("ParseGeminiResponse returned unexpected error: %v", err)
			}
			if string(partText) != `{"decision":true}` {
				t.Errorf("ParseGeminiResponse extracted %q, want %q", string(partText), `{"decision":true}`)
			}
		})

		t.Run("ParseGeminiResponse with invalid JSON or empty candidates", func(t *testing.T) {
			invalidInputs := [][]byte{
				[]byte(`invalid json`),
				[]byte(`{}`),
				[]byte(`{"candidates":[]}`),
				[]byte(`{"candidates":[{"content":{"parts":[]}}]}`),
			}
			for _, in := range invalidInputs {
				if _, err := semantic.ParseGeminiResponse(in); err == nil {
					t.Errorf("ParseGeminiResponse(%q) expected error, got nil", string(in))
				}
			}
		})
	})
}

func TestKronkProvider_EvalModes(t *testing.T) {
	t.Run("noul mode without required APIKey", func(t *testing.T) {
		var capturedReq *http.Request
		var capturedBody []byte

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq = r
			bodyBytes, _ := io.ReadAll(r.Body)
			capturedBody = bodyBytes
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"model":"chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0","answers":{"eval":{"type":"noul","noul":0.91}}}`))
		}))
		defer srv.Close()

		client := semantic.NewClient(semantic.ClientConfig{
			Provider: semantic.ProviderKronk,
			Endpoint: srv.URL,
			APIKey:   "",
			Timeout:  2 * time.Second,
		})

		if !client.IsConfigured() {
			t.Fatal("IsConfigured() = false for ProviderKronk without APIKey, want true")
		}

		dec, err := client.EvalNoul(context.Background(), semantic.EvalRequest{
			State:     "func ok() {}",
			Question:  "isValid?",
			Threshold: 0.8,
		})
		if err != nil {
			t.Fatalf("EvalNoul returned unexpected error: %v", err)
		}

		if capturedReq.Method != http.MethodPost {
			t.Errorf("HTTP method = %q, want %q", capturedReq.Method, http.MethodPost)
		}
		if auth := capturedReq.Header.Get("Authorization"); auth != "" {
			t.Errorf("Authorization header should be empty when APIKey == \"\", got %q", auth)
		}

		var payload map[string]any
		if err := json.Unmarshal(capturedBody, &payload); err != nil {
			t.Fatalf("request body is not valid JSON: %v", err)
		}
		if _, ok := payload["model"]; !ok {
			t.Errorf("request payload missing 'model' field: %s", string(capturedBody))
		}
		if payload["state"] != "func ok() {}" {
			t.Errorf("payload 'state' = %v, want 'func ok() {}'", payload["state"])
		}
		questions, ok := payload["questions"].(map[string]any)
		if !ok {
			t.Fatalf("payload missing 'questions': %s", string(capturedBody))
		}
		evalQ, ok := questions["eval"].(map[string]any)
		if !ok {
			t.Fatalf("payload missing 'questions.eval': %s", string(capturedBody))
		}
		if evalQ["type"] != "noul" {
			t.Errorf("questions.eval.type = %v, want 'noul'", evalQ["type"])
		}

		if !dec.Decision {
			t.Errorf("Decision = %v, want true", dec.Decision)
		}
		if dec.Confidence != 0.91 {
			t.Errorf("Confidence = %v, want 0.91", dec.Confidence)
		}
	})

	t.Run("choice mode with criteria and options", func(t *testing.T) {
		var capturedBody []byte

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bodyBytes, _ := io.ReadAll(r.Body)
			capturedBody = bodyBytes
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"model":"chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0","answers":{"eval":{"type":"choice","choice":"refactor","confidence":0.88}}}`))
		}))
		defer srv.Close()

		client := semantic.NewClient(semantic.ClientConfig{
			Provider: semantic.ProviderKronk,
			Endpoint: srv.URL,
			Timeout:  2 * time.Second,
		})

		dec, err := client.EvalChoice(context.Background(), semantic.EvalRequest{
			State:     "rename helper functions",
			Question:  "Classify change type",
			Threshold: 0.80,
			Choices:   []string{"feature", "bugfix", "refactor"},
		})
		if err != nil {
			t.Fatalf("EvalChoice returned unexpected error: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(capturedBody, &payload); err != nil {
			t.Fatalf("request body is not valid JSON: %v", err)
		}
		questions, ok := payload["questions"].(map[string]any)
		if !ok {
			t.Fatalf("payload missing 'questions': %s", string(capturedBody))
		}
		evalQ, ok := questions["eval"].(map[string]any)
		if !ok {
			t.Fatalf("payload missing 'questions.eval': %s", string(capturedBody))
		}
		if evalQ["type"] != "choice" {
			t.Errorf("questions.eval.type = %v, want 'choice'", evalQ["type"])
		}
		criteria, _ := evalQ["criteria"].(string)
		for _, opt := range []string{"feature", "bugfix", "refactor"} {
			if !strings.Contains(criteria, opt) {
				t.Errorf("questions.eval.criteria = %q, want to contain option %q", criteria, opt)
			}
		}

		if dec.Selected != "refactor" {
			t.Errorf("Selected = %q, want 'refactor'", dec.Selected)
		}
		if dec.Confidence != 0.88 {
			t.Errorf("Confidence = %v, want 0.88", dec.Confidence)
		}
	})

	t.Run("score mode", func(t *testing.T) {
		var capturedBody []byte

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bodyBytes, _ := io.ReadAll(r.Body)
			capturedBody = bodyBytes
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"model":"chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0","answers":{"eval":{"type":"score","score":8.5,"confidence":0.90}}}`))
		}))
		defer srv.Close()

		client := semantic.NewClient(semantic.ClientConfig{
			Provider: semantic.ProviderKronk,
			Endpoint: srv.URL,
			Timeout:  2 * time.Second,
		})

		dec, err := client.EvalScore(context.Background(), semantic.EvalRequest{
			State:     "clean code with tests",
			Question:  "Rate quality",
			Threshold: 0.80,
			MaxScore:  10.0,
		})
		if err != nil {
			t.Fatalf("EvalScore returned unexpected error: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(capturedBody, &payload); err != nil {
			t.Fatalf("request body is not valid JSON: %v", err)
		}
		questions, ok := payload["questions"].(map[string]any)
		if !ok {
			t.Fatalf("payload missing 'questions': %s", string(capturedBody))
		}
		evalQ, ok := questions["eval"].(map[string]any)
		if !ok {
			t.Fatalf("payload missing 'questions.eval': %s", string(capturedBody))
		}
		if evalQ["type"] != "score" {
			t.Errorf("questions.eval.type = %v, want 'score'", evalQ["type"])
		}

		if dec.Score != 8.5 {
			t.Errorf("Score = %v, want 8.5", dec.Score)
		}
		if dec.MaxScore != 10.0 {
			t.Errorf("MaxScore = %v, want 10.0", dec.MaxScore)
		}
	})

	t.Run("Authorization Bearer header sent only when APIKey is non-empty and never in URL", func(t *testing.T) {
		apiKey := "kronk-secret-token-456"
		var capturedReq *http.Request

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq = r
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"model":"chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0","answers":{"eval":{"type":"noul","noul":0.95}}}`))
		}))
		defer srv.Close()

		client := semantic.NewClient(semantic.ClientConfig{
			Provider: semantic.ProviderKronk,
			Endpoint: srv.URL,
			APIKey:   apiKey,
			Timeout:  2 * time.Second,
		})

		_, err := client.EvalNoul(context.Background(), semantic.EvalRequest{
			State:     "diff",
			Question:  "ok?",
			Threshold: 0.8,
		})
		if err != nil {
			t.Fatalf("EvalNoul returned unexpected error: %v", err)
		}

		wantAuth := "Bearer " + apiKey
		if got := capturedReq.Header.Get("Authorization"); got != wantAuth {
			t.Errorf("Authorization header = %q, want %q", got, wantAuth)
		}
		if strings.Contains(capturedReq.URL.String(), apiKey) {
			t.Errorf("APIKey must not appear in URL: %q", capturedReq.URL.String())
		}
	})
}

func TestEvalBatchNoul_KronkSingleRequest(t *testing.T) {
	var requestCount int
	var capturedBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		bodyBytes, _ := io.ReadAll(r.Body)
		capturedBody = bodyBytes
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"model":"chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0","answers":{"yagni":{"type":"noul","noul":0.92},"minimalism":{"type":"noul","noul":0.85}}}`))
	}))
	defer srv.Close()

	client := semantic.NewClient(semantic.ClientConfig{
		Provider: semantic.ProviderKronk,
		Endpoint: srv.URL,
		Timeout:  2 * time.Second,
	})

	questions := map[string]string{
		"yagni":      "Does the code avoid speculative abstractions?",
		"minimalism": "Is the code simple and direct?",
	}

	res, err := client.EvalBatchNoul(context.Background(), "simple code", questions, 0.8)
	if err != nil {
		t.Fatalf("EvalBatchNoul returned unexpected error: %v", err)
	}

	if requestCount != 1 {
		t.Errorf("requestCount = %d, want 1", requestCount)
	}

	var payload map[string]any
	if err := json.Unmarshal(capturedBody, &payload); err != nil {
		t.Fatalf("request body is not valid JSON: %v", err)
	}
	qMap, ok := payload["questions"].(map[string]any)
	if !ok {
		t.Fatalf("payload missing 'questions': %s", string(capturedBody))
	}
	if _, ok := qMap["yagni"]; !ok {
		t.Errorf("payload missing 'questions.yagni': %s", string(capturedBody))
	}
	if _, ok := qMap["minimalism"]; !ok {
		t.Errorf("payload missing 'questions.minimalism': %s", string(capturedBody))
	}

	if len(res) != 2 {
		t.Fatalf("len(res) = %d, want 2", len(res))
	}
	if res["yagni"] == nil || !res["yagni"].Decision {
		t.Errorf("res[\"yagni\"].Decision = %+v, want true", res["yagni"])
	}
	if res["minimalism"] == nil || !res["minimalism"].Decision {
		t.Errorf("res[\"minimalism\"].Decision = %+v, want true", res["minimalism"])
	}
}
