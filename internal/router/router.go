package router

import (
	"aurora/internal/coordinator"
	"aurora/internal/domain"
	"aurora/internal/replica"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Router admits incoming requests, attaches an immutable activation epoch and model version,
// and routes requests to eligible replicas.
type Router struct {
	mu          sync.RWMutex
	coord       coordinator.Coordinator
	replicas    map[domain.ReplicaID]*replica.Replica
	replicaKeys []domain.ReplicaID
	rrIndex     int
}

// NewRouter constructs a new Router bound to a Coordinator and a set of Replicas.
func NewRouter(coord coordinator.Coordinator, replicas []*replica.Replica) (*Router, error) {
	if coord == nil {
		return nil, errors.New("coordinator cannot be nil")
	}
	if len(replicas) == 0 {
		return nil, errors.New("replica set cannot be empty")
	}

	repMap := make(map[domain.ReplicaID]*replica.Replica, len(replicas))
	repKeys := make([]domain.ReplicaID, 0, len(replicas))

	for _, r := range replicas {
		if r == nil {
			continue
		}
		id := r.ID()
		repMap[id] = r
		repKeys = append(repKeys, id)
	}

	return &Router{
		coord:       coord,
		replicas:    repMap,
		replicaKeys: repKeys,
		rrIndex:     0,
	}, nil
}

// AdmitRequest captures the current activation epoch and active version atomically,
// assigns the request, and selects an eligible READY replica for that version.
func (r *Router) AdmitRequest(requestID string) (*domain.RequestAssignment, error) {
	if strings.TrimSpace(requestID) == "" {
		return nil, domain.ErrEmptyID
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	activeVer, epoch := r.coord.GetActiveVersion()

	// Find an eligible replica that is READY and loaded with activeVer
	selectedReplica, err := r.selectEligibleReplica(activeVer)
	if err != nil {
		return nil, err
	}

	return domain.NewRequestAssignment(requestID, epoch, activeVer, selectedReplica.ID())
}

// selectEligibleReplica finds an eligible replica for the version using round-robin over ready replicas.
// Fail-closed rule: If no replica is ready for the requested version, returns ErrNoEligibleReplica.
func (r *Router) selectEligibleReplica(ver domain.ModelVersion) (*replica.Replica, error) {
	n := len(r.replicaKeys)
	if n == 0 {
		return nil, domain.ErrNoEligibleReplica
	}

	// Try round-robin from current index
	startIndex := r.rrIndex
	for i := 0; i < n; i++ {
		idx := (startIndex + i) % n
		id := r.replicaKeys[idx]
		rep := r.replicas[id]
		if rep != nil && rep.CanServe(ver) {
			r.rrIndex = (idx + 1) % n
			return rep, nil
		}
	}

	// Fail closed: Do NOT fallback to any other version
	return nil, fmt.Errorf("%w: no ready replica for version %s", domain.ErrNoEligibleReplica, ver)
}

// RouteAndExecute executes an already admitted request against its selected replica.
// Enforces the version-fencing invariant that requests retain their assigned version.
func (r *Router) RouteAndExecute(req *domain.RequestAssignment) (string, error) {
	if req == nil {
		return "", errors.New("request assignment cannot be nil")
	}

	r.mu.RLock()
	rep, exists := r.replicas[req.SelectedReplicaID]
	r.mu.RUnlock()

	if !exists || rep == nil {
		return "", fmt.Errorf("selected replica %s not found in registry", req.SelectedReplicaID)
	}

	return rep.ServeRequest(req)
}
