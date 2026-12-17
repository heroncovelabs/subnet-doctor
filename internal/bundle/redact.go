// Package bundle assembles redacted support bundles for subnet-doctor.
package bundle

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

const (
	redacted      = "[REDACTED]"
	schemaVersion = "subnet-doctor-bundle/v1"
)

// SupportBundle is the machine-readable artifact produced by BuildBundle.
type SupportBundle struct {
	SchemaVersion string          `json:"schema_version"`
	Endpoint      string          `json:"endpoint"`
	Results       []checks.Result `json:"results"`
	Metadata      map[string]any  `json:"metadata"`
}

var cueWords = []string{"mnemonic", "seed", "phrase", "recovery", "backup", "wallet", "secret"}
var sensitiveSubstrings = []string{"secret", "token", "key", "password", "mnemonic", "seed", "auth"}

var (
	pemPrivateKeyRe           = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	pemPrivateKeyIncompleteRe = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*$`)
	urlCredentialRe           = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^\s/@]+:[^\s/@]*@[^\s/:@?#]+(?::[0-9]+)?`)
	urlUserRe                 = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^\s/@]+@[^\s/:@?#]+(?::[0-9]+)?`)
	urlBareCredentialRe       = regexp.MustCompile(`(^|[^A-Za-z0-9_])([^\s/@:]+:[^\s/@]*@[^\s/:@]+)`)
	bearerTokenRe             = regexp.MustCompile(`(?i)\b(Bearer[ \t]+)([A-Za-z0-9._~+/=-]+)`)
	inlineSecretRe            = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])(api_key|api-key|apikey|api_token|apitoken|access_token|accesstoken|auth_token|authtoken|refresh_token|refreshtoken|client_secret|clientsecret|secret_key|secretkey|private_key|privatekey|token|secret|password|passwd|pwd|auth)([ \t]*[:=][ \t]*)(?:"[^"]*"|'[^']*'|[^\s,;&]+)`)
	hex64PrefixedRe           = regexp.MustCompile(`(?i)\b0x[0-9a-f]{64}\b`)
	hex64BareRe               = regexp.MustCompile(`(^|[^0-9a-fA-F])([0-9a-fA-F]{64})($|[^0-9a-fA-F])`)
)

// RedactString replaces credentials, private keys, and seed phrases in input.
func RedactString(input string) string {
	out := redactMnemonics(input)
	out = pemPrivateKeyRe.ReplaceAllLiteralString(out, redacted)
	out = pemPrivateKeyIncompleteRe.ReplaceAllLiteralString(out, redacted)
	out = urlCredentialRe.ReplaceAllString(out, "${1}"+redacted)
	out = urlUserRe.ReplaceAllString(out, "${1}"+redacted)
	out = urlBareCredentialRe.ReplaceAllString(out, "${1}"+redacted)
	out = bearerTokenRe.ReplaceAllString(out, "${1}"+redacted)
	out = inlineSecretRe.ReplaceAllString(out, "${1}${2}${3}"+redacted)
	out = hex64PrefixedRe.ReplaceAllLiteralString(out, redacted)
	return redactHex64Bare(out)
}

func redactHex64Bare(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	last, search := 0, 0
	for search <= len(s) {
		match := hex64BareRe.FindStringSubmatchIndex(s[search:])
		if match == nil {
			break
		}
		start := search + match[4]
		end := search + match[5]
		// Leave 0x-prefixed bodies to hex64PrefixedRe so a value malformed
		// past 64 hex chars is not partially redacted here.
		if start >= 2 && (s[start-2:start] == "0x" || s[start-2:start] == "0X") {
			search = end
			continue
		}
		b.WriteString(s[last:start])
		b.WriteString(redacted)
		last, search = end, end
	}
	b.WriteString(s[last:])
	return b.String()
}

type wordSpan struct{ start, end int }

func redactMnemonics(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	last := 0
	for i := 0; i < len(s); {
		if !isASCIILetter(s[i]) {
			i++
			continue
		}
		words, end := scanWordRun(s, i)
		if start, ok := mnemonicRedactionStart(s, words); ok {
			b.WriteString(s[last:start])
			b.WriteString(redacted)
			last = end
		}
		i = end
	}
	b.WriteString(s[last:])
	return b.String()
}

func scanWordRun(s string, start int) ([]wordSpan, int) {
	words := make([]wordSpan, 0, 12)
	i := start
	for {
		wordStart := i
		for i < len(s) && isASCIILetter(s[i]) {
			i++
		}
		words = append(words, wordSpan{start: wordStart, end: i})
		next := i
		for next < len(s) && (s[next] == ' ' || s[next] == '\t') {
			next++
		}
		if next == len(s) || !isASCIILetter(s[next]) {
			return words, i
		}
		i = next
	}
}

