// Package audit implements an append-only, hash-chained JSONL audit log for
// PreToolUse hook decisions with symlink clobbering protection, bounded
// rotation, log-injection sanitization, and tamper-evident chain verification.
package audit

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GenesisHash is the 64-character zero SHA-256 hex digest used as prev_hash
// for the first entry in a fresh audit log file.
const GenesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

// MaxReasonBytes is the maximum length in bytes allowed for a sanitized
// audit entry reason.
const MaxReasonBytes = 512

const (
	defaultMaxBackups  = 3
	maxScannedBackups  = 100
	maxLineBytes       = 64 * 1024
	maxTargetPathBytes = 1024
	maxMetadataBytes   = 128
)

// Entry represents a single tamper-evident JSONL record in the hook audit log.
type Entry struct {
	TS         string `json:"ts"`
	AgentType  string `json:"agent_type"`
	Tool       string `json:"tool"`
	TargetPath string `json:"target_path"`
	Decision   string `json:"decision"`
	Reason     string `json:"reason"`
	DeliveryID string `json:"delivery_id"`
	PrevHash   string `json:"prev_hash"`
	Hash       string `json:"hash"`
}

// Options configures Append behavior (containment root, rotation limits, and
// deterministic clock).
type Options struct {
	RootDir    string
	MaxBytes   int64
	MaxBackups int
	Now        func() time.Time
}

// Candidate represents a repeated denial pattern (count >= 2) that may
// indicate an overly broad protection or RBAC rule (false-positive signal).
type Candidate struct {
	AgentType  string `json:"agent_type"`
	TargetPath string `json:"target_path"`
	Count      int    `json:"count"`
}

// Summary aggregates metrics and chain verification state for an audit log file
// and its rotated numeric backups.
type Summary struct {
	TotalEntries            int            `json:"total_entries"`
	DenyTotal               int            `json:"deny_total"`
	AllowTotal              int            `json:"allow_total"`
	FilesVerified           int            `json:"files_verified,omitempty"`
	RotatedFiles            int            `json:"rotated_files,omitempty"`
	ByAgent                 map[string]int `json:"by_agent"`
	ByPath                  map[string]int `json:"by_path"`
	ByReason                map[string]int `json:"by_reason"`
	FalsePositiveCandidates []Candidate    `json:"false_positive_candidates,omitempty"`
	ChainValid              bool           `json:"chain_valid"`
	ChainError              string         `json:"chain_error,omitempty"`
}

type refMutex struct {
	mu   sync.Mutex
	refs int
}

var (
	pathLocksMu sync.Mutex
	pathLocks   = make(map[string]*refMutex)
)

func acquirePathLock(logPath string) func() {
	key := filepath.Clean(logPath)
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}
	pathLocksMu.Lock()
	entry, ok := pathLocks[key]
	if !ok {
		entry = &refMutex{}
		pathLocks[key] = entry
	}
	entry.refs++
	pathLocksMu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		pathLocksMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(pathLocks, key)
		}
		pathLocksMu.Unlock()
	}
}

// ComputeHash returns the deterministic SHA-256 hex digest over all canonical
// fields of e excluding Hash itself.
func ComputeHash(e Entry) string {
	h := sha256.New()
	writeField := func(s string) {
		var lenBuf [8]byte
		binary.BigEndian.PutUint64(lenBuf[:], uint64(len(s)))
		_, _ = h.Write(lenBuf[:])
		_, _ = h.Write([]byte(s))
	}
	writeField(e.TS)
	writeField(e.AgentType)
	writeField(e.Tool)
	writeField(e.TargetPath)
	writeField(e.Decision)
	writeField(e.Reason)
	writeField(e.DeliveryID)
	writeField(e.PrevHash)
	return hex.EncodeToString(h.Sum(nil))
}

