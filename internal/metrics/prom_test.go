package metrics_test

import (
	"strings"
	"testing"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
	"github.com/heroncovelabs/subnet-doctor/internal/metrics"
)

const (
	statusHeader = "# HELP subnet_doctor_check_status Whether a check reported the given status (1) or not (0).\n" +
		"# TYPE subnet_doctor_check_status gauge\n"
	countHeader = "# HELP subnet_doctor_checks Number of check results by status.\n" +
		"# TYPE subnet_doctor_checks gauge\n"
)

func assertOutput(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("unexpected output\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderPrometheusFullOutput(t *testing.T) {
	results := []checks.Result{
		{Name: "system_health", Status: checks.StatusFail, Detail: "secret detail"},
		{Name: "endpoint_url", Status: checks.StatusPass},
		{Name: "finality_lag", Status: checks.StatusWarn},
		{Name: "node_drift", Status: checks.StatusPass},
	}
	want := statusHeader +
		`subnet_doctor_check_status{name="endpoint_url",status="fail"} 0
subnet_doctor_check_status{name="endpoint_url",status="pass"} 1
subnet_doctor_check_status{name="endpoint_url",status="warn"} 0
subnet_doctor_check_status{name="finality_lag",status="fail"} 0
subnet_doctor_check_status{name="finality_lag",status="pass"} 0
subnet_doctor_check_status{name="finality_lag",status="warn"} 1
subnet_doctor_check_status{name="node_drift",status="fail"} 0
subnet_doctor_check_status{name="node_drift",status="pass"} 1
subnet_doctor_check_status{name="node_drift",status="warn"} 0
subnet_doctor_check_status{name="system_health",status="fail"} 1
subnet_doctor_check_status{name="system_health",status="pass"} 0
subnet_doctor_check_status{name="system_health",status="warn"} 0
` + countHeader +
		`subnet_doctor_checks{status="fail"} 1
subnet_doctor_checks{status="pass"} 2
subnet_doctor_checks{status="warn"} 1
`
	assertOutput(t, metrics.RenderPrometheus(results, nil), want)
}

func TestRenderPrometheusEmptyResults(t *testing.T) {
	want := statusHeader + countHeader +
		`subnet_doctor_checks{status="fail"} 0
subnet_doctor_checks{status="pass"} 0
subnet_doctor_checks{status="warn"} 0
`
	assertOutput(t, metrics.RenderPrometheus(nil, nil), want)
	assertOutput(t, metrics.RenderPrometheus([]checks.Result{}, map[string]string{}), want)
}

func TestRenderPrometheusSortsLabelKeys(t *testing.T) {
	results := []checks.Result{{Name: "c", Status: checks.StatusPass}}
	labels := map[string]string{"zone": "z", "chain": "finney", "Region": "eu", "_x1": "u", "owner": ""}
	want := statusHeader +
		`subnet_doctor_check_status{Region="eu",_x1="u",chain="finney",name="c",owner="",status="fail",zone="z"} 0
subnet_doctor_check_status{Region="eu",_x1="u",chain="finney",name="c",owner="",status="pass",zone="z"} 1
subnet_doctor_check_status{Region="eu",_x1="u",chain="finney",name="c",owner="",status="warn",zone="z"} 0
` + countHeader +
		`subnet_doctor_checks{Region="eu",_x1="u",chain="finney",owner="",status="fail",zone="z"} 0
subnet_doctor_checks{Region="eu",_x1="u",chain="finney",owner="",status="pass",zone="z"} 1
subnet_doctor_checks{Region="eu",_x1="u",chain="finney",owner="",status="warn",zone="z"} 0
`
	assertOutput(t, metrics.RenderPrometheus(results, labels), want)
}

func TestRenderPrometheusEscapesLabelValues(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"backslash", `a\b`, `a\\b`},
		{"quote", `a"b`, `a\"b`},
		{"newline", "a\nb", `a\nb`},
		{"literal backslash n", `a\nb`, `a\\nb`},
		{"combined", "\\\"\n", `\\\"\n`},
		{"tab and unicode unchanged", "a\tτ{},=", "a\tτ{},="},
		{"invalid utf-8 replaced", "a\xffb", "a\uFFFDb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := []checks.Result{{Name: tt.value, Status: checks.Status(tt.value)}}
			got := metrics.RenderPrometheus(results, map[string]string{"extra": tt.value})
			for _, want := range []string{
				`subnet_doctor_check_status{extra="` + tt.want + `",name="` + tt.want + `",status="` + tt.want + `"} 1` + "\n",
				`subnet_doctor_checks{extra="` + tt.want + `",status="` + tt.want + `"} 1` + "\n",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("output missing %q:\n%s", want, got)
				}
			}
		})
	}
}

