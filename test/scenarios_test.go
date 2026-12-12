package test

import (
	"aurora/internal/coordinator"
	"aurora/internal/domain"
	"aurora/internal/replica"
	"aurora/internal/router"
	"errors"
	"strings"
	"testing"
)

// T-01: N=3; v1 active -> Initialize coordinator -> ActiveVersion=v1; Q=2.
func TestT01_InitializeCoordinator(t *testing.T) {
	coord, err := coordinator.NewCoordinator(coordinator.Config{
		ClusterSize:    3,
		InitialVersion: "v1",
	})
	if err != nil {
		t.Fatalf("T-01 Failed: coordinator initialization failed: %v", err)
	}

	activeVer, epoch := coord.GetActiveVersion()
	if activeVer != "v1" {
		t.Fatalf("T-01 Failed: expected ActiveVersion=v1, got %s", activeVer)
	}
	if epoch != 1 {
		t.Fatalf("T-01 Failed: expected initial epoch 1, got %d", epoch)
	}
	if coord.GetQuorum() != 2 {
		t.Fatalf("T-01 Failed: expected Q=2 for N=3, got %d", coord.GetQuorum())
	}
}

// T-02: v1 active; v2 deployment started -> Check active version -> v1 remains active during preparation.
func TestT02_ActiveVersionRemainsDuringPreparation(t *testing.T) {
	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	dep, err := coord.ProposeDeployment("dep-v2", "v2")
	if err != nil {
		t.Fatalf("T-02 Failed: propose deployment failed: %v", err)
	}
	if dep.State != domain.DeploymentPreparing {
		t.Fatalf("T-02 Failed: expected state PREPARING, got %s", dep.State)
	}

	activeVer, epoch := coord.GetActiveVersion()
	if activeVer != "v1" || epoch != 1 {
		t.Fatalf("T-02 Failed: active version changed during preparation! got ver=%s epoch=%d", activeVer, epoch)
	}
}

// T-03: Only replica A READY(v2) -> Attempt activation -> Rejected; active version remains v1.
func TestT03_ActivationRejectedWhenQuorumNotMet(t *testing.T) {
	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")

	// Only 1 replica reports READY
	_ = coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-A",
		DeploymentID: "dep-v2",
		Version:      "v2",
		Success:      true,
	})

	_, err := coord.Activate("v2")
	if !errors.Is(err, domain.ErrQuorumNotMet) {
		t.Fatalf("T-03 Failed: expected ErrQuorumNotMet, got %v", err)
	}

	activeVer, epoch := coord.GetActiveVersion()
	if activeVer != "v1" || epoch != 1 {
		t.Fatalf("T-03 Failed: active version mutated despite rejected activation! got ver=%s epoch=%d", activeVer, epoch)
	}
}

// T-04: A and B READY(v2) -> Attempt activation -> Activation succeeds; active version becomes v2.
func TestT04_ActivationSucceedsWhenQuorumMet(t *testing.T) {
	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")

	_ = coord.RecordReadiness(domain.ReadinessReport{ReplicaID: "replica-A", DeploymentID: "dep-v2", Version: "v2", Success: true})
	_ = coord.RecordReadiness(domain.ReadinessReport{ReplicaID: "replica-B", DeploymentID: "dep-v2", Version: "v2", Success: true})

	newEpoch, err := coord.Activate("v2")
	if err != nil {
		t.Fatalf("T-04 Failed: activation should succeed with 2/3 replicas ready, got err: %v", err)
	}
	if newEpoch != 2 {
		t.Fatalf("T-04 Failed: expected epoch to increment to 2, got %d", newEpoch)
	}

	activeVer, epoch := coord.GetActiveVersion()
	if activeVer != "v2" || epoch != 2 {
		t.Fatalf("T-04 Failed: expected active version v2 and epoch 2, got ver=%s epoch=%d", activeVer, epoch)
	}
}

// T-05: A READY(v2) sent twice -> Count readiness -> A counts once; duplicate cannot satisfy quorum alone.
func TestT05_DuplicateReadyCountsOnce(t *testing.T) {
	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")

	report := domain.ReadinessReport{ReplicaID: "replica-A", DeploymentID: "dep-v2", Version: "v2", Success: true}
	_ = coord.RecordReadiness(report)
	_ = coord.RecordReadiness(report) // duplicate

	dep := coord.GetCurrentDeployment()
	if len(dep.ReadyReplicaIDs) != 1 {
		t.Fatalf("T-05 Failed: duplicate report counted multiple times, len=%d", len(dep.ReadyReplicaIDs))
	}

	// Should still fail activation because ready count is 1 < 2
	_, err := coord.Activate("v2")
	if !errors.Is(err, domain.ErrQuorumNotMet) {
		t.Fatalf("T-05 Failed: expected ErrQuorumNotMet from duplicate report attempt, got %v", err)
	}
}

