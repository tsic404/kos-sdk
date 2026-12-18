package manifest_test

// Covers SDK-AC-4 / SDK-AC-5's framework API 1.3 floor (SDK-C-3, SDK-C-4,
// KOSD-C-16): declaring runtime.sharedClassDelete or enabling matchTargetUID
// requires a non-empty, satisfiable frameworkVersion range that admits nothing
// below 1.3 on the major.minor axis. The packaging tests exercise the same
// checks through the pack entry.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/manifest"
	"github.com/tsic404/kos-sdk/validate"
)

func sharedClassDeleteRuntime() map[string]any {
	return map[string]any{
		"image": sdktest.RuntimeImage,
		"sharedClassDelete": []any{
			map[string]any{"group": "desktop.kos.example", "resource": "desktopentries"},
		},
	}
}

func uidMatchReference() map[string]any {
	return map[string]any{
		"path":           "spec.applicationRef",
		"group":          "apps.kos.example",
		"kind":           "Application",
		"matchTargetUID": true,
	}
}

func runtimeFloorExtensions(frameworkVersion string) map[string]map[string]any {
	return map[string]map[string]any{
		"runtime.sharedClassDelete": sdktest.RuntimeControllerExtension(frameworkVersion, sharedClassDeleteRuntime()),
		"matchTargetUID":            sdktest.UIDReferenceExtension(frameworkVersion, uidMatchReference()),
	}
}

// withUnrelatedPayload adds a contribution value the packer can encode but a
// float64 decode cannot hold, beside the runtime field under test.
func withUnrelatedPayload(declaration map[string]any) map[string]any {
	contributions := declaration["contributions"].(map[string]any)
	contributions["settings"] = []any{map[string]any{"weight": json.Number("1e400")}}
	return declaration
}

func roleSetWithRuntimeField(frameworkVersion, field string) map[string]any {
	declaration := sdktest.ActionPageExtension(frameworkVersion,
		sdktest.PageAction(map[string]any{"requiredRoles": []any{"Owner"}}))
	contributions := declaration["contributions"].(map[string]any)
	switch field {
	case "runtime.sharedClassDelete":
		contributions["controllers"] = []any{
			map[string]any{"id": "desktop-entry", "runtime": sharedClassDeleteRuntime()},
		}
	case "matchTargetUID":
		declaration["apiGroup"] = "desktop.kos.example"
		contributions["objectClasses"] = []any{
			map[string]any{
				"group":      "desktop.kos.example",
				"kind":       "DesktopEntry",
				"resource":   "desktopentries",
				"versions":   []any{"v1"},
				"namespaced": true,
				"references": []any{uidMatchReference()},
			},
		}
	}
	return declaration
}

func frameworkIssueMessages(issues []validate.Issue, code validate.Code) []string {
	var messages []string
	for _, issue := range issues {
		if issue.Path == "$.frameworkVersion" && issue.Code == code {
			messages = append(messages, issue.Message)
		}
	}
	return messages
}

func requireFrameworkMessage(t *testing.T, messages []string, wants ...string) {
	t.Helper()
	for _, message := range messages {
		matched := true
		for _, want := range wants {
			if !strings.Contains(message, want) {
				matched = false
				break
			}
		}
		if matched {
			return
		}
	}
	t.Fatalf("no frameworkVersion diagnostic states %v; got %v", wants, messages)
}

func requireFrameworkFloorIssue(t *testing.T, issues []validate.Issue, code validate.Code, wants ...string) {
	t.Helper()
	issue, ok := findIssue(issues, "$.frameworkVersion", code)
	if !ok {
		t.Fatalf("expected a %s issue at $.frameworkVersion, got %v", code, issues)
	}
	for _, want := range wants {
		if !strings.Contains(issue.Message, want) {
			t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
		}
	}
}

