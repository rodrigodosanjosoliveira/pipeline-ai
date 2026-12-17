// Package metrics collects, persists, and calculates engineering and governance metrics (DORA).
package metrics

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

// Directory and file constants for metrics storage.
const (
	DirName  = ".pipeline-state"
	FileName = "metrics.json"
)

// Sentinel errors for the metrics package.
var (
	ErrCorruptedMetrics = errors.New("corrupted metrics")
	ErrNotFound         = errors.New("metrics file not found")
	ErrNotImplemented   = errors.New("not implemented")
)

var mu sync.Mutex

// EventType categorizes events observed in the pipeline.
type EventType string

const (
	EventDeployment   EventType = "deployment"
	EventRestore      EventType = "restore"
	EventGate         EventType = "gate"
	EventStage        EventType = "stage"
	EventDelivery     EventType = "delivery"
	EventSemanticEval EventType = "semantic_eval"
)

// Event records a point-in-time occurrence in the pipeline lifecycle.
type Event struct {
	ID         string            `json:"id,omitempty"`
	Type       EventType         `json:"type"`
	DeliveryID string            `json:"delivery_id,omitempty"`
	Timestamp  time.Time         `json:"timestamp"`
	Duration   time.Duration     `json:"duration,omitempty"`
	Success    bool              `json:"success"`
	Stage      string            `json:"stage,omitempty"`
	Message    string            `json:"message,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// StageDuration records the time spent in a specific stage.
type StageDuration struct {
	Stage      string        `json:"stage"`
	DeliveryID string        `json:"delivery_id,omitempty"`
	Duration   time.Duration `json:"duration"`
	Timestamp  time.Time     `json:"timestamp"`
	Success    bool          `json:"success"`
}

// DeliveryMetric consolidates the lifecycle of a delivery.
type DeliveryMetric struct {
	DeliveryID  string                   `json:"delivery_id"`
	TaskCode    string                   `json:"task_code,omitempty"`
	StartedAt   time.Time                `json:"started_at"`
	CompletedAt *time.Time               `json:"completed_at,omitempty"`
	Success     bool                     `json:"success"`
	LeadTime    time.Duration            `json:"lead_time,omitempty"`
	Stages      map[string]time.Duration `json:"stages,omitempty"`
}

// MetricsData represents the persisted metrics store.
type MetricsData struct {
	Version    int              `json:"version"`
	UpdatedAt  time.Time        `json:"updated_at"`
	Events     []Event          `json:"events,omitempty"`
	Stages     []StageDuration  `json:"stages,omitempty"`
	Deliveries []DeliveryMetric `json:"deliveries,omitempty"`
}

// SemanticSummary aggregates telemetry for semantic evaluations (System One / Jev).
type SemanticSummary struct {
	TotalEvaluations  int            `json:"total_evaluations"`
	ApprovedTotal     int            `json:"approved_total"`
	RejectedTotal     int            `json:"rejected_total"`
	ApprovalRate      float64        `json:"approval_rate"`      // Percentage (0.0 to 100.0)
	AverageConfidence float64        `json:"average_confidence"` // Average confidence (0.0 to 1.0)
	AverageDuration   time.Duration  `json:"average_duration"`
	ByMode            map[string]int `json:"by_mode"` // Count by mode ("noul", "choice", "score")
	ByProvider        map[string]int `json:"by_provider,omitempty"`
	ByModel           map[string]int `json:"by_model,omitempty"`
}

// DORAMetrics consolidates the four key DORA metrics.
type DORAMetrics struct {
	DeploymentFrequency float64         `json:"deployment_frequency"` // Deployments per day
	DeploymentsTotal    int             `json:"deployments_total"`
	LeadTimeForChanges  time.Duration   `json:"lead_time_for_changes"` // Average lead time
	ChangeFailureRate   float64         `json:"change_failure_rate"`   // Failure rate percentage (0.0 to 100.0)
	FailedDeployments   int             `json:"failed_deployments"`
	TimeToRestore       time.Duration   `json:"time_to_restore"` // Average MTTR
	RestoresTotal       int             `json:"restores_total"`
	Semantic            SemanticSummary `json:"semantic"`
	HookAudit           *audit.Summary  `json:"hook_audit,omitempty"`
}

// DORAOptions configures time-window parameters for DORA calculation.
type DORAOptions struct {
	Window time.Duration
	Since  time.Time
	Until  time.Time
}

// Aliases for naming compatibility.
type (
	MetricEvent     = Event
	StageMetric     = StageDuration
	DeliveryMetrics = DeliveryMetric
	DORASummary     = DORAMetrics
)

// Store encapsulates metrics persistence and calculation operations for a workspace.
type Store struct {
	rootDir string
}

// NewStore creates a new Store instance for rootDir.
func NewStore(rootDir string) *Store {
	if rootDir == "" {
		rootDir = "."
	}
	return &Store{rootDir: rootDir}
}

// Load reads metrics from the Store.
func (s *Store) Load() (*MetricsData, error) {
	return Load(s.rootDir)
}

// Save persists metrics to the Store.
func (s *Store) Save(data *MetricsData) error {
	return Save(s.rootDir, data)
}

// RecordEvent appends an event to the Store.
func (s *Store) RecordEvent(event Event) error {
	return RecordEvent(s.rootDir, event)
}

// RecordStageDuration records a stage duration in the Store.
func (s *Store) RecordStageDuration(deliveryID, stage string, duration time.Duration, success ...bool) error {
	return RecordStageDuration(s.rootDir, deliveryID, stage, duration, success...)
}

// RecordSemanticEval records a semantic evaluation in the Store.
func (s *Store) RecordSemanticEval(deliveryID, mode string, duration time.Duration, success bool, confidence float64) error {
	return RecordSemanticEval(s.rootDir, deliveryID, mode, duration, success, confidence)
}

// RecordDeliveryClose records the completion of a delivery in the Store.
func (s *Store) RecordDeliveryClose(deliveryID, taskCode string, openedAt, completedAt time.Time) error {
	return RecordDeliveryClose(s.rootDir, deliveryID, taskCode, openedAt, completedAt)
}

// CalculateDORA calculates DORA metrics from the Store data.
func (s *Store) CalculateDORA(opts ...DORAOptions) (*DORAMetrics, error) {
	return GetDORA(s.rootDir, opts...)
}

// ParseMetrics unmarshals JSON bytes into MetricsData with fail-safe tolerance.
func ParseMetrics(data []byte) (*MetricsData, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return &MetricsData{
			Version:    1,
			Events:     []Event{},
			Stages:     []StageDuration{},
			Deliveries: []DeliveryMetric{},
		}, nil
	}

	var md MetricsData
	if err := json.Unmarshal(trimmed, &md); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCorruptedMetrics, err)
	}

	if md.Events == nil {
		md.Events = []Event{}
	}
	if md.Stages == nil {
		md.Stages = []StageDuration{}
	}
	if md.Deliveries == nil {
		md.Deliveries = []DeliveryMetric{}
	}
	if md.Version == 0 {
		md.Version = 1
	}

	return &md, nil
}

// Load reads the persisted metrics from rootDir.
func Load(rootDir string) (*MetricsData, error) {
	stateDir := filepath.Join(rootDir, DirName)
	metricsFile := filepath.Join(stateDir, FileName)

	data, err := os.ReadFile(metricsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return &MetricsData{
				Version:    1,
				Events:     []Event{},
				Stages:     []StageDuration{},
				Deliveries: []DeliveryMetric{},
			}, nil
		}
		return nil, err
	}

	return ParseMetrics(data)
}

// Save persists metrics to the default file inside rootDir.
func Save(rootDir string, data *MetricsData) error {
	mu.Lock()
	defer mu.Unlock()

	if data == nil {
		data = &MetricsData{Version: 1}
	}
	if data.Version == 0 {
		data.Version = 1
	}
	if data.UpdatedAt.IsZero() {
		data.UpdatedAt = time.Now().UTC()
	}
	if data.Events == nil {
		data.Events = []Event{}
	}
	if data.Stages == nil {
		data.Stages = []StageDuration{}
	}
	if data.Deliveries == nil {
		data.Deliveries = []DeliveryMetric{}
	}

	stateDir := filepath.Join(rootDir, DirName)
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", stateDir, err)
	}

	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal metrics: %w", err)
	}

	tmpFile := filepath.Join(stateDir, fmt.Sprintf("%s.tmp.%d", FileName, time.Now().UnixNano()))
	if err := os.WriteFile(tmpFile, raw, 0o644); err != nil {
		return fmt.Errorf("failed to write temporary metrics file: %w", err)
	}

	targetFile := filepath.Join(stateDir, FileName)
	if err := os.Rename(tmpFile, targetFile); err != nil {
		_ = os.Remove(tmpFile)
		if writeErr := os.WriteFile(targetFile, raw, 0o644); writeErr != nil {
			return fmt.Errorf("failed to persist metrics: %w", writeErr)
		}
	}

	return nil
}

// RecordEvent appends an event to the metrics log in rootDir.
func RecordEvent(rootDir string, event Event) error {
	data, err := Load(rootDir)
	if err != nil {
		return err
	}

	if event.ID == "" {
		event.ID = fmt.Sprintf("evt-%d", len(data.Events)+1)
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}

	data.Events = append(data.Events, event)
	data.UpdatedAt = time.Now().UTC()

	return Save(rootDir, data)
}

// RecordStageDuration records the duration of a stage in rootDir.
func RecordStageDuration(rootDir string, deliveryID, stage string, duration time.Duration, success ...bool) error {
	succ := true
	if len(success) > 0 {
		succ = success[0]
	}

	data, err := Load(rootDir)
	if err != nil {
		return err
	}

	sd := StageDuration{
		Stage:      stage,
		DeliveryID: deliveryID,
		Duration:   duration,
		Timestamp:  time.Now().UTC(),
		Success:    succ,
	}

	data.Stages = append(data.Stages, sd)
	data.UpdatedAt = time.Now().UTC()

	return Save(rootDir, data)
}

// RecordSemanticEval records a semantic evaluation telemetry event (System One / Jev).
func RecordSemanticEval(rootDir, deliveryID, mode string, duration time.Duration, success bool, confidence float64) error {
	return RecordSemanticEvalWithProvider(rootDir, deliveryID, mode, "", "", duration, success, confidence)
}

// RecordSemanticEvalWithProvider records a semantic evaluation telemetry event with provider and model (without credentials).
func RecordSemanticEvalWithProvider(rootDir, deliveryID, mode, provider, model string, duration time.Duration, success bool, confidence float64) error {
	meta := map[string]string{
		"mode":       strings.TrimSpace(mode),
		"confidence": fmt.Sprintf("%.2f", confidence),
	}
	if p := strings.TrimSpace(provider); p != "" {
		meta["provider"] = p
	}
	if m := strings.TrimSpace(model); m != "" {
		meta["model"] = m
	}
	return RecordEvent(rootDir, Event{
		Type:       EventSemanticEval,
		DeliveryID: strings.TrimSpace(deliveryID),
		Timestamp:  time.Now().UTC(),
		Duration:   duration,
		Success:    success,
		Stage:      strings.TrimSpace(mode),
		Metadata:   meta,
	})
}

// RecordDeliveryClose records the completion of a delivery along with its Lead Time calculation and a DORA deployment event.
func RecordDeliveryClose(rootDir, deliveryID, taskCode string, openedAt, completedAt time.Time) error {
	data, err := Load(rootDir)
	if err != nil {
		return err
	}

	if completedAt.IsZero() {
		completedAt = time.Now().UTC()
	}
	if openedAt.IsZero() {
		openedAt = completedAt
	}

	leadTime := completedAt.Sub(openedAt)
	if leadTime < 0 {
		leadTime = 0
	}

	cleanDelID := strings.TrimSpace(deliveryID)
	cleanTask := strings.TrimSpace(taskCode)

	compCopy := completedAt
	data.Deliveries = append(data.Deliveries, DeliveryMetric{
		DeliveryID:  cleanDelID,
		TaskCode:    cleanTask,
		StartedAt:   openedAt,
		CompletedAt: &compCopy,
		Success:     true,
		LeadTime:    leadTime,
	})

	data.Events = append(data.Events, Event{
		ID:         fmt.Sprintf("evt-%d", len(data.Events)+1),
		Type:       EventDeployment,
		DeliveryID: cleanDelID,
		Timestamp:  completedAt,
		Duration:   leadTime,
		Success:    true,
		Stage:      "delivery_close",
	})

	data.UpdatedAt = completedAt
	return Save(rootDir, data)
}

// CalculateDORA calculates the four DORA metrics over the provided dataset.
func CalculateDORA(data *MetricsData, opts ...DORAOptions) DORAMetrics {
	byMode := map[string]int{
		"noul":   0,
		"choice": 0,
		"score":  0,
	}
	if data == nil {
		return DORAMetrics{
			Semantic: SemanticSummary{
				ByMode: byMode,
			},
		}
	}

	var opt DORAOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	filterEvent := func(t time.Time) bool {
		if !opt.Since.IsZero() && t.Before(opt.Since) {
			return false
		}
		if !opt.Until.IsZero() && t.After(opt.Until) {
			return false
		}
		return true
	}

	// 1. Deployments & CFR
	var deploymentsTotal int
	var failedDeployments int
	var hasDeploymentEvents bool

	for _, e := range data.Events {
		if e.Type == EventDeployment {
			if !filterEvent(e.Timestamp) {
				continue
			}
			hasDeploymentEvents = true
			deploymentsTotal++
			if !e.Success {
				failedDeployments++
			}
		}
	}

	if !hasDeploymentEvents && len(data.Deliveries) > 0 {
		for _, d := range data.Deliveries {
			t := d.StartedAt
			if d.CompletedAt != nil {
				t = *d.CompletedAt
			}
			if !filterEvent(t) {
				continue
			}
			deploymentsTotal++
			if !d.Success {
				failedDeployments++
			}
		}
	}

	if deploymentsTotal == 0 {
		for _, e := range data.Events {
			if e.Type == EventGate && filterEvent(e.Timestamp) {
				deploymentsTotal++
				if !e.Success {
					failedDeployments++
				}
			}
		}
	}

	var cfr float64
	if deploymentsTotal > 0 {
		cfr = (float64(failedDeployments) / float64(deploymentsTotal)) * 100.0
	}

	// 2. Deployment Frequency
	var window time.Duration
	if opt.Window > 0 {
		window = opt.Window
	} else if !opt.Since.IsZero() && !opt.Until.IsZero() {
		window = opt.Until.Sub(opt.Since)
	}

	var deployFreq float64
	if deploymentsTotal > 0 {
		if window > 0 {
			days := window.Hours() / 24.0
			if days > 0 {
				deployFreq = float64(deploymentsTotal) / days
			} else {
				deployFreq = float64(deploymentsTotal)
			}
		} else {
			var minT, maxT time.Time
			for _, e := range data.Events {
				if e.Type == EventDeployment && filterEvent(e.Timestamp) {
					if minT.IsZero() || e.Timestamp.Before(minT) {
						minT = e.Timestamp
					}
					if maxT.IsZero() || e.Timestamp.After(maxT) {
						maxT = e.Timestamp
					}
				}
			}
			if minT.IsZero() {
				for _, d := range data.Deliveries {
					t := d.StartedAt
					if d.CompletedAt != nil {
						t = *d.CompletedAt
					}
					if !filterEvent(t) {
						continue
					}
					if minT.IsZero() || t.Before(minT) {
						minT = t
					}
					if maxT.IsZero() || t.After(maxT) {
						maxT = t
					}
				}
			}
			if minT.IsZero() {
				for _, e := range data.Events {
					if e.Type == EventGate && filterEvent(e.Timestamp) {
						if minT.IsZero() || e.Timestamp.Before(minT) {
							minT = e.Timestamp
						}
						if maxT.IsZero() || e.Timestamp.After(maxT) {
							maxT = e.Timestamp
						}
					}
				}
			}
			span := maxT.Sub(minT)
			days := span.Hours() / 24.0
			if days < 1.0 {
				days = 1.0
			}
			deployFreq = float64(deploymentsTotal) / days
		}
	}

	// 3. Lead Time For Changes (average duration of successfully completed deliveries)
	var totalLeadTime time.Duration
	var leadTimeCount int
	for _, d := range data.Deliveries {
		t := d.StartedAt
		if d.CompletedAt != nil {
			t = *d.CompletedAt
		}
		if !filterEvent(t) {
			continue
		}
		if !d.Success {
			continue
		}
		lt := d.LeadTime
		if lt == 0 && d.CompletedAt != nil && !d.StartedAt.IsZero() {
			lt = d.CompletedAt.Sub(d.StartedAt)
		}
		if lt > 0 {
			totalLeadTime += lt
			leadTimeCount++
		}
	}

	var avgLeadTime time.Duration
	if leadTimeCount > 0 {
		avgLeadTime = time.Duration(int64(totalLeadTime) / int64(leadTimeCount))
	} else if deploymentsTotal > 0 {
		var evtDur time.Duration
		var evtCount int
		for _, e := range data.Events {
			if e.Type == EventDeployment && e.Success && e.Duration > 0 && filterEvent(e.Timestamp) {
				evtDur += e.Duration
				evtCount++
			}
		}
		if evtCount == 0 {
			for _, e := range data.Events {
				if e.Type == EventGate && e.Success && e.Duration > 0 && filterEvent(e.Timestamp) {
					evtDur += e.Duration
					evtCount++
				}
			}
		}
		if evtCount > 0 {
			avgLeadTime = time.Duration(int64(evtDur) / int64(evtCount))
		}
	}

	// 4. Time To Restore (MTTR)
	var totalRestoreDuration time.Duration
	var restoresTotal int
	for _, e := range data.Events {
		if e.Type == EventRestore {
			if !filterEvent(e.Timestamp) {
				continue
			}
			restoresTotal++
			if e.Duration > 0 {
				totalRestoreDuration += e.Duration
			}
		}
	}

	if restoresTotal == 0 {
		var inFailure bool
		var failStart time.Time
		for _, e := range data.Events {
			if e.Type != EventDeployment && e.Type != EventGate {
				continue
			}
			if !filterEvent(e.Timestamp) {
				continue
			}
			if !e.Success {
				if !inFailure {
					inFailure = true
					failStart = e.Timestamp
				}
			} else if inFailure {
				restoresTotal++
				if e.Timestamp.After(failStart) {
					totalRestoreDuration += e.Timestamp.Sub(failStart)
				}
				inFailure = false
			}
		}
	}

	var mttr time.Duration
	if restoresTotal > 0 {
		mttr = time.Duration(int64(totalRestoreDuration) / int64(restoresTotal))
	}

	// 5. Semantic Sensor Summary (System One / Jev)
	var semanticTotal int
	var semanticApproved int
	var semanticRejected int
	var totalSemanticDur time.Duration
	var totalConfidence float64
	var byProvider map[string]int
	var byModel map[string]int

	for _, e := range data.Events {
		if e.Type != EventSemanticEval {
			continue
		}
		if !filterEvent(e.Timestamp) {
			continue
		}
		semanticTotal++
		if e.Success {
			semanticApproved++
		} else {
			semanticRejected++
		}
		if e.Duration > 0 {
			totalSemanticDur += e.Duration
		}
		if e.Metadata != nil {
			if rawConf, ok := e.Metadata["confidence"]; ok {
				if c, err := strconv.ParseFloat(strings.TrimSpace(rawConf), 64); err == nil && !math.IsNaN(c) && !math.IsInf(c, 0) && c >= 0.0 && c <= 1.0 {
					totalConfidence += c
				}
			}
			if p := strings.TrimSpace(e.Metadata["provider"]); p != "" {
				if byProvider == nil {
					byProvider = make(map[string]int)
				}
				byProvider[p]++
			}
			if m := strings.TrimSpace(e.Metadata["model"]); m != "" {
				if byModel == nil {
					byModel = make(map[string]int)
				}
				byModel[m]++
			}
		}
		var mode string
		if e.Metadata != nil {
			mode = strings.ToLower(strings.TrimSpace(e.Metadata["mode"]))
		}
		if mode == "" {
			mode = strings.ToLower(strings.TrimSpace(e.Stage))
		}
		if mode == "" {
			mode = "noul"
		}
		byMode[mode]++
	}

	var semanticApprovalRate float64
	var avgConfidence float64
	var avgSemanticDur time.Duration
	if semanticTotal > 0 {
		semanticApprovalRate = (float64(semanticApproved) / float64(semanticTotal)) * 100.0
		avgConfidence = totalConfidence / float64(semanticTotal)
		avgSemanticDur = time.Duration(int64(totalSemanticDur) / int64(semanticTotal))
	}

	semSummary := SemanticSummary{
		TotalEvaluations:  semanticTotal,
		ApprovedTotal:     semanticApproved,
		RejectedTotal:     semanticRejected,
		ApprovalRate:      semanticApprovalRate,
		AverageConfidence: avgConfidence,
		AverageDuration:   avgSemanticDur,
		ByMode:            byMode,
	}
	if len(byProvider) > 0 {
		semSummary.ByProvider = byProvider
	}
	if len(byModel) > 0 {
		semSummary.ByModel = byModel
	}

	return DORAMetrics{
		DeploymentFrequency: deployFreq,
		DeploymentsTotal:    deploymentsTotal,
		LeadTimeForChanges:  avgLeadTime,
		ChangeFailureRate:   cfr,
		FailedDeployments:   failedDeployments,
		TimeToRestore:       mttr,
		RestoresTotal:       restoresTotal,
		Semantic:            semSummary,
	}
}

// CalculateDORAWithOptions loads data from rootDir and calculates DORA metrics, returning by value.
func CalculateDORAWithOptions(rootDir string, opts ...DORAOptions) (DORAMetrics, error) {
	data, err := Load(rootDir)
	if err != nil {
		return DORAMetrics{}, err
	}
	dora := CalculateDORA(data, opts...)
	dora.HookAudit = loadHookAuditSummary(rootDir)
	return dora, nil
}

// GetDORA loads data from rootDir and calculates DORA metrics.
func GetDORA(rootDir string, opts ...DORAOptions) (*DORAMetrics, error) {
	dora, err := CalculateDORAWithOptions(rootDir, opts...)
	if err != nil {
		return nil, err
	}
	return &dora, nil
}

func loadHookAuditSummary(rootDir string) *audit.Summary {
	auditRel := config.DefaultHookAuditPath
	baseDir := rootDir
	if cfg, err := config.Load(rootDir); err == nil && cfg != nil {
		auditRel = cfg.HookAuditPath()
		baseDir = cfg.Root()
	} else if err != nil && !errors.Is(err, config.ErrNotFound) {
		return &audit.Summary{
			ByAgent:    map[string]int{},
			ByPath:     map[string]int{},
			ByReason:   map[string]int{},
			ChainValid: false,
			ChainError: fmt.Sprintf("invalid configuration: %v", err),
		}
	}
	logPath := filepath.Join(baseDir, filepath.FromSlash(auditRel))
	if _, err := os.Lstat(logPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	sum, err := audit.SummarizeFile(logPath)
	if err != nil {
		return &audit.Summary{
			ByAgent:    map[string]int{},
			ByPath:     map[string]int{},
			ByReason:   map[string]int{},
			ChainValid: false,
			ChainError: err.Error(),
		}
	}
	return &sum
}
