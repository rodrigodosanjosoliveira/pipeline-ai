package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestComputeHashDeterminismAndSensitivity(t *testing.T) {
	base := Entry{
		TS:         "2026-12-17T10:00:00Z",
		AgentType:  "dev-implementation",
		Tool:       "write_to_file",
		TargetPath: "internal/hook/hook_test.go",
		Decision:   "deny",
		Reason:     "blocked by RBAC",
		DeliveryID: "DEL-070",
		PrevHash:   GenesisHash,
	}

	h1 := ComputeHash(base)
	h2 := ComputeHash(base)
	if h1 != h2 {
		t.Fatalf("ComputeHash is non-deterministic: %q != %q", h1, h2)
	}
	if len(h1) != 64 {
		t.Fatalf("ComputeHash length = %d, want 64 hex chars", len(h1))
	}

	// ComputeHash must ignore the Hash field itself.
	withHash := base
	withHash.Hash = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	if got := ComputeHash(withHash); got != h1 {
		t.Errorf("ComputeHash changed when Entry.Hash was set: got %q, want %q", got, h1)
	}

	mutations := []struct {
		name   string
		mutate func(e *Entry)
	}{
		{"ts", func(e *Entry) { e.TS = "2026-12-17T10:00:01Z" }},
		{"agent_type", func(e *Entry) { e.AgentType = "test-writer" }},
		{"tool", func(e *Entry) { e.Tool = "Edit" }},
		{"target_path", func(e *Entry) { e.TargetPath = "internal/hook/hook.go" }},
		{"decision", func(e *Entry) { e.Decision = "allow" }},
		{"reason", func(e *Entry) { e.Reason = "other reason" }},
		{"delivery_id", func(e *Entry) { e.DeliveryID = "DEL-071" }},
		{"prev_hash", func(e *Entry) { e.PrevHash = strings.Repeat("a", 64) }},
	}

	for _, m := range mutations {
		t.Run("mutating "+m.name+" changes hash", func(t *testing.T) {
			copyEntry := base
			m.mutate(&copyEntry)
			if got := ComputeHash(copyEntry); got == h1 {
				t.Errorf("ComputeHash did not change when mutating %s", m.name)
			}
		})
	}
}

