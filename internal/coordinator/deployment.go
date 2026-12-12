package coordinator

import (
	"aurora/internal/domain"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Coordinator defines the interface for managing deployment lifecycles and activation epochs.
// This clean interface allows the in-memory prototype to be replaced by a Raft-replicated state machine in future milestones (FR-11).
type Coordinator interface {
	ProposeDeployment(id domain.DeploymentID, newVersion domain.ModelVersion) (*domain.Deployment, error)
	RecordReadiness(report domain.ReadinessReport) error
	Activate(targetVersion domain.ModelVersion) (uint64, error)
	AbortDeployment(id domain.DeploymentID, reason string) error
	GetActiveVersion() (domain.ModelVersion, uint64)
	GetCurrentDeployment() *domain.Deployment
	GetQuorum() int
	GetClusterSize() int
	GetLogs() []string
}

// InMemCoordinator is a thread-safe, deterministic in-memory coordinator implementation.
type InMemCoordinator struct {
	mu                sync.RWMutex
	clusterSize       int
	requiredQuorum    int
	activeVersion     domain.ModelVersion
	activationEpoch   uint64
	currentDeployment *domain.Deployment
	eventLogs         []string
}

// Config provides initial parameters for the Coordinator.
type Config struct {
	ClusterSize    int
	ExplicitQuorum int // 0 means calculate majority quorum floor(N/2)+1
	InitialVersion domain.ModelVersion
	InitialEpoch   uint64
}

// NewCoordinator creates and initializes an InMemCoordinator.
func NewCoordinator(cfg Config) (*InMemCoordinator, error) {
	if cfg.ClusterSize <= 0 {
		return nil, fmt.Errorf("%w: cluster size must be > 0", domain.ErrInvalidQuorum)
	}

	quorum := cfg.ExplicitQuorum
	if quorum <= 0 {
		quorum = domain.CalculateQuorum(cfg.ClusterSize)
	}
	if quorum > cfg.ClusterSize {
		return nil, fmt.Errorf("%w: quorum %d cannot exceed cluster size %d", domain.ErrInvalidQuorum, quorum, cfg.ClusterSize)
	}

	initialVer := cfg.InitialVersion
	if strings.TrimSpace(string(initialVer)) == "" {
		initialVer = "v1"
	}

	epoch := cfg.InitialEpoch
	if epoch == 0 {
		epoch = 1
	}

	c := &InMemCoordinator{
		clusterSize:     cfg.ClusterSize,
		requiredQuorum:  quorum,
		activeVersion:   initialVer,
		activationEpoch: epoch,
		eventLogs:       make([]string, 0),
	}

	c.logEvent(fmt.Sprintf("Coordinator initialized: ActiveVersion=%s, ActivationEpoch=%d, ClusterSize=%d, RequiredQuorum=%d",
		c.activeVersion, c.activationEpoch, c.clusterSize, c.requiredQuorum))

	return c, nil
}

func (c *InMemCoordinator) logEvent(msg string) {
	c.eventLogs = append(c.eventLogs, msg)
}

// ProposeDeployment initiates a new rollout while keeping the existing ActiveVersion active.
func (c *InMemCoordinator) ProposeDeployment(id domain.DeploymentID, newVersion domain.ModelVersion) (*domain.Deployment, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if strings.TrimSpace(string(id)) == "" {
		return nil, domain.ErrEmptyID
	}
	if strings.TrimSpace(string(newVersion)) == "" {
		return nil, domain.ErrInvalidVersion
	}

	// Check if active version is already this version
	if c.activeVersion == newVersion {
		return nil, fmt.Errorf("%w: target version %s is already active", domain.ErrInvalidState, newVersion)
	}

	// If there's an ongoing active deployment, check its state
	if c.currentDeployment != nil && c.currentDeployment.State == domain.DeploymentPreparing {
		c.logEvent(fmt.Sprintf("Superseding previous deployment %s with new deployment %s", c.currentDeployment.ID, id))
		c.currentDeployment.State = domain.DeploymentAborted
	}

	dep, err := domain.NewDeployment(id, c.activeVersion, newVersion, c.requiredQuorum)
	if err != nil {
		return nil, err
	}
	dep.State = domain.DeploymentPreparing
	c.currentDeployment = dep

	c.logEvent(fmt.Sprintf("Deployment proposed: ID=%s, OldVersion=%s, NewVersion=%s, RequiredQuorum=%d (ActiveVersion remains %s)",
		dep.ID, dep.OldVersion, dep.NewVersion, dep.RequiredQuorum, c.activeVersion))

	// Return a copy
	return c.copyDeployment(dep), nil
}

// RecordReadiness processes a readiness report from a replica.
func (c *InMemCoordinator) RecordReadiness(report domain.ReadinessReport) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.currentDeployment == nil {
		return domain.ErrDeploymentNotFound
	}

	// Fail-closed rule: Check deployment ID match
	if report.DeploymentID != c.currentDeployment.ID {
		c.logEvent(fmt.Sprintf("Rejected stale READY report: Replica=%s sent deployment=%s, current=%s",
			report.ReplicaID, report.DeploymentID, c.currentDeployment.ID))
		return fmt.Errorf("%w: expected %s, got %s", domain.ErrStaleDeploymentReport, c.currentDeployment.ID, report.DeploymentID)
	}

	// Fail-closed rule: Check aborted state
	if c.currentDeployment.State == domain.DeploymentAborted {
		c.logEvent(fmt.Sprintf("Rejected READY report for aborted deployment %s from replica %s", report.DeploymentID, report.ReplicaID))
		return domain.ErrDeploymentAborted
	}

	// Fail-closed rule: Check if deployment is already active
	if c.currentDeployment.State == domain.DeploymentActive {
		return domain.ErrDeploymentAlreadyActive
	}

	// Fail-closed rule: Check version match
	if report.Version != c.currentDeployment.NewVersion {
		c.logEvent(fmt.Sprintf("Rejected mismatched version report: Replica=%s sent version=%s, expected %s",
			report.ReplicaID, report.Version, c.currentDeployment.NewVersion))
		return fmt.Errorf("%w: expected %s, got %s", domain.ErrVersionMismatch, c.currentDeployment.NewVersion, report.Version)
	}

	if !report.Success {
		c.logEvent(fmt.Sprintf("Readiness report FAILED for replica %s on deployment %s: %s",
			report.ReplicaID, report.DeploymentID, report.ErrorMessage))
		return nil
	}

	// Record unique replica ID
	c.currentDeployment.ReadyReplicaIDs[report.ReplicaID] = true
	readyCount := len(c.currentDeployment.ReadyReplicaIDs)

	c.logEvent(fmt.Sprintf("Recorded READY report from replica %s for deployment %s (ReadyCount=%d/%d)",
		report.ReplicaID, report.DeploymentID, readyCount, c.currentDeployment.RequiredQuorum))

	if readyCount >= c.currentDeployment.RequiredQuorum {
		c.currentDeployment.State = domain.DeploymentReadyQuorumReached
		c.logEvent(fmt.Sprintf("Readiness Quorum Reached for deployment %s (%d/%d replicas ready)",
			c.currentDeployment.ID, readyCount, c.currentDeployment.RequiredQuorum))
	}

	return nil
}

