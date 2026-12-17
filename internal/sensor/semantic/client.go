package semantic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

type sanitizedError struct {
	err error
	msg string
}

func (s *sanitizedError) Error() string {
	return s.msg
}

func (s *sanitizedError) Unwrap() error {
	return s.err
}

func sanitizeErr(err error, apiKey string) error {
	if err == nil {
		return nil
	}
	if apiKey == "" || !strings.Contains(err.Error(), apiKey) {
		return err
	}
	return &sanitizedError{
		err: err,
		msg: strings.ReplaceAll(err.Error(), apiKey, "[REDACTED]"),
	}
}

// Client is the HTTP client for the semantic sensor.
type Client struct {
	cfg        ClientConfig
	httpClient *http.Client
}

// NewClient creates a new Client instance with the specified configuration.
func NewClient(cfg ClientConfig) *Client {
	return &Client{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: cfg.Timeout},
	}
}

// effectiveProvider determines the active semantic provider (gemini, kronk, or jev).
func (c *Client) effectiveProvider() string {
	p := strings.ToLower(strings.TrimSpace(c.cfg.Provider))
	if p == ProviderGemini {
		return ProviderGemini
	}
	if p == ProviderKronk {
		return ProviderKronk
	}
	if p == "" && strings.Contains(c.cfg.Endpoint, GeminiEndpointHost) {
		return ProviderGemini
	}
	if p == "" && strings.TrimSpace(os.Getenv(EnvKronkEndpoint)) != "" {
		return ProviderKronk
	}
	return ProviderJev
}

// effectiveModel returns the semantic evaluation model for the configured provider.
func (c *Client) effectiveModel() string {
	model := strings.TrimSpace(c.cfg.Model)
	if model != "" {
		return model
	}
	switch c.effectiveProvider() {
	case ProviderGemini:
		return DefaultGeminiModel
	case ProviderKronk:
		return DefaultKronkModel
	default:
		return ""
	}
}

// effectiveEndpoint returns the target URL for the semantic request.
func (c *Client) effectiveEndpoint() string {
	switch c.effectiveProvider() {
	case ProviderGemini:
		if strings.TrimSpace(c.cfg.Endpoint) != "" {
			return strings.TrimSpace(c.cfg.Endpoint)
		}
		return fmt.Sprintf(GeminiGenerateContentEndpointFormat, c.effectiveModel())
	case ProviderKronk:
		ep := strings.TrimSpace(c.cfg.Endpoint)
		if ep == "" {
			ep = strings.TrimSpace(os.Getenv(EnvKronkEndpoint))
		}
		if ep == "" {
			return DefaultKronkEndpoint
		}
		if u, err := url.Parse(ep); err == nil && (u.Path == "" || u.Path == "/") {
			u.Path = "/v1/decide"
			return u.String()
		}
		return ep
	default:
		return c.cfg.Endpoint
	}
}

// IsConfigured checks whether the client has the required endpoint and credentials configured.
func (c *Client) IsConfigured() bool {
	switch c.effectiveProvider() {
	case ProviderGemini:
		return strings.TrimSpace(c.cfg.APIKey) != ""
	case ProviderKronk:
		return true
	default:
		return strings.TrimSpace(c.cfg.Endpoint) != "" && strings.TrimSpace(c.cfg.APIKey) != ""
	}
}

