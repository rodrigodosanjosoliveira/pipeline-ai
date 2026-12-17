package semantic

import (
	"errors"
	"time"
)

const (
	// ProviderJev identifies the System One (Jev) semantic sensor.
	ProviderJev = "jev"

	// ProviderGemini identifies the native Google Gemini API semantic sensor.
	ProviderGemini = "gemini"

	// ProviderKronk identifies the local Kronk server semantic sensor (/v1/decide).
	ProviderKronk = "kronk"

	// DefaultGeminiModel is the default model for semantic evaluations.
	DefaultGeminiModel = "gemini-4-hydrogen-low"

	// DefaultGeminiThinkingLevel is the default reasoning level (low).
	DefaultGeminiThinkingLevel = "low"

	// DefaultKronkEndpoint is the default endpoint of the local Kronk server.
	DefaultKronkEndpoint = "http://localhost:11435/v1/decide"

	// DefaultKronkModel is the default model for semantic evaluations via Kronk.
	DefaultKronkModel = "chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0"

	// GeminiEndpointHost is the default host for the Google Gemini API.
	GeminiEndpointHost = "generativelanguage.googleapis.com"

	// GeminiGenerateContentEndpointFormat is the URL template for Gemini generateContent calls.
	GeminiGenerateContentEndpointFormat = "https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent"

	// EnvSemanticEndpoint is the generic environment variable for the semantic sensor endpoint.
	EnvSemanticEndpoint = "PIPELINE_SEMANTIC_ENDPOINT"

	// EnvJevEndpoint is the environment variable for the Jev server endpoint.
	EnvJevEndpoint = "JEV_ENDPOINT"

	// EnvKronkEndpoint is the environment variable for the local Kronk server endpoint.
	EnvKronkEndpoint = "KRONK_ENDPOINT"

	// EnvKronkModel is the environment variable for the local Kronk server model.
	EnvKronkModel = "KRONK_MODEL"

	// EnvKronkAPIKey is the environment variable for the optional local Kronk server API key.
	EnvKronkAPIKey = "KRONK_API_KEY"
)

var (
	// ErrInvalidRequest indicates that the request parameters are invalid.
	ErrInvalidRequest = errors.New("invalid request: state and question must not be empty, threshold must be between 0.0 and 1.0")

	// ErrInsufficientConfidence indicates that the returned confidence score fell below the required threshold.
	ErrInsufficientConfidence = errors.New("insufficient confidence score")

	// ErrResponseTooLarge indicates that the response body exceeded MaxBodyBytes.
	ErrResponseTooLarge = errors.New("response body exceeds max allowed bytes")

	// ErrUnauthorized indicates an authentication failure with the sensor API.
	ErrUnauthorized = errors.New("unauthorized: invalid or missing api key")

	// ErrServerFailure indicates an internal server error (5xx) from the remote sensor.
	ErrServerFailure = errors.New("server failure")

	// ErrInvalidChoice indicates that the option selected by the sensor is not in the allowed list.
	ErrInvalidChoice = errors.New("invalid choice: selected option is not in allowed choices")

	// ErrInvalidScore indicates that the returned score or max_score is out of valid bounds.
	ErrInvalidScore = errors.New("invalid score: score out of bounds")
)

// NoulDecision represents a boolean decision with confidence and rationale from the semantic sensor.
type NoulDecision struct {
	Decision   bool    `json:"decision"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	LatencyMs  int64   `json:"latency_ms,omitempty"`
}

// ChoiceDecision represents a multiple-choice decision with a probability distribution.
type ChoiceDecision struct {
	Selected   string             `json:"selected"`
	Confidence float64            `json:"confidence"`
	Options    map[string]float64 `json:"options"`
	Reason     string             `json:"reason,omitempty"`
	LatencyMs  int64              `json:"latency_ms,omitempty"`
}

// ScoreDecision represents an evaluation with a continuous numerical score.
type ScoreDecision struct {
	Score     float64 `json:"score"`
	MaxScore  float64 `json:"max_score"`
	Reason    string  `json:"reason"`
	LatencyMs int64   `json:"latency_ms,omitempty"`
}

// EvalRequest defines the parameters for evaluating a semantic state.
type EvalRequest struct {
	Mode      string   `json:"mode,omitempty"`
	State     string   `json:"state"`
	Question  string   `json:"question"`
	Threshold float64  `json:"threshold"`
	Choices   []string `json:"choices,omitempty"`
	MaxScore  float64  `json:"max_score,omitempty"`
}

// ClientConfig holds connection settings and security constraints for the semantic client.
type ClientConfig struct {
	Endpoint      string
	APIKey        string
	Timeout       time.Duration
	MaxBodyBytes  int64
	Provider      string
	Model         string
	ThinkingLevel string
}
