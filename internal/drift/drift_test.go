package drift_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
	"github.com/heroncovelabs/subnet-doctor/internal/drift"
)

func baseSnapshot() drift.NodeSnapshot {
	return drift.NodeSnapshot{
		Name:           "node-a",
		Chain:          "finney",
		SpecVersion:    100,
		RuntimeVersion: 200,
		GenesisHash:    "0xabc123",
		BestBlock:      1000,
		FinalizedBlock: 990,
		Peers:          8,
	}
}

func TestCompareSnapshotsMatching(t *testing.T) {
	a := baseSnapshot()
	b := baseSnapshot()
	// Name and Peers are not compared.
	b.Name = "node-b"
	b.Peers = 42

	findings := drift.CompareSnapshots(a, b, 0)
	if findings == nil {
		t.Fatal("CompareSnapshots returned nil, want non-nil empty slice")
	}
	if len(findings) != 0 {
		t.Fatalf("CompareSnapshots returned %d findings, want 0: %+v", len(findings), findings)
	}
}

func TestCompareSnapshotsMismatchClasses(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(*drift.NodeSnapshot)
		wantField string
		wantSev   checks.Status
		wantLeft  string
		wantRight string
	}{
		{
			name:      "genesis hash fails",
			mutate:    func(s *drift.NodeSnapshot) { s.GenesisHash = "0xdef456" },
			wantField: "genesis_hash",
			wantSev:   checks.StatusFail,
			wantLeft:  "0xabc123",
			wantRight: "0xdef456",
		},
		{
			name:      "chain fails",
			mutate:    func(s *drift.NodeSnapshot) { s.Chain = "testfinney" },
			wantField: "chain",
			wantSev:   checks.StatusFail,
			wantLeft:  "finney",
			wantRight: "testfinney",
		},
		{
			name:      "spec version fails",
			mutate:    func(s *drift.NodeSnapshot) { s.SpecVersion = 101 },
			wantField: "spec_version",
			wantSev:   checks.StatusFail,
			wantLeft:  "100",
			wantRight: "101",
		},
		{
			name:      "runtime version fails",
			mutate:    func(s *drift.NodeSnapshot) { s.RuntimeVersion = 201 },
			wantField: "runtime_version",
			wantSev:   checks.StatusFail,
			wantLeft:  "200",
			wantRight: "201",
		},
		{
			name:      "best block warns",
			mutate:    func(s *drift.NodeSnapshot) { s.BestBlock = 1011 },
			wantField: "best_block",
			wantSev:   checks.StatusWarn,
			wantLeft:  "1000",
			wantRight: "1011",
		},
		{
			name:      "finalized block warns",
			mutate:    func(s *drift.NodeSnapshot) { s.FinalizedBlock = 979 },
			wantField: "finalized_block",
			wantSev:   checks.StatusWarn,
			wantLeft:  "990",
			wantRight: "979",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := baseSnapshot()
			b := baseSnapshot()
			tt.mutate(&b)

			findings := drift.CompareSnapshots(a, b, 10)
			if len(findings) != 1 {
				t.Fatalf("got %d findings, want 1: %+v", len(findings), findings)
			}
			got := findings[0]
			if got.Field != tt.wantField {
				t.Errorf("Field = %q, want %q", got.Field, tt.wantField)
			}
			if got.Severity != tt.wantSev {
				t.Errorf("Severity = %q, want %q", got.Severity, tt.wantSev)
			}
			if got.Left != tt.wantLeft || got.Right != tt.wantRight {
				t.Errorf("Left/Right = %q/%q, want %q/%q", got.Left, got.Right, tt.wantLeft, tt.wantRight)
			}
			if got.Message == "" {
				t.Error("Message is empty")
			}
		})
	}
}

func TestCompareSnapshotsStrictBoundary(t *testing.T) {
	a := baseSnapshot()
	b := baseSnapshot()
	b.BestBlock = a.BestBlock + 10
	b.FinalizedBlock = a.FinalizedBlock - 10

	if findings := drift.CompareSnapshots(a, b, 10); len(findings) != 0 {
		t.Fatalf("diff == maxBlockDelta produced findings: %+v", findings)
	}

	b.BestBlock = a.BestBlock + 11
	findings := drift.CompareSnapshots(a, b, 10)
	if len(findings) != 1 || findings[0].Field != "best_block" || findings[0].Severity != checks.StatusWarn {
		t.Fatalf("diff == maxBlockDelta+1: got %+v, want one best_block warning", findings)
	}
}

