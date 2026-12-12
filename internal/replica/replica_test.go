package replica

import (
	"aurora/internal/domain"
	"errors"
	"testing"
)

func TestReplicaLifecycleSuccess(t *testing.T) {
	rep, err := New("rep-1", "v1")
	if err != nil {
		t.Fatalf("failed to create replica: %v", err)
	}

	snap := rep.Snapshot()
	if snap.Readiness != domain.ReadinessReady || snap.LoadedVersion != "v1" {
		t.Fatalf("expected rep-1 to start READY on v1, got %+v", snap)
	}

	// Begin prepare v2
	err = rep.BeginPrepare("v2", "dep-v2")
	if err != nil {
		t.Fatalf("failed to begin prepare: %v", err)
	}

	snap = rep.Snapshot()
	if snap.Readiness != domain.ReadinessPreparing || snap.PreparedVersion != "v2" {
		t.Fatalf("expected rep-1 to be PREPARING on v2, got %+v", snap)
	}

	// Report ready
	report, err := rep.ReportReady("dep-v2")
	if err != nil {
		t.Fatalf("failed to report ready: %v", err)
	}

	if !report.Success || report.Version != "v2" || report.DeploymentID != "dep-v2" {
		t.Fatalf("unexpected report content: %+v", report)
	}

	snap = rep.Snapshot()
	if snap.Readiness != domain.ReadinessReady || snap.PreparedVersion != "v2" {
		t.Fatalf("expected rep-1 to be READY on v2, got %+v", snap)
	}

	if !rep.CanServe("v2") {
		t.Errorf("expected replica to be able to serve v2")
	}
}

func TestReplicaLifecycleFailure(t *testing.T) {
	rep, err := New("rep-2", "v1")
	if err != nil {
		t.Fatalf("failed to create replica: %v", err)
	}

	err = rep.BeginPrepare("v2", "dep-v2")
	if err != nil {
		t.Fatalf("failed to begin prepare: %v", err)
	}

	// Report failed
	report, err := rep.ReportFailed("dep-v2", "GPU memory exhausted")
	if err != nil {
		t.Fatalf("unexpected error reporting failure: %v", err)
	}

	if report.Success {
		t.Fatalf("expected failure report")
	}

	snap := rep.Snapshot()
	if snap.Readiness != domain.ReadinessFailed {
		t.Fatalf("expected state FAILED, got %v", snap.Readiness)
	}

	if rep.CanServe("v2") {
		t.Errorf("failed replica should NOT be able to serve v2")
	}
}

func TestReplicaStaleDeploymentCheck(t *testing.T) {
	rep, err := New("rep-3", "v1")
	if err != nil {
		t.Fatalf("failed to create replica: %v", err)
	}

	// Prepare dep-1
	_ = rep.BeginPrepare("v2", "dep-1")
	// Then update to dep-2
	_ = rep.BeginPrepare("v2.1", "dep-2")

	// Attempting to report for dep-1 should be rejected as stale
	_, err = rep.ReportReady("dep-1")
	if !errors.Is(err, domain.ErrStaleDeploymentReport) {
		t.Fatalf("expected ErrStaleDeploymentReport, got %v", err)
	}
}
