// Package metrics renders check results in the Prometheus text exposition format.
package metrics

import (
	"fmt"
	"sort"
	"strings"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

const (
	checkStatusMetric = "subnet_doctor_check_status"
	checksMetric      = "subnet_doctor_checks"

	nameLabel   = "name"
	statusLabel = "status"
)

// labelEscaper escapes the characters that are special inside a label value.
var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// RenderPrometheus renders results as Prometheus text exposition lines.
//
// Every check name gets one subnet_doctor_check_status sample per status, set
// to 1 for a reported status and 0 otherwise. subnet_doctor_checks counts the
// results in each status. The pass, warn and fail statuses are always present;
// any other reported status is added alongside them. Results sharing a name are
// merged into one set of samples, since duplicate series are invalid, but each
// is still counted.
//
// labels are attached to every sample. Keys that are not valid label names, that
// start with the reserved "__" prefix, or that collide with the built-in name
// and status labels are omitted. Invalid UTF-8 in label values is replaced with
// U+FFFD. Output does not depend on result order or map iteration order.
func RenderPrometheus(results []checks.Result, labels map[string]string) string {
	counts := map[string]int{
		string(checks.StatusPass): 0,
		string(checks.StatusWarn): 0,
		string(checks.StatusFail): 0,
	}
	reported := make(map[string]map[string]bool, len(results))
	for _, r := range results {
		// Clean values before grouping so they cannot collide afterwards.
		name, status := validUTF8(r.Name), validUTF8(string(r.Status))
		counts[status]++
		if reported[name] == nil {
			reported[name] = make(map[string]bool, 1)
		}
		reported[name][status] = true
	}

	base := make(map[string]string, len(labels))
	for key, value := range labels {
		if isUsableLabelName(key) {
			base[key] = validUTF8(value)
		}
	}
	statuses := sortedKeys(counts)

	var b strings.Builder
	writeHeader(&b, checkStatusMetric, "Whether a check reported the given status (1) or not (0).")
	for _, name := range sortedKeys(reported) {
		for _, status := range statuses {
			value := 0
			if reported[name][status] {
				value = 1
			}
			writeSample(&b, checkStatusMetric, base, map[string]string{nameLabel: name, statusLabel: status}, value)
		}
	}

	writeHeader(&b, checksMetric, "Number of check results by status.")
	for _, status := range statuses {
		writeSample(&b, checksMetric, base, map[string]string{statusLabel: status}, counts[status])
	}
	return b.String()
}

func writeHeader(b *strings.Builder, metric, help string) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s gauge\n", metric, help, metric)
}

// writeSample writes one sample line with base and own labels sorted by key.
func writeSample(b *strings.Builder, metric string, base, own map[string]string, value int) {
	merged := make(map[string]string, len(base)+len(own))
	for key, v := range base {
		merged[key] = v
	}
	for key, v := range own {
		merged[key] = v
	}

	pairs := make([]string, 0, len(merged))
	for _, key := range sortedKeys(merged) {
		pairs = append(pairs, key+`="`+labelEscaper.Replace(merged[key])+`"`)
	}
	fmt.Fprintf(b, "%s{%s} %d\n", metric, strings.Join(pairs, ","), value)
}

// isUsableLabelName reports whether key matches [a-zA-Z_][a-zA-Z0-9_]* and is
// not reserved by Prometheus or by this package.
func isUsableLabelName(key string) bool {
	if key == "" || key == nameLabel || key == statusLabel || strings.HasPrefix(key, "__") {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		isLetter := c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isLetter && (!isDigit || i == 0) {
			return false
		}
	}
	return true
}

func validUTF8(s string) string {
	return strings.ToValidUTF8(s, "\uFFFD")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