// T-06: Replica reports READY(v1) during v2 deployment -> Submit report -> Report does not count toward v2.
func TestT06_WrongVersionReportIgnored(t *testing.T) {
	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")

	err := coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-A",
		DeploymentID: "dep-v2",
		Version:      "v1", // wrong version
		Success:      true,
	})
	if !errors.Is(err, domain.ErrVersionMismatch) {
		t.Fatalf("T-06 Failed: expected ErrVersionMismatch, got %v", err)
	}

	dep := coord.GetCurrentDeployment()
	if len(dep.ReadyReplicaIDs) != 0 {
		t.Fatalf("T-06 Failed: wrong version report counted toward quorum!")
	}
}

// T-07: Request admitted before activation -> Activate v2, then complete request -> Request remains assigned to v1.
func TestT07_PreActivationRequestRemainsOnV1(t *testing.T) {
	repA, _ := replica.New("replica-A", "v1")
	repB, _ := replica.New("replica-B", "v1")
	repC, _ := replica.New("replica-C", "v1")

	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	r, _ := router.NewRouter(coord, []*replica.Replica{repA, repB, repC})

	// Admit request before activation
	reqPre, err := r.AdmitRequest("req-pre-01")
	if err != nil {
		t.Fatalf("T-07 Failed: failed to admit pre-activation request: %v", err)
	}
	if reqPre.AssignedVersion != "v1" || reqPre.AdmissionEpoch != 1 {
		t.Fatalf("T-07 Failed: expected req to have v1 / epoch 1, got %s / %d", reqPre.AssignedVersion, reqPre.AdmissionEpoch)
	}

	// Now rollout and activate v2
	_, _ = coord.ProposeDeployment("dep-v2", "v2")
	_ = repA.BeginPrepare("v2", "dep-v2")
	_ = repB.BeginPrepare("v2", "dep-v2")
	repA_report, _ := repA.ReportReady("dep-v2")
	repB_report, _ := repB.ReportReady("dep-v2")
	_ = coord.RecordReadiness(*repA_report)
	_ = coord.RecordReadiness(*repB_report)
	_, _ = coord.Activate("v2")

	// Complete pre-activation request
	out, err := r.RouteAndExecute(reqPre)
	if err != nil {
		t.Fatalf("T-07 Failed: pre-activation request execution failed: %v", err)
	}
	if !strings.Contains(out, "model version v1") {
		t.Fatalf("T-07 Failed: in-flight request was served by wrong version! Output: %s", out)
	}
}

// T-08: Request admitted after activation -> Route request -> Assignment is v2 and target replica is READY(v2).
func TestT08_PostActivationRequestAssignedToV2(t *testing.T) {
	repA, _ := replica.New("replica-A", "v1")
	repB, _ := replica.New("replica-B", "v1")
	repC, _ := replica.New("replica-C", "v1")

	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	r, _ := router.NewRouter(coord, []*replica.Replica{repA, repB, repC})

	// Setup v2 activation with repA and repB ready
	_, _ = coord.ProposeDeployment("dep-v2", "v2")
	_ = repA.BeginPrepare("v2", "dep-v2")
	_ = repB.BeginPrepare("v2", "dep-v2")
	repA_report, _ := repA.ReportReady("dep-v2")
	repB_report, _ := repB.ReportReady("dep-v2")
	_ = coord.RecordReadiness(*repA_report)
	_ = coord.RecordReadiness(*repB_report)
	_, err := coord.Activate("v2")
	if err != nil {
		t.Fatalf("T-08 Failed: activation error: %v", err)
	}

	// Admit post-activation request
	reqPost, err := r.AdmitRequest("req-post-01")
	if err != nil {
		t.Fatalf("T-08 Failed: failed to admit post request: %v", err)
	}
	if reqPost.AssignedVersion != "v2" || reqPost.AdmissionEpoch != 2 {
		t.Fatalf("T-08 Failed: expected v2 / epoch 2, got %s / %d", reqPost.AssignedVersion, reqPost.AdmissionEpoch)
	}

	// Target replica must be replica-A or replica-B (NOT replica-C which is still on v1)
	if reqPost.SelectedReplicaID == "replica-C" {
		t.Fatalf("T-08 Failed: routed v2 request to replica-C which is not ready for v2!")
	}

	out, err := r.RouteAndExecute(reqPost)
	if err != nil {
		t.Fatalf("T-08 Failed: execute failed: %v", err)
	}
	if !strings.Contains(out, "model version v2") {
		t.Fatalf("T-08 Failed: expected execution on v2, got %s", out)
	}
}