// TestValidateExtension__accepts_runtime_fields_on_framework_1_3 keeps the target
// ranges that admit no version under 1.3 and checks that the used fields survive
// into the produced manifest.
func TestValidateExtension__accepts_runtime_fields_on_framework_1_3(t *testing.T) {
	ranges := []string{
		"1.3",
		">=1.3 <2.0",
		">=2.0",
		">1.2 <2.0",
		">1.2",
		">=1.3.0 <1.4",
		"=1.3",
	}
	for field, declaration := range runtimeFloorExtensions("1.3") {
		for _, frameworkVersion := range ranges {
			t.Run(field+"/"+frameworkVersion, func(t *testing.T) {
				candidate := declaration
				candidate["frameworkVersion"] = frameworkVersion

				result := manifest.ValidateExtensionManifest(candidate)
				if !result.OK() {
					t.Fatalf("%s on %q was rejected: %v", field, frameworkVersion, result.Issues)
				}
				assertRuntimeFieldRetained(t, jsonObject(t, result.Manifest), field)
			})
		}
	}
}

// TestValidateExtension__rejects_runtime_fields_below_framework_1_3 covers the
// range half of SDK-TC-4: a target admitting 1.2 or below is refused at
// $.frameworkVersion, naming the range, the field used and the 1.3 floor.
func TestValidateExtension__rejects_runtime_fields_below_framework_1_3(t *testing.T) {
	for _, frameworkVersion := range []string{">=1.2 <2.0", "1.2", "<2.0", ">=1.0", "=1.2", ">=1.2.0 <1.3"} {
		for field, declaration := range runtimeFloorExtensions(frameworkVersion) {
			t.Run(field+"/"+frameworkVersion, func(t *testing.T) {
				result := manifest.ValidateExtensionManifest(declaration)
				if result.OK() {
					t.Fatalf("%s on %q was accepted", field, frameworkVersion)
				}
				if result.Manifest != nil {
					t.Fatal("a rejected manifest must not yield an artifact")
				}
				requireFrameworkFloorIssue(t, result.Issues, validate.CodeInvalidValue, frameworkVersion, field, "1.3")
			})
		}
	}
}

// TestValidateExtension__rejects_runtime_fields_with_no_axis_version covers the
// discrete major.minor axis at the 1.3 floor: a range with no axis version is
// unsatisfiable even when a dense version space would hold a patch release.
func TestValidateExtension__rejects_runtime_fields_with_no_axis_version(t *testing.T) {
	for _, frameworkVersion := range []string{">1.3 <1.4", ">=1.3 <1.3", ">1.2 <1.3", ">=1.3.1 <1.4"} {
		for field, declaration := range runtimeFloorExtensions(frameworkVersion) {
			t.Run(field+"/"+frameworkVersion, func(t *testing.T) {
				result := manifest.ValidateExtensionManifest(declaration)
				if result.OK() {
					t.Fatalf("%s on %q was accepted", field, frameworkVersion)
				}
				requireFrameworkFloorIssue(t, result.Issues, validate.CodeInvalidValue, frameworkVersion, field, "1.3")
			})
		}
	}
}

// TestValidateExtension__rejects_unusable_framework_range_for_runtime_fields
// keeps the remaining range refusals apart: missing, empty, null, non-string
// and unreadable values each report at $.frameworkVersion with the field and
// the 1.3 floor.
func TestValidateExtension__rejects_unusable_framework_range_for_runtime_fields(t *testing.T) {
	cases := []struct {
		name             string
		frameworkVersion any
		omit             bool
		code             validate.Code
		messageHas       []string
	}{
		{name: "missing target", omit: true, code: validate.CodeMissingField, messageHas: []string{"missing", "1.3"}},
		{name: "empty target", frameworkVersion: "", code: validate.CodeInvalidValue, messageHas: []string{"empty", "1.3"}},
		{name: "null target", frameworkVersion: nil, code: validate.CodeInvalidValue, messageHas: []string{"null", "1.3"}},
		{name: "number target", frameworkVersion: 13, code: validate.CodeInvalidValue, messageHas: []string{"13", "1.3"}},
		{name: "not a number sequence", frameworkVersion: "latest", code: validate.CodeInvalidValue, messageHas: []string{`"latest"`, "1.3"}},
		{name: "empty comparator", frameworkVersion: ">=1.3 <", code: validate.CodeInvalidValue, messageHas: []string{">=1.3 <", "1.3"}},
	}
	for _, frameworkVersion := range []string{"runtime.sharedClassDelete", "matchTargetUID"} {
		for _, testCase := range cases {
			t.Run(frameworkVersion+"/"+testCase.name, func(t *testing.T) {
				declaration := runtimeFloorExtensions(">=1.3 <2.0")[frameworkVersion]
				if testCase.omit {
					delete(declaration, "frameworkVersion")
				} else {
					declaration["frameworkVersion"] = testCase.frameworkVersion
				}

				result := manifest.ValidateExtensionManifest(declaration)
				if result.OK() {
					t.Fatalf("target %v with %s was accepted", testCase.frameworkVersion, frameworkVersion)
				}
				requireFrameworkFloorIssue(t, result.Issues, testCase.code, append(testCase.messageHas, frameworkVersion)...)
			})
		}
	}
}

