package checks

import (
	"fmt"
	"net/url"
	"strings"
)

type Status string

const (
	StatusPass Status = "pass"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
)

type Result struct {
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
}

func CheckEndpointURL(raw string) Result {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Result{Name: "endpoint_url", Status: StatusFail, Detail: "endpoint URL is empty"}
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return Result{Name: "endpoint_url", Status: StatusFail, Detail: "endpoint URL is malformed"}
	}
	switch u.Scheme {
	case "wss", "https":
		return Result{Name: "endpoint_url", Status: StatusPass, Detail: fmt.Sprintf("secure endpoint %s://%s", u.Scheme, u.Host)}
	case "ws", "http":
		return Result{Name: "endpoint_url", Status: StatusWarn, Detail: fmt.Sprintf("unencrypted endpoint %s://%s", u.Scheme, u.Host)}
	default:
		return Result{Name: "endpoint_url", Status: StatusFail, Detail: fmt.Sprintf("unsupported scheme %q", u.Scheme)}
	}
}
