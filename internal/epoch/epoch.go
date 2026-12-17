// Package epoch computes Bittensor epoch windows and finality safety checks.
package epoch

import (
	"fmt"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

// MEVMortalEraBlocks is the number of blocks in the MEV mortal-era window,
// after which mortal transactions may expire before finalization.
const MEVMortalEraBlocks uint64 = 8

// EpochWindow describes the epoch containing a given block for a subnet.
type EpochWindow struct {
	NetUID               uint64 `json:"netuid"`
	Tempo                uint64 `json:"tempo"`
	EpochLength          uint64 `json:"epoch_length"`
	EpochIndex           uint64 `json:"epoch_index"`
	CurrentBlock         uint64 `json:"current_block"`
	EpochStartBlock      uint64 `json:"epoch_start_block"`
	EpochEndBlock        uint64 `json:"epoch_end_block"`
	NextEpochBlock       uint64 `json:"next_epoch_block"`
	BlocksIntoEpoch      uint64 `json:"blocks_into_epoch"`
	BlocksUntilNextEpoch uint64 `json:"blocks_until_next_epoch"`
	AtEpochBoundary      bool   `json:"at_epoch_boundary"`
}

// ComputeEpochWindow returns the epoch window for currentBlock on the subnet
// identified by netuid with the given tempo. Epoch length is tempo+1, and a
// block b is an epoch boundary when (b+netuid)%epochLength == 0.
func ComputeEpochWindow(currentBlock, netuid, tempo uint64) EpochWindow {
	length := tempo + 1
	if tempo == ^uint64(0) {
		length = ^uint64(0)
	}

	offset := addMod(currentBlock, netuid, length)
	blocksUntilNext := length - offset

	epochStart := uint64(0)
	if offset <= currentBlock {
		epochStart = currentBlock - offset
	}

	return EpochWindow{
		NetUID:               netuid,
		Tempo:                tempo,
		EpochLength:          length,
		EpochIndex:           epochIndex(currentBlock, netuid, length),
		CurrentBlock:         currentBlock,
		EpochStartBlock:      epochStart,
		EpochEndBlock:        addSaturating(currentBlock, blocksUntilNext-1),
		NextEpochBlock:       addSaturating(currentBlock, blocksUntilNext),
		BlocksIntoEpoch:      currentBlock - epochStart,
		BlocksUntilNextEpoch: blocksUntilNext,
		AtEpochBoundary:      offset == 0,
	}
}

// CheckFinalityLag evaluates how far finalization trails the best block and
// reports whether the lag risks mortal transactions expiring.
func CheckFinalityLag(bestBlock, finalizedBlock, maxSafeLag uint64) checks.Result {
	if finalizedBlock > bestBlock {
		return checks.Result{
			Name:   "finality_lag",
			Status: checks.StatusFail,
			Detail: fmt.Sprintf("finalized block %d is ahead of best block %d", finalizedBlock, bestBlock),
		}
	}

	lag := bestBlock - finalizedBlock
	mevRisk := lag > MEVMortalEraBlocks

	switch {
	case lag > maxSafeLag && mevRisk:
		return checks.Result{
			Name:   "finality_lag",
			Status: checks.StatusFail,
			Detail: fmt.Sprintf("unhealthy finality lag: %d blocks exceeds maximum safe lag %d and the MEV mortal-era window of %d blocks; commit-reveal transactions may expire before finalization", lag, maxSafeLag, MEVMortalEraBlocks),
		}
	case lag > maxSafeLag:
		return checks.Result{
			Name:   "finality_lag",
			Status: checks.StatusFail,
			Detail: fmt.Sprintf("unhealthy finality lag: %d blocks exceeds maximum safe lag %d", lag, maxSafeLag),
		}
	case mevRisk:
		return checks.Result{
			Name:   "finality_lag",
			Status: checks.StatusWarn,
			Detail: fmt.Sprintf("finality lag %d blocks exceeds the MEV mortal-era window of %d blocks; commit-reveal transactions may expire before finalization", lag, MEVMortalEraBlocks),
		}
	default:
		return checks.Result{
			Name:   "finality_lag",
			Status: checks.StatusPass,
			Detail: fmt.Sprintf("finality lag %d blocks is within maximum safe lag %d", lag, maxSafeLag),
		}
	}
}

// addMod returns (a+b) mod m without overflowing. m must be greater than zero.
func addMod(a, b, m uint64) uint64 {
	a %= m
	b %= m
	if a >= m-b {
		return a - (m - b)
	}
	return a + b
}

// addSaturating returns a+b, or the maximum uint64 value on overflow.
func addSaturating(a, b uint64) uint64 {
	sum := a + b
	if sum < a {
		return ^uint64(0)
	}
	return sum
}

// epochIndex returns floor((block+netuid)/length), saturating on overflow.
func epochIndex(block, netuid, length uint64) uint64 {
	q1 := block / length
	r1 := block % length
	q2 := netuid / length
	r2 := netuid % length

	index := addSaturating(q1, q2)
	if r1 >= length-r2 {
		index = addSaturating(index, 1)
	}
	return index
}