// CheckAvailable checks connectivity and health of the semantic sensor endpoint.
func (c *Client) CheckAvailable(ctx context.Context) bool {
	if !c.IsConfigured() {
		return false
	}
	endpoint := c.effectiveEndpoint()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	if c.effectiveProvider() == ProviderGemini {
		if c.cfg.APIKey != "" {
			req.Header.Set("x-goog-api-key", c.cfg.APIKey)
		}
	} else {
		if c.cfg.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusBadRequest
}

// doPost sends an authenticated HTTP POST request to the semantic sensor endpoint,
// enforcing body size limits (MaxBodyBytes) and error sanitization.
func (c *Client) doPost(ctx context.Context, req EvalRequest) ([]byte, int64, error) {
	var payloadBytes []byte
	var err error

	if c.effectiveProvider() == ProviderGemini {
		var prompt string
		var schema map[string]any

		switch req.Mode {
		case "choice":
			prompt = fmt.Sprintf("Question: %s\nChoices: %s\nState:\n%s\nSelect the best choice from the allowed choices for the provided state. Return a JSON object with selected (must be one of the choices), confidence (0.0 to 1.0), options (probabilities map), and reason.",
				req.Question, strings.Join(req.Choices, ", "), req.State)
			schema = map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"selected":   map[string]any{"type": "STRING"},
					"confidence": map[string]any{"type": "NUMBER"},
					"options": map[string]any{
						"type":                 "OBJECT",
						"additionalProperties": map[string]any{"type": "NUMBER"},
					},
					"reason": map[string]any{"type": "STRING"},
				},
				"required": []string{"selected", "confidence", "options", "reason"},
			}
		case "score":
			prompt = fmt.Sprintf("Question: %s\nMax Score: %f\nState:\n%s\nEvaluate and rate the state on a numerical scale up to max_score. Return a JSON object with score, max_score, and reason.",
				req.Question, req.MaxScore, req.State)
			schema = map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"score":     map[string]any{"type": "NUMBER"},
					"max_score": map[string]any{"type": "NUMBER"},
					"reason":    map[string]any{"type": "STRING"},
				},
				"required": []string{"score", "max_score", "reason"},
			}
		default: // "noul"
			prompt = fmt.Sprintf("Question: %s\nState:\n%s\nEvaluate the question against the provided state and return a JSON object with boolean decision, confidence score (0.0 to 1.0), and reason.",
				req.Question, req.State)
			schema = map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"decision":   map[string]any{"type": "BOOLEAN"},
					"confidence": map[string]any{"type": "NUMBER"},
					"reason":     map[string]any{"type": "STRING"},
				},
				"required": []string{"decision", "confidence", "reason"},
			}
		}

		thinkingLevel := strings.ToLower(strings.TrimSpace(c.cfg.ThinkingLevel))
		if thinkingLevel == "" {
			thinkingLevel = DefaultGeminiThinkingLevel
		}

		geminiPayload := map[string]any{
			"contents": []map[string]any{
				{
					"role": "user",
					"parts": []map[string]any{
						{"text": prompt},
					},
				},
			},
			"generationConfig": map[string]any{
				"responseMimeType": "application/json",
				"responseSchema":   schema,
				"thinkingConfig": map[string]any{
					"thinkingLevel": thinkingLevel,
				},
			},
		}
		payloadBytes, err = json.Marshal(geminiPayload)
	} else if c.effectiveProvider() == ProviderKronk {
		question := map[string]any{
			"type":         req.Mode,
			"instructions": req.Question,
		}
		switch req.Mode {
		case "choice":
			question["criteria"] = strings.Join(req.Choices, ", ")
		case "score":
			maxSteps := int(req.MaxScore)
			if maxSteps < 2 {
				maxSteps = 9
			}
			if maxSteps > 9 {
				maxSteps = 9
			}
			levels := make([]string, 0, maxSteps+1)
			for i := 0; i <= maxSteps; i++ {
				levels = append(levels, fmt.Sprintf("%d", i))
			}
			question["criteria"] = levels
		}
		kronkPayload := map[string]any{
			"model": c.effectiveModel(),
			"state": req.State,
			"questions": map[string]any{
				"eval": question,
			},
		}
		payloadBytes, err = json.Marshal(kronkPayload)
	} else {
		payloadBytes, err = json.Marshal(req)
	}

	if err != nil {
		return nil, 0, sanitizeErr(err, c.cfg.APIKey)
	}

	endpoint := c.effectiveEndpoint()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, 0, sanitizeErr(err, c.cfg.APIKey)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if c.effectiveProvider() == ProviderGemini {
		if c.cfg.APIKey != "" {
			httpReq.Header.Set("x-goog-api-key", c.cfg.APIKey)
		}
	} else {
		if c.cfg.APIKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		}
	}

	start := time.Now()
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, 0, sanitizeErr(err, c.cfg.APIKey)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, 0, ErrUnauthorized
	}
	if resp.StatusCode >= http.StatusInternalServerError {
		return nil, 0, ErrServerFailure
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, 0, sanitizeErr(fmt.Errorf("unexpected status code: %d", resp.StatusCode), c.cfg.APIKey)
	}

	maxLimit := c.cfg.MaxBodyBytes
	if maxLimit <= 0 {
		maxLimit = 10 * 1024 * 1024
	}

	limitReader := io.LimitReader(resp.Body, maxLimit+1)
	body, err := io.ReadAll(limitReader)
	if err != nil {
		return nil, 0, sanitizeErr(err, c.cfg.APIKey)
	}
	if int64(len(body)) > maxLimit {
		return nil, 0, ErrResponseTooLarge
	}

	latencyMs := time.Since(start).Milliseconds()
	return body, latencyMs, nil
}