// Append sanitizes, hash-chains, and appends e as a single JSONL line to logPath.
// It refuses symlinks at the active log path, its parent directory, any
// intermediate directory beneath opts.RootDir, or any rotated backup path
// (SEC-02), and enforces bounded rotation when opts.MaxBytes > 0 (SEC-06).
func Append(logPath string, e Entry, opts Options) (Entry, error) {
	if strings.TrimSpace(logPath) == "" || strings.ContainsRune(logPath, 0) {
		return Entry{}, errors.New("audit: invalid log path")
	}
	if opts.MaxBytes < 0 {
		return Entry{}, fmt.Errorf("audit: invalid negative max_bytes: %d", opts.MaxBytes)
	}
	if opts.MaxBackups < 0 {
		return Entry{}, fmt.Errorf("audit: invalid negative max_backups: %d", opts.MaxBackups)
	}

	release := acquirePathLock(logPath)
	defer release()

	cleanPath := filepath.Clean(logPath)

	// SEC-02: When RootDir is provided, verify logPath stays strictly inside
	// RootDir and no intermediate ancestor directory or target segment is a symlink.
	if strings.TrimSpace(opts.RootDir) != "" {
		verifiedPath, err := verifyPathUnderRoot(opts.RootDir, cleanPath)
		if err != nil {
			return Entry{}, err
		}
		cleanPath = verifiedPath
	}

	parentDir := filepath.Dir(cleanPath)

	// SEC-02: Refuse symlinks on parent directory and active log path.
	if err := rejectIfSymlink(parentDir); err != nil {
		return Entry{}, err
	}
	if err := rejectIfSymlink(cleanPath); err != nil {
		return Entry{}, err
	}

	if err := os.MkdirAll(parentDir, 0o750); err != nil {
		return Entry{}, fmt.Errorf("audit: failed to create log directory %s: %w", parentDir, err)
	}
	if strings.TrimSpace(opts.RootDir) != "" {
		if _, err := verifyPathUnderRoot(opts.RootDir, cleanPath); err != nil {
			return Entry{}, err
		}
	}
	if err := rejectIfSymlink(parentDir); err != nil {
		return Entry{}, err
	}

	// SEC-01: Acquire cross-process file lock on <logPath>.lock to serialize
	// chain reads, rotation, and appends across concurrent OS processes.
	lockPath := cleanPath + ".lock"
	if strings.TrimSpace(opts.RootDir) != "" {
		if _, err := verifyPathUnderRoot(opts.RootDir, lockPath); err != nil {
			return Entry{}, err
		}
	}
	if err := rejectNonRegularIfExists(lockPath); err != nil {
		return Entry{}, err
	}
	releaseCross, err := acquireCrossProcessLock(lockPath)
	if err != nil {
		return Entry{}, err
	}
	defer releaseCross()

	// Sanitize and bound all fields against log injection and DoS (SEC-04).
	e.TS = truncateUTF8(sanitizeField(e.TS), maxMetadataBytes)
	if e.TS == "" {
		nowFn := opts.Now
		if nowFn == nil {
			nowFn = time.Now
		}
		e.TS = nowFn().UTC().Format(time.RFC3339Nano)
	}
	e.AgentType = truncateUTF8(sanitizeField(e.AgentType), maxMetadataBytes)
	e.Tool = truncateUTF8(sanitizeField(e.Tool), maxMetadataBytes)
	e.TargetPath = truncateUTF8(sanitizeField(e.TargetPath), maxTargetPathBytes)
	e.Decision = truncateUTF8(sanitizeField(e.Decision), maxMetadataBytes)
	e.Reason = sanitizeReason(e.Reason)
	e.DeliveryID = truncateUTF8(sanitizeField(e.DeliveryID), maxMetadataBytes)

	// Inspect current file status using Lstat to avoid following symlinks.
	var existingSize int64
	var fileExists bool
	info, statErr := os.Lstat(cleanPath)
	if statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return Entry{}, fmt.Errorf("audit: refusing to write to symlink %s", cleanPath)
		}
		if info.IsDir() {
			return Entry{}, fmt.Errorf("audit: log path %s is a directory", cleanPath)
		}
		if !info.Mode().IsRegular() {
			return Entry{}, fmt.Errorf("audit: log path %s is not a regular file", cleanPath)
		}
		fileExists = true
		existingSize = info.Size()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return Entry{}, fmt.Errorf("audit: failed to inspect %s: %w", cleanPath, statErr)
	}

	// Compute encoded line length using placeholder 64-hex hashes (exact length match).
	probe := e
	probe.PrevHash = GenesisHash
	probe.Hash = GenesisHash
	probeBytes, err := json.Marshal(probe)
	if err != nil {
		return Entry{}, fmt.Errorf("audit: failed to marshal entry: %w", err)
	}
	lineLen := int64(len(probeBytes) + 1) // +1 for trailing '\n'

	// SEC-06: Bounded rotation when appending would exceed MaxBytes.
	rotated := false
	if opts.MaxBytes > 0 && fileExists && existingSize > 0 && existingSize+lineLen > opts.MaxBytes {
		maxBackups := opts.MaxBackups
		if maxBackups <= 0 {
			maxBackups = defaultMaxBackups
		}
		if err := rotateFiles(cleanPath, maxBackups); err != nil {
			return Entry{}, err
		}
		rotated = true
		fileExists = false
		existingSize = 0
	}

	prevHash := GenesisHash
	if !rotated && fileExists && existingSize > 0 {
		lastHash, err := readLastHash(cleanPath)
		if err != nil {
			return Entry{}, fmt.Errorf("audit: failed to read chain head from %s: %w", cleanPath, err)
		}
		if lastHash != "" {
			prevHash = lastHash
		}
	}

	e.PrevHash = prevHash
	e.Hash = ComputeHash(e)

	encoded, err := json.Marshal(e)
	if err != nil {
		return Entry{}, fmt.Errorf("audit: failed to marshal entry: %w", err)
	}
	encoded = append(encoded, '\n')

	// Re-verify containment and symlink safety right before opening active file.
	if strings.TrimSpace(opts.RootDir) != "" {
		if _, err := verifyPathUnderRoot(opts.RootDir, cleanPath); err != nil {
			return Entry{}, err
		}
	}
	if err := rejectIfSymlink(cleanPath); err != nil {
		return Entry{}, err
	}

	f, err := openNoFollow(cleanPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return Entry{}, fmt.Errorf("audit: failed to open %s: %w", cleanPath, err)
	}
	if _, err := f.Write(encoded); err != nil {
		_ = f.Close()
		return Entry{}, fmt.Errorf("audit: failed to append to %s: %w", cleanPath, err)
	}
	if err := f.Close(); err != nil {
		return Entry{}, fmt.Errorf("audit: failed to close %s: %w", cleanPath, err)
	}

	return e, nil
}

