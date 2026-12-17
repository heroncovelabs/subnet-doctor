package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/heroncovelabs/subnet-doctor/internal/bundle"
	"github.com/heroncovelabs/subnet-doctor/internal/drift"
)

func TestVersionFlag(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"--version"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr=%q)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "subnet-doctor v"+version) {
		t.Fatalf("unexpected version output: %q", out.String())
	}
}

func TestOfflineTableAndEpochAndFinality(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{
		"--endpoint", "wss://entrypoint-finney.opentensor.ai:443",
		"--no-rpc",
		"--netuid", "76",
		"--tempo", "360",
		"--block", "5000000",
		"--best-block", "5000000",
		"--finalized-block", "4999996",
		"--max-safe-lag", "12",
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (out=%q err=%q)", code, out.String(), errBuf.String())
	}
	text := out.String()
	for _, want := range []string{"NAME", "endpoint_url", "finality_lag", "epoch_window", "3 pass, 0 warn, 0 fail"} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected output to contain %q, got:\n%s", want, text)
		}
	}
}

func TestBundleRedactsEndpointCredentials(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{
		"--endpoint", "https://operator:supersecretpass@rpc.example.com:443",
		"--no-rpc",
		"--bundle",
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (err=%q)", code, errBuf.String())
	}
	if strings.Contains(out.String(), "supersecretpass") {
		t.Fatalf("secret leaked in bundle output: %s", out.String())
	}
	var b bundle.SupportBundle
	if err := json.Unmarshal(out.Bytes(), &b); err != nil {
		t.Fatalf("invalid bundle JSON: %v", err)
	}
	if b.SchemaVersion != "subnet-doctor-bundle/v1" {
		t.Fatalf("unexpected schema_version: %q", b.SchemaVersion)
	}
	if !strings.Contains(b.Endpoint, "[REDACTED]") {
		t.Fatalf("expected redacted endpoint, got %q", b.Endpoint)
	}
}

func TestDriftComparisonPassAndFail(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.json")
	pathB := filepath.Join(dir, "b.json")

	snapA := drift.NodeSnapshot{
		Name: "node-a", Chain: "finney", SpecVersion: 210, RuntimeVersion: 1,
		GenesisHash: "0xabc", BestBlock: 1000, FinalizedBlock: 998, Peers: 20,
	}
	snapB := drift.NodeSnapshot{
		Name: "node-b", Chain: "finney", SpecVersion: 211, RuntimeVersion: 1,
		GenesisHash: "0xabc", BestBlock: 1001, FinalizedBlock: 998, Peers: 18,
	}
	rawA, _ := json.Marshal(snapA)
	rawB, _ := json.Marshal(snapB)
	if err := os.WriteFile(pathA, rawA, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, rawB, 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{
		"--endpoint", "wss://entrypoint-finney.opentensor.ai:443",
		"--no-rpc",
		"--compare-a", pathA,
		"--compare-b", pathB,
		"--json",
	}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("expected exit 1 on spec_version drift, got %d (out=%s)", code, out.String())
	}
	var rep cliReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid JSON report: %v", err)
	}
	if len(rep.Drift) != 1 || rep.Drift[0].Field != "spec_version" {
		t.Fatalf("unexpected drift findings: %+v", rep.Drift)
	}
}

func TestLiveJSONRPCProbeAgainstMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "system_health":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"isSyncing":false,"peers":14,"shouldHavePeers":true}}`))
		case "state_getRuntimeVersion":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"specName":"node-subtensor","specVersion":251}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := run([]string{"--endpoint", srv.URL, "--json"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0 from healthy mock RPC, got %d (out=%s err=%s)", code, out.String(), errBuf.String())
	}
	var rep cliReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	// Plaintext http:// mock URL produces 1 warn on endpoint_url + 2 passes for RPC probes.
	if rep.Summary.Pass != 2 || rep.Summary.Warn != 1 || rep.Summary.Fail != 0 {
		t.Fatalf("expected 2 pass + 1 warn (http endpoint) + 0 fail, got %+v", rep.Summary)
	}
}
