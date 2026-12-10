package validate_test

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/tsic404/kos-sdk/validate"
)

func TestIssue__string_names_path_code_and_message(t *testing.T) {
	issue := validate.Issue{
		Path:    "$.name",
		Code:    validate.CodeMissingField,
		Message: `missing required field "name"`,
	}
	want := `$.name: missing-field (missing required field "name")`
	if got := issue.String(); got != want {
		t.Fatalf("Issue.String() = %q, want %q", got, want)
	}
}

func TestResult__ok_requires_manifest_and_no_issues(t *testing.T) {
	manifest := "app"
	tests := []struct {
		name   string
		result validate.Result[string]
		want   bool
	}{
		{name: "manifest with no issues", result: validate.Result[string]{Manifest: &manifest}, want: true},
		{name: "nil manifest", result: validate.Result[string]{Issues: nil}, want: false},
		{name: "nil manifest with issues", result: validate.Result[string]{Issues: []validate.Issue{{Path: "$"}}}, want: false},
		{name: "manifest with issues", result: validate.Result[string]{Manifest: &manifest, Issues: []validate.Issue{{Path: "$"}}}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.result.OK(); got != test.want {
				t.Fatalf("Result.OK() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestInvalidError__message_lists_what_and_issues(t *testing.T) {
	err := &validate.InvalidError{
		What: "manifest",
		Issues: []validate.Issue{
			{Path: "$.name", Code: validate.CodeMissingField, Message: `missing required field "name"`},
		},
	}
	want := `manifest is invalid: [$.name: missing-field (missing required field "name")]`
	if got := err.Error(); got != want {
		t.Fatalf("InvalidError.Error() = %q, want %q", got, want)
	}
}

func TestChecker__add_accumulates_numbered_issues(t *testing.T) {
	checker := &validate.Checker{}
	checker.Add("$.a", validate.CodeInvalidType, "saw %q", "x")
	checker.Add("$.b", validate.CodeInvalidValue, "zero is not allowed")

	if len(checker.Issues) != 2 {
		t.Fatalf("got %d issues, want 2: %+v", len(checker.Issues), checker.Issues)
	}
	first := checker.Issues[0]
	if first.Path != "$.a" || first.Code != validate.CodeInvalidType || first.Message != `saw "x"` {
		t.Fatalf("first issue = %+v", first)
	}
	second := checker.Issues[1]
	if second.Path != "$.b" || second.Code != validate.CodeInvalidValue || second.Message != "zero is not allowed" {
		t.Fatalf("second issue = %+v", second)
	}
}

func TestJoin__extends_json_paths(t *testing.T) {
	tests := []struct {
		path string
		key  string
		want string
	}{
		{path: "$", key: "name", want: "$.name"},
		{path: "$", key: "items", want: "$.items"},
		{path: "$.spec", key: "version", want: "$.spec.version"},
		{path: "$[0]", key: "kind", want: "$[0].kind"},
	}
	for _, test := range tests {
		t.Run(test.path+"+"+test.key, func(t *testing.T) {
			if got := validate.Join(test.path, test.key); got != test.want {
				t.Fatalf("Join(%q, %q) = %q, want %q", test.path, test.key, got, test.want)
			}
		})
	}
}

func TestIndex__appends_array_index(t *testing.T) {
	tests := []struct {
		path  string
		index int
		want  string
	}{
		{path: "$", index: 0, want: "$[0]"},
		{path: "$.items", index: 2, want: "$.items[2]"},
		{path: "$.items[2].tags", index: 11, want: "$.items[2].tags[11]"},
	}
	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			if got := validate.Index(test.path, test.index); got != test.want {
				t.Fatalf("Index(%q, %d) = %q, want %q", test.path, test.index, got, test.want)
			}
		})
	}
}

func TestField__missing_key_is_reported(t *testing.T) {
	checker := &validate.Checker{}
	value, ok := checker.Field(map[string]any{"other": 1}, "name", "$.spec")
	if ok || value != nil {
		t.Fatalf("Field() = (%v, %v), want (nil, false)", value, ok)
	}
	if len(checker.Issues) != 1 {
		t.Fatalf("got %d issues, want 1: %+v", len(checker.Issues), checker.Issues)
	}
	issue := checker.Issues[0]
	if issue.Path != "$.spec.name" || issue.Code != validate.CodeMissingField {
		t.Fatalf("issue = %+v", issue)
	}
	if issue.Message != `missing required field "name"` {
		t.Fatalf("message = %q", issue.Message)
	}
}

func TestField__present_null_is_returned(t *testing.T) {
	checker := &validate.Checker{}
	value, ok := checker.Field(map[string]any{"name": nil}, "name", "$")
	if !ok {
		t.Fatal("Field() reported a present null as absent")
	}
	if value != nil {
		t.Fatalf("Field() = %v, want nil", value)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("got issues for a present field: %+v", checker.Issues)
	}
}

func TestOptional__absence_differs_from_present_null(t *testing.T) {
	checker := &validate.Checker{}
	record := map[string]any{"name": nil}

	if value, ok := checker.Optional(record, "missing"); ok || value != nil {
		t.Fatalf("Optional(missing) = (%v, %v), want (nil, false)", value, ok)
	}
	if value, ok := checker.Optional(record, "name"); !ok || value != nil {
		t.Fatalf("Optional(present null) = (%v, %v), want (nil, true)", value, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("Optional() recorded issues: %+v", checker.Issues)
	}
}

func TestRejectUnknown__reports_each_unknown_field_sorted_with_path(t *testing.T) {
	checker := &validate.Checker{}
	checker.RejectUnknown(map[string]any{
		"zeta":  1,
		"kind":  "app",
		"alpha": true,
		"beta":  nil,
	}, []string{"kind"}, "$.spec")

	if len(checker.Issues) != 3 {
		t.Fatalf("got %d issues, want 3: %+v", len(checker.Issues), checker.Issues)
	}
	wantPaths := []string{"$.spec.alpha", "$.spec.beta", "$.spec.zeta"}
	wantNames := []string{"alpha", "beta", "zeta"}
	for index, issue := range checker.Issues {
		if issue.Path != wantPaths[index] {
			t.Fatalf("issue %d path = %q, want %q", index, issue.Path, wantPaths[index])
		}
		if issue.Code != validate.CodeUnknownField {
			t.Fatalf("issue %d code = %q, want %q", index, issue.Code, validate.CodeUnknownField)
		}
		wantMessage := `field "` + wantNames[index] + `" is not defined by the declaration`
		if issue.Message != wantMessage {
			t.Fatalf("issue %d message = %q, want %q", index, issue.Message, wantMessage)
		}
	}
}

func TestRejectUnknown__allowed_fields_are_silent(t *testing.T) {
	checker := &validate.Checker{}
	checker.RejectUnknown(map[string]any{"kind": "app", "apiVersion": "v1"}, []string{"kind", "apiVersion"}, "$")
	if len(checker.Issues) != 0 {
		t.Fatalf("got issues for declared fields: %+v", checker.Issues)
	}
}

func TestRecord__accepts_object_and_rejects_other_values(t *testing.T) {
	checker := &validate.Checker{}
	object := map[string]any{"key": "value"}
	got, ok := checker.Record(object, "$.spec")
	if !ok || got["key"] != "value" {
		t.Fatalf("Record(object) = (%v, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("valid object recorded issues: %+v", checker.Issues)
	}

	for _, value := range []any{[]any{}, "text", 1.0, nil, true} {
		checker := &validate.Checker{}
		if got, ok := checker.Record(value, "$.spec"); ok || got != nil {
			t.Fatalf("Record(%T) = (%v, %v), want (nil, false)", value, got, ok)
		}
		if len(checker.Issues) != 1 {
			t.Fatalf("Record(%T) recorded %d issues, want 1", value, len(checker.Issues))
		}
		issue := checker.Issues[0]
		if issue.Path != "$.spec" || issue.Code != validate.CodeInvalidType || issue.Message != "expected an object" {
			t.Fatalf("Record(%T) issue = %+v", value, issue)
		}
	}
}

func TestArray__accepts_array_and_rejects_other_values(t *testing.T) {
	checker := &validate.Checker{}
	array := []any{"a", "b"}
	got, ok := checker.Array(array, "$.items")
	if !ok || len(got) != 2 || got[1] != "b" {
		t.Fatalf("Array(array) = (%v, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("valid array recorded issues: %+v", checker.Issues)
	}

	for _, value := range []any{map[string]any{}, "text", 1.0, nil, false} {
		checker := &validate.Checker{}
		if got, ok := checker.Array(value, "$.items"); ok || got != nil {
			t.Fatalf("Array(%T) = (%v, %v), want (nil, false)", value, got, ok)
		}
		if len(checker.Issues) != 1 {
			t.Fatalf("Array(%T) recorded %d issues, want 1", value, len(checker.Issues))
		}
		issue := checker.Issues[0]
		if issue.Path != "$.items" || issue.Code != validate.CodeInvalidType || issue.Message != "expected an array" {
			t.Fatalf("Array(%T) issue = %+v", value, issue)
		}
	}
}

func TestString__accepts_non_empty_and_rejects_empty_or_non_string(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.String("value", "$.name"); !ok || got != "value" {
		t.Fatalf("String(\"value\") = (%q, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("valid string recorded issues: %+v", checker.Issues)
	}

	for _, test := range []struct {
		name  string
		value any
	}{
		{name: "empty string", value: ""},
		{name: "number", value: 1.0},
		{name: "null", value: nil},
		{name: "bool", value: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checker := &validate.Checker{}
			if got, ok := checker.String(test.value, "$.name"); ok || got != "" {
				t.Fatalf("String(%T %v) = (%q, %v), want (\"\", false)", test.value, test.value, got, ok)
			}
			if len(checker.Issues) != 1 {
				t.Fatalf("recorded %d issues, want 1", len(checker.Issues))
			}
			issue := checker.Issues[0]
			if issue.Path != "$.name" || issue.Code != validate.CodeInvalidType || issue.Message != "expected a non-empty string" {
				t.Fatalf("issue = %+v", issue)
			}
		})
	}
}

func TestNumber__accepts_go_and_json_numeric_types(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  float64
	}{
		{name: "float64", value: 2.5, want: 2.5},
		{name: "float32", value: float32(1.5), want: 1.5},
		{name: "int", value: int(3), want: 3},
		{name: "int64", value: int64(-4), want: -4},
		{name: "json.Number", value: json.Number("6.25"), want: 6.25},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			checker := &validate.Checker{}
			got, ok := checker.Number(test.value, "$.replicas", false)
			if !ok || got != test.want {
				t.Fatalf("Number(%v) = (%v, %v), want (%v, true)", test.value, got, ok, test.want)
			}
			if len(checker.Issues) != 0 {
				t.Fatalf("valid number recorded issues: %+v", checker.Issues)
			}
		})
	}
}

func TestNumber__rejects_nan_and_infinity(t *testing.T) {
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		checker := &validate.Checker{}
		if got, ok := checker.Number(value, "$.weight", false); ok || got != 0 {
			t.Fatalf("Number(%v) = (%v, %v), want (0, false)", value, got, ok)
		}
		if len(checker.Issues) != 1 {
			t.Fatalf("Number(%v) recorded %d issues, want 1", value, len(checker.Issues))
		}
		issue := checker.Issues[0]
		if issue.Path != "$.weight" || issue.Code != validate.CodeInvalidType {
			t.Fatalf("Number(%v) issue = %+v", value, issue)
		}
	}
}

