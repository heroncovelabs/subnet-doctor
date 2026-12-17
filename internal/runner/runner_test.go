package runner_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
	"github.com/heroncovelabs/subnet-doctor/internal/runner"
)

func TestSubnetDoctorRunnerOrdering(t *testing.T) {
	newCheck := func(name string, work time.Duration) runner.CheckFunc {
		return func(ctx context.Context) checks.Result {
			time.Sleep(work)
			return checks.Result{Name: name, Status: checks.StatusPass, Detail: name + " finished"}
		}
	}

	r := runner.Runner{
		Timeout: time.Second,
		Checks: []runner.CheckFunc{
			newCheck("slow-check", 40*time.Millisecond),
			newCheck("fast-check", 5*time.Millisecond),
			newCheck("medium-check", 20*time.Millisecond),
		},
	}

	got := r.Run(context.Background())
	wantNames := []string{"slow-check", "fast-check", "medium-check"}
	if len(got) != len(wantNames) {
		t.Fatalf("Run returned %d results, want %d: %+v", len(got), len(wantNames), got)
	}
	for i, want := range wantNames {
		if got[i].Name != want {
			t.Fatalf("result %d name = %q, want %q (completion order leaked into output)", i, got[i].Name, want)
		}
	}
}

func TestSubnetDoctorRunnerTimeout(t *testing.T) {
	t.Run("cooperative", func(t *testing.T) {
		cooperative := func(ctx context.Context) checks.Result {
			<-ctx.Done()
			return checks.Result{Name: "cooperative", Status: checks.StatusFail, Detail: "context canceled"}
		}
		r := runner.Runner{
			Timeout: 30 * time.Millisecond,
			Checks:  []runner.CheckFunc{cooperative},
		}

		start := time.Now()
		got := r.Run(context.Background())
		elapsed := time.Since(start)

		if elapsed > 500*time.Millisecond {
			t.Fatalf("Run took %v with a 30ms timeout, want well under 1s", elapsed)
		}
		if len(got) != 1 {
			t.Fatalf("Run returned %d results, want 1: %+v", len(got), got)
		}
		if got[0].Status != checks.StatusFail {
			t.Fatalf("status = %q, want %q", got[0].Status, checks.StatusFail)
		}
	})

	t.Run("non-cooperative", func(t *testing.T) {
		stubborn := func(ctx context.Context) checks.Result {
			time.Sleep(500 * time.Millisecond)
			return checks.Result{Name: "stubborn", Status: checks.StatusPass, Detail: "ignored context"}
		}
		r := runner.Runner{
			Timeout: 20 * time.Millisecond,
			Checks:  []runner.CheckFunc{stubborn},
		}

		start := time.Now()
		got := r.Run(context.Background())
		elapsed := time.Since(start)

		if elapsed >= 450*time.Millisecond {
			t.Fatalf("Run blocked for %v on a non-cooperative check, want well under 500ms", elapsed)
		}
		if len(got) != 1 {
			t.Fatalf("Run returned %d results, want 1: %+v", len(got), got)
		}
		if got[0].Status != checks.StatusFail {
			t.Fatalf("status = %q, want %q", got[0].Status, checks.StatusFail)
		}
	})
}

func TestSubnetDoctorSummary(t *testing.T) {
	pass := checks.Result{Name: "p", Status: checks.StatusPass, Detail: "ok"}
	warn := checks.Result{Name: "w", Status: checks.StatusWarn, Detail: "degraded"}
	fail := checks.Result{Name: "f", Status: checks.StatusFail, Detail: "broken"}

	assertSummary := func(t *testing.T, results []checks.Result, wantPass, wantWarn, wantFail, wantExit int) {
		t.Helper()
		gotPass, gotWarn, gotFail, gotExit := runner.Summary(results)
		if gotPass != wantPass || gotWarn != wantWarn || gotFail != wantFail || gotExit != wantExit {
			t.Fatalf("Summary(%d results) = (pass=%d, warn=%d, fail=%d, exit=%d), want (pass=%d, warn=%d, fail=%d, exit=%d)",
				len(results), gotPass, gotWarn, gotFail, gotExit, wantPass, wantWarn, wantFail, wantExit)
		}
	}

	assertSummary(t, []checks.Result{pass, warn}, 1, 1, 0, 0)
	assertSummary(t, []checks.Result{pass, warn, fail}, 1, 1, 1, 1)
	assertSummary(t, nil, 0, 0, 0, 0)
}

