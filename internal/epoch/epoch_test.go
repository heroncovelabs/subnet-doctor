package epoch_test

import (
	"strings"
	"testing"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
	"github.com/heroncovelabs/subnet-doctor/internal/epoch"
)

func TestEpochWindowTempoSchedule(t *testing.T) {
	tests := []struct {
		name   string
		block  uint64
		netuid uint64
		tempo  uint64
		want   epoch.EpochWindow
	}{
		{
			name:   "mid epoch",
			block:  25,
			netuid: 0,
			tempo:  9,
			want: epoch.EpochWindow{
				NetUID:               0,
				Tempo:                9,
				EpochLength:          10,
				EpochIndex:           2,
				CurrentBlock:         25,
				EpochStartBlock:      20,
				EpochEndBlock:        29,
				NextEpochBlock:       30,
				BlocksIntoEpoch:      5,
				BlocksUntilNextEpoch: 5,
				AtEpochBoundary:      false,
			},
		},
		{
			name:   "exact epoch boundary",
			block:  30,
			netuid: 0,
			tempo:  9,
			want: epoch.EpochWindow{
				NetUID:               0,
				Tempo:                9,
				EpochLength:          10,
				EpochIndex:           3,
				CurrentBlock:         30,
				EpochStartBlock:      30,
				EpochEndBlock:        39,
				NextEpochBlock:       40,
				BlocksIntoEpoch:      0,
				BlocksUntilNextEpoch: 10,
				AtEpochBoundary:      true,
			},
		},
		{
			name:   "netuid shifts window",
			block:  25,
			netuid: 3,
			tempo:  9,
			want: epoch.EpochWindow{
				NetUID:               3,
				Tempo:                9,
				EpochLength:          10,
				EpochIndex:           2,
				CurrentBlock:         25,
				EpochStartBlock:      17,
				EpochEndBlock:        26,
				NextEpochBlock:       27,
				BlocksIntoEpoch:      8,
				BlocksUntilNextEpoch: 2,
				AtEpochBoundary:      false,
			},
		},
		{
			name:   "tempo zero means every block",
			block:  7,
			netuid: 2,
			tempo:  0,
			want: epoch.EpochWindow{
				NetUID:               2,
				Tempo:                0,
				EpochLength:          1,
				EpochIndex:           9,
				CurrentBlock:         7,
				EpochStartBlock:      7,
				EpochEndBlock:        7,
				NextEpochBlock:       8,
				BlocksIntoEpoch:      0,
				BlocksUntilNextEpoch: 1,
				AtEpochBoundary:      true,
			},
		},
		{
			name:   "start clamps to zero",
			block:  5,
			netuid: 3,
			tempo:  10,
			want: epoch.EpochWindow{
				NetUID:               3,
				Tempo:                10,
				EpochLength:          11,
				EpochIndex:           0,
				CurrentBlock:         5,
				EpochStartBlock:      0,
				EpochEndBlock:        7,
				NextEpochBlock:       8,
				BlocksIntoEpoch:      5,
				BlocksUntilNextEpoch: 3,
				AtEpochBoundary:      false,
			},
		},
		{
			name:   "genesis with netuid offset",
			block:  0,
			netuid: 5,
			tempo:  10,
			want: epoch.EpochWindow{
				NetUID:               5,
				Tempo:                10,
				EpochLength:          11,
				EpochIndex:           0,
				CurrentBlock:         0,
				EpochStartBlock:      0,
				EpochEndBlock:        5,
				NextEpochBlock:       6,
				BlocksIntoEpoch:      0,
				BlocksUntilNextEpoch: 6,
				AtEpochBoundary:      false,
			},
		},
		{
			name:   "genesis zero tempo",
			block:  0,
			netuid: 0,
			tempo:  0,
			want: epoch.EpochWindow{
				NetUID:               0,
				Tempo:                0,
				EpochLength:          1,
				EpochIndex:           0,
				CurrentBlock:         0,
				EpochStartBlock:      0,
				EpochEndBlock:        0,
				NextEpochBlock:       1,
				BlocksIntoEpoch:      0,
				BlocksUntilNextEpoch: 1,
				AtEpochBoundary:      true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := epoch.ComputeEpochWindow(tt.block, tt.netuid, tt.tempo)
			if got != tt.want {
				t.Fatalf("ComputeEpochWindow(%d, %d, %d) = %+v, want %+v", tt.block, tt.netuid, tt.tempo, got, tt.want)
			}
		})
	}
}

