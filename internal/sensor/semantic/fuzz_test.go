package semantic_test

import (
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic"
)

// FuzzParseNoulResponse tests parser robustness against malformed or random inputs.
func FuzzParseNoulResponse(f *testing.F) {
	// Representative seed corpus
	f.Add([]byte(`{"decision": true, "confidence": 0.95, "reason": "OK"}`))
	f.Add([]byte(`{"decision": false, "confidence": 0.12, "reason": "Failed condition"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"decision": null, "confidence": "high"}`))
	f.Add([]byte(`{"nested": {"key": 123}}`))
	f.Add([]byte(`invalid json string`))
	f.Add([]byte(``))
	f.Add([]byte(`{"decision": true, "confidence": 1e309}`))
	f.Add([]byte(`{"decision": true, "confidence": -0.5, "reason": "\u0000\ufffd"}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		// The parser must not panic or hang on any byte sequence
		_, _ = semantic.ParseNoulResponse(data)
	})
}

// FuzzParseChoiceResponse tests multiple-choice parser robustness against malformed inputs.
func FuzzParseChoiceResponse(f *testing.F) {
	f.Add([]byte(`{"selected": "feature", "confidence": 0.92, "options": {"feature": 0.92, "bugfix": 0.08}, "reason": "OK"}`))
	f.Add([]byte(`{"selected": "", "confidence": 0.0, "options": {}}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"selected": null, "options": "invalid"}`))
	f.Add([]byte(`invalid json`))
	f.Add([]byte(``))

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = semantic.ParseChoiceResponse(data)
	})
}

// FuzzParseScoreResponse tests continuous score parser robustness against malformed inputs.
func FuzzParseScoreResponse(f *testing.F) {
	f.Add([]byte(`{"score": 8.5, "max_score": 10.0, "reason": "Good quality"}`))
	f.Add([]byte(`{"score": -5.0, "max_score": 0.0}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"score": "high", "max_score": null}`))
	f.Add([]byte(`invalid json`))
	f.Add([]byte(``))

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = semantic.ParseScoreResponse(data)
	})
}

// FuzzParseGeminiResponse tests Gemini payload extraction robustness against malformed or random inputs.
func FuzzParseGeminiResponse(f *testing.F) {
	f.Add([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"decision\":true,\"confidence\":0.92,\"reason\":\"ok\"}"}]}}]}`))
	f.Add([]byte(`{"candidates":[]}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"candidates":[{"content":{"parts":[]}}]}`))
	f.Add([]byte(`{"candidates":[{"content":{"parts":[{"text":""}]}}]}`))
	f.Add([]byte(`invalid json string`))
	f.Add([]byte(``))
	f.Add([]byte(`{"candidates":null}`))
	f.Add([]byte(`{"candidates":[{"content":null}]}`))
	f.Add([]byte(`{"candidates":[{"content":{"parts":[{"text":null}]}}]}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = semantic.ParseGeminiResponse(data)
	})
}
