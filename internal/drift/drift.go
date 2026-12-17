// Package drift compares node snapshots and reports configuration drift.
package drift

import (
	"fmt"
	"sort"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

// NodeSnapshot is a point-in-time view of a node's chain identity and sync state.
type NodeSnapshot struct {
	Name           string `json:"name"`
	Chain          string `json:"chain"`
	SpecVersion    uint64 `json:"spec_version"`
	RuntimeVersion uint64 `json:"runtime_version"`
	GenesisHash    string `json:"genesis_hash"`
	BestBlock      uint64 `json:"best_block"`
	FinalizedBlock uint64 `json:"finalized_block"`
	Peers          int    `json:"peers"`
}

// DriftFinding describes a single difference between two node snapshots.
type DriftFinding struct {
	Field    string        `json:"field"`
	Severity checks.Status `json:"severity"`
	Left     string        `json:"left"`
	Right    string        `json:"right"`
	Message  string        `json:"message"`
}

// CompareSnapshots compares two node snapshots and returns findings sorted by
// field name. Identity fields (genesis hash, chain, spec version, runtime
// version) produce failures; sync progress differences beyond maxBlockDelta
// produce warnings. Name and peer count are intentionally ignored.
func CompareSnapshots(a, b NodeSnapshot, maxBlockDelta uint64) []DriftFinding {
	findings := make([]DriftFinding, 0, 6)

	if a.GenesisHash != b.GenesisHash {
		findings = append(findings, DriftFinding{
			Field:    "genesis_hash",
			Severity: checks.StatusFail,
			Left:     a.GenesisHash,
			Right:    b.GenesisHash,
			Message:  fmt.Sprintf("genesis hash differs: %s != %s", a.GenesisHash, b.GenesisHash),
		})
	}

	if a.Chain != b.Chain {
		findings = append(findings, DriftFinding{
			Field:    "chain",
			Severity: checks.StatusFail,
			Left:     a.Chain,
			Right:    b.Chain,
			Message:  fmt.Sprintf("chain differs: %s != %s", a.Chain, b.Chain),
		})
	}

	if a.SpecVersion != b.SpecVersion {
		findings = append(findings, DriftFinding{
			Field:    "spec_version",
			Severity: checks.StatusFail,
			Left:     fmt.Sprintf("%d", a.SpecVersion),
			Right:    fmt.Sprintf("%d", b.SpecVersion),
			Message:  fmt.Sprintf("spec version differs: %d != %d", a.SpecVersion, b.SpecVersion),
		})
	}

	if a.RuntimeVersion != b.RuntimeVersion {
		findings = append(findings, DriftFinding{
			Field:    "runtime_version",
			Severity: checks.StatusFail,
			Left:     fmt.Sprintf("%d", a.RuntimeVersion),
			Right:    fmt.Sprintf("%d", b.RuntimeVersion),
			Message:  fmt.Sprintf("runtime version differs: %d != %d", a.RuntimeVersion, b.RuntimeVersion),
		})
	}

	if delta := absDiff(a.BestBlock, b.BestBlock); delta > maxBlockDelta {
		findings = append(findings, DriftFinding{
			Field:    "best_block",
			Severity: checks.StatusWarn,
			Left:     fmt.Sprintf("%d", a.BestBlock),
			Right:    fmt.Sprintf("%d", b.BestBlock),
			Message:  fmt.Sprintf("best block differs by %d blocks, exceeding max delta %d", delta, maxBlockDelta),
		})
	}

	if delta := absDiff(a.FinalizedBlock, b.FinalizedBlock); delta > maxBlockDelta {
		findings = append(findings, DriftFinding{
			Field:    "finalized_block",
			Severity: checks.StatusWarn,
			Left:     fmt.Sprintf("%d", a.FinalizedBlock),
			Right:    fmt.Sprintf("%d", b.FinalizedBlock),
			Message:  fmt.Sprintf("finalized block differs by %d blocks, exceeding max delta %d", delta, maxBlockDelta),
		})
	}

	sort.Slice(findings, func(i, j int) bool {
		return findings[i].Field < findings[j].Field
	})

	return findings
}

// ToCheckResult summarizes drift findings as a single checks.Result.
func ToCheckResult(findings []DriftFinding) checks.Result {
	result := checks.Result{
		Name:   "node_drift",
		Status: checks.StatusPass,
		Detail: "no drift detected",
	}
	if len(findings) == 0 {
		return result
	}

	failCount := 0
	warnCount := 0
	for _, f := range findings {
		switch f.Severity {
		case checks.StatusFail:
			failCount++
		case checks.StatusWarn:
			warnCount++
		}
	}

	result.Detail = fmt.Sprintf("%d drift findings: %d fail, %d warn", len(findings), failCount, warnCount)
	if failCount > 0 {
		result.Status = checks.StatusFail
	} else {
		result.Status = checks.StatusWarn
	}
	return result
}

// absDiff returns |a-b| without unsigned underflow.
func absDiff(a, b uint64) uint64 {
	if a > b {
		return a - b
	}
	return b - a
}