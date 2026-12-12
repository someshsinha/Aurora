package router

import (
	"aurora/internal/coordinator"
	"aurora/internal/domain"
	"aurora/internal/replica"
	"errors"
	"strings"
	"testing"
)

func TestRouterVersionFencingAndInFlightSafety(t *testing.T) {
	// Setup 3 replicas on v1
	repA, _ := replica.New("replica-A", "v1")
	repB, _ := replica.New("replica-B", "v1")
	repC, _ := replica.New("replica-C", "v1")

	coord, _ := coordinator.NewCoordinator(coordinator.Config{
		ClusterSize:    3,
		InitialVersion: "v1",
	})

	r, err := NewRouter(coord, []*replica.Replica{repA, repB, repC})
	if err != nil {
		t.Fatalf("failed to create router: %v", err)
	}

	// 1. Admit Request 1 before rollout
	reqPre, err := r.AdmitRequest("req-1")
	if err != nil {
		t.Fatalf("failed to admit req-1: %v", err)
	}
	if reqPre.AssignedVersion != "v1" || reqPre.AdmissionEpoch != 1 {
		t.Fatalf("expected req-1 to be assigned v1 (epoch 1), got ver=%s epoch=%d", reqPre.AssignedVersion, reqPre.AdmissionEpoch)
	}

	// 2. Start v2 deployment
	_, _ = coord.ProposeDeployment("dep-v2", "v2")
	_ = repA.BeginPrepare("v2", "dep-v2")
	_ = repB.BeginPrepare("v2", "dep-v2")

	reportA, _ := repA.ReportReady("dep-v2")
	reportB, _ := repB.ReportReady("dep-v2")
	_ = coord.RecordReadiness(*reportA)
	_ = coord.RecordReadiness(*reportB)

	// Activate v2
	epoch2, err := coord.Activate("v2")
	if err != nil {
		t.Fatalf("activation failed: %v", err)
	}
	if epoch2 != 2 {
		t.Fatalf("expected epoch 2, got %d", epoch2)
	}

	// 3. Admit Request 2 AFTER activation
	reqPost, err := r.AdmitRequest("req-2")
	if err != nil {
		t.Fatalf("failed to admit req-2: %v", err)
	}
	if reqPost.AssignedVersion != "v2" || reqPost.AdmissionEpoch != 2 {
		t.Fatalf("expected req-2 to be assigned v2 (epoch 2), got ver=%s epoch=%d", reqPost.AssignedVersion, reqPost.AdmissionEpoch)
	}

	// Verified target replica for reqPost is ready for v2
	if reqPost.SelectedReplicaID != "replica-A" && reqPost.SelectedReplicaID != "replica-B" {
		t.Fatalf("req-2 must be routed to replica-A or replica-B (which are ready for v2), got %s", reqPost.SelectedReplicaID)
	}

	// 4. In-flight execution: Execute reqPre now (after activation has completed)
	// reqPre must STILL execute on v1 and NOT switch to v2
	outPre, err := r.RouteAndExecute(reqPre)
	if err != nil {
		t.Fatalf("failed to execute pre-activation request: %v", err)
	}
	if !strings.Contains(outPre, "model version v1") {
		t.Fatalf("expected req-1 to process on v1, got: %s", outPre)
	}

	// Execute reqPost on v2
	outPost, err := r.RouteAndExecute(reqPost)
	if err != nil {
		t.Fatalf("failed to execute post-activation request: %v", err)
	}
	if !strings.Contains(outPost, "model version v2") {
		t.Fatalf("expected req-2 to process on v2, got: %s", outPost)
	}
}

func TestRouterFailClosedNoEligibleReplica(t *testing.T) {
	// Replica A is NOT_READY/FAILED for v1
	repA, _ := replica.New("replica-A", "v1")
	_ = repA.BeginPrepare("v2", "dep-v2")
	_, _ = repA.ReportFailed("dep-v2", "crash")

	coord, _ := coordinator.NewCoordinator(coordinator.Config{
		ClusterSize:    1,
		InitialVersion: "v1",
	})

	r, _ := NewRouter(coord, []*replica.Replica{repA})

	// Active is v1, but repA is in FAILED state (cannot serve v1 or v2)
	_, err := r.AdmitRequest("req-fail")
	if !errors.Is(err, domain.ErrNoEligibleReplica) {
		t.Fatalf("expected ErrNoEligibleReplica, got %v", err)
	}
}