// ReadEntries parses and strictly validates all canonical JSONL entries from
// logPath. When logPath does not exist, it returns (nil, nil). Symlinks,
// non-regular files, lines exceeding 64 KiB, blank/whitespace-only lines,
// unknown JSON fields, trailing tokens, and non-canonical formatting all return
// an error (SEC-03).
func ReadEntries(logPath string) ([]Entry, error) {
	if strings.TrimSpace(logPath) == "" || strings.ContainsRune(logPath, 0) {
		return nil, errors.New("audit: invalid log path")
	}
	cleanPath := filepath.Clean(logPath)
	if err := rejectSymlinkParentDir(cleanPath); err != nil {
		return nil, err
	}

	info, err := os.Lstat(cleanPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("audit: failed to inspect %s: %w", logPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("audit: refusing to read symlink %s", logPath)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("audit: refusing to read non-regular file %s", logPath)
	}
	if info.Size() == 0 {
		return []Entry{}, nil
	}

	f, err := openNoFollow(cleanPath, os.O_RDONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("audit: failed to open %s: %w", logPath, err)
	}
	defer func() { _ = f.Close() }()

	reader := bufio.NewReader(f)
	var entries []Entry
	lineNum := 0

	for {
		line, eof, readErr := readBoundedLine(reader, maxLineBytes)
		if readErr != nil {
			return nil, fmt.Errorf("audit: failed reading %s at line %d: %w", logPath, lineNum+1, readErr)
		}
		if len(line) > 0 {
			lineNum++
			entry, parseErr := parseCanonicalLine(line, lineNum)
			if parseErr != nil {
				return nil, parseErr
			}
			entries = append(entries, entry)
		}
		if eof {
			break
		}
	}

	return entries, nil
}

// readBoundedLine reads one line (up to and including '\n', or EOF) bounded to
// at most limit bytes so oversized newline-free files fail cleanly without OOM.
func readBoundedLine(r *bufio.Reader, limit int) (line []byte, eof bool, err error) {
	for {
		chunk, readErr := r.ReadSlice('\n')
		if len(line)+len(chunk) > limit {
			return nil, false, fmt.Errorf("line exceeds maximum allowed length of %d bytes", limit)
		}
		line = append(line, chunk...)
		if readErr == nil {
			return line, false, nil
		}
		if errors.Is(readErr, io.EOF) {
			return line, true, nil
		}
		if errors.Is(readErr, bufio.ErrBufferFull) {
			if len(line) >= limit {
				return nil, false, fmt.Errorf("line exceeds maximum allowed length of %d bytes", limit)
			}
			continue
		}
		return nil, false, readErr
	}
}

func parseCanonicalLine(line []byte, lineNum int) (Entry, error) {
	rawLine := bytes.TrimSuffix(line, []byte("\n"))
	if len(bytes.TrimSpace(rawLine)) == 0 {
		return Entry{}, fmt.Errorf("audit: blank or whitespace-only line at line %d", lineNum)
	}
	if bytes.IndexByte(rawLine, '\r') >= 0 {
		return Entry{}, fmt.Errorf("audit: non-canonical carriage return at line %d", lineNum)
	}

	var entry Entry
	dec := json.NewDecoder(bytes.NewReader(rawLine))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entry); err != nil {
		return Entry{}, fmt.Errorf("audit: malformed JSON at line %d: %w", lineNum, err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return Entry{}, fmt.Errorf("audit: trailing data after JSON object at line %d", lineNum)
	}

	canonical, err := json.Marshal(entry)
	if err != nil {
		return Entry{}, fmt.Errorf("audit: failed to canonicalize entry at line %d: %w", lineNum, err)
	}
	if !bytes.Equal(rawLine, canonical) {
		return Entry{}, fmt.Errorf("audit: non-canonical or tampered JSON at line %d", lineNum)
	}

	return entry, nil
}

// VerifyChain validates the tamper-evident SHA-256 hash chain across entries.
// An empty slice is considered valid.
func VerifyChain(entries []Entry) error {
	for i, e := range entries {
		expectedPrev := GenesisHash
		if i > 0 {
			expectedPrev = entries[i-1].Hash
		}
		if e.PrevHash != expectedPrev {
			return fmt.Errorf("audit: chain broken at entry %d: prev_hash mismatch", i)
		}
		if e.Hash == "" {
			return fmt.Errorf("audit: chain broken at entry %d: empty hash", i)
		}
		expectedHash := ComputeHash(e)
		if e.Hash != expectedHash {
			return fmt.Errorf("audit: chain broken at entry %d: hash mismatch", i)
		}
	}
	return nil
}

type rotatedBackup struct {
	index int
	path  string
}

func parsePositiveBackupIndex(suffix string) (int, bool) {
	if suffix == "" {
		return 0, false
	}
	for i := 0; i < len(suffix); i++ {
		if suffix[i] < '0' || suffix[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(suffix)
	if err != nil || n < 1 || strconv.Itoa(n) != suffix {
		return 0, false
	}
	return n, true
}

// discoverRotatedBackups scans the parent directory of logPath for numeric
// rotated backups matching "<base>.<N>" (N >= 1) case-insensitively on the
// filename prefix, sorted oldest-to-newest (descending N). If more than
// maxScannedBackups exist, exceededLimit is true and the returned slice is
// bounded to maxScannedBackups.
func discoverRotatedBackups(logPath string) ([]rotatedBackup, bool, error) {
	cleanPath := filepath.Clean(logPath)
	if err := rejectSymlinkParentDir(cleanPath); err != nil {
		return nil, false, err
	}
	dir := filepath.Dir(cleanPath)
	base := filepath.Base(cleanPath)
	prefix := base + "."

	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("audit: failed to scan directory %s: %w", dir, err)
	}

	var backups []rotatedBackup
	for _, de := range dirEntries {
		name := de.Name()
		if len(name) <= len(prefix) || !strings.EqualFold(name[:len(prefix)], prefix) {
			continue
		}
		idx, ok := parsePositiveBackupIndex(name[len(prefix):])
		if !ok {
			continue
		}
		backups = append(backups, rotatedBackup{
			index: idx,
			path:  filepath.Join(dir, name),
		})
	}

	// Sort oldest-to-newest (highest numeric suffix first, e.g., .3, .2, .1).
	sort.Slice(backups, func(i, j int) bool {
		if backups[i].index != backups[j].index {
			return backups[i].index > backups[j].index
		}
		return backups[i].path < backups[j].path
	})

	exceededLimit := len(backups) > maxScannedBackups
	if exceededLimit {
		backups = backups[:maxScannedBackups]
	}
	return backups, exceededLimit, nil
}

// HasAuditFiles reports whether either the active audit log at logPath or any
// numeric rotated backup (logPath.1..N, matched case-insensitively) exists on
// disk, or whether the parent directory is a symlink/non-directory that must
// not be silently suppressed. It never creates side-effect files.
func HasAuditFiles(logPath string) bool {
	if strings.TrimSpace(logPath) == "" || strings.ContainsRune(logPath, 0) {
		return false
	}
	cleanPath := filepath.Clean(logPath)
	if err := rejectSymlinkParentDir(cleanPath); err != nil {
		return true
	}
	if _, err := os.Lstat(cleanPath); err == nil || !errors.Is(err, os.ErrNotExist) {
		return true
	}
	backups, _, err := discoverRotatedBackups(cleanPath)
	return err != nil || len(backups) > 0
}

// HasAuditFilesInRoot is like HasAuditFiles, additionally verifying that
// logPath stays strictly beneath rootDir without traversing any symlinked
// parent or intermediate directory inside rootDir. If root containment fails,
// it returns true so callers invoke SummarizeFileInRoot and surface the tamper
// error rather than treating the audit log as absent. It never creates files.
func HasAuditFilesInRoot(rootDir, logPath string) bool {
	if strings.TrimSpace(logPath) == "" || strings.ContainsRune(logPath, 0) {
		return false
	}
	cleanPath := filepath.Clean(logPath)
	if strings.TrimSpace(rootDir) != "" {
		verifiedPath, err := verifyPathUnderRoot(rootDir, cleanPath)
		if err != nil {
			return true
		}
		cleanPath = verifiedPath
	}
	return HasAuditFiles(cleanPath)
}

// SummarizeFile reads logPath and all numeric rotated backups (<logPath>.1..N),
// verifies every file's hash chain independently under a shared read lock (if a
// lockfile exists), and aggregates denial statistics and cross-file
// repeated-denial false-positive candidates.
// If neither the active log nor any rotated backup exists, it returns an empty
// summary with ChainValid=true without creating any side-effect files.
// If any file or parent directory is a symlink, non-regular file, missing while
// backups exist, exceeds maxScannedBackups, contains malformed/non-canonical
// JSON, or has a broken hash chain, it records the failure in Summary
// (ChainValid=false, ChainError) and returns a nil error so callers can render
// structured reports.
func SummarizeFile(logPath string) (Summary, error) {
	return summarizeFileWithRoot("", logPath)
}

// SummarizeFileInRoot is like SummarizeFile, additionally verifying that
// logPath and its lockfile remain strictly contained inside rootDir with no
// symlinked parent or intermediate directories beneath rootDir.
func SummarizeFileInRoot(rootDir, logPath string) (Summary, error) {
	return summarizeFileWithRoot(rootDir, logPath)
}

func summarizeFileWithRoot(rootDir, logPath string) (Summary, error) {
	sum := Summary{
		ByAgent:    make(map[string]int),
		ByPath:     make(map[string]int),
		ByReason:   make(map[string]int),
		ChainValid: true,
	}

	if strings.TrimSpace(logPath) == "" || strings.ContainsRune(logPath, 0) {
		sum.ChainValid = false
		sum.ChainError = "audit: invalid log path"
		return sum, nil
	}

	releasePath := acquirePathLock(logPath)
	defer releasePath()

	cleanPath := filepath.Clean(logPath)
	hasRoot := strings.TrimSpace(rootDir) != ""
	if hasRoot {
		verifiedPath, err := verifyPathUnderRoot(rootDir, cleanPath)
		if err != nil {
			sum.ChainValid = false
			sum.ChainError = err.Error()
			return sum, nil
		}
		cleanPath = verifiedPath
		if _, err := verifyPathUnderRoot(rootDir, cleanPath+".lock"); err != nil {
			sum.ChainValid = false
			sum.ChainError = err.Error()
			return sum, nil
		}
	}

	if err := rejectSymlinkParentDir(cleanPath); err != nil {
		sum.ChainValid = false
		sum.ChainError = err.Error()
		return sum, nil
	}

	releaseCross, lockErr := acquireCrossProcessReadLock(cleanPath + ".lock")
	if lockErr != nil {
		sum.ChainValid = false
		sum.ChainError = lockErr.Error()
		return sum, nil
	}
	defer releaseCross()

	// Re-verify parent/root containment under the shared lock to close TOCTOU windows.
	if hasRoot {
		if _, err := verifyPathUnderRoot(rootDir, cleanPath); err != nil {
			sum.ChainValid = false
			sum.ChainError = err.Error()
			return sum, nil
		}
	}
	if err := rejectSymlinkParentDir(cleanPath); err != nil {
		sum.ChainValid = false
		sum.ChainError = err.Error()
		return sum, nil
	}

	_, activeStatErr := os.Lstat(cleanPath)
	activeExists := activeStatErr == nil
	activeMissing := errors.Is(activeStatErr, os.ErrNotExist)

	backups, exceededLimit, scanErr := discoverRotatedBackups(cleanPath)
	if scanErr != nil {
		sum.ChainValid = false
		sum.ChainError = scanErr.Error()
		return sum, nil
	}

	if activeMissing && len(backups) == 0 {
		return sum, nil
	}

	recordErr := func(msg string) {
		sum.ChainValid = false
		if sum.ChainError == "" {
			sum.ChainError = msg
		}
	}

	if !activeExists && !activeMissing {
		recordErr(fmt.Sprintf("%s: failed to inspect: %v", filepath.Base(cleanPath), activeStatErr))
	} else if activeMissing && len(backups) > 0 {
		recordErr(fmt.Sprintf("%s: active audit log is missing while %d rotated backup(s) exist", filepath.Base(cleanPath), len(backups)))
	}

	if exceededLimit {
		recordErr(fmt.Sprintf("audit: rotated backup count exceeds scan limit of %d files", maxScannedBackups))
	}

	type pairKey struct {
		agent string
		path  string
	}
	pairCounts := make(map[pairKey]int)

	aggregateEntries := func(entries []Entry) {
		for _, e := range entries {
			sum.TotalEntries++
			switch strings.ToLower(strings.TrimSpace(e.Decision)) {
			case "deny":
				sum.DenyTotal++
				agent := strings.TrimSpace(e.AgentType)
				if agent == "" {
					agent = "main-session"
				}
				sum.ByAgent[agent]++
				if e.TargetPath != "" {
					sum.ByPath[e.TargetPath]++
					pairCounts[pairKey{agent: agent, path: e.TargetPath}]++
				}
				if e.Reason != "" {
					sum.ByReason[e.Reason]++
				}
			case "allow":
				sum.AllowTotal++
			}
		}
	}

	verifyAndAggregate := func(filePath string) {
		entries, err := ReadEntries(filePath)
		if err != nil {
			recordErr(fmt.Sprintf("%s: %v", filepath.Base(filePath), err))
			return
		}
		if verifyErr := VerifyChain(entries); verifyErr != nil {
			recordErr(fmt.Sprintf("%s: %v", filepath.Base(filePath), verifyErr))
		}
		aggregateEntries(entries)
	}

	for _, b := range backups {
		sum.RotatedFiles++
		sum.FilesVerified++
		verifyAndAggregate(b.path)
	}
	if activeExists {
		sum.FilesVerified++
		verifyAndAggregate(cleanPath)
	}

	for k, count := range pairCounts {
		if count >= 2 {
			sum.FalsePositiveCandidates = append(sum.FalsePositiveCandidates, Candidate{
				AgentType:  k.agent,
				TargetPath: k.path,
				Count:      count,
			})
		}
	}

	sort.Slice(sum.FalsePositiveCandidates, func(i, j int) bool {
		if sum.FalsePositiveCandidates[i].Count != sum.FalsePositiveCandidates[j].Count {
			return sum.FalsePositiveCandidates[i].Count > sum.FalsePositiveCandidates[j].Count
		}
		if sum.FalsePositiveCandidates[i].AgentType != sum.FalsePositiveCandidates[j].AgentType {
			return sum.FalsePositiveCandidates[i].AgentType < sum.FalsePositiveCandidates[j].AgentType
		}
		return sum.FalsePositiveCandidates[i].TargetPath < sum.FalsePositiveCandidates[j].TargetPath
	})

	return sum, nil
}

// verifyPathUnderRoot ensures targetPath stays strictly inside rootDir and
// walks every segment from canonicalRoot down to targetPath calling os.Lstat,
// refusing any intermediate directory or file symlink before any write/mkdir.
func verifyPathUnderRoot(rootDir, targetPath string) (string, error) {
	if strings.ContainsRune(rootDir, 0) {
		return "", errors.New("audit: invalid root directory")
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", fmt.Errorf("audit: invalid root directory %s: %w", rootDir, err)
	}
	canonicalRoot := absRoot
	if resolved, evalErr := filepath.EvalSymlinks(absRoot); evalErr == nil {
		canonicalRoot = resolved
	}

	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return "", fmt.Errorf("audit: invalid log path %s: %w", targetPath, err)
	}

	rel, relErr := filepath.Rel(absRoot, absTarget)
	if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		rel, relErr = filepath.Rel(canonicalRoot, absTarget)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("audit: log path %s escapes root directory %s", targetPath, rootDir)
		}
	}
	if rel == "." || rel == "" {
		return "", fmt.Errorf("audit: log path %s cannot be the root directory itself", targetPath)
	}

	cur := canonicalRoot
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", fmt.Errorf("audit: log path %s contains traversal", targetPath)
		}
		cur = filepath.Join(cur, seg)
		if err := rejectIfSymlink(cur); err != nil {
			return "", err
		}
	}
	return cur, nil
}