func TestRenderPrometheusOmitsUnusableLabelNames(t *testing.T) {
	results := []checks.Result{{Name: "c", Status: checks.StatusPass}}
	labels := map[string]string{
		"":          "empty",
		"1st":       "leading digit",
		"node-id":   "hyphen",
		"a\nb":      "newline",
		"é":         "non-ascii",
		"__name__":  "reserved prefix",
		"name":      "collides",
		"status":    "collides",
		"validName": "kept",
	}
	want := metrics.RenderPrometheus(results, map[string]string{"validName": "kept"})
	assertOutput(t, metrics.RenderPrometheus(results, labels), want)
	if !strings.Contains(want, `{name="c",status="pass",validName="kept"} 1`) {
		t.Fatalf("valid label missing:\n%s", want)
	}
}

func TestRenderPrometheusMergesDuplicateNames(t *testing.T) {
	results := []checks.Result{
		{Name: "dup", Status: checks.StatusPass},
		{Name: "dup", Status: checks.StatusFail},
		{Name: "dup", Status: checks.StatusPass},
	}
	want := statusHeader +
		`subnet_doctor_check_status{name="dup",status="fail"} 1
subnet_doctor_check_status{name="dup",status="pass"} 1
subnet_doctor_check_status{name="dup",status="warn"} 0
` + countHeader +
		`subnet_doctor_checks{status="fail"} 1
subnet_doctor_checks{status="pass"} 2
subnet_doctor_checks{status="warn"} 0
`
	assertOutput(t, metrics.RenderPrometheus(results, nil), want)
}

func TestRenderPrometheusUnknownStatusAndEmptyName(t *testing.T) {
	results := []checks.Result{
		{Name: "", Status: checks.StatusFail},
		{Name: "odd", Status: "skipped"},
	}
	want := statusHeader +
		`subnet_doctor_check_status{name="",status="fail"} 1
subnet_doctor_check_status{name="",status="pass"} 0
subnet_doctor_check_status{name="",status="skipped"} 0
subnet_doctor_check_status{name="",status="warn"} 0
subnet_doctor_check_status{name="odd",status="fail"} 0
subnet_doctor_check_status{name="odd",status="pass"} 0
subnet_doctor_check_status{name="odd",status="skipped"} 1
subnet_doctor_check_status{name="odd",status="warn"} 0
` + countHeader +
		`subnet_doctor_checks{status="fail"} 1
subnet_doctor_checks{status="pass"} 0
subnet_doctor_checks{status="skipped"} 1
subnet_doctor_checks{status="warn"} 0
`
	assertOutput(t, metrics.RenderPrometheus(results, nil), want)
}

func TestRenderPrometheusDeterministicAndPure(t *testing.T) {
	a := checks.Result{Name: "a", Status: checks.StatusPass}
	b := checks.Result{Name: "b", Status: checks.StatusWarn}
	c := checks.Result{Name: "c", Status: checks.StatusFail}
	labels := map[string]string{"k1": "1", "k2": "2", "k3": "3", "k4": "4", "name": "x"}

	forward := []checks.Result{a, b, c}
	reversed := []checks.Result{c, b, a}
	want := metrics.RenderPrometheus(forward, labels)
	for i := 0; i < 50; i++ {
		assertOutput(t, metrics.RenderPrometheus(reversed, labels), want)
	}

	if reversed[0] != c || reversed[1] != b || reversed[2] != a {
		t.Errorf("results were modified: %+v", reversed)
	}
	if len(labels) != 5 || labels["name"] != "x" {
		t.Errorf("labels were modified: %v", labels)
	}
	if !strings.HasSuffix(want, "\n") || strings.HasSuffix(want, "\n\n") {
		t.Errorf("output must end with exactly one newline: %q", want)
	}
}