func TestNumber__rejects_non_numeric_values(t *testing.T) {
	for _, value := range []any{"12", "abc", nil, true, []any{1.0}, map[string]any{"n": 1.0}} {
		checker := &validate.Checker{}
		if got, ok := checker.Number(value, "$.replicas", false); ok || got != 0 {
			t.Fatalf("Number(%T %v) = (%v, %v), want (0, false)", value, value, got, ok)
		}
		if len(checker.Issues) != 1 {
			t.Fatalf("Number(%T %v) recorded %d issues, want 1", value, value, len(checker.Issues))
		}
		issue := checker.Issues[0]
		if issue.Path != "$.replicas" || issue.Code != validate.CodeInvalidType {
			t.Fatalf("Number(%T %v) issue = %+v", value, value, issue)
		}
	}
}

func TestNumber__rejects_unparsable_json_number(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.Number(json.Number("not-a-number"), "$.replicas", false); ok || got != 0 {
		t.Fatalf("Number(invalid json.Number) = (%v, %v), want (0, false)", got, ok)
	}
	if len(checker.Issues) != 1 {
		t.Fatalf("recorded %d issues, want 1", len(checker.Issues))
	}
	if checker.Issues[0].Path != "$.replicas" {
		t.Fatalf("issue = %+v", checker.Issues[0])
	}
}