func TestCompareSnapshotsUnsignedUnderflowSafety(t *testing.T) {
	max := ^uint64(0)

	a := baseSnapshot()
	a.BestBlock = 0
	a.FinalizedBlock = 0
	b := baseSnapshot()
	b.BestBlock = max
	b.FinalizedBlock = max

	// Small max delta: both directions must warn rather than wrap to a tiny diff.
	for _, pair := range [][2]drift.NodeSnapshot{{a, b}, {b, a}} {
		findings := drift.CompareSnapshots(pair[0], pair[1], 10)
		if len(findings) != 2 {
			t.Fatalf("got %d findings, want 2: %+v", len(findings), findings)
		}
		for _, f := range findings {
			if f.Severity != checks.StatusWarn {
				t.Errorf("Field %s severity = %q, want warn", f.Field, f.Severity)
			}
		}
	}

	// Diff exactly equal to max delta (max - 0) must not warn.
	if findings := drift.CompareSnapshots(a, b, max); len(findings) != 0 {
		t.Fatalf("diff == max delta produced findings: %+v", findings)
	}
}

func TestCompareSnapshotsDeterministicFieldOrder(t *testing.T) {
	a := baseSnapshot()
	b := baseSnapshot()
	b.GenesisHash = "0xdef456"
	b.Chain = "testfinney"
	b.SpecVersion = 101
	b.RuntimeVersion = 201
	b.BestBlock = 1100
	b.FinalizedBlock = 1090

	findings := drift.CompareSnapshots(a, b, 10)
	wantOrder := []string{"best_block", "chain", "finalized_block", "genesis_hash", "runtime_version", "spec_version"}
	if len(findings) != len(wantOrder) {
		t.Fatalf("got %d findings, want %d: %+v", len(findings), len(wantOrder), findings)
	}
	for i, want := range wantOrder {
		if findings[i].Field != want {
			t.Errorf("findings[%d].Field = %q, want %q", i, findings[i].Field, want)
		}
	}

	again := drift.CompareSnapshots(a, b, 10)
	if !reflect.DeepEqual(findings, again) {
		t.Fatalf("repeat call not deterministic:\nfirst:  %+v\nsecond: %+v", findings, again)
	}
}

func TestToCheckResult(t *testing.T) {
	t.Run("empty passes", func(t *testing.T) {
		result := drift.ToCheckResult(nil)
		if result.Name != "node_drift" {
			t.Errorf("Name = %q, want %q", result.Name, "node_drift")
		}
		if result.Status != checks.StatusPass {
			t.Errorf("Status = %q, want %q", result.Status, checks.StatusPass)
		}
		if result.Detail == "" {
			t.Error("Detail is empty")
		}
	})

	t.Run("warn only warns", func(t *testing.T) {
		a := baseSnapshot()
		b := baseSnapshot()
		b.BestBlock += 50
		b.FinalizedBlock -= 50
		result := drift.ToCheckResult(drift.CompareSnapshots(a, b, 10))
		if result.Name != "node_drift" {
			t.Errorf("Name = %q, want %q", result.Name, "node_drift")
		}
		if result.Status != checks.StatusWarn {
			t.Errorf("Status = %q, want %q", result.Status, checks.StatusWarn)
		}
		if result.Detail == "" {
			t.Error("Detail is empty")
		}
		if !strings.Contains(result.Detail, "2") || !strings.Contains(result.Detail, "warn") {
			t.Errorf("Detail %q does not summarize counts", result.Detail)
		}
	})

	t.Run("fail plus warn fails", func(t *testing.T) {
		a := baseSnapshot()
		b := baseSnapshot()
		b.Chain = "testfinney"
		b.BestBlock += 50
		result := drift.ToCheckResult(drift.CompareSnapshots(a, b, 10))
		if result.Name != "node_drift" {
			t.Errorf("Name = %q, want %q", result.Name, "node_drift")
		}
		if result.Status != checks.StatusFail {
			t.Errorf("Status = %q, want %q", result.Status, checks.StatusFail)
		}
		if result.Detail == "" {
			t.Error("Detail is empty")
		}
		if !strings.Contains(result.Detail, "1 fail") || !strings.Contains(result.Detail, "1 warn") {
			t.Errorf("Detail %q does not summarize fail/warn counts", result.Detail)
		}
	})
}