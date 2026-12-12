# AURORA: Consensus-Based Distributed AI Model Serving Platform

> **Milestone 0 (Initial 10% Vertical Slice Prototype)**  
> **Core Focus:** Raft-coordinated deployment metadata • Readiness-gated activation • Version-fenced routing

---

## 1. Executive Summary & Problem Statement

In distributed AI model serving systems, model replicas download weights, allocate accelerator memory (VRAM), and perform warmup health-checks asynchronously. A naive rolling update or traffic switch can route incoming inference requests to inconsistent model versions or unready replicas.

**Aurora** decouples deployment agreement, model readiness tracking, and request routing:
1. **Coordination / Consensus:** Orders deployment state changes and provides an atomic, committed activation boundary with a monotonically increasing logical `ActivationEpoch`.
2. **Readiness Gate:** Tracks replica preparation state and enforces a readiness quorum $Q = \lfloor N/2 \rfloor + 1$ before activation is permitted.
3. **Version-Fenced Router:** Captures the active `ActivationEpoch` at request admission time and ensures in-flight requests remain pinned to their admitted model version even across activations.

> **Honest Scope Notice:** For this initial M0 milestone, the consensus layer is modeled via an in-memory coordinator behind a clean Go interface (`coordinator.Coordinator`). Subsequent milestones (M1–M3) integrate full multi-node Raft consensus and gRPC transport without changing the core router semantics.

---

## 2. Architecture & Domain Model

```
                    ┌───────────────────────────────┐
                    │      Client / Evaluation      │
                    └───────────────┬───────────────┘
                                    │ AdmitRequest(reqID)
                                    ▼
                    ┌───────────────────────────────┐
                    │      Version-Fenced Router    │
                    │  (Captures ActivationEpoch)   │
                    └───────┬───────────────┬───────┘
                            │               │
        Read ActiveVersion  │               │ Route to Ready Replica
        & ActivationEpoch   ▼               ▼
┌───────────────────────────────┐       ┌───────────────────────────────┐
│     Deployment Coordinator    │       │     Simulated Replicas (N=3)  │
│  - Proposed / Preparing       │       │  - Replica A (Ready v1, v2)   │
│  - Readiness Quorum (Q=2)     │◀──────│  - Replica B (Ready v1, v2)   │
│  - Atomic ACTIVATE(v_new)     │ READY │  - Replica C (Ready v1)       │
└───────────────────────────────┘       └───────────────────────────────┘
```

### Domain Entities

| Entity | Core Fields | Responsibilities |
|---|---|---|
| `Replica` | `ID`, `LoadedVersion`, `PreparedVersion`, `Readiness`, `LastReadyDeploymentID` | Simulates weight download, loading, and health-checks; serves requests matching ready versions. |
| `Deployment` | `ID`, `OldVersion`, `NewVersion`, `State`, `ReadyReplicaIDs`, `RequiredQuorum` | Tracks rollout lifecycle (`PROPOSED` $\to$ `PREPARING` $\to$ `READY_QUORUM_REACHED` $\to$ `ACTIVE` / `ABORTED`). |
| `Coordinator` | `ActiveVersion`, `ActivationEpoch`, `CurrentDeployment`, `RequiredQuorum` | Enforces quorum gating, fail-closed activation, and activation epoch increments. |
| `RequestAssignment` | `RequestID`, `AdmissionEpoch`, `AssignedVersion`, `SelectedReplicaID` | Immutable token binding an admitted request to a version and node. |

---

## 3. Fail-Closed Invariants & Safety Guarantees

1. **Quorum Gating ($Q = \lfloor N/2 \rfloor + 1$):**
   - For $N=3$, quorum is $Q=2$. Activation attempts with $< Q$ ready reports are rejected fail-closed.
2. **Version Fencing & In-Flight Immutability:**
   - A request admitted before activation remains pinned to `v_old` until completion, even if activation to `v_new` happens while the request is in-flight.
3. **No Cross-Version Fallback:**
   - If no replica is ready for an assigned version, the router returns a controlled error (`ErrNoEligibleReplica`) and **never** silently falls back to a different model version.