func TestNumber__rejects_non_positive_when_positive_required(t *testing.T) {
	for _, value := range []any{0.0, -1.5, int(0), int64(-2), json.Number("0")} {
		checker := &validate.Checker{}
		if got, ok := checker.Number(value, "$.replicas", true); ok || got != 0 {
			t.Fatalf("Number(%v, positive) = (%v, %v), want (0, false)", value, got, ok)
		}
		if len(checker.Issues) != 1 {
			t.Fatalf("Number(%v, positive) recorded %d issues, want 1", value, len(checker.Issues))
		}
		issue := checker.Issues[0]
		if issue.Path != "$.replicas" || issue.Code != validate.CodeInvalidType {
			t.Fatalf("issue = %+v", issue)
		}
		if issue.Message == "" {
			t.Fatal("positive rejection carried an empty message")
		}
	}
}

func TestNumber__accepts_positive_and_negative_when_sign_is_not_constrained(t *testing.T) {
	for _, value := range []float64{0, -3.5, 7} {
		checker := &validate.Checker{}
		if got, ok := checker.Number(value, "$.replicas", false); !ok || got != value {
			t.Fatalf("Number(%v, not positive) = (%v, %v), want (%v, true)", value, got, ok, value)
		}
	}
	checker := &validate.Checker{}
	if got, ok := checker.Number(2.5, "$.replicas", true); !ok || got != 2.5 {
		t.Fatalf("Number(2.5, positive) = (%v, %v)", got, ok)
	}
}