func TestEpochWindowInvariants(t *testing.T) {
	tempos := []uint64{0, 1, 2, 9, 10, 360}
	for block := uint64(0); block <= 40; block++ {
		for netuid := uint64(0); netuid <= 6; netuid++ {
			for _, tempo := range tempos {
				w := epoch.ComputeEpochWindow(block, netuid, tempo)
				if w.EpochStartBlock > block || block > w.EpochEndBlock {
					t.Fatalf("block=%d netuid=%d tempo=%d: start=%d end=%d does not contain block", block, netuid, tempo, w.EpochStartBlock, w.EpochEndBlock)
				}
				if w.EpochStartBlock+w.BlocksIntoEpoch != block {
					t.Fatalf("block=%d netuid=%d tempo=%d: start=%d into=%d does not sum to block", block, netuid, tempo, w.EpochStartBlock, w.BlocksIntoEpoch)
				}
				if w.BlocksUntilNextEpoch < 1 {
					t.Fatalf("block=%d netuid=%d tempo=%d: until=%d, want >= 1", block, netuid, tempo, w.BlocksUntilNextEpoch)
				}
				if w.NextEpochBlock != block+w.BlocksUntilNextEpoch {
					t.Fatalf("block=%d netuid=%d tempo=%d: next=%d, want block+until=%d", block, netuid, tempo, w.NextEpochBlock, block+w.BlocksUntilNextEpoch)
				}
				if w.EpochEndBlock != w.NextEpochBlock-1 {
					t.Fatalf("block=%d netuid=%d tempo=%d: end=%d, want next-1=%d", block, netuid, tempo, w.EpochEndBlock, w.NextEpochBlock-1)
				}
				wantBoundary := (block+netuid)%(tempo+1) == 0
				if w.AtEpochBoundary != wantBoundary {
					t.Fatalf("block=%d netuid=%d tempo=%d: boundary=%t, want %t", block, netuid, tempo, w.AtEpochBoundary, wantBoundary)
				}
				wantIndex := (block + netuid) / (tempo + 1)
				if w.EpochIndex != wantIndex {
					t.Fatalf("block=%d netuid=%d tempo=%d: index=%d, want %d", block, netuid, tempo, w.EpochIndex, wantIndex)
				}
				if w.BlocksIntoEpoch != block-w.EpochStartBlock {
					t.Fatalf("block=%d netuid=%d tempo=%d: into=%d, want block-start=%d", block, netuid, tempo, w.BlocksIntoEpoch, block-w.EpochStartBlock)
				}
			}
		}
	}
}

func TestEpochWindowDeterministicAndSaturated(t *testing.T) {
	max := ^uint64(0)

	assertSame := func(block, netuid, tempo uint64) {
		t.Helper()
		first := epoch.ComputeEpochWindow(block, netuid, tempo)
		second := epoch.ComputeEpochWindow(block, netuid, tempo)
		if first != second {
			t.Fatalf("ComputeEpochWindow(%d, %d, %d) not deterministic:\nfirst:  %+v\nsecond: %+v", block, netuid, tempo, first, second)
		}
	}

	assertSame(max, max, max)
	assertSame(max, 0, max)
	assertSame(max, 1, 0)
	assertSame(0, max, max)
	assertSame(25, 0, 9)
}

func TestFinalityLagClassification(t *testing.T) {
	tests := []struct {
		name       string
		best       uint64
		finalized  uint64
		maxSafeLag uint64
		wantStatus checks.Status
		wantMEV    bool
		wantExpire bool
	}{
		{
			name:       "lag within mortal era",
			best:       100,
			finalized:  98,
			maxSafeLag: 10,
			wantStatus: checks.StatusPass,
		},
		{
			name:       "lag exactly mortal era window",
			best:       100,
			finalized:  92,
			maxSafeLag: 10,
			wantStatus: checks.StatusPass,
		},
		{
			name:       "lag beyond mortal era window",
			best:       100,
			finalized:  91,
			maxSafeLag: 10,
			wantStatus: checks.StatusWarn,
			wantMEV:    true,
			wantExpire: true,
		},
		{
			name:       "MEV risk despite generous max safe lag",
			best:       100,
			finalized:  91,
			maxSafeLag: 100,
			wantStatus: checks.StatusWarn,
			wantMEV:    true,
			wantExpire: true,
		},
		{
			name:       "lag exceeds max safe without MEV risk",
			best:       100,
			finalized:  95,
			maxSafeLag: 3,
			wantStatus: checks.StatusFail,
		},
		{
			name:       "lag exceeds both thresholds",
			best:       100,
			finalized:  80,
			maxSafeLag: 10,
			wantStatus: checks.StatusFail,
			wantMEV:    true,
		},
		{
			name:       "fully finalized",
			best:       100,
			finalized:  100,
			maxSafeLag: 0,
			wantStatus: checks.StatusPass,
		},
		{
			name:       "one block behind with zero tolerance",
			best:       101,
			finalized:  100,
			maxSafeLag: 0,
			wantStatus: checks.StatusFail,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := epoch.CheckFinalityLag(tt.best, tt.finalized, tt.maxSafeLag)
			if result.Name != "finality_lag" {
				t.Fatalf("result.Name = %q, want %q", result.Name, "finality_lag")
			}
			if result.Status != tt.wantStatus {
				t.Fatalf("result.Status = %q, want %q (detail: %s)", result.Status, tt.wantStatus, result.Detail)
			}
			if tt.wantMEV && !strings.Contains(result.Detail, "MEV") {
				t.Fatalf("detail %q does not mention MEV", result.Detail)
			}
			if tt.wantExpire && !strings.Contains(result.Detail, "expire") {
				t.Fatalf("detail %q does not mention expire", result.Detail)
			}
		})
	}
}

func TestFinalityLagRejectsInconsistentBlocks(t *testing.T) {
	result := epoch.CheckFinalityLag(100, 101, 10)
	if result.Status != checks.StatusFail {
		t.Fatalf("result.Status = %q, want %q (detail: %s)", result.Status, checks.StatusFail, result.Detail)
	}
	if !strings.Contains(result.Detail, "ahead") {
		t.Fatalf("detail %q does not mention finalized block being ahead", result.Detail)
	}
}