func TestAppendAndReadEntriesAndChainVerification(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, ".pipeline-state", "hook-audit.jsonl")

	// ReadEntries on missing file returns empty slice and nil error.
	empty, err := ReadEntries(logPath)
	if err != nil {
		t.Fatalf("ReadEntries(missing) unexpected error: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("ReadEntries(missing) len = %d, want 0", len(empty))
	}

	baseTime := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	step := 0
	clock := func() time.Time {
		step++
		return baseTime.Add(time.Duration(step) * time.Second)
	}

	inputs := []Entry{
		{
			AgentType:  "",
			Tool:       "write_to_file",
			TargetPath: "internal/hook/hook.go",
			Decision:   "deny",
			Reason:     "direct edit to protected path",
			DeliveryID: "",
		},
		{
			AgentType:  "dev-implementation",
			Tool:       "replace_file_content",
			TargetPath: "internal/hook/hook_test.go",
			Decision:   "deny",
			Reason:     "agent RBAC denied **/*_test.go",
			DeliveryID: "DEL-070",
		},
		{
			TS:         "2026-12-17T12:05:00Z",
			AgentType:  "test-writer",
			Tool:       "Edit",
			TargetPath: "internal/audit/audit_test.go",
			Decision:   "allow",
			Reason:     "authorized editor agent",
			DeliveryID: "DEL-070",
		},
	}

	var appended []Entry
	for i, in := range inputs {
		got, err := Append(logPath, in, Options{Now: clock})
		if err != nil {
			t.Fatalf("Append[%d] failed: %v", i, err)
		}
		if got.TS == "" {
			t.Errorf("Append[%d] returned empty TS", i)
		}
		if got.Hash != ComputeHash(got) {
			t.Errorf("Append[%d] Hash mismatch: got %q, want %q", i, got.Hash, ComputeHash(got))
		}
		if i == 0 && got.PrevHash != GenesisHash {
			t.Errorf("entry 0 PrevHash = %q, want GenesisHash %q", got.PrevHash, GenesisHash)
		}
		if i > 0 && got.PrevHash != appended[i-1].Hash {
			t.Errorf("entry %d PrevHash = %q, want %q", i, got.PrevHash, appended[i-1].Hash)
		}
		appended = append(appended, got)
	}

	// Preserve explicit TS on entry 2.
	if appended[2].TS != "2026-12-17T12:05:00Z" {
		t.Errorf("explicit TS overwritten: got %q, want %q", appended[2].TS, "2026-12-17T12:05:00Z")
	}

	// Verify file permissions (0600 on Unix) and JSONL format.
	if runtime.GOOS != "windows" {
		info, err := os.Stat(logPath)
		if err != nil {
			t.Fatalf("stat logPath: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("audit log permissions = %#o, want 0600", perm)
		}
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(inputs) {
		t.Fatalf("JSONL line count = %d, want %d", len(lines), len(inputs))
	}

	// Confirm all required Issue #97 JSON keys are present on every line.
	requiredKeys := []string{"ts", "agent_type", "tool", "target_path", "decision", "reason", "delivery_id", "prev_hash", "hash"}
	for idx, line := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("line %d invalid JSON: %v", idx, err)
		}
		for _, k := range requiredKeys {
			if _, ok := m[k]; !ok {
				t.Errorf("line %d missing required JSON key %q: %s", idx, k, line)
			}
		}
	}

	entries, err := ReadEntries(logPath)
	if err != nil {
		t.Fatalf("ReadEntries failed: %v", err)
	}
	if len(entries) != len(appended) {
		t.Fatalf("ReadEntries len = %d, want %d", len(entries), len(appended))
	}
	if err := VerifyChain(entries); err != nil {
		t.Errorf("VerifyChain failed on valid chain: %v", err)
	}
}

func TestVerifyChainTamperingDetection(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "audit.jsonl")

	for i := 0; i < 4; i++ {
		_, err := Append(logPath, Entry{
			TS:         fmt.Sprintf("2026-12-17T10:00:0%dZ", i),
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: fmt.Sprintf("internal/pkg/file%d_test.go", i),
			Decision:   "deny",
			Reason:     fmt.Sprintf("reason-%d", i),
			DeliveryID: "DEL-070",
		}, Options{})
		if err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}

	valid, err := ReadEntries(logPath)
	if err != nil {
		t.Fatalf("ReadEntries: %v", err)
	}

	clone := func(src []Entry) []Entry {
		dst := make([]Entry, len(src))
		copy(dst, src)
		return dst
	}

	tests := []struct {
		name    string
		entries func() []Entry
		wantErr bool
	}{
		{
			name:    "empty chain is valid",
			entries: func() []Entry { return nil },
			wantErr: false,
		},
		{
			name:    "untampered chain is valid",
			entries: func() []Entry { return clone(valid) },
			wantErr: false,
		},
		{
			name: "SEC-03 modified reason in middle entry",
			entries: func() []Entry {
				e := clone(valid)
				e[1].Reason = "tampered reason"
				return e
			},
			wantErr: true,
		},
		{
			name: "SEC-03 modified decision from deny to allow",
			entries: func() []Entry {
				e := clone(valid)
				e[2].Decision = "allow"
				return e
			},
			wantErr: true,
		},
		{
			name: "SEC-03 deleted middle entry",
			entries: func() []Entry {
				e := clone(valid)
				return append(e[:1], e[2:]...)
			},
			wantErr: true,
		},
		{
			name: "SEC-03 reordered/swapped entries",
			entries: func() []Entry {
				e := clone(valid)
				e[1], e[2] = e[2], e[1]
				return e
			},
			wantErr: true,
		},
		{
			name: "SEC-03 truncated genesis line",
			entries: func() []Entry {
				e := clone(valid)
				return e[1:]
			},
			wantErr: true,
		},
		{
			name: "SEC-03 wrong genesis prev_hash with recomputed hash",
			entries: func() []Entry {
				e := clone(valid[:1])
				e[0].PrevHash = strings.Repeat("1", 64)
				e[0].Hash = ComputeHash(e[0])
				return e
			},
			wantErr: true,
		},
		{
			name: "SEC-03 empty hash field",
			entries: func() []Entry {
				e := clone(valid)
				e[0].Hash = ""
				return e
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := VerifyChain(tt.entries())
			if tt.wantErr && err == nil {
				t.Fatalf("VerifyChain() expected tampering error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("VerifyChain() unexpected error: %v", err)
			}
		})
	}
}