// EvalNoul submits a boolean evaluation request to the semantic sensor.
func (c *Client) EvalNoul(ctx context.Context, req EvalRequest) (*NoulDecision, error) {
	if req.State == "" || req.Question == "" || req.Threshold < 0.0 || req.Threshold > 1.0 {
		return nil, ErrInvalidRequest
	}
	if req.Mode == "" {
		req.Mode = "noul"
	}

	body, latencyMs, err := c.doPost(ctx, req)
	if err != nil {
		return nil, err
	}

	if c.effectiveProvider() == ProviderKronk {
		return c.evalKronkNoul(body, latencyMs, req)
	}

	if c.effectiveProvider() == ProviderGemini {
		parsed, err := ParseGeminiResponse(body)
		if err != nil {
			return nil, sanitizeErr(err, c.cfg.APIKey)
		}
		body = parsed
	}

	decision, err := ParseNoulResponse(body)
	if err != nil {
		return nil, sanitizeErr(err, c.cfg.APIKey)
	}

	if decision.LatencyMs == 0 {
		decision.LatencyMs = latencyMs
	}

	if decision.Confidence < req.Threshold {
		return nil, ErrInsufficientConfidence
	}

	return decision, nil
}

type kronkQuestion struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
}

// EvalBatchNoul submits multiple boolean (noul) questions against the same state.
// When using Kronk, all questions are sent in a single HTTP request.
// For Gemini and Jev, questions are evaluated sequentially in deterministic key order.
func (c *Client) EvalBatchNoul(ctx context.Context, state string, questions map[string]string, threshold float64) (map[string]*NoulDecision, error) {
	if strings.TrimSpace(state) == "" || len(questions) == 0 || threshold < 0.0 || threshold > 1.0 {
		return nil, ErrInvalidRequest
	}

	keys := make([]string, 0, len(questions))
	for k := range questions {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	if c.effectiveProvider() == ProviderKronk {
		qMap := make(map[string]kronkQuestion, len(questions))
		for _, k := range keys {
			qMap[k] = kronkQuestion{
				Type:         "noul",
				Instructions: questions[k],
			}
		}
		kronkPayload := map[string]any{
			"model":     c.effectiveModel(),
			"state":     state,
			"questions": qMap,
		}
		payloadBytes, err := json.Marshal(kronkPayload)
		if err != nil {
			return nil, sanitizeErr(err, c.cfg.APIKey)
		}

		endpoint := c.effectiveEndpoint()
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payloadBytes))
		if err != nil {
			return nil, sanitizeErr(err, c.cfg.APIKey)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if c.cfg.APIKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		}

		start := time.Now()
		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			return nil, sanitizeErr(err, c.cfg.APIKey)
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized {
			return nil, ErrUnauthorized
		}
		if resp.StatusCode >= http.StatusInternalServerError {
			return nil, ErrServerFailure
		}
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return nil, sanitizeErr(fmt.Errorf("unexpected status code: %d", resp.StatusCode), c.cfg.APIKey)
		}

		maxLimit := c.cfg.MaxBodyBytes
		if maxLimit <= 0 {
			maxLimit = 10 * 1024 * 1024
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxLimit+1))
		if err != nil {
			return nil, sanitizeErr(err, c.cfg.APIKey)
		}
		if int64(len(body)) > maxLimit {
			return nil, ErrResponseTooLarge
		}
		latencyMs := time.Since(start).Milliseconds()

		trimmed := bytes.TrimSpace(body)
		if len(trimmed) == 0 {
			return nil, errors.New("empty response body")
		}
		var kronkResp kronkResponse
		if err := json.Unmarshal(trimmed, &kronkResp); err != nil {
			return nil, sanitizeErr(fmt.Errorf("kronk response json invalid: %w", err), c.cfg.APIKey)
		}

		results := make(map[string]*NoulDecision, len(keys))
		for _, k := range keys {
			ans, ok := kronkResp.Answers[k]
			if !ok {
				return nil, fmt.Errorf("kronk response missing answers.%s", k)
			}
			confidence := ans.Confidence
			if confidence == 0 {
				confidence = ans.Noul
			}
			results[k] = &NoulDecision{
				Decision:   ans.Noul >= threshold,
				Confidence: confidence,
				Reason:     ans.Reason,
				LatencyMs:  latencyMs,
			}
		}
		return results, nil
	}

	results := make(map[string]*NoulDecision, len(keys))
	for _, k := range keys {
		dec, err := c.EvalNoul(ctx, EvalRequest{
			Mode:      "noul",
			State:     state,
			Question:  questions[k],
			Threshold: threshold,
		})
		if err != nil {
			return nil, err
		}
		results[k] = dec
	}
	return results, nil
}

