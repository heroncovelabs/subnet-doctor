package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

const (
	rpcTimeout = 2 * time.Second
	maxRPCBody = 1 << 20
)

var rpcMethods = []string{"system_health", "state_getRuntimeVersion"}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

type systemHealthResult struct {
	IsSyncing       bool `json:"isSyncing"`
	Peers           int  `json:"peers"`
	ShouldHavePeers bool `json:"shouldHavePeers"`
}

func ProbeJSONRPC(ctx context.Context, endpointURL string) []checks.Result {
	results := make([]checks.Result, len(rpcMethods))
	for i, method := range rpcMethods {
		results[i].Name = method
	}

	endpoint, ok := normalizeEndpoint(endpointURL)
	if !ok {
		for i := range results {
			results[i].Status = checks.StatusFail
			results[i].Detail = "invalid endpoint URL"
		}
		return results
	}
	if ctx == nil {
		ctx = context.Background()
	}

	// Bound the whole probe, not just each request, so two slow methods cannot
	// multiply the strict timeout.
	probeCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	client := &http.Client{Timeout: rpcTimeout}
	for i, method := range rpcMethods {
		results[i] = probeMethod(probeCtx, client, endpoint, method)
	}
	return results
}

func normalizeEndpoint(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	parsed.Scheme = scheme
	return parsed.String(), true
}

func probeMethod(ctx context.Context, client *http.Client, endpoint, method string) checks.Result {
	fail := func(detail string) checks.Result {
		return checks.Result{Name: method, Status: checks.StatusFail, Detail: detail}
	}

	payload, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  method,
		Params:  []any{},
	})
	if err != nil {
		return fail("failed to encode request")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fail("request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "subnet-doctor")

	resp, err := client.Do(req)
	if err != nil {
		return fail(classifyRPCError(ctx, err))
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fail(fmt.Sprintf("unexpected HTTP status %d", resp.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRPCBody))
	if err != nil {
		return fail(classifyRPCError(ctx, err))
	}

	var decoded rpcResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return fail("invalid JSON response")
	}
	if decoded.Error != nil {
		return fail(fmt.Sprintf("JSON-RPC error (code %d)", decoded.Error.Code))
	}
	if len(bytes.TrimSpace(decoded.Result)) == 0 {
		return fail("empty JSON-RPC result")
	}

	switch method {
	case "system_health":
		return checkSystemHealth(method, decoded.Result)
	case "state_getRuntimeVersion":
		return checkRuntimeVersion(method, decoded.Result)
	default:
		return fail("unsupported method")
	}
}

func classifyRPCError(ctx context.Context, err error) string {
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return "request canceled: context canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "request timed out: context deadline exceeded"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "request timed out: context deadline exceeded"
	}
	return "request failed"
}

func checkSystemHealth(method string, raw json.RawMessage) checks.Result {
	var health *systemHealthResult
	if err := json.Unmarshal(raw, &health); err != nil || health == nil {
		return checks.Result{Name: method, Status: checks.StatusFail, Detail: "invalid system_health result"}
	}
	if health.IsSyncing {
		return checks.Result{Name: method, Status: checks.StatusFail, Detail: "node is syncing"}
	}
	if health.ShouldHavePeers && health.Peers == 0 {
		return checks.Result{Name: method, Status: checks.StatusFail, Detail: "node has no peers"}
	}
	return checks.Result{
		Name:   method,
		Status: checks.StatusPass,
		Detail: fmt.Sprintf("node is synced with %d peers", health.Peers),
	}
}

func checkRuntimeVersion(method string, raw json.RawMessage) checks.Result {
	var version map[string]json.RawMessage
	if err := json.Unmarshal(raw, &version); err != nil || version == nil {
		return checks.Result{Name: method, Status: checks.StatusFail, Detail: "invalid runtime version result"}
	}
	return checks.Result{
		Name:   method,
		Status: checks.StatusPass,
		Detail: "runtime version retrieved",
	}
}