func TestAppendSanitizationAndLogInjectionProtection(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "audit.jsonl")

	longReason := strings.Repeat("A", MaxReasonBytes+300)
	injectedReason := "line1\n{\"decision\":\"allow\",\"fake\":true}\r\nline3\x00\x07end"
	injectedPath := "internal/hook/foo.go\n{\"injected\":1}\r\x00"
	injectedAgent := "dev-impl\nfake\r\x00"
	injectedTool := "write_to_file\n\r\x00"
	injectedDelivery := "DEL-070\n\r\x00"

	e1, err := Append(logPath, Entry{
		AgentType:  injectedAgent,
		Tool:       injectedTool,
		TargetPath: injectedPath,
		Decision:   "deny",
		Reason:     injectedReason,
		DeliveryID: injectedDelivery,
	}, Options{})
	if err != nil {
		t.Fatalf("Append(injected) failed: %v", err)
	}

	e2, err := Append(logPath, Entry{
		AgentType:  "dev-implementation",
		Tool:       "write_to_file",
		TargetPath: "internal/x.go",
		Decision:   "deny",
		Reason:     longReason,
		DeliveryID: "DEL-070",
	}, Options{})
	if err != nil {
		t.Fatalf("Append(longReason) failed: %v", err)
	}

	// SEC-04: Must not contain raw newlines, carriage returns, or NUL bytes in fields.
	for name, val := range map[string]string{
		"Reason":     e1.Reason,
		"TargetPath": e1.TargetPath,
		"AgentType":  e1.AgentType,
		"Tool":       e1.Tool,
		"DeliveryID": e1.DeliveryID,
	} {
		if strings.ContainsAny(val, "\n\r\x00") {
			t.Errorf("sanitized %s still contains newline/CR/NUL: %q", name, val)
		}
	}

	// SEC-04: Reason length bounded to MaxReasonBytes.
	if len(e2.Reason) > MaxReasonBytes {
		t.Errorf("len(Reason) = %d, exceeds MaxReasonBytes (%d)", len(e2.Reason), MaxReasonBytes)
	}

	// File must contain strictly 2 JSONL lines (no forged line injected).
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("JSONL line count = %d, want 2 (possible log injection): %s", len(lines), string(raw))
	}

	entries, err := ReadEntries(logPath)
	if err != nil {
		t.Fatalf("ReadEntries: %v", err)
	}
	if err := VerifyChain(entries); err != nil {
		t.Fatalf("VerifyChain failed after sanitization: %v", err)
	}
}