func TestSubnetDoctorFormatTable(t *testing.T) {
	results := []checks.Result{
		{Name: "alpha-node", Status: checks.StatusPass, Detail: "alpha detail marker"},
		{Name: "beta-node", Status: checks.StatusWarn, Detail: "beta detail marker"},
		{Name: "gamma-node", Status: checks.StatusFail, Detail: "gamma detail marker"},
	}

	out := runner.FormatTable(results)

	for _, header := range []string{"NAME", "STATUS", "DETAIL"} {
		if !sdContainsFold(out, header) {
			t.Errorf("table missing header token %q:\n%s", header, out)
		}
	}
	for _, r := range results {
		if !strings.Contains(out, r.Name) {
			t.Errorf("table missing name %q:\n%s", r.Name, out)
		}
		if !sdContainsFold(out, string(r.Status)) {
			t.Errorf("table missing status %q:\n%s", r.Status, out)
		}
		if !strings.Contains(out, r.Detail) {
			t.Errorf("table missing detail %q:\n%s", r.Detail, out)
		}
	}

	alphaIdx := strings.Index(out, "alpha-node")
	betaIdx := strings.Index(out, "beta-node")
	gammaIdx := strings.Index(out, "gamma-node")
	if alphaIdx < 0 || betaIdx < 0 || gammaIdx < 0 || !(alphaIdx < betaIdx && betaIdx < gammaIdx) {
		t.Fatalf("rows out of order: alpha=%d beta=%d gamma=%d\n%s", alphaIdx, betaIdx, gammaIdx, out)
	}
}

func TestSubnetDoctorProbeHealthy(t *testing.T) {
	srv := sdRPCServer(t, func(method string) string {
		switch method {
		case "system_health":
			return `{"jsonrpc":"2.0","id":1,"result":{"isSyncing":false,"peers":8,"shouldHavePeers":true}}`
		case "state_getRuntimeVersion":
			return `{"jsonrpc":"2.0","id":1,"result":{"specName":"test","specVersion":42}}`
		default:
			return `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"unknown method"}}`
		}
	})
	defer srv.Close()

	got := runner.ProbeJSONRPC(context.Background(), srv.URL)
	if len(got) != 2 {
		t.Fatalf("ProbeJSONRPC returned %d results, want 2: %+v", len(got), got)
	}
	wantNames := []string{"system_health", "state_getRuntimeVersion"}
	for i, want := range wantNames {
		if got[i].Name != want {
			t.Errorf("result %d name = %q, want %q", i, got[i].Name, want)
		}
		if got[i].Status != checks.StatusPass {
			t.Errorf("result %d (%s) status = %q, want %q (detail: %s)", i, got[i].Name, got[i].Status, checks.StatusPass, got[i].Detail)
		}
	}
}

func TestSubnetDoctorProbeUnhealthy(t *testing.T) {
	srv := sdRPCServer(t, func(method string) string {
		switch method {
		case "system_health":
			return `{"jsonrpc":"2.0","id":1,"result":{"isSyncing":true,"peers":0,"shouldHavePeers":true}}`
		case "state_getRuntimeVersion":
			return `{"jsonrpc":"2.0","id":1,"result":{"specName":"test","specVersion":42}}`
		default:
			return `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"unknown method"}}`
		}
	})
	defer srv.Close()

	got := runner.ProbeJSONRPC(context.Background(), srv.URL)
	if len(got) != 2 {
		t.Fatalf("ProbeJSONRPC returned %d results, want 2: %+v", len(got), got)
	}
	if got[0].Status != checks.StatusFail {
		t.Errorf("system_health status = %q, want %q (detail: %s)", got[0].Status, checks.StatusFail, got[0].Detail)
	}
	if got[1].Status != checks.StatusPass {
		t.Errorf("state_getRuntimeVersion status = %q, want %q (detail: %s)", got[1].Status, checks.StatusPass, got[1].Detail)
	}
}

func TestSubnetDoctorProbeError(t *testing.T) {
	srv := sdRPCServer(t, func(method string) string {
		return `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"nope"}}`
	})
	defer srv.Close()

	got := runner.ProbeJSONRPC(context.Background(), srv.URL)
	sdAssertBothFail(t, got)
}

func TestSubnetDoctorProbeTimeout(t *testing.T) {
	t.Run("context deadline", func(t *testing.T) {
		srv := sdRPCServer(t, func(method string) string {
			time.Sleep(400 * time.Millisecond)
			return `{"jsonrpc":"2.0","id":1,"result":{}}`
		})
		defer srv.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()

		start := time.Now()
		got := runner.ProbeJSONRPC(ctx, srv.URL)
		elapsed := time.Since(start)

		if elapsed >= 350*time.Millisecond {
			t.Fatalf("ProbeJSONRPC took %v with a 40ms deadline, want < 350ms", elapsed)
		}
		sdAssertBothFail(t, got)
	})

	t.Run("malformed response", func(t *testing.T) {
		srv := sdRPCServer(t, func(method string) string {
			return `{this is not valid json`
		})
		defer srv.Close()

		got := runner.ProbeJSONRPC(context.Background(), srv.URL)
		sdAssertBothFail(t, got)
	})
}

func sdRPCServer(t *testing.T, respond func(method string) string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("failed to decode JSON-RPC request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(respond(req.Method)))
	}))
}

func sdAssertBothFail(t *testing.T, got []checks.Result) {
	t.Helper()
	if len(got) != 2 {
		t.Fatalf("ProbeJSONRPC returned %d results, want 2: %+v", len(got), got)
	}
	for i, r := range got {
		if r.Status != checks.StatusFail {
			t.Errorf("result %d (%s) status = %q, want %q (detail: %s)", i, r.Name, r.Status, checks.StatusFail, r.Detail)
		}
	}
}

func sdContainsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}