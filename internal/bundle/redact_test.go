package bundle_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/heroncovelabs/subnet-doctor/internal/bundle"
	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

type redactStringCase struct {
	name  string
	input string
	want  string
}

func runRedactStringTests(t *testing.T, tests []redactStringCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := bundle.RedactString(tt.input); got != tt.want {
				t.Errorf("RedactString(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func requireMap(t *testing.T, value any) map[string]any {
	t.Helper()
	result, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("value has type %T, want map[string]any", value)
	}
	return result
}

func requireAnySlice(t *testing.T, value any) []any {
	t.Helper()
	result, ok := value.([]any)
	if !ok {
		t.Fatalf("value has type %T, want []any", value)
	}
	return result
}

func requireStringSlice(t *testing.T, value any) []string {
	t.Helper()
	result, ok := value.([]string)
	if !ok {
		t.Fatalf("value has type %T, want []string", value)
	}
	return result
}

func TestRedactStringPrivateKeys(t *testing.T) {
	runRedactStringTests(t, []redactStringCase{
		{name: "PKCS8", input: "-----BEGIN PRIVATE KEY-----\nMC4CAQAwBQYDK2VwBCIEIG\n-----END PRIVATE KEY-----", want: "[REDACTED]"},
		{name: "RSA", input: "-----BEGIN RSA PRIVATE KEY-----\nMIIE\n-----END RSA PRIVATE KEY-----", want: "[REDACTED]"},
		{name: "OpenSSH", input: "-----BEGIN OPENSSH PRIVATE KEY-----\nAAA\n-----END OPENSSH PRIVATE KEY-----", want: "[REDACTED]"},
		{name: "PGP", input: "-----BEGIN PGP PRIVATE KEY BLOCK-----\nAAA\n-----END PGP PRIVATE KEY BLOCK-----", want: "[REDACTED]"},
		{name: "surrounding text", input: "prefix\n-----BEGIN EC PRIVATE KEY-----\nbody\n-----END EC PRIVATE KEY-----\nsuffix", want: "prefix\n[REDACTED]\nsuffix"},
		{name: "truncated", input: "-----BEGIN PRIVATE KEY-----\nMC4CAQAw", want: "[REDACTED]"},
	})
}

func TestRedactStringBearerAndInlineTokens(t *testing.T) {
	runRedactStringTests(t, []redactStringCase{
		{name: "authorization bearer", input: "Authorization: Bearer abcDEF123._~+/=-", want: "Authorization: Bearer [REDACTED]"},
		{name: "lowercase bearer", input: "bearer abc123", want: "bearer [REDACTED]"},
		{name: "bearer before comma", input: "Bearer abc, next", want: "Bearer [REDACTED], next"},
		{name: "API key equals", input: "api_key=abc123", want: "api_key=[REDACTED]"},
		{name: "API key colon", input: "api-key: abc123", want: "api-key: [REDACTED]"},
		{name: "quoted API token", input: "API_TOKEN = \"abc123\"", want: "API_TOKEN = [REDACTED]"},
		{name: "quoted password", input: "password='hunter2'", want: "password=[REDACTED]"},
		{name: "client secret", input: "client_secret=xyz", want: "client_secret=[REDACTED]"},
		{name: "auth", input: "auth: token", want: "auth: [REDACTED]"},
		{name: "token before comma", input: "token=abc,other=def", want: "token=[REDACTED],other=def"},
		{name: "token substring", input: "mytoken=abc", want: "mytoken=abc"},
		{name: "username", input: "username=alice", want: "username=alice"},
	})
}

func TestRedactStringURLCredentials(t *testing.T) {
	runRedactStringTests(t, []redactStringCase{
		{name: "HTTPS user and password", input: "https://alice:secret@example.com/path", want: "https://[REDACTED]/path"},
		{name: "postgres with port", input: "postgres://user:pass@localhost:5432/db", want: "postgres://[REDACTED]/db"},
		{name: "user only", input: "https://user@example.com", want: "https://[REDACTED]"},
		{name: "user and password without path", input: "https://alice:secret@example.com", want: "https://[REDACTED]"},
		{name: "port is not a credential", input: "https://example.com:443/path", want: "https://example.com:443/path"},
		{name: "websocket endpoint", input: "wss://entrypoint-finney.opentensor.ai:443", want: "wss://entrypoint-finney.opentensor.ai:443"},
		{name: "query without path", input: "https://user:pass@example.com?x=1", want: "https://[REDACTED]?x=1"},
	})
}

func TestRedactStringHexSecrets(t *testing.T) {
	runRedactStringTests(t, []redactStringCase{
		{name: "prefixed lowercase", input: "key 0x" + strings.Repeat("ab", 32), want: "key [REDACTED]"},
		{name: "prefixed uppercase digits", input: "0x" + strings.Repeat("AB", 32), want: "[REDACTED]"},
		{name: "uppercase prefix", input: "0X" + strings.Repeat("cd", 32), want: "[REDACTED]"},
		{name: "bare in angle brackets", input: "<" + strings.Repeat("cd", 32) + ">", want: "<[REDACTED]>"},
		{name: "two bare values", input: strings.Repeat("ab", 32) + " " + strings.Repeat("ef", 32), want: "[REDACTED] [REDACTED]"},
		{name: "prefixed too short", input: "0x" + strings.Repeat("a", 63), want: "0x" + strings.Repeat("a", 63)},
		{name: "bare too long", input: strings.Repeat("a", 65), want: strings.Repeat("a", 65)},
		{name: "malformed prefixed value", input: "0x" + strings.Repeat("a", 64) + "g", want: "0x" + strings.Repeat("a", 64) + "g"},
	})
}

func TestRedactStringMnemonics(t *testing.T) {
	p12 := "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	p24 := strings.TrimSpace(strings.Repeat("abandon ", 23)) + " art"
	runRedactStringTests(t, []redactStringCase{
		{name: "twelve words", input: p12, want: "[REDACTED]"},
		{name: "twenty four words", input: p24, want: "[REDACTED]"},
		{name: "mnemonic cue", input: "mnemonic: " + p12, want: "mnemonic: [REDACTED]"},
		{name: "seed cue in sentence", input: "the seed is " + p12, want: "the seed is [REDACTED]"},
		{name: "mnemonic before inline secret", input: "secret: " + p12, want: "secret: [REDACTED]"},
		{name: "title case", input: "Abandon Abandon Abandon Abandon Abandon Abandon Abandon Abandon Abandon Abandon Abandon About", want: "[REDACTED]"},
		{name: "uppercase", input: strings.ToUpper(p12), want: "[REDACTED]"},
		{name: "eleven words", input: strings.TrimSpace(strings.Repeat("abandon ", 11)), want: strings.TrimSpace(strings.Repeat("abandon ", 11))},
		{name: "thirteen words without cue", input: strings.TrimSpace(strings.Repeat("abandon ", 13)), want: strings.TrimSpace(strings.Repeat("abandon ", 13))},
		{name: "ordinary twelve word sentence", input: "This is a normal sentence with twelve words in it for testing", want: "This is a normal sentence with twelve words in it for testing"},
		{name: "ordinary sentence", input: "The quick brown fox jumps over the lazy dog", want: "The quick brown fox jumps over the lazy dog"},
		{name: "empty", input: "", want: ""},
	})
}

func TestRedactMapSensitiveKeys(t *testing.T) {
	input := map[string]any{
		"secret": "value", "API_TOKEN": "value", "privateKey": "value",
		"password": "value", "mnemonic": "value", "seed": "value",
		"auth": "value", "monkey": "value", "username": "alice", "count": 7,
	}
	output := bundle.RedactMap(input)
	for _, key := range []string{"secret", "API_TOKEN", "privateKey", "password", "mnemonic", "seed", "auth", "monkey"} {
		t.Run(key, func(t *testing.T) {
			if got := output[key]; got != "[REDACTED]" {
				t.Errorf("output[%q] = %#v, want [REDACTED]", key, got)
			}
		})
	}
	if got := output["username"]; got != "alice" {
		t.Errorf("username = %#v, want alice", got)
	}
	if got := output["count"]; got != 7 {
		t.Errorf("count = %#v, want 7", got)
	}
}

func TestRedactMapNestedAndSlices(t *testing.T) {
	hex := "0x" + strings.Repeat("ab", 32)
	input := map[string]any{
		"note":  "Bearer abc",
		"token": "topsecret",
		"nested": map[string]any{
			"auth_token": "tok",
			"text":       "api_key=xyz",
			"deep": []any{
				hex,
				map[string]any{"password": "p", "safe": "value"},
			},
		},
		"list":    []string{hex, "hello"},
		"dict":    map[string]string{"token": "abc", "safe": hex},
		"bytes":   []byte{1, 2, 3},
		"nothing": nil,
	}
	output := bundle.RedactMap(input)
	if got := output["note"]; got != "Bearer [REDACTED]" {
		t.Errorf("note = %#v, want Bearer [REDACTED]", got)
	}
	if got := output["token"]; got != "[REDACTED]" {
		t.Errorf("token = %#v, want [REDACTED]", got)
	}
	nested := requireMap(t, output["nested"])
	if got := nested["auth_token"]; got != "[REDACTED]" {
		t.Errorf("auth_token = %#v, want [REDACTED]", got)
	}
	if got := nested["text"]; got != "api_key=[REDACTED]" {
		t.Errorf("text = %#v, want api_key=[REDACTED]", got)
	}
	deep := requireAnySlice(t, nested["deep"])
	if len(deep) != 2 {
		t.Fatalf("deep has length %d, want 2", len(deep))
	}
	if got := deep[0]; got != "[REDACTED]" {
		t.Errorf("deep[0] = %#v, want [REDACTED]", got)
	}
	deepMap := requireMap(t, deep[1])
	if got := deepMap["password"]; got != "[REDACTED]" {
		t.Errorf("deep password = %#v, want [REDACTED]", got)
	}
	if got := deepMap["safe"]; got != "value" {
		t.Errorf("deep safe = %#v, want value", got)
	}
	if got := requireStringSlice(t, output["list"]); !reflect.DeepEqual(got, []string{"[REDACTED]", "hello"}) {
		t.Errorf("list = %#v, want redacted hex and hello", got)
	}
	dict, ok := output["dict"].(map[string]string)
	if !ok {
		t.Fatalf("dict has type %T, want map[string]string", output["dict"])
	}
	if dict["token"] != "[REDACTED]" || dict["safe"] != "[REDACTED]" {
		t.Errorf("dict = %#v, want both values redacted", dict)
	}
	bytesValue, ok := output["bytes"].([]byte)
	if !ok {
		t.Fatalf("bytes has type %T, want []byte", output["bytes"])
	}
	if !reflect.DeepEqual(bytesValue, []byte{1, 2, 3}) {
		t.Errorf("bytes = %v, want [1 2 3]", bytesValue)
	}
	if got := output["nothing"]; got != nil {
		t.Errorf("nothing = %#v, want nil", got)
	}
}

func TestRedactMapDoesNotMutateOrAlias(t *testing.T) {
	hex := "0x" + strings.Repeat("ab", 32)
	nested := map[string]any{"token": "tok", "note": "original"}
	list := []string{hex, "hello"}
	bytesValue := []byte{1, 2, 3}
	input := map[string]any{
		"api_key": "abc", "username": "alice", "nested": nested,
		"list": list, "bytes": bytesValue,
	}
	output := bundle.RedactMap(input)
	if input["api_key"] != "abc" || nested["token"] != "tok" || list[0] != hex {
		t.Fatalf("RedactMap mutated its input: %#v", input)
	}
	output["username"] = "bob"
	requireMap(t, output["nested"])["note"] = "changed"
	requireStringSlice(t, output["list"])[0] = "changed"
	outputBytes, ok := output["bytes"].([]byte)
	if !ok {
		t.Fatalf("output bytes has type %T, want []byte", output["bytes"])
	}
	outputBytes[0] = 9
	if input["username"] != "alice" {
		t.Errorf("input username changed to %#v", input["username"])
	}
	if nested["note"] != "original" || nested["token"] != "tok" {
		t.Errorf("input nested map changed: %#v", nested)
	}
	if list[0] != hex || list[1] != "hello" {
		t.Errorf("input list changed: %#v", list)
	}
	if !reflect.DeepEqual(bytesValue, []byte{1, 2, 3}) {
		t.Errorf("input bytes changed: %v", bytesValue)
	}
}

func TestRedactMapNil(t *testing.T) {
	var input map[string]any
	if got := bundle.RedactMap(input); got != nil {
		t.Fatalf("RedactMap(nil) = %#v, want nil", got)
	}
}

func TestSupportBundleJSONFields(t *testing.T) {
	original := bundle.SupportBundle{
		SchemaVersion: "v",
		Endpoint:      "e",
		Results:       []checks.Result{{Name: "n", Status: checks.StatusPass, Detail: "d"}},
		Metadata:      map[string]any{"k": "v"},
	}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("json.Unmarshal() into fields error = %v", err)
	}
	for _, key := range []string{"schema_version", "endpoint", "results", "metadata"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("JSON field %q is missing", key)
		}
	}
	if _, ok := fields["SchemaVersion"]; ok {
		t.Error("JSON unexpectedly contains SchemaVersion")
	}
	var roundTrip bundle.SupportBundle
	if err := json.Unmarshal(data, &roundTrip); err != nil {
		t.Fatalf("json.Unmarshal() into SupportBundle error = %v", err)
	}
	if roundTrip.SchemaVersion != original.SchemaVersion || roundTrip.Endpoint != original.Endpoint {
		t.Errorf("round-trip scalar fields = %#v, want %#v", roundTrip, original)
	}
	if !reflect.DeepEqual(roundTrip.Results, original.Results) {
		t.Errorf("round-trip Results = %#v, want %#v", roundTrip.Results, original.Results)
	}
	if !reflect.DeepEqual(roundTrip.Metadata, original.Metadata) {
		t.Errorf("round-trip Metadata = %#v, want %#v", roundTrip.Metadata, original.Metadata)
	}
}