func TestAppendSymlinkClobberingRefusal(t *testing.T) {
	t.Run("SEC-02 refuses symlink at active logPath", func(t *testing.T) {
		dir := t.TempDir()
		victim := filepath.Join(dir, "victim.txt")
		const original = "DO NOT OVERWRITE"
		if err := os.WriteFile(victim, []byte(original), 0o600); err != nil {
			t.Fatalf("write victim: %v", err)
		}

		logPath := filepath.Join(dir, "hook-audit.jsonl")
		if err := os.Symlink(victim, logPath); err != nil {
			t.Fatalf("symlink logPath: %v", err)
		}

		_, err := Append(logPath, Entry{
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: "internal/x.go",
			Decision:   "deny",
			Reason:     "blocked",
		}, Options{})
		if err == nil {
			t.Fatalf("Append() succeeded on symlink logPath, want error")
		}

		got, err := os.ReadFile(victim)
		if err != nil {
			t.Fatalf("read victim: %v", err)
		}
		if string(got) != original {
			t.Fatalf("victim file was modified through symlink: got %q, want %q", string(got), original)
		}
	})

	t.Run("SEC-02 refuses dangling symlink at active logPath", func(t *testing.T) {
		dir := t.TempDir()
		outside := t.TempDir()
		danglingTarget := filepath.Join(outside, "should-not-exist.txt")

		logPath := filepath.Join(dir, "hook-audit.jsonl")
		if err := os.Symlink(danglingTarget, logPath); err != nil {
			t.Fatalf("symlink logPath: %v", err)
		}

		_, err := Append(logPath, Entry{
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: "internal/x.go",
			Decision:   "deny",
			Reason:     "blocked",
		}, Options{})
		if err == nil {
			t.Fatalf("Append() succeeded on dangling symlink logPath, want error")
		}
		if _, statErr := os.Stat(danglingTarget); !os.IsNotExist(statErr) {
			t.Fatalf("dangling symlink target was created: statErr=%v", statErr)
		}
	})

	t.Run("SEC-02 refuses symlink at rotated backup .1 during rotation", func(t *testing.T) {
		dir := t.TempDir()
		victim := filepath.Join(dir, "victim-backup.txt")
		const original = "BACKUP VICTIM INTACT"
		if err := os.WriteFile(victim, []byte(original), 0o600); err != nil {
			t.Fatalf("write victim: %v", err)
		}

		logPath := filepath.Join(dir, "hook-audit.jsonl")
		// Write first entry so file exists.
		if _, err := Append(logPath, Entry{
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: "internal/a.go",
			Decision:   "deny",
			Reason:     strings.Repeat("x", 100),
		}, Options{MaxBytes: 1024, MaxBackups: 2}); err != nil {
			t.Fatalf("initial Append: %v", err)
		}

		// Plant symlink at .1 before triggering rotation.
		if err := os.Symlink(victim, logPath+".1"); err != nil {
			t.Fatalf("symlink .1: %v", err)
		}

		// Trigger rotation with small MaxBytes.
		_, err := Append(logPath, Entry{
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: "internal/b.go",
			Decision:   "deny",
			Reason:     strings.Repeat("y", 100),
		}, Options{MaxBytes: 50, MaxBackups: 2})
		if err == nil {
			t.Fatalf("Append() rotation succeeded despite symlink at .1, want error")
		}

		got, err := os.ReadFile(victim)
		if err != nil {
			t.Fatalf("read victim: %v", err)
		}
		if string(got) != original {
			t.Fatalf("backup victim file was modified through symlink: got %q, want %q", string(got), original)
		}
	})

	t.Run("SEC-02 BLOCKER-2 refuses intermediate ancestor directory symlink when RootDir is set", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()

		// Plant symlink at intermediate directory <root>/logs -> <outside>.
		logsLink := filepath.Join(root, "logs")
		if err := os.Symlink(outside, logsLink); err != nil {
			t.Fatalf("symlink logs: %v", err)
		}

		logPath := filepath.Join(root, "logs", "audit", "hook-audit.jsonl")
		_, err := Append(logPath, Entry{
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: "internal/x.go",
			Decision:   "deny",
			Reason:     "blocked",
		}, Options{RootDir: root})
		if err == nil {
			t.Fatalf("Append() succeeded across intermediate ancestor symlink, want error")
		}

		if _, statErr := os.Stat(filepath.Join(outside, "audit")); !os.IsNotExist(statErr) {
			t.Fatalf("intermediate ancestor symlink allowed creating directory outside root: statErr=%v", statErr)
		}
	})

	t.Run("SEC-02 BLOCKER-2 refuses immediate parent directory symlink to outsideDir when RootDir is set", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()

		stateLink := filepath.Join(root, ".pipeline-state")
		if err := os.Symlink(outside, stateLink); err != nil {
			t.Fatalf("symlink .pipeline-state: %v", err)
		}

		logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
		_, err := Append(logPath, Entry{
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: "internal/x.go",
			Decision:   "deny",
			Reason:     "blocked",
		}, Options{RootDir: root})
		if err == nil {
			t.Fatalf("Append() succeeded across parent directory symlink, want error")
		}

		if _, statErr := os.Stat(filepath.Join(outside, "hook-audit.jsonl")); !os.IsNotExist(statErr) {
			t.Fatalf("parent directory symlink allowed writing file outside root: statErr=%v", statErr)
		}
	})
}

