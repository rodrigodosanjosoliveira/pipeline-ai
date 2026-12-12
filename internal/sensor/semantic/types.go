package semantic

import (
	"errors"
	"time"
)

const (
	// ProviderJev identifica o sensor semântico System One (Jev).
	ProviderJev = "jev"

	// ProviderGemini identifica o sensor semântico via Google Gemini API nativa.
	ProviderGemini = "gemini"

	// ProviderKronk identifica o sensor semântico local via servidor Kronk (/v1/decide).
	ProviderKronk = "kronk"

	// DefaultGeminiModel é o modelo padrão para avaliações semânticas.
	DefaultGeminiModel = "gemini-4-hydrogen-low"

	// DefaultGeminiThinkingLevel é o nível de raciocínio padrão (low).
	DefaultGeminiThinkingLevel = "low"

	// DefaultKronkEndpoint é o endpoint padrão do servidor local Kronk.
	DefaultKronkEndpoint = "http://localhost:11435/v1/decide"

	// DefaultKronkModel é o modelo padrão para avaliações semânticas via Kronk.
	DefaultKronkModel = "chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0"

	// GeminiEndpointHost é o host padrão da API do Google Gemini.
	GeminiEndpointHost = "generativelanguage.googleapis.com"

	// GeminiGenerateContentEndpointFormat é o template de URL para chamadas generateContent do Gemini.
	GeminiGenerateContentEndpointFormat = "https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent"

	// EnvSemanticEndpoint é a variável de ambiente genérica de endpoint do sensor semântico.
	EnvSemanticEndpoint = "PIPELINE_SEMANTIC_ENDPOINT"

	// EnvJevEndpoint é a variável de ambiente de endpoint do servidor Jev.
	EnvJevEndpoint = "JEV_ENDPOINT"

	// EnvKronkEndpoint é a variável de ambiente de endpoint do servidor local Kronk.
	EnvKronkEndpoint = "KRONK_ENDPOINT"

	// EnvKronkModel é a variável de ambiente do modelo do servidor local Kronk.
	EnvKronkModel = "KRONK_MODEL"

	// EnvKronkAPIKey é a variável de ambiente de API key opcional do servidor local Kronk.
	EnvKronkAPIKey = "KRONK_API_KEY"
)

var (
	// ErrInvalidRequest indica que os parâmetros da requisição são inválidos.
	ErrInvalidRequest = errors.New("invalid request: state and question must not be empty, threshold must be between 0.0 and 1.0")

	// ErrInsufficientConfidence indica que o score de confiança retornou abaixo do threshold requerido.
	ErrInsufficientConfidence = errors.New("insufficient confidence score")

	// ErrResponseTooLarge indica que o corpo da resposta excedeu MaxBodyBytes.
	ErrResponseTooLarge = errors.New("response body exceeds max allowed bytes")

	// ErrUnauthorized indica falha de autenticação com a API do sensor.
	ErrUnauthorized = errors.New("unauthorized: invalid or missing api key")

	// ErrServerFailure indica falha interna (5xx) no servidor remoto do sensor.
	ErrServerFailure = errors.New("server failure")

	// ErrInvalidChoice indica que a opção selecionada pelo sensor não pertence à lista permitida.
	ErrInvalidChoice = errors.New("invalid choice: selected option is not in allowed choices")

	// ErrInvalidScore indica que o score retornado ou max_score estão fora dos limites válidos.
	ErrInvalidScore = errors.New("invalid score: score out of bounds")
)

// NoulDecision representa uma decisão booleana com confiança e justificativa do sensor semântico.
type NoulDecision struct {
	Decision   bool    `json:"decision"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	LatencyMs  int64   `json:"latency_ms,omitempty"`
}

// ChoiceDecision representa uma decisão de múltipla escolha com distribuição de probabilidades.
type ChoiceDecision struct {
	Selected   string             `json:"selected"`
	Confidence float64            `json:"confidence"`
	Options    map[string]float64 `json:"options"`
	Reason     string             `json:"reason,omitempty"`
	LatencyMs  int64              `json:"latency_ms,omitempty"`
}

// ScoreDecision representa uma avaliação com pontuação numérica contínua.
type ScoreDecision struct {
	Score     float64 `json:"score"`
	MaxScore  float64 `json:"max_score"`
	Reason    string  `json:"reason"`
	LatencyMs int64   `json:"latency_ms,omitempty"`
}

// EvalRequest define os parâmetros para avaliação de um estado semântico.
type EvalRequest struct {
	Mode      string   `json:"mode,omitempty"`
	State     string   `json:"state"`
	Question  string   `json:"question"`
	Threshold float64  `json:"threshold"`
	Choices   []string `json:"choices,omitempty"`
	MaxScore  float64  `json:"max_score,omitempty"`
}

// ClientConfig armazena as configurações de conexão e restrições de segurança do cliente semântico.
type ClientConfig struct {
	Endpoint      string
	APIKey        string
	Timeout       time.Duration
	MaxBodyBytes  int64
	Provider      string
	Model         string
	ThinkingLevel string
}