// Activate switches the active model version to targetVersion if and only if readiness quorum is satisfied.
func (c *InMemCoordinator) Activate(targetVersion domain.ModelVersion) (uint64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.currentDeployment == nil {
		return 0, domain.ErrDeploymentNotFound
	}

	if c.currentDeployment.NewVersion != targetVersion {
		return 0, fmt.Errorf("%w: target %s does not match deployment target %s", domain.ErrVersionMismatch, targetVersion, c.currentDeployment.NewVersion)
	}

	if c.currentDeployment.State == domain.DeploymentActive {
		return 0, domain.ErrDuplicateActivation
	}

	if c.currentDeployment.State == domain.DeploymentAborted {
		return 0, domain.ErrDeploymentAborted
	}

	readyCount := len(c.currentDeployment.ReadyReplicaIDs)
	if readyCount < c.currentDeployment.RequiredQuorum {
		c.logEvent(fmt.Sprintf("Activation REJECTED for version %s: Quorum not met (%d/%d ready). ActiveVersion remains %s",
			targetVersion, readyCount, c.currentDeployment.RequiredQuorum, c.activeVersion))
		return 0, fmt.Errorf("%w: ready=%d, required=%d", domain.ErrQuorumNotMet, readyCount, c.currentDeployment.RequiredQuorum)
	}

	// Quorum is satisfied: Perform atomic activation
	c.activeVersion = targetVersion
	c.activationEpoch++
	c.currentDeployment.State = domain.DeploymentActive

	c.logEvent(fmt.Sprintf("ACTIVATION SUCCESS: ActiveVersion is now %s (ActivationEpoch=%d, QuorumSatisfied=%d/%d)",
		c.activeVersion, c.activationEpoch, readyCount, c.currentDeployment.RequiredQuorum))

	return c.activationEpoch, nil
}

// AbortDeployment aborts a pending deployment, leaving the ActiveVersion intact.
func (c *InMemCoordinator) AbortDeployment(id domain.DeploymentID, reason string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.currentDeployment == nil || c.currentDeployment.ID != id {
		return domain.ErrDeploymentNotFound
	}

	if c.currentDeployment.State == domain.DeploymentActive {
		return errors.New("cannot abort an already active deployment; use explicit rollback deployment")
	}

	c.currentDeployment.State = domain.DeploymentAborted
	c.logEvent(fmt.Sprintf("Deployment %s ABORTED. Reason: %s (ActiveVersion remains %s)", id, reason, c.activeVersion))
	return nil
}

// GetActiveVersion returns the current active model version and its activation epoch.
func (c *InMemCoordinator) GetActiveVersion() (domain.ModelVersion, uint64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.activeVersion, c.activationEpoch
}

// GetCurrentDeployment returns a snapshot copy of the current deployment.
func (c *InMemCoordinator) GetCurrentDeployment() *domain.Deployment {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.copyDeployment(c.currentDeployment)
}

// GetQuorum returns the configured readiness quorum.
func (c *InMemCoordinator) GetQuorum() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.requiredQuorum
}

// GetClusterSize returns the cluster size N.
func (c *InMemCoordinator) GetClusterSize() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.clusterSize
}

// GetLogs returns the coordinator event log history.
func (c *InMemCoordinator) GetLogs() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	logsCopy := make([]string, len(c.eventLogs))
	copy(logsCopy, c.eventLogs)
	return logsCopy
}

func (c *InMemCoordinator) copyDeployment(d *domain.Deployment) *domain.Deployment {
	if d == nil {
		return nil
	}
	readyCopy := make(map[domain.ReplicaID]bool, len(d.ReadyReplicaIDs))
	for k, v := range d.ReadyReplicaIDs {
		readyCopy[k] = v
	}
	return &domain.Deployment{
		ID:              d.ID,
		OldVersion:      d.OldVersion,
		NewVersion:      d.NewVersion,
		State:           d.State,
		ReadyReplicaIDs: readyCopy,
		RequiredQuorum:  d.RequiredQuorum,
	}
}