// EvalChoice submits a multiple-choice evaluation request to the semantic sensor.
func (c *Client) EvalChoice(ctx context.Context, req EvalRequest) (*ChoiceDecision, error) {
	if req.State == "" || req.Question == "" || req.Threshold < 0.0 || req.Threshold > 1.0 || len(req.Choices) < 2 {
		return nil, ErrInvalidRequest
	}
	if req.Mode == "" {
		req.Mode = "choice"
	}

	body, latencyMs, err := c.doPost(ctx, req)
	if err != nil {
		return nil, err
	}

	if c.effectiveProvider() == ProviderKronk {
		return c.evalKronkChoice(body, latencyMs, req)
	}

	if c.effectiveProvider() == ProviderGemini {
		parsed, err := ParseGeminiResponse(body)
		if err != nil {
			return nil, sanitizeErr(err, c.cfg.APIKey)
		}
		body = parsed
	}

	decision, err := ParseChoiceResponse(body)
	if err != nil {
		return nil, sanitizeErr(err, c.cfg.APIKey)
	}

	if decision.LatencyMs == 0 {
		decision.LatencyMs = latencyMs
	}

	selected := strings.TrimSpace(decision.Selected)
	if selected == "" {
		return nil, ErrInvalidChoice
	}

	allowed := false
	for _, ch := range req.Choices {
		trimmedChoice := strings.TrimSpace(ch)
		if trimmedChoice != "" && (selected == trimmedChoice || strings.EqualFold(selected, trimmedChoice)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, ErrInvalidChoice
	}

	if decision.Confidence < req.Threshold {
		return nil, ErrInsufficientConfidence
	}

	return decision, nil
}

// EvalScore submits a continuous numerical score evaluation request to the semantic sensor.
func (c *Client) EvalScore(ctx context.Context, req EvalRequest) (*ScoreDecision, error) {
	if req.State == "" || req.Question == "" || req.Threshold < 0.0 || req.Threshold > 1.0 {
		return nil, ErrInvalidRequest
	}
	if req.Mode == "" {
		req.Mode = "score"
	}

	body, latencyMs, err := c.doPost(ctx, req)
	if err != nil {
		return nil, err
	}

	if c.effectiveProvider() == ProviderKronk {
		return c.evalKronkScore(body, latencyMs, req)
	}

	if c.effectiveProvider() == ProviderGemini {
		parsed, err := ParseGeminiResponse(body)
		if err != nil {
			return nil, sanitizeErr(err, c.cfg.APIKey)
		}
		body = parsed
	}

	decision, err := ParseScoreResponse(body)
	if err != nil {
		return nil, sanitizeErr(err, c.cfg.APIKey)
	}

	if decision.LatencyMs == 0 {
		decision.LatencyMs = latencyMs
	}

	if decision.MaxScore == 0 && req.MaxScore > 0 {
		decision.MaxScore = req.MaxScore
	}

	if decision.MaxScore <= 0 || decision.Score < 0 || decision.Score > decision.MaxScore {
		return nil, ErrInvalidScore
	}

	if (decision.Score / decision.MaxScore) < req.Threshold {
		return nil, ErrInsufficientConfidence
	}

	return decision, nil
}

type geminiCandidatePart struct {
	Text string `json:"text"`
}

type geminiCandidateContent struct {
	Parts []geminiCandidatePart `json:"parts"`
	Role  string                `json:"role,omitempty"`
}

type geminiCandidate struct {
	Content geminiCandidateContent `json:"content"`
}

type geminiResponse struct {
	Candidates []geminiCandidate `json:"candidates"`
}

// ParseGeminiResponse unmarshals the official Gemini envelope and extracts the JSON text from the first candidate.
func ParseGeminiResponse(data []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty response body")
	}

	var resp geminiResponse
	if err := json.Unmarshal(trimmed, &resp); err != nil {
		return nil, fmt.Errorf("gemini response json invalid: %w", err)
	}

	if len(resp.Candidates) == 0 {
		return nil, errors.New("gemini response has no candidates")
	}

	parts := resp.Candidates[0].Content.Parts
	if len(parts) == 0 {
		return nil, errors.New("gemini candidate has no content parts")
	}

	text := strings.TrimSpace(parts[0].Text)
	if text == "" {
		return nil, errors.New("gemini response text part is empty")
	}

	return []byte(text), nil
}

