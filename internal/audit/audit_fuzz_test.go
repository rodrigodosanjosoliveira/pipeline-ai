package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func FuzzAuditVerifyAndParse(f *testing.F) {
	// Seed corpus: empty, malformed, valid single-line JSON, multi-line tampered, control chars.
	f.Add([]byte(""))
	f.Add([]byte("{invalid-json}\n"))
	f.Add([]byte(`{"ts":"2026-12-17T00:00:00Z","agent_type":"dev-implementation","tool":"write_to_file","target_path":"internal/x.go","decision":"deny","reason":"blocked","delivery_id":"DEL-070","prev_hash":"0000000000000000000000000000000000000000000000000000000000000000","hash":"deadbeef"}` + "\n"))
	f.Add([]byte("\n\n   \n"))
	f.Add([]byte("{\"reason\":\"line1\\nline2\",\"decision\":\"deny\"}\n{\"decision\":\"allow\"}\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, "fuzz-audit.jsonl")
		if err := os.WriteFile(logPath, data, 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		entries, readErr := ReadEntries(logPath)
		var verifyErr error
		if readErr == nil {
			verifyErr = VerifyChain(entries)
			for _, e := range entries {
				h1 := ComputeHash(e)
				h2 := ComputeHash(e)
				if h1 != h2 {
					t.Fatalf("ComputeHash non-deterministic for entry %+v", e)
				}
			}
		}

		sum, sumErr := SummarizeFile(logPath)
		if sumErr != nil {
			t.Fatalf("SummarizeFile must not fail on arbitrary file content: %v", sumErr)
		}

		if readErr != nil || verifyErr != nil {
			if sum.ChainValid {
				t.Fatalf("SummarizeFile reported ChainValid=true despite readErr=%v verifyErr=%v", readErr, verifyErr)
			}
			if sum.ChainError == "" {
				t.Fatalf("SummarizeFile reported ChainValid=false with empty ChainError")
			}
		}
	})
}
