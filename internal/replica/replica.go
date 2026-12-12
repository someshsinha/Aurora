package replica

import (
	"aurora/internal/domain"
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrReplicaNotPreparing = errors.New("replica is not in PREPARING state")
	ErrInvalidReplicaID    = errors.New("invalid replica ID")
)

// Replica models an individual model-serving node replica.
// It maintains all loaded model weights in memory so in-flight requests on older versions
// can complete safely while new versions are actively served.
type Replica struct {
	mu                    sync.RWMutex
	id                    domain.ReplicaID
	activeLoadedVersion   domain.ModelVersion
	preparedVersion       domain.ModelVersion
	loadedModels          map[domain.ModelVersion]bool
	currentDeploymentID   domain.DeploymentID
	lastReadyDeploymentID domain.DeploymentID
	readiness             domain.ReadinessState
	isOffline             bool
}

// New creates a new replica with an initial active loaded version.
func New(id domain.ReplicaID, initialVersion domain.ModelVersion) (*Replica, error) {
	if strings.TrimSpace(string(id)) == "" {
		return nil, fmt.Errorf("%w: %v", domain.ErrEmptyID, "replica id")
	}
	if strings.TrimSpace(string(initialVersion)) == "" {
		return nil, fmt.Errorf("%w: %v", domain.ErrInvalidVersion, "initial version")
	}

	loaded := make(map[domain.ModelVersion]bool)
	loaded[initialVersion] = true

	return &Replica{
		id:                    id,
		activeLoadedVersion:   initialVersion,
		preparedVersion:       initialVersion,
		loadedModels:          loaded,
		lastReadyDeploymentID: "",
		readiness:             domain.ReadinessReady,
	}, nil
}

// ID returns the replica ID.
func (r *Replica) ID() domain.ReplicaID {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.id
}

// Snapshot returns an immutable snapshot of current replica state.
func (r *Replica) Snapshot() domain.ReplicaSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return domain.ReplicaSnapshot{
		ID:                    r.id,
		LoadedVersion:         r.activeLoadedVersion,
		PreparedVersion:       r.preparedVersion,
		Readiness:             r.readiness,
		LastReadyDeploymentID: r.lastReadyDeploymentID,
	}
}

// BeginPrepare signals the replica to begin downloading/preparing a new target version for a deployment.
func (r *Replica) BeginPrepare(version domain.ModelVersion, deploymentID domain.DeploymentID) error {
	if strings.TrimSpace(string(version)) == "" {
		return domain.ErrInvalidVersion
	}
	if strings.TrimSpace(string(deploymentID)) == "" {
		return domain.ErrEmptyID
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.preparedVersion = version
	r.currentDeploymentID = deploymentID
	r.readiness = domain.ReadinessPreparing
	return nil
}

// SimulateOutcome allows deterministic simulation of model preparation (download, weights loading, warmup & health-check).
func (r *Replica) SimulateOutcome(deploymentID domain.DeploymentID, succeed bool, failReason string) (*domain.ReadinessReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.currentDeploymentID != deploymentID {
		return nil, fmt.Errorf("%w: expected %s, got %s", domain.ErrStaleDeploymentReport, r.currentDeploymentID, deploymentID)
	}

	if r.readiness != domain.ReadinessPreparing {
		return nil, fmt.Errorf("%w: current readiness is %s", ErrReplicaNotPreparing, r.readiness)
	}

	if succeed {
		r.readiness = domain.ReadinessReady
		r.loadedModels[r.preparedVersion] = true
		r.lastReadyDeploymentID = deploymentID
		return &domain.ReadinessReport{
			ReplicaID:    r.id,
			DeploymentID: deploymentID,
			Version:      r.preparedVersion,
			Success:      true,
		}, nil
	}

	r.readiness = domain.ReadinessFailed
	if failReason == "" {
		failReason = "simulated health check or weights loading failed"
	}
	return &domain.ReadinessReport{
		ReplicaID:    r.id,
		DeploymentID: deploymentID,
		Version:      r.preparedVersion,
		Success:      false,
		ErrorMessage: failReason,
	}, nil
}

// ReportReady is a helper that completes a successful preparation and returns the READY report.
func (r *Replica) ReportReady(deploymentID domain.DeploymentID) (*domain.ReadinessReport, error) {
	return r.SimulateOutcome(deploymentID, true, "")
}

// ReportFailed is a helper that marks preparation failed and returns the failure report.
func (r *Replica) ReportFailed(deploymentID domain.DeploymentID, reason string) (*domain.ReadinessReport, error) {
	return r.SimulateOutcome(deploymentID, false, reason)
}

// CommitActivation is called when the global coordinator activates a new model version.
func (r *Replica) CommitActivation(newVersion domain.ModelVersion) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.loadedModels[newVersion] && r.readiness != domain.ReadinessFailed {
		r.activeLoadedVersion = newVersion
	}
}

// SetOffline sets node health status to offline (e.g. node crash simulation).
func (r *Replica) SetOffline(offline bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.isOffline = offline
}

// CanServe checks whether this replica is currently READY and eligible to serve the requested model version.
func (r *Replica) CanServe(version domain.ModelVersion) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.isOffline || r.readiness == domain.ReadinessFailed {
		return false
	}

	return r.loadedModels[version]
}

// ServeRequest simulates request execution on this replica for a version-assigned request.
func (r *Replica) ServeRequest(req *domain.RequestAssignment) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if req == nil {
		return "", errors.New("request assignment is nil")
	}

	if r.isOffline || r.readiness == domain.ReadinessFailed {
		return "", fmt.Errorf("%w: replica %s is not healthy (readiness=%s)", domain.ErrReplicaNotReady, r.id, r.readiness)
	}

	if !r.loadedModels[req.AssignedVersion] {
		return "", fmt.Errorf("%w: replica %s does not have version %s loaded in memory (readiness=%s, activeLoaded=%s, prepared=%s)",
			domain.ErrVersionMismatch, r.id, req.AssignedVersion, r.readiness, r.activeLoadedVersion, r.preparedVersion)
	}

	return fmt.Sprintf("request %s processed by replica %s on model version %s (admission epoch %d)",
		req.RequestID, r.id, req.AssignedVersion, req.AdmissionEpoch), nil
}