// ParseNoulResponse unmarshals and validates the boolean JSON response from the semantic sensor.
func ParseNoulResponse(data []byte) (*NoulDecision, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty response body")
	}

	var decision NoulDecision
	if err := json.Unmarshal(trimmed, &decision); err != nil {
		return nil, err
	}

	return &decision, nil
}

// ParseChoiceResponse unmarshals and validates the multiple-choice JSON response from the semantic sensor.
func ParseChoiceResponse(data []byte) (*ChoiceDecision, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty response body")
	}

	var decision ChoiceDecision
	if err := json.Unmarshal(trimmed, &decision); err != nil {
		return nil, err
	}

	return &decision, nil
}

// ParseScoreResponse unmarshals and validates the continuous score JSON response from the semantic sensor.
func ParseScoreResponse(data []byte) (*ScoreDecision, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty response body")
	}

	var decision ScoreDecision
	if err := json.Unmarshal(trimmed, &decision); err != nil {
		return nil, err
	}

	return &decision, nil
}

type kronkAnswer struct {
	Type       string  `json:"type"`
	Noul       float64 `json:"noul"`
	Choice     string  `json:"choice"`
	Score      float64 `json:"score"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

type kronkResponse struct {
	Model   string                 `json:"model"`
	Answers map[string]kronkAnswer `json:"answers"`
}

func parseKronkAnswer(data []byte) (*kronkAnswer, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty response body")
	}

	var resp kronkResponse
	if err := json.Unmarshal(trimmed, &resp); err != nil {
		return nil, fmt.Errorf("kronk response json invalid: %w", err)
	}

	ans, ok := resp.Answers["eval"]
	if !ok {
		return nil, errors.New("kronk response missing answers.eval")
	}
	return &ans, nil
}

func (c *Client) evalKronkNoul(body []byte, latencyMs int64, req EvalRequest) (*NoulDecision, error) {
	ans, err := parseKronkAnswer(body)
	if err != nil {
		return nil, sanitizeErr(err, c.cfg.APIKey)
	}

	confidence := ans.Confidence
	if confidence == 0 {
		confidence = ans.Noul
	}

	decision := &NoulDecision{
		Decision:   ans.Noul >= 0.5,
		Confidence: confidence,
		Reason:     ans.Reason,
		LatencyMs:  latencyMs,
	}

	if decision.Confidence < req.Threshold {
		return nil, ErrInsufficientConfidence
	}

	return decision, nil
}

func (c *Client) evalKronkChoice(body []byte, latencyMs int64, req EvalRequest) (*ChoiceDecision, error) {
	ans, err := parseKronkAnswer(body)
	if err != nil {
		return nil, sanitizeErr(err, c.cfg.APIKey)
	}

	decision := &ChoiceDecision{
		Selected:   ans.Choice,
		Confidence: ans.Confidence,
		Reason:     ans.Reason,
		LatencyMs:  latencyMs,
	}

	selected := strings.TrimSpace(decision.Selected)
	if selected == "" {
		return nil, ErrInvalidChoice
	}

	allowed := false
	for _, ch := range req.Choices {
		trimmedChoice := strings.TrimSpace(ch)
		if trimmedChoice != "" && (selected == trimmedChoice || strings.EqualFold(selected, trimmedChoice)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, ErrInvalidChoice
	}

	if decision.Confidence < req.Threshold {
		return nil, ErrInsufficientConfidence
	}

	return decision, nil
}

func (c *Client) evalKronkScore(body []byte, latencyMs int64, req EvalRequest) (*ScoreDecision, error) {
	ans, err := parseKronkAnswer(body)
	if err != nil {
		return nil, sanitizeErr(err, c.cfg.APIKey)
	}

	decision := &ScoreDecision{
		Score:     ans.Score,
		MaxScore:  req.MaxScore,
		Reason:    ans.Reason,
		LatencyMs: latencyMs,
	}

	if decision.MaxScore <= 0 || decision.Score < 0 || decision.Score > decision.MaxScore {
		return nil, ErrInvalidScore
	}

	if (decision.Score / decision.MaxScore) < req.Threshold {
		return nil, ErrInsufficientConfidence
	}

	return decision, nil
}
