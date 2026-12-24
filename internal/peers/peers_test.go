package peers_test

import (
	"testing"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
	"github.com/heroncovelabs/subnet-doctor/internal/peers"
)

func TestEvaluatePeerHealth(t *testing.T) {
	tests := []struct {
		name       string
		health     peers.PeerHealth
		minPeers   int
		wantStatus checks.Status
		wantDetail string
	}{
		{
			name:       "healthy node above minimum",
			health:     peers.PeerHealth{Peers: 12, ShouldHavePeers: true, BestBlock: 100, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusPass,
			wantDetail: "peer count 12 meets minimum 5: peers=12 state=synced best=100 highest=100",
		},
		{
			name:       "peer count exactly at minimum",
			health:     peers.PeerHealth{Peers: 5, ShouldHavePeers: true, BestBlock: 100, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusPass,
			wantDetail: "peer count 5 meets minimum 5: peers=5 state=synced best=100 highest=100",
		},
		{
			name:       "peer count one below minimum",
			health:     peers.PeerHealth{Peers: 4, ShouldHavePeers: true, BestBlock: 100, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusWarn,
			wantDetail: "peer count 4 is below minimum 5: peers=4 state=synced best=100 highest=100",
		},
		{
			name:       "low peers warn even when peers are not expected",
			health:     peers.PeerHealth{Peers: 1, BestBlock: 100, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusWarn,
			wantDetail: "peer count 1 is below minimum 5: peers=1 state=synced best=100 highest=100",
		},
		{
			name:       "no peers when peers are expected",
			health:     peers.PeerHealth{ShouldHavePeers: true, BestBlock: 100, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusFail,
			wantDetail: "node has no peers: peers=0 state=synced best=100 highest=100",
		},
		{
			name:       "no peers when expected fails despite zero minimum",
			health:     peers.PeerHealth{ShouldHavePeers: true},
			minPeers:   0,
			wantStatus: checks.StatusFail,
			wantDetail: "node has no peers: peers=0 state=synced best=0 highest=0",
		},
		{
			name:       "no peers when not expected warns below minimum",
			health:     peers.PeerHealth{},
			minPeers:   1,
			wantStatus: checks.StatusWarn,
			wantDetail: "peer count 0 is below minimum 1: peers=0 state=synced best=0 highest=0",
		},
		{
			name:       "no peers when not expected passes with zero minimum",
			health:     peers.PeerHealth{},
			minPeers:   0,
			wantStatus: checks.StatusPass,
			wantDetail: "peer count 0 meets minimum 0: peers=0 state=synced best=0 highest=0",
		},
		{
			name:       "syncing fails despite enough peers",
			health:     peers.PeerHealth{Peers: 12, IsSyncing: true, ShouldHavePeers: true, BestBlock: 90, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusFail,
			wantDetail: "node is syncing: peers=12 state=syncing best=90 highest=100 behind=10",
		},
		{
			name:       "syncing takes precedence over low peers",
			health:     peers.PeerHealth{Peers: 1, IsSyncing: true, BestBlock: 90, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusFail,
			wantDetail: "node is syncing: peers=1 state=syncing best=90 highest=100 behind=10",
		},
		{
			name:       "syncing takes precedence over missing peers",
			health:     peers.PeerHealth{IsSyncing: true, ShouldHavePeers: true, BestBlock: 90, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusFail,
			wantDetail: "node is syncing: peers=0 state=syncing best=90 highest=100 behind=10",
		},
		{
			name:       "block gap alone does not change status",
			health:     peers.PeerHealth{Peers: 8, ShouldHavePeers: true, BestBlock: 90, HighestBlock: 100},
			minPeers:   5,
			wantStatus: checks.StatusPass,
			wantDetail: "peer count 8 meets minimum 5: peers=8 state=synced best=90 highest=100 behind=10",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := peers.EvaluatePeerHealth(tt.health, tt.minPeers)
			want := checks.Result{Name: "peer_health", Status: tt.wantStatus, Detail: tt.wantDetail}
			if got != want {
				t.Fatalf("EvaluatePeerHealth(%+v, %d) = %+v, want %+v", tt.health, tt.minPeers, got, want)
			}
		})
	}
}

func TestFormatPeerSummary(t *testing.T) {
	tests := []struct {
		name   string
		health peers.PeerHealth
		want   string
	}{
		{
			name:   "zero value",
			health: peers.PeerHealth{},
			want:   "peers=0 state=synced best=0 highest=0",
		},
		{
			name:   "synced at highest block",
			health: peers.PeerHealth{Peers: 8, ShouldHavePeers: true, BestBlock: 100, HighestBlock: 100},
			want:   "peers=8 state=synced best=100 highest=100",
		},
		{
			name:   "syncing behind highest block",
			health: peers.PeerHealth{Peers: 3, IsSyncing: true, BestBlock: 75, HighestBlock: 100},
			want:   "peers=3 state=syncing best=75 highest=100 behind=25",
		},
		{
			name:   "best ahead of highest does not underflow",
			health: peers.PeerHealth{Peers: 3, BestBlock: 101, HighestBlock: 100},
			want:   "peers=3 state=synced best=101 highest=100",
		},
		{
			name:   "maximum block gap",
			health: peers.PeerHealth{Peers: 1, IsSyncing: true, HighestBlock: ^uint64(0)},
			want:   "peers=1 state=syncing best=0 highest=18446744073709551615 behind=18446744073709551615",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := peers.FormatPeerSummary(tt.health); got != tt.want {
				t.Fatalf("FormatPeerSummary(%+v) = %q, want %q", tt.health, got, tt.want)
			}
		})
	}
}
