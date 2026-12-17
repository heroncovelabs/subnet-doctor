package checks

import "testing"

func TestCheckEndpointURL(t *testing.T) {
	if r := CheckEndpointURL("wss://entrypoint-finney.opentensor.ai:443"); r.Status != StatusPass {
		t.Fatalf("expected pass for wss, got %+v", r)
	}
	if r := CheckEndpointURL("ws://127.0.0.1:9944"); r.Status != StatusWarn {
		t.Fatalf("expected warn for ws, got %+v", r)
	}
	if r := CheckEndpointURL("ftp://example.com"); r.Status != StatusFail {
		t.Fatalf("expected fail for ftp, got %+v", r)
	}
	if r := CheckEndpointURL("   "); r.Status != StatusFail {
		t.Fatalf("expected fail for empty, got %+v", r)
	}
}