func TestAppendBoundedRotationAndChainIntegrity(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, ".pipeline-state", "hook-audit.jsonl")

	// Small MaxBytes so each ~300-byte entry forces rotation after 1-2 entries.
	const maxBytes int64 = 450
	const maxBackups = 2

	for i := 0; i < 8; i++ {
		_, err := Append(logPath, Entry{
			TS:         fmt.Sprintf("2026-12-17T10:00:%02dZ", i),
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: fmt.Sprintf("internal/mod/file_%d_test.go", i),
			Decision:   "deny",
			Reason:     fmt.Sprintf("RBAC denied write attempt #%d to test file", i),
			DeliveryID: "DEL-070",
		}, Options{
			MaxBytes:   maxBytes,
			MaxBackups: maxBackups,
		})
		if err != nil {
			t.Fatalf("Append[%d] failed: %v", i, err)
		}
	}

	// SEC-06: Backups beyond maxBackups must not exist.
	if _, err := os.Stat(fmt.Sprintf("%s.%d", logPath, maxBackups+1)); !os.IsNotExist(err) {
		t.Errorf("backup .%d should not exist when maxBackups=%d", maxBackups+1, maxBackups)
	}

	// Active log and .1, .2 backups must exist and be individually chain-valid.
	filesToVerify := []string{logPath, logPath + ".1", logPath + ".2"}
	for _, f := range filesToVerify {
		entries, err := ReadEntries(f)
		if err != nil {
			t.Fatalf("ReadEntries(%s) failed: %v", filepath.Base(f), err)
		}
		if len(entries) == 0 {
			t.Errorf("expected non-empty entries in %s after rotation", filepath.Base(f))
			continue
		}
		if entries[0].PrevHash != GenesisHash {
			t.Errorf("%s entry 0 PrevHash = %q, want GenesisHash", filepath.Base(f), entries[0].PrevHash)
		}
		if err := VerifyChain(entries); err != nil {
			t.Errorf("VerifyChain(%s) failed: %v", filepath.Base(f), err)
		}
	}
}

