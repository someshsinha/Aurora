package domain

import (
	"errors"
	"testing"
)

func TestQuorumCalculation(t *testing.T) {
	tests := []struct {
		n    int
		want int
	}{
		{0, 0},
		{1, 1}, // floor(1/2) + 1 = 0 + 1 = 1
		{2, 2}, // floor(2/2) + 1 = 1 + 1 = 2
		{3, 2}, // floor(3/2) + 1 = 1 + 1 = 2
		{4, 3}, // floor(4/2) + 1 = 2 + 1 = 3
		{5, 3}, // floor(5/2) + 1 = 2 + 1 = 3
	}

	for _, tt := range tests {
		got := CalculateQuorum(tt.n)
		if got != tt.want {
			t.Errorf("CalculateQuorum(%d) = %d; want %d", tt.n, got, tt.want)
		}
	}
}

func TestNewDeploymentValidation(t *testing.T) {
	// Valid
	d, err := NewDeployment("dep-1", "v1", "v2", 2)
	if err != nil || d == nil {
		t.Fatalf("expected valid deployment, got error: %v", err)
	}
	if d.State != DeploymentProposed {
		t.Errorf("expected state %v, got %v", DeploymentProposed, d.State)
	}

	// Invalid empty ID
	_, err = NewDeployment("", "v1", "v2", 2)
	if !errors.Is(err, ErrEmptyID) {
		t.Errorf("expected ErrEmptyID, got %v", err)
	}

	// Invalid empty version
	_, err = NewDeployment("dep-1", "", "v2", 2)
	if !errors.Is(err, ErrInvalidVersion) {
		t.Errorf("expected ErrInvalidVersion, got %v", err)
	}

	// Invalid quorum
	_, err = NewDeployment("dep-1", "v1", "v2", 0)
	if !errors.Is(err, ErrInvalidQuorum) {
		t.Errorf("expected ErrInvalidQuorum, got %v", err)
	}
}

func TestNewRequestAssignmentValidation(t *testing.T) {
	// Valid
	req, err := NewRequestAssignment("req-101", 1, "v1", "replica-1")
	if err != nil || req == nil {
		t.Fatalf("expected valid request assignment, got error: %v", err)
	}

	// Empty request ID
	_, err = NewRequestAssignment("", 1, "v1", "replica-1")
	if !errors.Is(err, ErrEmptyID) {
		t.Errorf("expected ErrEmptyID, got %v", err)
	}

	// Empty version
	_, err = NewRequestAssignment("req-101", 1, "", "replica-1")
	if !errors.Is(err, ErrInvalidVersion) {
		t.Errorf("expected ErrInvalidVersion, got %v", err)
	}

	// Empty replica ID
	_, err = NewRequestAssignment("req-101", 1, "v1", "")
	if !errors.Is(err, ErrEmptyID) {
		t.Errorf("expected ErrEmptyID, got %v", err)
	}
}