func rejectIfSymlink(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("audit: failed to inspect %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("audit: refusing symlink path %s", path)
	}
	return nil
}

func rejectNonRegularIfExists(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("audit: failed to inspect %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("audit: refusing symlink path %s", path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("audit: refusing non-regular file %s", path)
	}
	return nil
}

func rejectSymlinkParentDir(cleanPath string) error {
	parentDir := filepath.Dir(cleanPath)
	info, err := os.Lstat(parentDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("audit: failed to inspect parent directory %s: %w", parentDir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("audit: refusing symlinked parent directory %s", parentDir)
	}
	if !info.IsDir() {
		return fmt.Errorf("audit: parent path %s is not a directory", parentDir)
	}
	return nil
}

func backupPath(logPath string, index int) string {
	return fmt.Sprintf("%s.%d", logPath, index)
}

func rotateFiles(logPath string, maxBackups int) error {
	// SEC-02: Verify neither the active file nor any backup slot is a symlink
	// before mutating the filesystem.
	if err := rejectIfSymlink(logPath); err != nil {
		return err
	}
	for i := 1; i <= maxBackups; i++ {
		if err := rejectIfSymlink(backupPath(logPath, i)); err != nil {
			return err
		}
	}

	oldest := backupPath(logPath, maxBackups)
	if err := os.Remove(oldest); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("audit: failed to remove oldest backup %s: %w", oldest, err)
	}

	for i := maxBackups - 1; i >= 1; i-- {
		src := backupPath(logPath, i)
		dst := backupPath(logPath, i+1)
		if _, err := os.Lstat(src); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("audit: failed to inspect backup %s: %w", src, err)
		}
		if err := os.Rename(src, dst); err != nil {
			return fmt.Errorf("audit: failed to rotate %s -> %s: %w", src, dst, err)
		}
	}

	dst := backupPath(logPath, 1)
	if err := os.Rename(logPath, dst); err != nil {
		return fmt.Errorf("audit: failed to rotate %s -> %s: %w", logPath, dst, err)
	}
	return nil
}

func readLastHash(logPath string) (string, error) {
	entries, err := ReadEntries(logPath)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", nil
	}
	last := entries[len(entries)-1]
	if last.Hash == "" {
		return "", errors.New("last audit log entry has empty hash")
	}
	return last.Hash, nil
}

func sanitizeField(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\r' || r == '\n' || r == 0 || r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func sanitizeReason(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for _, r := range s {
		switch {
		case r == '\r' || r == '\n' || r == '\t' || r == ' ':
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		case r == 0 || r < 0x20 || r == 0x7f:
			continue
		default:
			b.WriteRune(r)
			lastSpace = false
		}
	}
	cleaned := strings.TrimSpace(b.String())
	return truncateUTF8(cleaned, MaxReasonBytes)
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	last := 0
	for i := range s {
		if i > maxBytes {
			break
		}
		last = i
	}
	return s[:last]
}