// TestValidateExtension__raises_the_framework_floor_to_1_3_over_a_role_set
// checks the higher floor wins when a declaration uses both a 1.2 field and a
// 1.3 field.
func TestValidateExtension__raises_the_framework_floor_to_1_3_over_a_role_set(t *testing.T) {
	declaration := sdktest.ActionPageExtension(">=1.2 <2.0",
		sdktest.PageAction(map[string]any{"requiredRoles": []any{"Owner"}}))
	declaration["contributions"].(map[string]any)["controllers"] = []any{
		map[string]any{"id": "desktop-entry", "runtime": sharedClassDeleteRuntime()},
	}

	result := manifest.ValidateExtensionManifest(declaration)
	if result.OK() {
		t.Fatal("a role set with sharedClassDelete on >=1.2 <2.0 was accepted")
	}
	requireFrameworkFloorIssue(t, result.Issues, validate.CodeInvalidValue, ">=1.2 <2.0", "runtime.sharedClassDelete", "1.3")

	declaration["frameworkVersion"] = ">=1.3 <2.0"
	if result := manifest.ValidateExtensionManifest(declaration); !result.OK() {
		t.Fatalf("the same declaration on >=1.3 <2.0 was rejected: %v", result.Issues)
	}
}

// TestValidateExtension__names_every_runtime_field_requiring_1_3 keeps the
// diagnostic from hiding one of two fields that both need the 1.3 floor.
func TestValidateExtension__names_every_runtime_field_requiring_1_3(t *testing.T) {
	declaration := sdktest.UIDReferenceExtension(">=1.2 <2.0", uidMatchReference())
	declaration["contributions"].(map[string]any)["controllers"] = []any{
		map[string]any{"id": "desktop-entry", "runtime": sharedClassDeleteRuntime()},
	}

	result := manifest.ValidateExtensionManifest(declaration)
	if result.OK() {
		t.Fatal("sharedClassDelete with matchTargetUID on >=1.2 <2.0 was accepted")
	}
	requireFrameworkFloorIssue(t, result.Issues, validate.CodeInvalidValue,
		">=1.2 <2.0", "runtime.sharedClassDelete", "matchTargetUID", "1.3")
}

// TestValidateExtension__reports_every_unmet_framework_floor covers the mixed
// 1.2/1.3 case: when both gates fail, the $.frameworkVersion diagnostic names
// requiredRoles and its 1.2 floor as well as the 1.3 field and its 1.3 floor.
// When only the 1.3 gate fails, the satisfied 1.2 gate is not reported.
func TestValidateExtension__reports_every_unmet_framework_floor(t *testing.T) {
	for _, field := range []string{"runtime.sharedClassDelete", "matchTargetUID"} {
		t.Run(field+"/both gates fail", func(t *testing.T) {
			result := manifest.ValidateExtensionManifest(roleSetWithRuntimeField(">=1.0 <2.0", field))
			if result.OK() {
				t.Fatalf("requiredRoles with %s on >=1.0 <2.0 was accepted", field)
			}
			if result.Manifest != nil {
				t.Fatal("a rejected manifest must not yield an artifact")
			}
			messages := frameworkIssueMessages(result.Issues, validate.CodeInvalidValue)
			requireFrameworkMessage(t, messages, ">=1.0 <2.0", "requiredRoles", "1.2")
			requireFrameworkMessage(t, messages, ">=1.0 <2.0", field, "1.3")
		})
		t.Run(field+"/only the 1.3 gate fails", func(t *testing.T) {
			result := manifest.ValidateExtensionManifest(roleSetWithRuntimeField(">=1.2 <2.0", field))
			if result.OK() {
				t.Fatalf("requiredRoles with %s on >=1.2 <2.0 was accepted", field)
			}
			messages := frameworkIssueMessages(result.Issues, validate.CodeInvalidValue)
			requireFrameworkMessage(t, messages, ">=1.2 <2.0", field, "1.3")
			for _, message := range messages {
				if strings.Contains(message, "requiredRoles") {
					t.Fatalf("a satisfied 1.2 gate was reported: %q", message)
				}
			}
		})
	}
}