4. **Stale & Duplicate Rejection:**
   - Duplicate readiness reports from the same replica count only once.
   - Reports for stale deployment IDs or mismatched model versions are rejected.
5. **Abort Safety:**
   - Failed replica preparations abort the deployment, leaving `v_old` active and protected against stale activation attempts.

---

## 4. Test Suite Coverage (T-01 through T-12)

All 12 formal test cases from the PRD specification are implemented and verified:

| Test ID | Scenario / Setup | Action | Expected Result | Status |
|---|---|---|---|---|
| **T-01** | $N=3$; `v1` active | Initialize coordinator | `ActiveVersion=v1; Q=2` | ✅ PASS |
| **T-02** | `v1` active; `v2` deployment started | Check active version | `v1` remains active during preparation | ✅ PASS |
| **T-03** | Only replica A `READY(v2)` | Attempt activation | Rejected; `ActiveVersion` remains `v1` | ✅ PASS |
| **T-04** | A and B `READY(v2)` | Attempt activation | Activation succeeds; `ActiveVersion` becomes `v2` | ✅ PASS |
| **T-05** | A `READY(v2)` sent twice | Count readiness | A counts once; duplicate cannot satisfy quorum | ✅ PASS |
| **T-06** | Replica reports `READY(v1)` during `v2` | Submit report | Report rejected; does not count toward `v2` | ✅ PASS |
| **T-07** | Request admitted before activation | Activate `v2`, then complete | Request remains assigned to `v1` | ✅ PASS |
| **T-08** | Request admitted after activation | Route request | Assignment is `v2` on a `READY(v2)` replica | ✅ PASS |
| **T-09** | No replica READY for assigned version | Route request | Controlled `ErrNoEligibleReplica`; no fallback | ✅ PASS |
| **T-10** | Model preparation fails | Abort deployment | `v1` remains active; `v2` never activated | ✅ PASS |
| **T-11** | Old deployment sends delayed READY | Submit stale report | Stale report ignored/rejected | ✅ PASS |
| **T-12** | Activation called twice | Repeat activation | Idempotent / error; no duplicate epoch skip | ✅ PASS |

---

## 5. Running the Project

### Prerequisites
- Go 1.22+

### Run Automated Tests (with Race Detector)
```bash
go test -v -race ./...
```

### Run All Tests Uncached
```bash
go test -count=1 -race ./...
```

### Run Live Scenario Demo
```bash
go run cmd/aurora/main.go
```

---

## 6. Live Demo Walkthrough

Running `go run cmd/aurora/main.go` executes two end-to-end scenarios:

1. **Scenario 1: Normal Rollout & Version-Fenced In-Flight Execution**
   - Cluster initialized ($N=3, Q=2$) with `v1` active.
   - Pre-activation request `REQ-001` admitted at `Epoch 1` (assigned to `v1`).
   - Deployment `dep-v2` proposed.
   - Replica A reports `READY` $\to$ Activation rejected ($1 < 2$).
   - Replica B reports `READY` $\to$ Quorum reached ($2/2$) $\to$ `ACTIVATE(v2)` increments to `Epoch 2`.
   - Post-activation request `REQ-002` admitted at `Epoch 2` (assigned to `v2`).
   - In-flight execution: `REQ-001` completes on `v1`, `REQ-002` completes on `v2`.

2. **Scenario 2: Preparation Failure & Safe Deployment Abort**
   - Deployment `dep-bad-v3` proposed.
   - Replica encounters simulated OOM/health-check failure.
   - Coordinator aborts deployment; `ActiveVersion` remains `v1`.
   - Subsequent requests route safely to healthy `v1` replicas without traffic leaks.

---

## 7. Roadmap Beyond Milestone 0

- **M1 (Real Raft Consensus):** Leader election, replicated append-entries log, commit index.
- **M2 (State Machine Integration):** Drive coordinator transitions from committed Raft log events.
- **M3 (gRPC & Multi-Node Cluster):** Protobuf message contracts and separate containerized node processes.
- **M4 (Fault Injection):** Leader crash, network partitions, split-brain tolerance tests.
- **M5 (Evaluation):** Compare activation latency and consistency against naive rolling updates.
