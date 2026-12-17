package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state"
)

var delRegex = regexp.MustCompile(`\|\s*DEL-(\d+)\s*\|`)

// ScaffoldDelivery creates the directory structure for a new delivery and updates INDEX.md.
func ScaffoldDelivery(rootDir, title, delivType, taskCode string) (string, string, error) {
	delivDir := filepath.Join(rootDir, "docs-ai", "deliveries")
	indexFile := filepath.Join(delivDir, "INDEX.md")

	cfg, _ := config.Load(rootDir)
	if cfg != nil {
		if cfg.DeliveriesDir != "" {
			delivDir = filepath.Join(rootDir, filepath.FromSlash(cfg.DeliveriesDir))
		}
		if cfg.IndexFile != "" {
			indexFile = filepath.Join(rootDir, filepath.FromSlash(cfg.IndexFile))
		}
	}

	maxNum := 0
	var indexContent string
	indexBytes, err := os.ReadFile(indexFile)
	if err != nil {
		if os.IsNotExist(err) {
			if cfg == nil || cfg.IsIndexRequired() {
				return "", "", fmt.Errorf("INDEX.md file not found at %s", indexFile)
			}
		} else {
			return "", "", fmt.Errorf("failed to read INDEX.md: %w", err)
		}
	} else {
		indexContent = string(indexBytes)
		commentRegex := regexp.MustCompile(`(?s)<!--.*?-->`)
		cleanContent := commentRegex.ReplaceAllString(indexContent, "")
		matches := delRegex.FindAllStringSubmatch(cleanContent, -1)
		for _, m := range matches {
			if len(m) > 1 {
				if num, err := strconv.Atoi(m[1]); err == nil && num > maxNum {
					maxNum = num
				}
			}
		}
	}

	if entries, err := os.ReadDir(delivDir); err == nil {
		dirDelRegex := regexp.MustCompile(`^DEL-(\d+)$`)
		for _, e := range entries {
			if e.IsDir() {
				if m := dirDelRegex.FindStringSubmatch(e.Name()); len(m) > 1 {
					if num, err := strconv.Atoi(m[1]); err == nil && num > maxNum {
						maxNum = num
					}
				}
			}
		}
	}

	nextNum := maxNum + 1
	deliveryID := fmt.Sprintf("DEL-%03d", nextNum)
	if taskCode == "" {
		taskCode = fmt.Sprintf("TASK-%03d", nextNum)
	}
	if delivType == "" {
		delivType = "feat"
	}

	today := time.Now().Format("2006-01-02")
	targetFolder := filepath.Join(delivDir, deliveryID)
	if err := os.MkdirAll(targetFolder, 0755); err != nil {
		return "", "", fmt.Errorf("failed to create delivery directory: %w", err)
	}

	reportContent := fmt.Sprintf(`---
delivery_id: %s
task_code: %s
title: %s
type: %s
status: draft
require_security: false
require_migration: false
require_performance: false
date: %s
---

# Context

Describe the context and motivation for this delivery here.

# Scope

- Define the in-scope items here.

**Out of scope:**
- Define items explicitly out of scope here.

# Implementation

Technical implementation details.

# Tests

**Gates:**

`+"```"+`
$ gofmt -l .
$ go build ./...
$ go vet ./...
$ go test ./...
`+"```"+`

# Code Review

**Blockers:** None.

**Accepted suggestions:** None.

**Rejected suggestions:** None.

# Final Checklist

- [ ] `+"`gofmt -l .`"+` with no output
- [ ] `+"`go build ./...`"+` clean
- [ ] `+"`go vet ./...`"+` clean
- [ ] `+"`go test ./...`"+` passing
- [ ] Scope covered by tests
- [ ] Nothing out of scope was implemented
- [ ] Documentation for touched modules updated
- [ ] Delivery registered in INDEX.md
`, deliveryID, taskCode, title, delivType, today)

	reportPath := filepath.Join(targetFolder, "report.md")
	if err := os.WriteFile(reportPath, []byte(reportContent), 0644); err != nil {
		return "", "", fmt.Errorf("failed to create report.md: %w", err)
	}

	if indexContent != "" {
		// Insert new row in INDEX.md right after the table separator line |---|
		newLine := fmt.Sprintf("| %s | %s | %s | %s | %s | draft |", deliveryID, taskCode, title, delivType, today)
		lines := strings.Split(indexContent, "\n")
		inserted := false
		var newLines []string

		for _, l := range lines {
			lower := strings.ToLower(l)
			if strings.Contains(lower, "no delivery registered") || strings.Contains(lower, "nenhuma delivery registrada") {
				continue
			}
			newLines = append(newLines, l)
			if !inserted && strings.HasPrefix(strings.TrimSpace(l), "|---") {
				newLines = append(newLines, newLine)
				inserted = true
			}
		}

		if !inserted {
			newLines = append(newLines, newLine)
		}

		if err := os.WriteFile(indexFile, []byte(strings.Join(newLines, "\n")), 0644); err != nil {
			return "", "", fmt.Errorf("failed to update INDEX.md: %w", err)
		}
	}

	if err := state.Open(rootDir, deliveryID, taskCode, 7*24*time.Hour); err != nil {
		return "", "", fmt.Errorf("failed to open active delivery: %w", err)
	}

	return deliveryID, reportPath, nil
}