func TestBoolean__accepts_bools_and_rejects_other_values(t *testing.T) {
	for _, value := range []bool{true, false} {
		checker := &validate.Checker{}
		got, ok := checker.Boolean(value, "$.enabled")
		if !ok || got != value {
			t.Fatalf("Boolean(%v) = (%v, %v), want (%v, true)", value, got, ok, value)
		}
	}

	for _, value := range []any{"true", 1.0, nil, []any{}} {
		checker := &validate.Checker{}
		if got, ok := checker.Boolean(value, "$.enabled"); ok || got {
			t.Fatalf("Boolean(%T %v) = (%v, %v), want (false, false)", value, value, got, ok)
		}
		if len(checker.Issues) != 1 {
			t.Fatalf("Boolean(%T %v) recorded %d issues, want 1", value, value, len(checker.Issues))
		}
		issue := checker.Issues[0]
		if issue.Path != "$.enabled" || issue.Code != validate.CodeInvalidType || issue.Message != "expected a boolean" {
			t.Fatalf("issue = %+v", issue)
		}
	}
}

func TestStringArray__accepts_non_empty_strings(t *testing.T) {
	checker := &validate.Checker{}
	got, ok := checker.StringArray([]any{"read", "write"}, "$.permissions")
	if !ok || len(got) != 2 || got[0] != "read" || got[1] != "write" {
		t.Fatalf("StringArray() = (%v, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("valid array recorded issues: %+v", checker.Issues)
	}
}

func TestStringArray__rejects_non_string_element_but_keeps_the_rest(t *testing.T) {
	checker := &validate.Checker{}
	got, ok := checker.StringArray([]any{"read", 7.0, "", "write"}, "$.permissions")
	if !ok {
		t.Fatal("StringArray() rejected the array itself")
	}
	if len(got) != 2 || got[0] != "read" || got[1] != "write" {
		t.Fatalf("StringArray() = %v, want [read write]", got)
	}
	if len(checker.Issues) != 2 {
		t.Fatalf("got %d issues, want 2: %+v", len(checker.Issues), checker.Issues)
	}
	if checker.Issues[0].Path != "$.permissions[1]" || checker.Issues[0].Code != validate.CodeInvalidType {
		t.Fatalf("first issue = %+v", checker.Issues[0])
	}
	if checker.Issues[1].Path != "$.permissions[2]" || checker.Issues[1].Code != validate.CodeInvalidType {
		t.Fatalf("second issue = %+v", checker.Issues[1])
	}
}

func TestStringArray__rejects_non_array_value(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.StringArray("read,write", "$.permissions"); ok || got != nil {
		t.Fatalf("StringArray(string) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 {
		t.Fatalf("got %d issues, want 1", len(checker.Issues))
	}
	if checker.Issues[0].Path != "$.permissions" || checker.Issues[0].Message != "expected an array" {
		t.Fatalf("issue = %+v", checker.Issues[0])
	}
}

func TestRequireString__reads_present_and_reports_absent(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.RequireString(map[string]any{"name": "app"}, "name", "$"); !ok || got != "app" {
		t.Fatalf("RequireString(present) = (%q, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("present field recorded issues: %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.RequireString(map[string]any{}, "name", "$"); ok || got != "" {
		t.Fatalf("RequireString(absent) = (%q, %v), want (\"\", false)", got, ok)
	}
	if len(checker.Issues) != 1 {
		t.Fatalf("absent field recorded %d issues, want 1", len(checker.Issues))
	}
	if checker.Issues[0].Path != "$.name" || checker.Issues[0].Code != validate.CodeMissingField {
		t.Fatalf("issue = %+v", checker.Issues[0])
	}
}

func TestRequireRecord__reads_present_and_reports_absent(t *testing.T) {
	checker := &validate.Checker{}
	got, ok := checker.RequireRecord(map[string]any{"spec": map[string]any{"x": 1.0}}, "spec", "$")
	if !ok || got["x"] != 1.0 {
		t.Fatalf("RequireRecord(present) = (%v, %v)", got, ok)
	}

	checker = &validate.Checker{}
	if got, ok := checker.RequireRecord(map[string]any{}, "spec", "$"); ok || got != nil {
		t.Fatalf("RequireRecord(absent) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Path != "$.spec" || checker.Issues[0].Code != validate.CodeMissingField {
		t.Fatalf("issues = %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.RequireRecord(map[string]any{"spec": "text"}, "spec", "$"); ok || got != nil {
		t.Fatalf("RequireRecord(wrong type) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Code != validate.CodeInvalidType || checker.Issues[0].Path != "$.spec" {
		t.Fatalf("issues = %+v", checker.Issues)
	}
}

func TestRequireArray__reads_present_and_reports_absent(t *testing.T) {
	checker := &validate.Checker{}
	got, ok := checker.RequireArray(map[string]any{"items": []any{"a"}}, "items", "$")
	if !ok || len(got) != 1 || got[0] != "a" {
		t.Fatalf("RequireArray(present) = (%v, %v)", got, ok)
	}

	checker = &validate.Checker{}
	if got, ok := checker.RequireArray(map[string]any{}, "items", "$"); ok || got != nil {
		t.Fatalf("RequireArray(absent) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Path != "$.items" || checker.Issues[0].Code != validate.CodeMissingField {
		t.Fatalf("issues = %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.RequireArray(map[string]any{"items": "text"}, "items", "$"); ok || got != nil {
		t.Fatalf("RequireArray(wrong type) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Code != validate.CodeInvalidType {
		t.Fatalf("issues = %+v", checker.Issues)
	}
}

func TestRequireStringArray__reads_present_and_reports_absent(t *testing.T) {
	checker := &validate.Checker{}
	got, ok := checker.RequireStringArray(map[string]any{"permissions": []any{"read"}}, "permissions", "$")
	if !ok || len(got) != 1 || got[0] != "read" {
		t.Fatalf("RequireStringArray(present) = (%v, %v)", got, ok)
	}

	checker = &validate.Checker{}
	if got, ok := checker.RequireStringArray(map[string]any{}, "permissions", "$"); ok || got != nil {
		t.Fatalf("RequireStringArray(absent) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Path != "$.permissions" || checker.Issues[0].Code != validate.CodeMissingField {
		t.Fatalf("issues = %+v", checker.Issues)
	}
}

func TestRequireNumber__reads_present_and_reports_absent(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.RequireNumber(map[string]any{"replicas": 3.0}, "replicas", "$", true); !ok || got != 3 {
		t.Fatalf("RequireNumber(present) = (%v, %v)", got, ok)
	}

	checker = &validate.Checker{}
	if got, ok := checker.RequireNumber(map[string]any{}, "replicas", "$", false); ok || got != 0 {
		t.Fatalf("RequireNumber(absent) = (%v, %v), want (0, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Path != "$.replicas" || checker.Issues[0].Code != validate.CodeMissingField {
		t.Fatalf("issues = %+v", checker.Issues)
	}
}

func TestRequireBoolean__reads_present_and_reports_absent(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.RequireBoolean(map[string]any{"enabled": true}, "enabled", "$"); !ok || !got {
		t.Fatalf("RequireBoolean(present) = (%v, %v)", got, ok)
	}

	checker = &validate.Checker{}
	if got, ok := checker.RequireBoolean(map[string]any{}, "enabled", "$"); ok || got {
		t.Fatalf("RequireBoolean(absent) = (%v, %v), want (false, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Path != "$.enabled" || checker.Issues[0].Code != validate.CodeMissingField {
		t.Fatalf("issues = %+v", checker.Issues)
	}
}

func TestOptionalString__handles_absent_null_and_value(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.OptionalString(map[string]any{}, "description", "$"); ok || got != "" {
		t.Fatalf("OptionalString(absent) = (%q, %v), want (\"\", false)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("absence recorded issues: %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.OptionalString(map[string]any{"description": nil}, "description", "$"); ok || got != "" {
		t.Fatalf("OptionalString(null) = (%q, %v), want (\"\", false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Code != validate.CodeInvalidType || checker.Issues[0].Path != "$.description" {
		t.Fatalf("null issues = %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.OptionalString(map[string]any{"description": "text"}, "description", "$"); !ok || got != "text" {
		t.Fatalf("OptionalString(value) = (%q, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("value recorded issues: %+v", checker.Issues)
	}
}

func TestOptionalRecord__handles_absent_null_and_value(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.OptionalRecord(map[string]any{}, "spec", "$"); ok || got != nil {
		t.Fatalf("OptionalRecord(absent) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("absence recorded issues: %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.OptionalRecord(map[string]any{"spec": nil}, "spec", "$"); ok || got != nil {
		t.Fatalf("OptionalRecord(null) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Code != validate.CodeInvalidType {
		t.Fatalf("null issues = %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.OptionalRecord(map[string]any{"spec": map[string]any{"x": 1.0}}, "spec", "$"); !ok || got["x"] != 1.0 {
		t.Fatalf("OptionalRecord(value) = (%v, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("value recorded issues: %+v", checker.Issues)
	}
}

func TestOptionalArray__handles_absent_null_and_value(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.OptionalArray(map[string]any{}, "items", "$"); ok || got != nil {
		t.Fatalf("OptionalArray(absent) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("absence recorded issues: %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.OptionalArray(map[string]any{"items": nil}, "items", "$"); ok || got != nil {
		t.Fatalf("OptionalArray(null) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Code != validate.CodeInvalidType {
		t.Fatalf("null issues = %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.OptionalArray(map[string]any{"items": []any{"a"}}, "items", "$"); !ok || len(got) != 1 || got[0] != "a" {
		t.Fatalf("OptionalArray(value) = (%v, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("value recorded issues: %+v", checker.Issues)
	}
}

func TestOptionalStringArray__handles_absent_null_and_value(t *testing.T) {
	checker := &validate.Checker{}
	if got, ok := checker.OptionalStringArray(map[string]any{}, "permissions", "$"); ok || got != nil {
		t.Fatalf("OptionalStringArray(absent) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("absence recorded issues: %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.OptionalStringArray(map[string]any{"permissions": nil}, "permissions", "$"); ok || got != nil {
		t.Fatalf("OptionalStringArray(null) = (%v, %v), want (nil, false)", got, ok)
	}
	if len(checker.Issues) != 1 || checker.Issues[0].Code != validate.CodeInvalidType {
		t.Fatalf("null issues = %+v", checker.Issues)
	}

	checker = &validate.Checker{}
	if got, ok := checker.OptionalStringArray(map[string]any{"permissions": []any{"read", "write"}}, "permissions", "$"); !ok || len(got) != 2 || got[1] != "write" {
		t.Fatalf("OptionalStringArray(value) = (%v, %v)", got, ok)
	}
	if len(checker.Issues) != 0 {
		t.Fatalf("value recorded issues: %+v", checker.Issues)
	}
}