// TestValidateExtension__requires_framework_1_3_for_declared_empty_shared_class_delete
// keeps a declared [] apart from an omitted field: [] requests no permission but
// still triggers the 1.3 gate, and a compliant artifact keeps the key as [].
func TestValidateExtension__requires_framework_1_3_for_declared_empty_shared_class_delete(t *testing.T) {
	declaration := sdktest.RuntimeControllerExtension(">=1.2 <2.0", map[string]any{
		"image":             sdktest.RuntimeImage,
		"sharedClassDelete": []any{},
	})
	result := manifest.ValidateExtensionManifest(declaration)
	if result.OK() {
		t.Fatal("an explicit empty sharedClassDelete on >=1.2 <2.0 was accepted")
	}
	if result.Manifest != nil {
		t.Fatal("a rejected manifest must not yield an artifact")
	}
	requireFrameworkFloorIssue(t, result.Issues, validate.CodeInvalidValue, ">=1.2 <2.0", "runtime.sharedClassDelete", "1.3")

	declaration["frameworkVersion"] = ">=1.3 <2.0"
	result = manifest.ValidateExtensionManifest(declaration)
	if !result.OK() {
		t.Fatalf("an explicit empty sharedClassDelete on >=1.3 <2.0 was rejected: %v", result.Issues)
	}
	produced := jsonObject(t, result.Manifest)
	controllers := produced["contributions"].(map[string]any)["controllers"].([]any)
	runtime := controllers[0].(map[string]any)["runtime"].(map[string]any)
	requests, present := runtime["sharedClassDelete"].([]any)
	if !present || len(requests) != 0 {
		t.Fatalf("produced sharedClassDelete = %v, want a declared empty array", runtime["sharedClassDelete"])
	}
}

// TestValidateExtension__reports_framework_floor_on_malformed_shared_class_delete
// keeps the 1.3 floor tied to declaration presence rather than successful
// parsing: a null list or a declared empty list with no image still reports the
// version diagnostic beside the structural error, and on 1.3 only the structural
// error remains.
func TestValidateExtension__reports_framework_floor_on_malformed_shared_class_delete(t *testing.T) {
	cases := []struct {
		name    string
		runtime map[string]any
		path    string
		code    validate.Code
	}{
		{
			name:    "null list",
			runtime: map[string]any{"image": sdktest.RuntimeImage, "sharedClassDelete": nil},
			path:    "$.contributions.controllers[0].runtime.sharedClassDelete",
			code:    validate.CodeInvalidType,
		},
		{
			name:    "declared empty list without image",
			runtime: map[string]any{"sharedClassDelete": []any{}},
			path:    "$.contributions.controllers[0].runtime.image",
			code:    validate.CodeMissingField,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Run("below 1.3", func(t *testing.T) {
				result := manifest.ValidateExtensionManifest(sdktest.RuntimeControllerExtension(">=1.2 <2.0", testCase.runtime))
				if result.OK() {
					t.Fatal("a malformed sharedClassDelete on >=1.2 <2.0 was accepted")
				}
				if result.Manifest != nil {
					t.Fatal("a rejected manifest must not yield an artifact")
				}
				if !hasIssue(result.Issues, testCase.path, testCase.code) {
					t.Fatalf("expected a %s issue at %s, got %v", testCase.code, testCase.path, result.Issues)
				}
				requireFrameworkFloorIssue(t, result.Issues, validate.CodeInvalidValue, ">=1.2 <2.0", "runtime.sharedClassDelete", "1.3")
			})
			t.Run("on 1.3", func(t *testing.T) {
				result := manifest.ValidateExtensionManifest(sdktest.RuntimeControllerExtension(">=1.3 <2.0", testCase.runtime))
				if !hasIssue(result.Issues, testCase.path, testCase.code) {
					t.Fatalf("expected a %s issue at %s, got %v", testCase.code, testCase.path, result.Issues)
				}
				if _, ok := findIssue(result.Issues, "$.frameworkVersion", validate.CodeInvalidValue); ok {
					t.Fatalf("a malformed sharedClassDelete on >=1.3 <2.0 still reported a framework floor: %v", result.Issues)
				}
			})
		})
	}
}

