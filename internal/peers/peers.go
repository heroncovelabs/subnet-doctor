// Package peers evaluates node peer connectivity and sync health.
package peers

import (
	"fmt"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

// PeerHealth is a point-in-time view of a node's peer count and sync progress.
type PeerHealth struct {
	Peers           int
	IsSyncing       bool
	ShouldHavePeers bool
	BestBlock       uint64
	HighestBlock    uint64
}

// EvaluatePeerHealth classifies peer health. A syncing node, or one without
// peers that should have them, fails; a node with fewer than minPeers peers
// warns; any other node passes. Failures take precedence over warnings.
func EvaluatePeerHealth(h PeerHealth, minPeers int) checks.Result {
	result := checks.Result{Name: "peer_health"}
	summary := FormatPeerSummary(h)

	switch {
	case h.IsSyncing:
		result.Status = checks.StatusFail
		result.Detail = fmt.Sprintf("node is syncing: %s", summary)
	case h.ShouldHavePeers && h.Peers == 0:
		result.Status = checks.StatusFail
		result.Detail = fmt.Sprintf("node has no peers: %s", summary)
	case h.Peers < minPeers:
		result.Status = checks.StatusWarn
		result.Detail = fmt.Sprintf("peer count %d is below minimum %d: %s", h.Peers, minPeers, summary)
	default:
		result.Status = checks.StatusPass
		result.Detail = fmt.Sprintf("peer count %d meets minimum %d: %s", h.Peers, minPeers, summary)
	}
	return result
}

// FormatPeerSummary returns a single-line description of peer count, sync state,
// and block progress. The number of blocks behind is included only when the
// highest known block is ahead of the best block.
func FormatPeerSummary(h PeerHealth) string {
	state := "synced"
	if h.IsSyncing {
		state = "syncing"
	}

	summary := fmt.Sprintf("peers=%d state=%s best=%d highest=%d", h.Peers, state, h.BestBlock, h.HighestBlock)
	if h.HighestBlock > h.BestBlock {
		summary += fmt.Sprintf(" behind=%d", h.HighestBlock-h.BestBlock)
	}
	return summary
}
