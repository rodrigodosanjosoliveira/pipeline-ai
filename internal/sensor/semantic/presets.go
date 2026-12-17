package semantic

import (
	"errors"
	"strings"
)

// ErrInvalidPreset indicates that the requested semantic preset does not exist.
var ErrInvalidPreset = errors.New("invalid semantic preset")

const yagniQuestion = "Does this code strictly follow the YAGNI principle and minimalism, with no overengineering, unnecessary single-implementation interfaces, duplicate domain types, or unrequested speculative abstractions?"

// ResolvePreset resolves a named semantic preset (e.g., "yagni", "minimalism", "ponytail")
// to its corresponding evaluation mode and calibrated question.
func ResolvePreset(name string) (mode string, question string, err error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "yagni", "minimalism", "ponytail":
		return "noul", yagniQuestion, nil
	default:
		return "", "", ErrInvalidPreset
	}
}