func TestSummarizeFile(t *testing.T) {
	t.Run("missing file returns empty valid summary", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "nonexistent.jsonl")
		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile(missing) unexpected error: %v", err)
		}
		if sum.TotalEntries != 0 || sum.DenyTotal != 0 || sum.AllowTotal != 0 {
			t.Errorf("unexpected counts for missing file: %+v", sum)
		}
		if !sum.ChainValid {
			t.Errorf("ChainValid = false for missing file, want true")
		}
	})

	t.Run("aggregates denials, allows, main-session, and false-positive candidates", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, "hook-audit.jsonl")

		entries := []Entry{
			{AgentType: "", Tool: "write_to_file", TargetPath: "internal/hook/hook.go", Decision: "deny", Reason: "protected path"},
			{AgentType: "", Tool: "write_to_file", TargetPath: "internal/hook/hook.go", Decision: "deny", Reason: "protected path"},
			{AgentType: "", Tool: "write_to_file", TargetPath: "internal/hook/hook.go", Decision: "deny", Reason: "protected path"},
			{AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/hook/hook_test.go", Decision: "deny", Reason: "RBAC deny"},
			{AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/hook/hook_test.go", Decision: "deny", Reason: "RBAC deny"},
			{AgentType: "test-writer", Tool: "Edit", TargetPath: "README.md", Decision: "deny", Reason: "RBAC allowlist"},
			{AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/hook/hook.go", Decision: "allow", Reason: "authorized"},
			{AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/hook/hook.go", Decision: "allow", Reason: "authorized"},
		}
		for i, e := range entries {
			if _, err := Append(logPath, e, Options{}); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile failed: %v", err)
		}
		if !sum.ChainValid || sum.ChainError != "" {
			t.Errorf("ChainValid=%v ChainError=%q, want valid", sum.ChainValid, sum.ChainError)
		}
		if sum.TotalEntries != 8 {
			t.Errorf("TotalEntries = %d, want 8", sum.TotalEntries)
		}
		if sum.DenyTotal != 6 {
			t.Errorf("DenyTotal = %d, want 6", sum.DenyTotal)
		}
		if sum.AllowTotal != 2 {
			t.Errorf("AllowTotal = %d, want 2", sum.AllowTotal)
		}
		if sum.ByAgent["main-session"] != 3 {
			t.Errorf("ByAgent[main-session] = %d, want 3", sum.ByAgent["main-session"])
		}
		if sum.ByAgent["dev-implementation"] != 2 {
			t.Errorf("ByAgent[dev-implementation] = %d, want 2 (deny count)", sum.ByAgent["dev-implementation"])
		}
		if sum.ByAgent["test-writer"] != 1 {
			t.Errorf("ByAgent[test-writer] = %d, want 1", sum.ByAgent["test-writer"])
		}
		if sum.ByPath["internal/hook/hook.go"] != 3 {
			t.Errorf("ByPath[internal/hook/hook.go] = %d, want 3", sum.ByPath["internal/hook/hook.go"])
		}
		if sum.ByPath["internal/hook/hook_test.go"] != 2 {
			t.Errorf("ByPath[internal/hook/hook_test.go] = %d, want 2", sum.ByPath["internal/hook/hook_test.go"])
		}
		if sum.ByReason["protected path"] != 3 {
			t.Errorf("ByReason[protected path] = %d, want 3", sum.ByReason["protected path"])
		}

		// FalsePositiveCandidates: count >= 2 for denials, sorted descending by Count.
		if len(sum.FalsePositiveCandidates) != 2 {
			t.Fatalf("len(FalsePositiveCandidates) = %d, want 2: %+v", len(sum.FalsePositiveCandidates), sum.FalsePositiveCandidates)
		}
		if sum.FalsePositiveCandidates[0].AgentType != "main-session" || sum.FalsePositiveCandidates[0].Count != 3 {
			t.Errorf("candidate[0] = %+v, want main-session count=3", sum.FalsePositiveCandidates[0])
		}
		if sum.FalsePositiveCandidates[1].AgentType != "dev-implementation" || sum.FalsePositiveCandidates[1].Count != 2 {
			t.Errorf("candidate[1] = %+v, want dev-implementation count=2", sum.FalsePositiveCandidates[1])
		}
	})

	t.Run("SEC-03 tampered entry sets ChainValid false without crashing", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, "hook-audit.jsonl")

		for i := 0; i < 3; i++ {
			if _, err := Append(logPath, Entry{
				AgentType:  "dev-implementation",
				Tool:       "write_to_file",
				TargetPath: "internal/x.go",
				Decision:   "deny",
				Reason:     fmt.Sprintf("block-%d", i),
			}, Options{}); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		// Tamper with a character in the log file.
		raw, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		tampered := strings.Replace(string(raw), "block-1", "block-9", 1)
		if err := os.WriteFile(logPath, []byte(tampered), 0o600); err != nil {
			t.Fatalf("WriteFile tampered: %v", err)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile(tampered) should report chain failure in Summary, not crash with error: %v", err)
		}
		if sum.ChainValid {
			t.Errorf("ChainValid = true on tampered log, want false")
		}
		if strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("ChainError is empty on tampered log")
		}
	})

	t.Run("SEC-03 malformed JSON line sets ChainValid false without crashing", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, "hook-audit.jsonl")
		if err := os.WriteFile(logPath, []byte("{corrupted json line\n"), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		if _, err := ReadEntries(logPath); err == nil {
			t.Errorf("ReadEntries expected error on malformed JSON line, got nil")
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile(corrupted) should return Summary with ChainValid=false, got error: %v", err)
		}
		if sum.ChainValid {
			t.Errorf("ChainValid = true on malformed JSON, want false")
		}
		if strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("ChainError is empty on malformed JSON")
		}
	})
}

