package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/heroncovelabs/subnet-doctor/internal/bundle"
	"github.com/heroncovelabs/subnet-doctor/internal/checks"
	"github.com/heroncovelabs/subnet-doctor/internal/drift"
	"github.com/heroncovelabs/subnet-doctor/internal/epoch"
	"github.com/heroncovelabs/subnet-doctor/internal/runner"
)

const version = "0.1.0"

type cliReport struct {
	Version     string               `json:"version"`
	Endpoint    string               `json:"endpoint"`
	Results     []checks.Result      `json:"results"`
	EpochWindow *epoch.EpochWindow   `json:"epoch_window,omitempty"`
	Drift       []drift.DriftFinding `json:"drift_findings,omitempty"`
	Summary     reportSummary        `json:"summary"`
}

type reportSummary struct {
	Pass     int `json:"pass"`
	Warn     int `json:"warn"`
	Fail     int `json:"fail"`
	ExitCode int `json:"exit_code"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("subnet-doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)

	endpoint := fs.String("endpoint", "https://entrypoint-finney.opentensor.ai:443", "Finney RPC endpoint URL")
	timeout := fs.Duration("timeout", 5*time.Second, "Per-check execution timeout")
	noRPC := fs.Bool("no-rpc", false, "Skip live HTTP JSON-RPC probing (offline/static checks only)")
	asJSON := fs.Bool("json", false, "Emit structured JSON output")
	asBundle := fs.Bool("bundle", false, "Emit a redacted subnet-doctor-bundle/v1 JSON support bundle")
	showVersion := fs.Bool("version", false, "Print version and exit")

	netuid := fs.Uint64("netuid", 0, "Subnet netuid for epoch window calculation")
	tempo := fs.Uint64("tempo", 0, "Subnet tempo for epoch window calculation (requires --block)")
	currentBlock := fs.Uint64("block", 0, "Current block number for epoch window calculation")

	bestBlock := fs.Uint64("best-block", 0, "Best block number for finality lag check")
	finalizedBlock := fs.Uint64("finalized-block", 0, "Finalized block number for finality lag check")
	maxSafeLag := fs.Uint64("max-safe-lag", 12, "Maximum safe finality lag in blocks")

	compareA := fs.String("compare-a", "", "Path to first node snapshot JSON file for drift comparison")
	compareB := fs.String("compare-b", "", "Path to second node snapshot JSON file for drift comparison")
	maxBlockDelta := fs.Uint64("max-block-delta", 10, "Maximum allowed block delta between snapshots before warning")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *showVersion {
		fmt.Fprintf(stdout, "subnet-doctor v%s\n", version)
		return 0
	}

	flagsSet := map[string]bool{}
	fs.Visit(func(f *flag.Flag) {
		flagsSet[f.Name] = true
	})

	var checkFns []runner.CheckFunc
	checkFns = append(checkFns, func(_ context.Context) checks.Result {
		return checks.CheckEndpointURL(*endpoint)
	})

	if flagsSet["best-block"] || flagsSet["finalized-block"] {
		bb, fb, msl := *bestBlock, *finalizedBlock, *maxSafeLag
		checkFns = append(checkFns, func(_ context.Context) checks.Result {
			return epoch.CheckFinalityLag(bb, fb, msl)
		})
	}

	var epochWin *epoch.EpochWindow
	if flagsSet["block"] && flagsSet["tempo"] {
		w := epoch.ComputeEpochWindow(*currentBlock, *netuid, *tempo)
		epochWin = &w
		checkFns = append(checkFns, func(_ context.Context) checks.Result {
			return checks.Result{
				Name:   "epoch_window",
				Status: checks.StatusPass,
				Detail: fmt.Sprintf("netuid=%d epoch=%d block=%d (%d/%d, %d until next)",
					w.NetUID, w.EpochIndex, w.CurrentBlock, w.BlocksIntoEpoch, w.EpochLength, w.BlocksUntilNextEpoch),
			}
		})
	}

	var driftFindings []drift.DriftFinding
	if *compareA != "" || *compareB != "" {
		if *compareA == "" || *compareB == "" {
			fmt.Fprintln(stderr, "error: both --compare-a and --compare-b must be provided together")
			return 2
		}
		snapA, err := readSnapshot(*compareA)
		if err != nil {
			fmt.Fprintf(stderr, "error reading --compare-a: %v\n", err)
			return 2
		}
		snapB, err := readSnapshot(*compareB)
		if err != nil {
			fmt.Fprintf(stderr, "error reading --compare-b: %v\n", err)
			return 2
		}
		driftFindings = drift.CompareSnapshots(snapA, snapB, *maxBlockDelta)
		checkFns = append(checkFns, func(_ context.Context) checks.Result {
			return drift.ToCheckResult(driftFindings)
		})
	}

	r := runner.NewRunner(*timeout, checkFns...)
	results := r.Run(context.Background())

	if !*noRPC && isHTTPURL(*endpoint) {
		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		rpcResults := runner.ProbeJSONRPC(ctx, *endpoint)
		cancel()
		results = append(results, rpcResults...)
	}

	pass, warn, fail, exitCode := runner.Summary(results)

	if *asBundle {
		meta := map[string]any{
			"version":   version,
			"pass":      pass,
			"warn":      warn,
			"fail":      fail,
			"exit_code": exitCode,
		}
		if epochWin != nil {
			meta["epoch_window"] = epochWin
		}
		if len(driftFindings) > 0 {
			meta["drift_findings"] = driftFindings
		}
		payload, err := bundle.BuildBundle(*endpoint, results, meta)
		if err != nil {
			fmt.Fprintf(stderr, "error building support bundle: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(payload))
		return exitCode
	}

	if *asJSON {
		rep := cliReport{
			Version:     version,
			Endpoint:    bundle.RedactString(*endpoint),
			Results:     results,
			EpochWindow: epochWin,
			Drift:       driftFindings,
			Summary: reportSummary{
				Pass:     pass,
				Warn:     warn,
				Fail:     fail,
				ExitCode: exitCode,
			},
		}
		out, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "error encoding JSON output: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(out))
		return exitCode
	}

	fmt.Fprint(stdout, runner.FormatTable(results))
	fmt.Fprintf(stdout, "\nSummary: %d pass, %d warn, %d fail\n", pass, warn, fail)
	return exitCode
}

func isHTTPURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func readSnapshot(path string) (drift.NodeSnapshot, error) {
	var snap drift.NodeSnapshot
	raw, err := os.ReadFile(path)
	if err != nil {
		return snap, err
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		return snap, err
	}
	return snap, nil
}
