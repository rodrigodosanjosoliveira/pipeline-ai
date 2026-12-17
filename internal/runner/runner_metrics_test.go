package runner

import (
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics"
)

func TestRunner_RecordsMetrics(t *testing.T) {
	tests := []struct {
		name       string
		deliveryID string
		taskCode   string
		wantStages []string
	}{
		{
			name:       "runner execution persists run and stage metrics",
			deliveryID: "DEL-020",
			taskCode:   "TASK-020",
			wantStages: []string{"doctor", "sensor", "validate"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := setupBaseWorkspace(t)
			setupValidDelivery(t, dir, tt.deliveryID, tt.taskCode)

			opts := Options{
				Dir:        dir,
				DeliveryID: tt.deliveryID,
				NoGit:      true,
			}

			res, err := Run(opts)
			if err != nil {
				t.Fatalf("Run failed unexpectedly: %v", err)
			}
			if res == nil || !res.OK {
				t.Fatalf("expected successful execution, got: %+v", res)
			}

			// Load generated metrics from the workspace root
			data, err := metrics.Load(dir)
			if err != nil {
				t.Fatalf("failed to load persisted metrics: %v", err)
			}
			if data == nil {
				t.Fatal("expected non-nil persisted metrics after runner execution")
			}

			// Must contain at least one recorded event
			if len(data.Events) == 0 {
				t.Error("expected recorded events in metrics.Events after Run, got 0")
			}

			// Must contain metrics for each executed stage
			recordedStages := make(map[string]bool)
			for _, st := range data.Stages {
				recordedStages[st.Stage] = true
			}

			for _, want := range tt.wantStages {
				if !recordedStages[want] {
					t.Errorf("required stage %q was not recorded in metrics.Stages", want)
				}
			}
		})
	}
}