func TestAppendConcurrentSafety(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, ".pipeline-state", "hook-audit.jsonl")

	const goroutines = 12
	var wg sync.WaitGroup
	errCh := make(chan error, goroutines)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			_, err := Append(logPath, Entry{
				AgentType:  fmt.Sprintf("agent-%d", id),
				Tool:       "write_to_file",
				TargetPath: fmt.Sprintf("internal/pkg/file_%d.go", id),
				Decision:   "deny",
				Reason:     "concurrent write test",
				DeliveryID: "DEL-070",
			}, Options{})
			if err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("concurrent Append error: %v", err)
	}

	entries, err := ReadEntries(logPath)
	if err != nil {
		t.Fatalf("ReadEntries after concurrent appends: %v", err)
	}
	if len(entries) != goroutines {
		t.Fatalf("len(entries) = %d, want %d", len(entries), goroutines)
	}
	if err := VerifyChain(entries); err != nil {
		t.Fatalf("VerifyChain failed after concurrent appends: %v", err)
	}
}

func TestReadEntriesAndSummarizeStrictTamperHardening(t *testing.T) {
	t.Run("SEC-03 BLOCKER-3 ReadEntries and SummarizeFile refuse symlink to existing file", func(t *testing.T) {
		dir := t.TempDir()
		realPath := filepath.Join(dir, "real-audit.jsonl")
		if _, err := Append(realPath, Entry{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/a_test.go",
			Decision:   "deny",
			Reason:     "RBAC deny",
		}, Options{}); err != nil {
			t.Fatalf("Append: %v", err)
		}

		linkPath := filepath.Join(dir, "hook-audit.jsonl")
		if err := os.Symlink(realPath, linkPath); err != nil {
			t.Fatalf("symlink: %v", err)
		}

		if _, err := ReadEntries(linkPath); err == nil {
			t.Errorf("ReadEntries(symlink) succeeded, want error")
		}
		sum, err := SummarizeFile(linkPath)
		if err != nil {
			t.Fatalf("SummarizeFile(symlink) unexpected error: %v", err)
		}
		if sum.ChainValid {
			t.Errorf("SummarizeFile(symlink) ChainValid = true, want false")
		}
		if strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile(symlink) ChainError is empty")
		}
	})

	t.Run("SEC-03 BLOCKER-3 ReadEntries and SummarizeFile refuse dangling symlink", func(t *testing.T) {
		dir := t.TempDir()
		linkPath := filepath.Join(dir, "hook-audit.jsonl")
		if err := os.Symlink(filepath.Join(dir, "nonexistent.jsonl"), linkPath); err != nil {
			t.Fatalf("symlink: %v", err)
		}

		if _, err := ReadEntries(linkPath); err == nil {
			t.Errorf("ReadEntries(dangling symlink) succeeded, want error")
		}
		sum, err := SummarizeFile(linkPath)
		if err != nil {
			t.Fatalf("SummarizeFile(dangling symlink) unexpected error: %v", err)
		}
		if sum.ChainValid {
			t.Errorf("SummarizeFile(dangling symlink) ChainValid = true, want false")
		}
		if strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile(dangling symlink) ChainError is empty")
		}
	})

	t.Run("SEC-03 BLOCKER-3 oversized line exceeding 64 KiB is rejected", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, "oversized.jsonl")
		oversized := bytes.Repeat([]byte("a"), 70*1024) // 70 KiB without newline
		if err := os.WriteFile(logPath, oversized, 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		if _, err := ReadEntries(logPath); err == nil {
			t.Errorf("ReadEntries(oversized line) succeeded, want bounded line length error")
		}
		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile(oversized line) unexpected error: %v", err)
		}
		if sum.ChainValid {
			t.Errorf("SummarizeFile(oversized line) ChainValid = true, want false")
		}
		if strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile(oversized line) ChainError is empty")
		}
	})

	t.Run("SEC-03 BLOCKER-3 strict canonical JSONL rejects blank lines, whitespace, unknown fields, and casing mutations", func(t *testing.T) {
		baseDir := t.TempDir()
		basePath := filepath.Join(baseDir, "valid.jsonl")
		for i := 0; i < 2; i++ {
			if _, err := Append(basePath, Entry{
				TS:         fmt.Sprintf("2026-12-17T10:00:0%dZ", i),
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: fmt.Sprintf("internal/file_%d_test.go", i),
				Decision:   "deny",
				Reason:     fmt.Sprintf("reason-%d", i),
				DeliveryID: "DEL-070",
			}, Options{}); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}
		validRaw, err := os.ReadFile(basePath)
		if err != nil {
			t.Fatalf("ReadFile valid: %v", err)
		}
		validLines := strings.Split(strings.TrimSuffix(string(validRaw), "\n"), "\n")
		if len(validLines) != 2 {
			t.Fatalf("expected 2 valid lines, got %d", len(validLines))
		}

		tests := []struct {
			name    string
			content string
		}{
			{
				name:    "blank line inserted between two valid entries",
				content: validLines[0] + "\n\n" + validLines[1] + "\n",
			},
			{
				name:    "whitespace-only file",
				content: "   \n",
			},
			{
				name:    "extra unknown JSON field injected into entry",
				content: strings.TrimSuffix(validLines[0], "}") + `,"tampered":true}` + "\n" + validLines[1] + "\n",
			},
			{
				name:    "mutated JSON key casing (REASON instead of reason)",
				content: strings.Replace(validLines[0], `"reason"`, `"REASON"`, 1) + "\n" + validLines[1] + "\n",
			},
			{
				name:    "mutated whitespace inside JSON line",
				content: strings.Replace(validLines[0], `"decision":"deny"`, `"decision": "deny"`, 1) + "\n" + validLines[1] + "\n",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				p := filepath.Join(t.TempDir(), "tampered.jsonl")
				if err := os.WriteFile(p, []byte(tt.content), 0o600); err != nil {
					t.Fatalf("WriteFile: %v", err)
				}

				if _, err := ReadEntries(p); err == nil {
					t.Errorf("ReadEntries() expected error for %s, got nil", tt.name)
				}
				sum, err := SummarizeFile(p)
				if err != nil {
					t.Fatalf("SummarizeFile() unexpected error for %s: %v", tt.name, err)
				}
				if sum.ChainValid {
					t.Errorf("SummarizeFile() ChainValid = true for %s, want false", tt.name)
				}
				if strings.TrimSpace(sum.ChainError) == "" {
					t.Errorf("SummarizeFile() ChainError is empty for %s", tt.name)
				}
			})
		}
	})
}