func TestBuildBundle(t *testing.T) {
	hex := "0x" + strings.Repeat("ab", 32)
	endpoint := "https://user:pass@example.com/path?x=1"
	results := []checks.Result{
		{Name: "endpoint_url", Status: checks.StatusPass, Detail: "secure endpoint https://example.com"},
		{Name: "auth_check", Status: checks.StatusFail, Detail: "api_key=supersecret"},
		{Name: "hex", Status: checks.StatusWarn, Detail: "key " + hex},
	}
	meta := map[string]any{
		"token":  "abc",
		"nested": map[string]any{"password": "hunter2", "note": "Bearer xyz"},
		"copy":   "https://u:p@host",
	}
	first, err := bundle.BuildBundle(endpoint, results, meta)
	if err != nil {
		t.Fatalf("BuildBundle() error = %v", err)
	}
	if !json.Valid(first) {
		t.Fatalf("BuildBundle() returned invalid JSON: %s", first)
	}
	second, err := bundle.BuildBundle(endpoint, results, meta)
	if err != nil {
		t.Fatalf("second BuildBundle() error = %v", err)
	}
	rendered := string(first)
	if string(second) != rendered {
		t.Errorf("BuildBundle() is not deterministic:\nfirst: %s\nsecond: %s", first, second)
	}
	var decoded map[string]any
	if err := json.Unmarshal(first, &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if got := decoded["schema_version"]; got != "subnet-doctor-bundle/v1" {
		t.Errorf("schema_version = %#v, want subnet-doctor-bundle/v1", got)
	}
	if got := decoded["endpoint"]; got != "https://[REDACTED]/path?x=1" {
		t.Errorf("endpoint = %#v, want redacted credentials", got)
	}
	decodedResults := requireAnySlice(t, decoded["results"])
	if len(decodedResults) != 3 {
		t.Fatalf("results has length %d, want 3", len(decodedResults))
	}
	wantDetails := []string{"secure endpoint https://example.com", "api_key=[REDACTED]", "key [REDACTED]"}
	for i, want := range wantDetails {
		if got := requireMap(t, decodedResults[i])["detail"]; got != want {
			t.Errorf("results[%d] detail = %#v, want %q", i, got, want)
		}
	}
	metadata := requireMap(t, decoded["metadata"])
	if got := metadata["token"]; got != "[REDACTED]" {
		t.Errorf("metadata token = %#v, want [REDACTED]", got)
	}
	nested := requireMap(t, metadata["nested"])
	if nested["password"] != "[REDACTED]" || nested["note"] != "Bearer [REDACTED]" {
		t.Errorf("nested metadata = %#v, want redacted password and bearer", nested)
	}
	if got := metadata["copy"]; got != "https://[REDACTED]" {
		t.Errorf("metadata copy = %#v, want https://[REDACTED]", got)
	}
	for _, secret := range []string{"supersecret", "hunter2", "xyz", "user:pass", hex} {
		if strings.Contains(rendered, secret) {
			t.Errorf("bundle contains unredacted secret %q", secret)
		}
	}
	var support bundle.SupportBundle
	if err := json.Unmarshal(first, &support); err != nil {
		t.Fatalf("json.Unmarshal() into SupportBundle error = %v", err)
	}
	if support.SchemaVersion != "subnet-doctor-bundle/v1" || support.Endpoint != "https://[REDACTED]/path?x=1" {
		t.Errorf("decoded bundle header = %#v, want redacted endpoint and v1 schema", support)
	}
	if len(support.Results) != 3 {
		t.Errorf("decoded Results length = %d, want 3", len(support.Results))
	}
	wantMetadata := map[string]any{
		"token":  "[REDACTED]",
		"nested": map[string]any{"password": "[REDACTED]", "note": "Bearer [REDACTED]"},
		"copy":   "https://[REDACTED]",
	}
	if !reflect.DeepEqual(support.Metadata, wantMetadata) {
		t.Errorf("decoded Metadata = %#v, want %#v", support.Metadata, wantMetadata)
	}
}

func TestBuildBundleMarshalError(t *testing.T) {
	_, err := bundle.BuildBundle("", nil, map[string]any{"bad": func() {}})
	if err == nil {
		t.Fatal("BuildBundle() error = nil, want marshal error")
	}
}

func TestBuildBundleNilInputs(t *testing.T) {
	out, err := bundle.BuildBundle("", nil, nil)
	if err != nil {
		t.Fatalf("BuildBundle() error = %v", err)
	}
	if !json.Valid(out) {
		t.Fatalf("BuildBundle() returned invalid JSON: %s", out)
	}
}