func mnemonicRedactionStart(s string, words []wordSpan) (int, bool) {
	n := len(words)
	if n == 12 || n == 24 {
		if looksLikeMnemonic(s, words) || hasImmediateCue(s, words[0].start) {
			return words[0].start, true
		}
	}
	if n <= 12 {
		return 0, false
	}
	if n >= 24 {
		first := n - 24
		if looksLikeMnemonic(s, words[first:]) && containsCueWord(s, words[:first]) {
			return words[first].start, true
		}
	}
	first := n - 12
	if looksLikeMnemonic(s, words[first:]) && containsCueWord(s, words[:first]) {
		return words[first].start, true
	}
	return 0, false
}

func looksLikeMnemonic(s string, words []wordSpan) bool {
	if len(words) == 0 {
		return false
	}
	allLower, allUpper, allTitle := true, true, true
	for _, word := range words {
		text := s[word.start:word.end]
		allLower = allLower && isLowerWord(text)
		allUpper = allUpper && isUpperWord(text)
		allTitle = allTitle && isTitleWord(text)
	}
	return allLower || allUpper || allTitle
}

func isLowerWord(word string) bool {
	if word == "" {
		return false
	}
	for i := 0; i < len(word); i++ {
		if word[i] < 'a' || word[i] > 'z' {
			return false
		}
	}
	return true
}

func isUpperWord(word string) bool {
	if word == "" {
		return false
	}
	for i := 0; i < len(word); i++ {
		if word[i] < 'A' || word[i] > 'Z' {
			return false
		}
	}
	return true
}

func isTitleWord(word string) bool {
	return len(word) >= 2 && word[0] >= 'A' && word[0] <= 'Z' && isLowerWord(word[1:])
}

func isASCIILetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func containsCueWord(s string, words []wordSpan) bool {
	for _, word := range words {
		for _, cue := range cueWords {
			if strings.EqualFold(s[word.start:word.end], cue) {
				return true
			}
		}
	}
	return false
}

// hasImmediateCue accepts a cue only when no other ASCII-letter word occurs
// between it and the run, and the entire cue lies within the 128-byte window.
func hasImmediateCue(s string, runStart int) bool {
	start := runStart - 128
	if start < 0 {
		start = 0
	}
	i := runStart
	for i > start && !isASCIILetter(s[i-1]) {
		i--
	}
	if i == start {
		return false
	}
	end := i
	for i > start && isASCIILetter(s[i-1]) {
		i--
	}
	if i == start && start > 0 && isASCIILetter(s[start-1]) {
		return false
	}
	for _, cue := range cueWords {
		if strings.EqualFold(s[i:end], cue) {
			return true
		}
	}
	return false
}

// RedactMap returns a redacted deep copy of input.
func RedactMap(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}
	out := make(map[string]any, len(input))
	for key, value := range input {
		if isSensitiveKey(key) {
			out[key] = redacted
		} else {
			out[key] = redactValue(value)
		}
	}
	return out
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, part := range sensitiveSubstrings {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

func redactValue(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return RedactString(v)
	case map[string]any:
		return RedactMap(v)
	case []any:
		if v == nil {
			return v
		}
		out := make([]any, len(v))
		for i, element := range v {
			out[i] = redactValue(element)
		}
		return out
	case []string:
		if v == nil {
			return v
		}
		out := make([]string, len(v))
		for i, element := range v {
			out[i] = RedactString(element)
		}
		return out
	case map[string]string:
		if v == nil {
			return v
		}
		out := make(map[string]string, len(v))
		for key, element := range v {
			if isSensitiveKey(key) {
				out[key] = redacted
			} else {
				out[key] = RedactString(element)
			}
		}
		return out
	case []byte:
		if v == nil {
			return v
		}
		out := make([]byte, len(v))
		copy(out, v)
		return out
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		return RedactString(rv.String())
	case reflect.Map:
		if rv.IsNil() {
			return map[string]any(nil)
		}
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			key := iter.Key()
			name := fmt.Sprint(key.Interface())
			if key.Kind() == reflect.String {
				name = key.String()
			}
			if isSensitiveKey(name) {
				out[name] = redacted
			} else {
				out[name] = redactValue(iter.Value().Interface())
			}
		}
		return out
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return []any(nil)
		}
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = redactValue(rv.Index(i).Interface())
		}
		return out
	default:
		return value
	}
}

// BuildBundle assembles a redacted support bundle and returns indented JSON.
func BuildBundle(endpoint string, results []checks.Result, meta map[string]any) ([]byte, error) {
	bundle := SupportBundle{
		SchemaVersion: schemaVersion,
		Endpoint:      RedactString(endpoint),
		Results:       make([]checks.Result, len(results)),
		Metadata:      RedactMap(meta),
	}
	for i, result := range results {
		bundle.Results[i] = checks.Result{
			Name:   RedactString(result.Name),
			Status: result.Status,
			Detail: RedactString(result.Detail),
		}
	}
	return json.MarshalIndent(bundle, "", "  ")
}
