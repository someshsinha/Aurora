package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Standard domain errors
var (
	ErrEmptyID                  = errors.New("identifier cannot be empty")
	ErrInvalidState             = errors.New("invalid state transition or value")
	ErrInvalidQuorum            = errors.New("required quorum must be positive and not exceed cluster size")
	ErrQuorumNotMet             = errors.New("readiness quorum not met; cannot activate deployment")
	ErrDeploymentNotFound       = errors.New("deployment not found")
	ErrDeploymentAlreadyActive   = errors.New("deployment is already active")
	ErrDeploymentAborted        = errors.New("deployment has been aborted")
	ErrStaleDeploymentReport    = errors.New("readiness report is for a stale or mismatched deployment")
	ErrVersionMismatch          = errors.New("readiness report version does not match target deployment version")
	ErrNoEligibleReplica        = errors.New("no replica is ready for the requested model version")
	ErrReplicaNotReady          = errors.New("replica is not in READY state for this operation")
	ErrDuplicateActivation      = errors.New("activation already completed for this deployment")
	ErrInvalidVersion           = errors.New("model version cannot be empty")
)

// ReadinessState represents the readiness of a replica for a specific model version.
type ReadinessState string

const (
	ReadinessNotReady  ReadinessState = "NOT_READY"
	ReadinessPreparing ReadinessState = "PREPARING"
	ReadinessReady     ReadinessState = "READY"
	ReadinessFailed    ReadinessState = "FAILED"
)

func (s ReadinessState) IsValid() bool {
	switch s {
	case ReadinessNotReady, ReadinessPreparing, ReadinessReady, ReadinessFailed:
		return true
	default:
		return false
	}
}

// DeploymentState represents the lifecycle phase of a model deployment.
type DeploymentState string

const (
	DeploymentProposed           DeploymentState = "PROPOSED"
	DeploymentPreparing          DeploymentState = "PREPARING"
	DeploymentReadyQuorumReached DeploymentState = "READY_QUORUM_REACHED"
	DeploymentActive             DeploymentState = "ACTIVE"
	DeploymentAborted            DeploymentState = "ABORTED"
)

func (s DeploymentState) IsValid() bool {
	switch s {
	case DeploymentProposed, DeploymentPreparing, DeploymentReadyQuorumReached, DeploymentActive, DeploymentAborted:
		return true
	default:
		return false
	}
}

// Strongly typed aliases
type ReplicaID string
type DeploymentID string
type ModelVersion string

// ReplicaSnapshot captures an immutable view of replica state at a moment in time.
type ReplicaSnapshot struct {
	ID                     ReplicaID      `json:"id"`
	LoadedVersion          ModelVersion   `json:"loaded_version"`
	PreparedVersion        ModelVersion   `json:"prepared_version"`
	Readiness              ReadinessState `json:"readiness"`
	LastReadyDeploymentID  DeploymentID   `json:"last_ready_deployment_id"`
}

// Deployment captures the deployment metadata and quorum state.
type Deployment struct {
	ID              DeploymentID          `json:"id"`
	OldVersion      ModelVersion          `json:"old_version"`
	NewVersion      ModelVersion          `json:"new_version"`
	State           DeploymentState       `json:"state"`
	ReadyReplicaIDs map[ReplicaID]bool    `json:"ready_replica_ids"`
	RequiredQuorum  int                   `json:"required_quorum"`
}

// NewDeployment constructs and validates a new Deployment entity in PROPOSED state.
func NewDeployment(id DeploymentID, oldVer, newVer ModelVersion, requiredQuorum int) (*Deployment, error) {
	if strings.TrimSpace(string(id)) == "" {
		return nil, fmt.Errorf("%w: deployment id", ErrEmptyID)
	}
	if strings.TrimSpace(string(oldVer)) == "" || strings.TrimSpace(string(newVer)) == "" {
		return nil, fmt.Errorf("%w: old and new versions are required", ErrInvalidVersion)
	}
	if requiredQuorum <= 0 {
		return nil, fmt.Errorf("%w: quorum must be >= 1", ErrInvalidQuorum)
	}
	return &Deployment{
		ID:              id,
		OldVersion:      oldVer,
		NewVersion:      newVer,
		State:           DeploymentProposed,
		ReadyReplicaIDs: make(map[ReplicaID]bool),
		RequiredQuorum:  requiredQuorum,
	}, nil
}

// ReadinessReport captures a status update from a replica regarding a deployment preparation.
type ReadinessReport struct {
	ReplicaID    ReplicaID    `json:"replica_id"`
	DeploymentID DeploymentID `json:"deployment_id"`
	Version      ModelVersion `json:"version"`
	Success      bool         `json:"success"`
	ErrorMessage string       `json:"error_message,omitempty"`
}

// RequestAssignment captures the immutable version-fenced assignment for an admitted request.
type RequestAssignment struct {
	RequestID        string       `json:"request_id"`
	AdmissionEpoch   uint64       `json:"admission_epoch"`
	AssignedVersion  ModelVersion `json:"assigned_version"`
	SelectedReplicaID ReplicaID   `json:"selected_replica_id"`
}

// NewRequestAssignment constructs and validates a RequestAssignment entity.
func NewRequestAssignment(reqID string, epoch uint64, version ModelVersion, replicaID ReplicaID) (*RequestAssignment, error) {
	if strings.TrimSpace(reqID) == "" {
		return nil, fmt.Errorf("%w: request id", ErrEmptyID)
	}
	if strings.TrimSpace(string(version)) == "" {
		return nil, fmt.Errorf("%w: assigned version", ErrInvalidVersion)
	}
	if strings.TrimSpace(string(replicaID)) == "" {
		return nil, fmt.Errorf("%w: selected replica id", ErrEmptyID)
	}
	return &RequestAssignment{
		RequestID:        reqID,
		AdmissionEpoch:   epoch,
		AssignedVersion:  version,
		SelectedReplicaID: replicaID,
	}, nil
}

// CalculateQuorum returns majority quorum Q = floor(N/2) + 1.
func CalculateQuorum(clusterSize int) int {
	if clusterSize <= 0 {
		return 0
	}
	return (clusterSize / 2) + 1
}