// TestValidateExtension__reports_framework_floor_beside_unrelated_payload keeps
// the 1.3 floor independent of the whole contributions block decoding: an
// unrelated payload that is encodable but outside float64 must not hide the
// runtime field that raises the floor (SDK-C-3, KOSD-C-16).
func TestValidateExtension__reports_framework_floor_beside_unrelated_payload(t *testing.T) {
	for field, declaration := range runtimeFloorExtensions(">=1.2 <2.0") {
		t.Run(field+"/below 1.3", func(t *testing.T) {
			result := manifest.ValidateExtensionManifest(withUnrelatedPayload(declaration))
			if result.OK() {
				t.Fatalf("%s beside an unrelated payload on >=1.2 <2.0 was accepted", field)
			}
			if result.Manifest != nil {
				t.Fatal("a rejected manifest must not yield an artifact")
			}
			requireFrameworkFloorIssue(t, result.Issues, validate.CodeInvalidValue,
				">=1.2 <2.0", field, "1.3")
		})
		t.Run(field+"/on 1.3", func(t *testing.T) {
			compliant := withUnrelatedPayload(runtimeFloorExtensions(">=1.3 <2.0")[field])
			if result := manifest.ValidateExtensionManifest(compliant); !result.OK() {
				t.Fatalf("%s beside an unrelated payload on >=1.3 <2.0 was rejected: %v", field, result.Issues)
			}
		})
	}
	t.Run("no runtime field on 1.2", func(t *testing.T) {
		declaration := withUnrelatedPayload(sdktest.MinimalExtension())
		declaration["frameworkVersion"] = ">=1.2 <2.0"
		if result := manifest.ValidateExtensionManifest(declaration); !result.OK() {
			t.Fatalf("unrelated payload without a 1.3 field on >=1.2 <2.0 was rejected: %v", result.Issues)
		}
	})
}

// TestValidateExtension__needs_no_framework_floor_without_runtime_fields keeps
// declarations that do not request the 1.3 fields on the older range.
func TestValidateExtension__needs_no_framework_floor_without_runtime_fields(t *testing.T) {
	cases := map[string]map[string]any{
		"runtime without shared class delete": sdktest.RuntimeControllerExtension(">=1.0 <2.0", map[string]any{
			"image": sdktest.RuntimeImage,
		}),
		"reference with matchTargetUID false": sdktest.UIDReferenceExtension(">=1.0 <2.0", map[string]any{
			"path": "spec.applicationRef", "group": "apps.kos.example", "kind": "Application", "matchTargetUID": false,
		}),
		"reference without matchTargetUID": sdktest.UIDReferenceExtension(">=1.0 <2.0", map[string]any{
			"path": "spec.applicationRef", "group": "apps.kos.example", "kind": "Application",
		}),
	}
	for name, declaration := range cases {
		t.Run(name, func(t *testing.T) {
			if result := manifest.ValidateExtensionManifest(declaration); !result.OK() {
				t.Fatalf("declaration without a 1.3 field was rejected: %v", result.Issues)
			}
		})
	}
}

func assertRuntimeFieldRetained(t *testing.T, produced map[string]any, field string) {
	t.Helper()
	contributions := produced["contributions"].(map[string]any)
	switch field {
	case "runtime.sharedClassDelete":
		controllers := contributions["controllers"].([]any)
		runtime := controllers[0].(map[string]any)["runtime"].(map[string]any)
		requests, ok := runtime["sharedClassDelete"].([]any)
		if !ok || len(requests) != 1 {
			t.Fatalf("produced sharedClassDelete = %v", runtime["sharedClassDelete"])
		}
		request := requests[0].(map[string]any)
		if request["group"] != "desktop.kos.example" || request["resource"] != "desktopentries" {
			t.Fatalf("produced sharedClassDelete entry = %v", request)
		}
	case "matchTargetUID":
		classes := contributions["objectClasses"].([]any)
		references := classes[0].(map[string]any)["references"].([]any)
		reference := references[0].(map[string]any)
		if reference["matchTargetUID"] != true {
			t.Fatalf("produced reference = %v, want matchTargetUID true", reference)
		}
	}
}
