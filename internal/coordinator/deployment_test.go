package coordinator

import (
	"aurora/internal/domain"
	"errors"
	"testing"
)

func TestCoordinatorQuorumGate(t *testing.T) {
	// N=3 -> default quorum Q=2
	coord, err := NewCoordinator(Config{
		ClusterSize:    3,
		InitialVersion: "v1",
	})
	if err != nil {
		t.Fatalf("failed to create coordinator: %v", err)
	}

	if coord.GetQuorum() != 2 {
		t.Fatalf("expected quorum 2, got %d", coord.GetQuorum())
	}

	ver, epoch := coord.GetActiveVersion()
	if ver != "v1" || epoch != 1 {
		t.Fatalf("expected initial v1 and epoch 1, got ver=%s epoch=%d", ver, epoch)
	}

	// Propose deployment for v2
	dep, err := coord.ProposeDeployment("dep-v2", "v2")
	if err != nil {
		t.Fatalf("failed to propose deployment: %v", err)
	}
	if dep.State != domain.DeploymentPreparing {
		t.Fatalf("expected state PREPARING, got %v", dep.State)
	}

	// Active version remains v1 during preparation
	ver, _ = coord.GetActiveVersion()
	if ver != "v1" {
		t.Fatalf("active version must remain v1 during preparation, got %s", ver)
	}

	// Attempt activation with 0 ready replicas -> should fail
	_, err = coord.Activate("v2")
	if !errors.Is(err, domain.ErrQuorumNotMet) {
		t.Fatalf("expected ErrQuorumNotMet with 0 ready replicas, got %v", err)
	}

	// Record 1 ready replica (replica A)
	err = coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-A",
		DeploymentID: "dep-v2",
		Version:      "v2",
		Success:      true,
	})
	if err != nil {
		t.Fatalf("unexpected error recording readiness: %v", err)
	}

	// 1 ready replica is < Q (2), activation must fail
	_, err = coord.Activate("v2")
	if !errors.Is(err, domain.ErrQuorumNotMet) {
		t.Fatalf("expected ErrQuorumNotMet with 1 ready replica, got %v", err)
	}
	ver, _ = coord.GetActiveVersion()
	if ver != "v1" {
		t.Fatalf("active version must remain v1, got %s", ver)
	}

	// Duplicate report from replica A should not increase ready count
	err = coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-A",
		DeploymentID: "dep-v2",
		Version:      "v2",
		Success:      true,
	})
	if err != nil {
		t.Fatalf("unexpected error recording duplicate readiness: %v", err)
	}
	if len(coord.GetCurrentDeployment().ReadyReplicaIDs) != 1 {
		t.Fatalf("duplicate report should not increase ready replica count")
	}

	// Record replica B ready
	err = coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-B",
		DeploymentID: "dep-v2",
		Version:      "v2",
		Success:      true,
	})
	if err != nil {
		t.Fatalf("unexpected error recording replica B readiness: %v", err)
	}

	dep = coord.GetCurrentDeployment()
	if dep.State != domain.DeploymentReadyQuorumReached {
		t.Fatalf("expected state READY_QUORUM_REACHED, got %v", dep.State)
	}

	// Activate v2 -> should succeed now
	newEpoch, err := coord.Activate("v2")
	if err != nil {
		t.Fatalf("failed to activate v2 with quorum met: %v", err)
	}
	if newEpoch != 2 {
		t.Fatalf("expected activation epoch 2, got %d", newEpoch)
	}

	ver, epoch = coord.GetActiveVersion()
	if ver != "v2" || epoch != 2 {
		t.Fatalf("expected active version v2 and epoch 2, got %s (epoch %d)", ver, epoch)
	}

	// Repeated activation should be rejected
	_, err = coord.Activate("v2")
	if !errors.Is(err, domain.ErrDuplicateActivation) {
		t.Fatalf("expected ErrDuplicateActivation on repeated activate, got %v", err)
	}
}

func TestCoordinatorMismatchedAndStaleReports(t *testing.T) {
	coord, _ := NewCoordinator(Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")

	// Report with wrong version (e.g. READY(v1))
	err := coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-A",
		DeploymentID: "dep-v2",
		Version:      "v1",
		Success:      true,
	})
	if !errors.Is(err, domain.ErrVersionMismatch) {
		t.Fatalf("expected ErrVersionMismatch, got %v", err)
	}

	// Report with wrong deployment ID
	err = coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-A",
		DeploymentID: "dep-old",
		Version:      "v2",
		Success:      true,
	})
	if !errors.Is(err, domain.ErrStaleDeploymentReport) {
		t.Fatalf("expected ErrStaleDeploymentReport, got %v", err)
	}
}

func TestCoordinatorAbortDeployment(t *testing.T) {
	coord, _ := NewCoordinator(Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")

	err := coord.AbortDeployment("dep-v2", "Preparation error on cluster nodes")
	if err != nil {
		t.Fatalf("unexpected error aborting deployment: %v", err)
	}

	dep := coord.GetCurrentDeployment()
	if dep.State != domain.DeploymentAborted {
		t.Fatalf("expected state ABORTED, got %v", dep.State)
	}

	// Active version remains v1
	ver, _ := coord.GetActiveVersion()
	if ver != "v1" {
		t.Fatalf("active version must remain v1 after abort, got %s", ver)
	}

	// Attempting to record readiness on aborted deployment should fail
	err = coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-A",
		DeploymentID: "dep-v2",
		Version:      "v2",
		Success:      true,
	})
	if !errors.Is(err, domain.ErrDeploymentAborted) {
		t.Fatalf("expected ErrDeploymentAborted, got %v", err)
	}

	// Attempting to activate aborted deployment should fail
	_, err = coord.Activate("v2")
	if !errors.Is(err, domain.ErrDeploymentAborted) {
		t.Fatalf("expected ErrDeploymentAborted, got %v", err)
	}
}