// T-09: No replica READY for assigned version -> Route request -> Controlled unavailable/error; no fallback to wrong version.
func TestT09_ControlledErrorWhenNoReplicaReady(t *testing.T) {
	repA, _ := replica.New("replica-A", "v1")
	// Make replica-A failed
	_ = repA.BeginPrepare("v2", "dep-v2")
	_, _ = repA.ReportFailed("dep-v2", "hardware error")

	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 1, InitialVersion: "v1"})
	r, _ := router.NewRouter(coord, []*replica.Replica{repA})

	_, err := r.AdmitRequest("req-fail")
	if !errors.Is(err, domain.ErrNoEligibleReplica) {
		t.Fatalf("T-09 Failed: expected ErrNoEligibleReplica controlled error, got %v", err)
	}
}

// T-10: Model preparation fails -> Abort deployment -> v1 remains active; v2 never becomes active.
func TestT10_ModelPreparationFailureAbortsDeployment(t *testing.T) {
	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")

	// Preparation fails on replicas
	err := coord.AbortDeployment("dep-v2", "Cluster memory pressure")
	if err != nil {
		t.Fatalf("T-10 Failed: abort error: %v", err)
	}

	dep := coord.GetCurrentDeployment()
	if dep.State != domain.DeploymentAborted {
		t.Fatalf("T-10 Failed: expected state ABORTED, got %s", dep.State)
	}

	activeVer, epoch := coord.GetActiveVersion()
	if activeVer != "v1" || epoch != 1 {
		t.Fatalf("T-10 Failed: active version changed after abort! got ver=%s epoch=%d", activeVer, epoch)
	}

	// v2 cannot be activated
	_, err = coord.Activate("v2")
	if !errors.Is(err, domain.ErrDeploymentAborted) {
		t.Fatalf("T-10 Failed: expected ErrDeploymentAborted on activate, got %v", err)
	}
}

// T-11: Old deployment sends delayed READY -> Submit stale report after abort/new deployment -> Stale report ignored/rejected.
func TestT11_DelayedStaleReportRejected(t *testing.T) {
	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")
	_ = coord.AbortDeployment("dep-v2", "Aborted for test")

	// Propose new deployment
	_, _ = coord.ProposeDeployment("dep-v2.1", "v2.1")

	// Delayed report from dep-v2
	err := coord.RecordReadiness(domain.ReadinessReport{
		ReplicaID:    "replica-A",
		DeploymentID: "dep-v2", // stale ID
		Version:      "v2",
		Success:      true,
	})

	if !errors.Is(err, domain.ErrStaleDeploymentReport) {
		t.Fatalf("T-11 Failed: expected ErrStaleDeploymentReport, got %v", err)
	}
}

// T-12: Activation called twice -> Repeat activation -> No duplicate epoch transition or ambiguous state.
func TestT12_ActivationCalledTwice(t *testing.T) {
	coord, _ := coordinator.NewCoordinator(coordinator.Config{ClusterSize: 3, InitialVersion: "v1"})
	_, _ = coord.ProposeDeployment("dep-v2", "v2")

	_ = coord.RecordReadiness(domain.ReadinessReport{ReplicaID: "replica-A", DeploymentID: "dep-v2", Version: "v2", Success: true})
	_ = coord.RecordReadiness(domain.ReadinessReport{ReplicaID: "replica-B", DeploymentID: "dep-v2", Version: "v2", Success: true})

	epoch1, err := coord.Activate("v2")
	if err != nil || epoch1 != 2 {
		t.Fatalf("T-12 Failed: initial activation failed: %v", err)
	}

	// Second activation call
	epoch2, err := coord.Activate("v2")
	if !errors.Is(err, domain.ErrDuplicateActivation) {
		t.Fatalf("T-12 Failed: expected ErrDuplicateActivation on repeat, got err=%v (epoch=%d)", err, epoch2)
	}

	// State and epoch remain strictly consistent
	activeVer, epoch := coord.GetActiveVersion()
	if activeVer != "v2" || epoch != 2 {
		t.Fatalf("T-12 Failed: state corrupted by repeated activation! ver=%s epoch=%d", activeVer, epoch)
	}
}
