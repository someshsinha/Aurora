package server

import (
	"aurora/internal/coordinator"
	"aurora/internal/domain"
	"aurora/internal/replica"
	"aurora/internal/router"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// Server encapsulates the web UI and REST API for the Aurora live simulator.
type Server struct {
	mu           sync.RWMutex
	coord        coordinator.Coordinator
	replicas     map[domain.ReplicaID]*replica.Replica
	replicaOrder []domain.ReplicaID
	router       *router.Router
	requests     []*domain.RequestAssignment
	results      map[string]string
	recentEvents []string
}

// NewServer initializes a Server instance with a default 3-node cluster.
func NewServer() (*Server, error) {
	s := &Server{
		requests:     make([]*domain.RequestAssignment, 0),
		results:      make(map[string]string),
		recentEvents: make([]string, 0),
	}
	if err := s.resetCluster(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) resetCluster() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	repA, _ := replica.New("replica-A", "v1")
	repB, _ := replica.New("replica-B", "v1")
	repC, _ := replica.New("replica-C", "v1")

	coord, err := coordinator.NewCoordinator(coordinator.Config{
		ClusterSize:    3,
		InitialVersion: "v1",
		InitialEpoch:   1,
	})
	if err != nil {
		return err
	}

	replicas := []*replica.Replica{repA, repB, repC}
	r, err := router.NewRouter(coord, replicas)
	if err != nil {
		return err
	}

	s.coord = coord
	s.replicas = map[domain.ReplicaID]*replica.Replica{
		"replica-A": repA,
		"replica-B": repB,
		"replica-C": repC,
	}
	s.replicaOrder = []domain.ReplicaID{"replica-A", "replica-B", "replica-C"}
	s.router = r
	s.requests = make([]*domain.RequestAssignment, 0)
	s.results = make(map[string]string)
	s.recentEvents = []string{"Cluster initialized: 3 replicas running model v1 (Quorum Q=2)"}

	return nil
}

func (s *Server) logEvent(msg string) {
	s.recentEvents = append(s.recentEvents, msg)
	if len(s.recentEvents) > 50 {
		s.recentEvents = s.recentEvents[len(s.recentEvents)-50:]
	}
}

type StateResponse struct {
	ActiveVersion   string                   `json:"active_version"`
	ActivationEpoch uint64                   `json:"activation_epoch"`
	ClusterSize     int                      `json:"cluster_size"`
	RequiredQuorum  int                      `json:"required_quorum"`
	CurrentQuorum   int                      `json:"current_quorum"`
	CanActivate     bool                     `json:"can_activate"`
	Deployment      *domain.Deployment       `json:"deployment"`
	Replicas        []domain.ReplicaSnapshot `json:"replicas"`
	Requests        []*domain.RequestAssignment `json:"requests"`
	Results         map[string]string        `json:"results"`
	Logs            []string                 `json:"logs"`
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	activeVer, epoch := s.coord.GetActiveVersion()
	dep := s.coord.GetCurrentDeployment()

	currentQuorum := 0
	if dep != nil {
		currentQuorum = len(dep.ReadyReplicaIDs)
	}

	canActivate := false
	if dep != nil && (dep.State == domain.DeploymentReadyQuorumReached || currentQuorum >= s.coord.GetQuorum()) && dep.State != domain.DeploymentActive && dep.State != domain.DeploymentAborted {
		canActivate = true
	}

	repSnapshots := make([]domain.ReplicaSnapshot, 0, len(s.replicaOrder))
	for _, id := range s.replicaOrder {
		if rep, ok := s.replicas[id]; ok {
			repSnapshots = append(repSnapshots, rep.Snapshot())
		}
	}

	resp := StateResponse{
		ActiveVersion:   string(activeVer),
		ActivationEpoch: epoch,
		ClusterSize:     s.coord.GetClusterSize(),
		RequiredQuorum:  s.coord.GetQuorum(),
		CurrentQuorum:   currentQuorum,
		CanActivate:     canActivate,
		Deployment:      dep,
		Replicas:        repSnapshots,
		Requests:        s.requests,
		Results:         s.results,
		Logs:            s.recentEvents,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handlePropose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeploymentID string `json:"deployment_id"`
		NewVersion   string `json:"new_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	dep, err := s.coord.ProposeDeployment(domain.DeploymentID(req.DeploymentID), domain.ModelVersion(req.NewVersion))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.logEvent(fmt.Sprintf("Proposed rollout %s: %s -> %s (Quorum needed: %d)", dep.ID, dep.OldVersion, dep.NewVersion, dep.RequiredQuorum))
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleReplicaPrepare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ReplicaID    string `json:"replica_id"`
		DeploymentID string `json:"deployment_id"`
		Version      string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rep, ok := s.replicas[domain.ReplicaID(req.ReplicaID)]
	if !ok {
		http.Error(w, "replica not found", http.StatusNotFound)
		return
	}

	if err := rep.BeginPrepare(domain.ModelVersion(req.Version), domain.DeploymentID(req.DeploymentID)); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.logEvent(fmt.Sprintf("[%s] Began downloading & preparing weights for model %s", req.ReplicaID, req.Version))
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleReplicaReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ReplicaID    string `json:"replica_id"`
		DeploymentID string `json:"deployment_id"`
		Succeed      bool   `json:"succeed"`
		Reason       string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rep, ok := s.replicas[domain.ReplicaID(req.ReplicaID)]
	if !ok {
		http.Error(w, "replica not found", http.StatusNotFound)
		return
	}

	report, err := rep.SimulateOutcome(domain.DeploymentID(req.DeploymentID), req.Succeed, req.Reason)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := s.coord.RecordReadiness(*report); err != nil {
		s.logEvent(fmt.Sprintf("[%s] Readiness report error: %v", req.ReplicaID, err))
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.Succeed {
		s.logEvent(fmt.Sprintf("[%s] Health check PASSED -> Reported READY for %s", req.ReplicaID, report.Version))
	} else {
		s.logEvent(fmt.Sprintf("[%s] Health check FAILED: %s", req.ReplicaID, req.Reason))
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleActivate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetVersion string `json:"target_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	epoch, err := s.coord.Activate(domain.ModelVersion(req.TargetVersion))
	if err != nil {
		s.logEvent(fmt.Sprintf("[ACTIVATION REJECTED]: %v", err))
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Commit activation on ready replicas so their active serving base updates to new version
	targetVer := domain.ModelVersion(req.TargetVersion)
	for _, rep := range s.replicas {
		rep.CommitActivation(targetVer)
	}

	s.logEvent(fmt.Sprintf("🚀 [ACTIVATION SUCCESS]: Switched active model to %s (Epoch incremented to %d)", req.TargetVersion, epoch))
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleAbort(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeploymentID string `json:"deployment_id"`
		Reason       string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.coord.AbortDeployment(domain.DeploymentID(req.DeploymentID), req.Reason); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.logEvent(fmt.Sprintf("⚠️ [DEPLOYMENT ABORTED]: Rollout %s aborted. Active version remains intact.", req.DeploymentID))
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleAdmitRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RequestID string `json:"request_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	assignment, err := s.router.AdmitRequest(req.RequestID)
	if err != nil {
		s.logEvent(fmt.Sprintf("[ADMISSION REJECTED]: req=%s error=%v", req.RequestID, err))
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.requests = append(s.requests, assignment)
	s.logEvent(fmt.Sprintf("📥 [REQUEST ADMITTED]: %s -> Epoch=%d, Version=%s, TargetNode=%s",
		assignment.RequestID, assignment.AdmissionEpoch, assignment.AssignedVersion, assignment.SelectedReplicaID))

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(assignment)
}

func (s *Server) handleExecuteRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RequestID string `json:"request_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var targetAssignment *domain.RequestAssignment
	for _, a := range s.requests {
		if a.RequestID == req.RequestID {
			targetAssignment = a
			break
		}
	}

	if targetAssignment == nil {
		http.Error(w, "request assignment not found", http.StatusNotFound)
		return
	}

	res, err := s.router.RouteAndExecute(targetAssignment)
	if err != nil {
		s.logEvent(fmt.Sprintf("❌ [EXECUTION FAILED]: req=%s error=%v", req.RequestID, err))
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.results[req.RequestID] = res
	s.logEvent(fmt.Sprintf("⚡ [EXECUTED]: %s", res))

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"result": res})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := s.resetCluster(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// RegisterRoutes sets up all API handlers and the embedded dashboard UI.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /", s.handleDashboard)
	mux.HandleFunc("GET /api/state", s.handleGetState)
	mux.HandleFunc("POST /api/propose", s.handlePropose)
	mux.HandleFunc("POST /api/replica/prepare", s.handleReplicaPrepare)
	mux.HandleFunc("POST /api/replica/report", s.handleReplicaReport)
	mux.HandleFunc("POST /api/activate", s.handleActivate)
	mux.HandleFunc("POST /api/abort", s.handleAbort)
	mux.HandleFunc("POST /api/request/admit", s.handleAdmitRequest)
	mux.HandleFunc("POST /api/request/execute", s.handleExecuteRequest)
	mux.HandleFunc("POST /api/reset", s.handleReset)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(dashboardHTML))
}
