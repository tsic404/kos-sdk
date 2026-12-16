package manifest_test

// Covers SDK-AC-4 / SDK-AC-5's page action clauses (SDK-C-3, SDK-C-4): the
// extension manifest judges a Page action's role declaration and, when any
// action declares requiredRoles, the framework target range that key needs
// (KOSD-C-16, KOSD-C-18). The packaging tests exercise the same checks through
// the pack entry.

import (
	"slices"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/manifest"
	"github.com/tsic404/kos-sdk/validate"
)

const roleSetActionPath = "$.contributions.pages[0].actions[0]"

// TestValidateExtension__accepts_a_role_set_on_framework_1_2 keeps the target
// ranges KOSD-TC-229 accepts and both role-set forms: on the major.minor axis
// >1.1 already starts at 1.2, and [] is a declaration of its own rather than an
// omission.
func TestValidateExtension__accepts_a_role_set_on_framework_1_2(t *testing.T) {
	cases := []struct {
		name             string
		frameworkVersion string
		requiredRoles    []any
	}{
		{name: "bare 1.2 with an empty set", frameworkVersion: "1.2", requiredRoles: []any{}},
		{name: "range from 1.2 with a set", frameworkVersion: ">=1.2 <2.0", requiredRoles: []any{"Owner", "Member"}},
		{name: "range from 1.2 with an empty set", frameworkVersion: ">=1.2 <2.0", requiredRoles: []any{}},
		{name: "major version above the floor", frameworkVersion: ">=2.0", requiredRoles: []any{"Owner"}},
		{name: "exclusive bound on 1.1 starts at 1.2", frameworkVersion: ">1.1 <2.0", requiredRoles: []any{"Owner"}},
		{name: "exclusive bound on 1.1 without an upper bound", frameworkVersion: ">1.1", requiredRoles: []any{"Owner"}},
		{name: "inclusive bound above 1.1 starts at 1.2", frameworkVersion: ">=1.1.9 <2.0", requiredRoles: []any{"Owner"}},
		{name: "trailing zeros are the axis point", frameworkVersion: ">=1.2.0 <1.3", requiredRoles: []any{"Owner"}},
		{name: "deeper trailing zeros are the axis point", frameworkVersion: ">=1.2.0.0 <1.3", requiredRoles: []any{}},
		{name: "bare version with a trailing zero", frameworkVersion: "1.2.0", requiredRoles: []any{"Owner"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(testCase.frameworkVersion,
				sdktest.PageAction(map[string]any{"requiredRoles": testCase.requiredRoles}))

			result := manifest.ValidateExtensionManifest(declaration)
			if !result.OK() {
				t.Fatalf("a role set on %q was rejected: %v", testCase.frameworkVersion, result.Issues)
			}

			produced := jsonObject(t, result.Manifest)
			_, action := pageAndAction(t, produced)
			roles, ok := action["requiredRoles"].([]any)
			if !ok {
				t.Fatalf("the produced action carries no requiredRoles: %v", action)
			}
			if !slices.Equal(roles, testCase.requiredRoles) {
				t.Fatalf("produced requiredRoles = %v, want %v", roles, testCase.requiredRoles)
			}
		})
	}
}

// TestValidateExtension__rejects_a_role_set_below_framework_1_2 covers the
// negative half of KOSD-TC-229's range table: these ranges admit 1.0 or 1.1 on
// the major.minor axis, so the declaration is refused and the diagnostic names
// the range it read and the 1.2 the role set needs.
func TestValidateExtension__rejects_a_role_set_below_framework_1_2(t *testing.T) {
	for _, frameworkVersion := range []string{">=1.0 <2.0", "1.1", "<2.0", ">=1.0", "=1.1"} {
		t.Run(frameworkVersion, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(frameworkVersion,
				sdktest.PageAction(map[string]any{"requiredRoles": []any{"Owner"}}))

			result := manifest.ValidateExtensionManifest(declaration)
			if result.OK() {
				t.Fatalf("a role set on %q was accepted", frameworkVersion)
			}
			if result.Manifest != nil {
				t.Fatal("a rejected manifest must not yield an artifact")
			}
			issue, ok := findIssue(result.Issues, "$.frameworkVersion", validate.CodeInvalidValue)
			if !ok {
				t.Fatalf("expected an invalid-value issue at $.frameworkVersion, got %v", result.Issues)
			}
			for _, want := range []string{frameworkVersion, "requiredRoles", "1.2"} {
				if !strings.Contains(issue.Message, want) {
					t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
				}
			}
		})
	}
}

// TestValidateExtension__rejects_a_range_with_no_axis_version covers the
// discrete major.minor axis: >1.2 <1.3 and >=1.2 <1.2 admit no framework API
// version at all, even though a dense version space would hold 1.2.1. The
// trailing-zero rows are the neighbouring rejections of the >=1.2.0 <1.3
// acceptance: 1.2.0 is the axis point 1.2, while its exclusive and non-zero
// patch siblings start at 1.3.
func TestValidateExtension__rejects_a_range_with_no_axis_version(t *testing.T) {
	for _, frameworkVersion := range []string{
		">1.2 <1.3", ">=1.2 <1.2", ">2.0 <2.0", ">1.1 <1.2",
		">1.2.0 <1.3", ">=1.2.1 <1.3", ">=1.2.0 <1.2",
	} {
		t.Run(frameworkVersion, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(frameworkVersion,
				sdktest.PageAction(map[string]any{"requiredRoles": []any{}}))

			result := manifest.ValidateExtensionManifest(declaration)
			if result.OK() {
				t.Fatalf("a role set on %q was accepted", frameworkVersion)
			}
			issue, ok := findIssue(result.Issues, "$.frameworkVersion", validate.CodeInvalidValue)
			if !ok {
				t.Fatalf("expected an invalid-value issue at $.frameworkVersion, got %v", result.Issues)
			}
			for _, want := range []string{frameworkVersion, "requiredRoles", "1.2"} {
				if !strings.Contains(issue.Message, want) {
					t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
				}
			}
		})
	}
}

// TestValidateExtension__rejects_an_unusable_framework_range_for_a_role_set
// covers the remaining range refusals and keeps their reasons apart: a missing
// field, an empty declaration, a null, another non-string and an unreadable
// range each report at $.frameworkVersion with a diagnostic that names what was
// declared.
func TestValidateExtension__rejects_an_unusable_framework_range_for_a_role_set(t *testing.T) {
	cases := []struct {
		name             string
		frameworkVersion any
		omit             bool
		code             validate.Code
		messageHas       []string
	}{
		{name: "missing target", omit: true, code: validate.CodeMissingField, messageHas: []string{"missing", "1.2"}},
		{name: "empty target", frameworkVersion: "", code: validate.CodeInvalidValue, messageHas: []string{"empty", "requiredRoles", "1.2"}},
		{name: "null target", frameworkVersion: nil, code: validate.CodeInvalidValue, messageHas: []string{"null", "requiredRoles", "1.2"}},
		{name: "number target", frameworkVersion: 12, code: validate.CodeInvalidValue, messageHas: []string{"12", "requiredRoles", "1.2"}},
		{name: "not a number sequence", frameworkVersion: "latest", code: validate.CodeInvalidValue, messageHas: []string{`"latest"`, "requiredRoles", "1.2"}},
		{name: "empty comparator", frameworkVersion: ">=1.2 <", code: validate.CodeInvalidValue, messageHas: []string{">=1.2 <", "requiredRoles", "1.2"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(">=1.2 <2.0",
				sdktest.PageAction(map[string]any{"requiredRoles": []any{"Owner"}}))
			if testCase.omit {
				delete(declaration, "frameworkVersion")
			} else {
				declaration["frameworkVersion"] = testCase.frameworkVersion
			}

			result := manifest.ValidateExtensionManifest(declaration)
			if result.OK() {
				t.Fatalf("target %v with a role set was accepted", testCase.frameworkVersion)
			}
			issue, ok := findIssue(result.Issues, "$.frameworkVersion", testCase.code)
			if !ok {
				t.Fatalf("expected a %s issue at $.frameworkVersion, got %v", testCase.code, result.Issues)
			}
			for _, want := range testCase.messageHas {
				if !strings.Contains(issue.Message, want) {
					t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
				}
			}
		})
	}
}

// TestValidateExtension__reports_both_diagnostics_for_a_null_role_set covers
// KOSD-TC-229's combined illegal-action step: requiredRoles: null makes the
// action invalid and still raises the framework floor, so one validation
// reports the action field and the target range.
func TestValidateExtension__reports_both_diagnostics_for_a_null_role_set(t *testing.T) {
	declaration := sdktest.ActionPageExtension(">=1.0 <2.0",
		sdktest.PageAction(map[string]any{"requiredRoles": nil}))

	result := manifest.ValidateExtensionManifest(declaration)
	if result.OK() {
		t.Fatal("a null role set on a low range was accepted")
	}
	if !hasIssue(result.Issues, roleSetActionPath+".requiredRoles", validate.CodeInvalidType) {
		t.Fatalf("expected an invalid-type issue at the action field, got %v", result.Issues)
	}
	issue, ok := findIssue(result.Issues, "$.frameworkVersion", validate.CodeInvalidValue)
	if !ok {
		t.Fatalf("expected an invalid-value issue at $.frameworkVersion, got %v", result.Issues)
	}
	for _, want := range []string{">=1.0 <2.0", "requiredRoles", "1.2"} {
		if !strings.Contains(issue.Message, want) {
			t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
		}
	}
}

// TestValidateExtension__rejects_an_illegal_action_role_field covers KOSD-TC-229's
// illegal-action steps: null, a non-array, an out-of-set or wrong-case element, a
// repeated element, and both keys together (the legacy one even when empty) each
// make the declaration invalid at the page, action and field they sit on.
func TestValidateExtension__rejects_an_illegal_action_role_field(t *testing.T) {
	cases := []struct {
		name       string
		action     map[string]any
		path       string
		code       validate.Code
		messageHas string
	}{
		{name: "null role set", action: map[string]any{"requiredRoles": nil}, path: roleSetActionPath + ".requiredRoles", code: validate.CodeInvalidType},
		{name: "role set is not an array", action: map[string]any{"requiredRoles": "Owner"}, path: roleSetActionPath + ".requiredRoles", code: validate.CodeInvalidType},
		{name: "element is not a string", action: map[string]any{"requiredRoles": []any{1}}, path: roleSetActionPath + ".requiredRoles[0]", code: validate.CodeInvalidType},
		{name: "role is out of the set", action: map[string]any{"requiredRoles": []any{"Admin"}}, path: roleSetActionPath + ".requiredRoles[0]", code: validate.CodeInvalidValue, messageHas: "Admin"},
		{name: "role case does not match", action: map[string]any{"requiredRoles": []any{"owner"}}, path: roleSetActionPath + ".requiredRoles[0]", code: validate.CodeInvalidValue, messageHas: "owner"},
		{name: "role appears twice", action: map[string]any{"requiredRoles": []any{"Owner", "Owner"}}, path: roleSetActionPath + ".requiredRoles[1]", code: validate.CodeInvalidValue, messageHas: "twice"},
		{name: "both keys", action: map[string]any{"requiredRoles": []any{"Owner"}, "requiredRole": "Member"}, path: roleSetActionPath + ".requiredRoles", code: validate.CodeInvalidValue, messageHas: "requiredRole"},
		{name: "both keys with an empty legacy value", action: map[string]any{"requiredRoles": []any{}, "requiredRole": ""}, path: roleSetActionPath + ".requiredRoles", code: validate.CodeInvalidValue, messageHas: "requiredRole"},
		{name: "legacy role is out of the set", action: map[string]any{"requiredRole": "admin"}, path: roleSetActionPath + ".requiredRole", code: validate.CodeInvalidValue, messageHas: "admin"},
		{name: "legacy role is not a string", action: map[string]any{"requiredRole": 1}, path: roleSetActionPath + ".requiredRole", code: validate.CodeInvalidType},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(">=1.2 <2.0", sdktest.PageAction(testCase.action))

			result := manifest.ValidateExtensionManifest(declaration)
			if result.OK() {
				t.Fatal("an illegal action role declaration was accepted")
			}
			if result.Manifest != nil {
				t.Fatal("a rejected manifest must not yield an artifact")
			}
			issue, ok := findIssue(result.Issues, testCase.path, testCase.code)
			if !ok {
				t.Fatalf("expected a %s issue at %s, got %v", testCase.code, testCase.path, result.Issues)
			}
			if testCase.messageHas != "" && !strings.Contains(issue.Message, testCase.messageHas) {
				t.Fatalf("diagnostic %q does not explain the violation with %q", issue.Message, testCase.messageHas)
			}
		})
	}
}

// TestValidateExtension__judges_go_native_role_slices_like_the_archive keeps
// the judgment equal to the JSON the packer writes: a Go caller's non-nil typed
// slice becomes an array and stays legal, while a nil slice becomes null and is
// refused, exactly as the same package would be after Verify decodes it
// (SDK-C-3, SDK-C-4).
func TestValidateExtension__judges_go_native_role_slices_like_the_archive(t *testing.T) {
	cases := []struct {
		name      string
		roles     any
		present   bool
		wantOK    bool
		wantRoles []any
	}{
		{name: "typed slice with a role", roles: []manifest.Role{manifest.RoleOwner}, present: true, wantOK: true, wantRoles: []any{"Owner"}},
		{name: "typed empty slice", roles: []manifest.Role{}, present: true, wantOK: true, wantRoles: []any{}},
		{name: "untyped empty slice", roles: []any{}, present: true, wantOK: true, wantRoles: []any{}},
		{name: "typed nil slice", roles: []manifest.Role(nil), present: true},
		{name: "untyped nil slice", roles: []any(nil), present: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(">=1.2 <2.0",
				sdktest.PageAction(map[string]any{"requiredRoles": testCase.roles}))

			result := manifest.ValidateExtensionManifest(declaration)
			if result.OK() != testCase.wantOK {
				t.Fatalf("judgment = %v, want %v (issues %v)", result.OK(), testCase.wantOK, result.Issues)
			}
			if !testCase.wantOK {
				if !hasIssue(result.Issues, roleSetActionPath+".requiredRoles", validate.CodeInvalidType) {
					t.Fatalf("expected a null diagnostic at the action field, got %v", result.Issues)
				}
				return
			}

			produced := jsonObject(t, result.Manifest)
			_, action := pageAndAction(t, produced)
			roles, ok := action["requiredRoles"].([]any)
			if !ok || !slices.Equal(roles, testCase.wantRoles) {
				t.Fatalf("produced requiredRoles = %v, want %v", action["requiredRoles"], testCase.wantRoles)
			}
		})
	}
}

// TestValidateExtension__accepts_the_legacy_single_role keeps the older
// declaration working on its own: requiredRole alone needs no 1.2 target, an
// empty value limits no role, and the two keys stay independent of each other.
func TestValidateExtension__accepts_the_legacy_single_role(t *testing.T) {
	cases := []struct {
		name         string
		requiredRole any
	}{
		{name: "named role", requiredRole: "Guest"},
		{name: "empty value", requiredRole: ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(">=1.0 <2.0",
				sdktest.PageAction(map[string]any{"requiredRole": testCase.requiredRole}))

			if result := manifest.ValidateExtensionManifest(declaration); !result.OK() {
				t.Fatalf("legacy requiredRole was rejected: %v", result.Issues)
			}
		})
	}
}

// TestValidateExtension__keeps_the_role_set_forms_apart checks that the SDK does
// not fold the three declarations into one: an omitted key stays absent, [] stays
// an empty array, and a set keeps its elements and order (KOSD-C-18, SDK-C-4).
func TestValidateExtension__keeps_the_role_set_forms_apart(t *testing.T) {
	declaration := sdktest.ActionPageExtension(">=1.2 <2.0",
		sdktest.PageAction(nil),
		sdktest.PageAction(map[string]any{"requiredRoles": []any{}}),
		sdktest.PageAction(map[string]any{"requiredRoles": []any{"Member", "Owner"}}))

	result := manifest.ValidateExtensionManifest(declaration)
	if !result.OK() {
		t.Fatalf("valid role-set forms were rejected: %v", result.Issues)
	}
	produced := jsonObject(t, result.Manifest)
	pages := produced["contributions"].(map[string]any)["pages"].([]any)
	actions := pages[0].(map[string]any)["actions"].([]any)

	if _, present := actions[0].(map[string]any)["requiredRoles"]; present {
		t.Fatalf("an omitted requiredRoles was written as %v", actions[0])
	}
	if roles, ok := actions[1].(map[string]any)["requiredRoles"].([]any); !ok || len(roles) != 0 {
		t.Fatalf("an explicit empty set was written as %v", actions[1])
	}
	roles, ok := actions[2].(map[string]any)["requiredRoles"].([]any)
	if !ok || !slices.Equal(roles, []any{"Member", "Owner"}) {
		t.Fatalf("a declared set was rewritten as %v", actions[2])
	}
}

// TestValidateExtension__needs_no_framework_floor_without_required_roles keeps
// the older declarations packing as before: a page without the new key and an
// extension without pages are not held to 1.2.
func TestValidateExtension__needs_no_framework_floor_without_required_roles(t *testing.T) {
	cases := map[string]map[string]any{
		"page without a role declaration": sdktest.ActionPageExtension(">=1.0 <2.0", sdktest.PageAction(nil)),
		"extension without pages":         sdktest.MinimalPageExtension(),
		"extension with a legacy role":    sdktest.ActionPageExtension(">=1.0 <2.0", sdktest.PageAction(map[string]any{"requiredRole": "Member"})),
	}
	for name, declaration := range cases {
		t.Run(name, func(t *testing.T) {
			if result := manifest.ValidateExtensionManifest(declaration); !result.OK() {
				t.Fatalf("declaration without requiredRoles was rejected: %v", result.Issues)
			}
		})
	}
}

func pageAndAction(t *testing.T, produced map[string]any) (map[string]any, map[string]any) {
	t.Helper()
	contributions, ok := produced["contributions"].(map[string]any)
	if !ok {
		t.Fatalf("contributions is not an object: %T", produced["contributions"])
	}
	pages, ok := contributions["pages"].([]any)
	if !ok || len(pages) == 0 {
		t.Fatalf("pages is not a non-empty array: %T", contributions["pages"])
	}
	page, ok := pages[0].(map[string]any)
	if !ok {
		t.Fatalf("page is not an object: %T", pages[0])
	}
	actions, ok := page["actions"].([]any)
	if !ok || len(actions) == 0 {
		t.Fatalf("actions is not a non-empty array: %T", page["actions"])
	}
	action, ok := actions[0].(map[string]any)
	if !ok {
		t.Fatalf("action is not an object: %T", actions[0])
	}
	return page, action
}

func findIssue(issues []validate.Issue, path string, code validate.Code) (validate.Issue, bool) {
	for _, issue := range issues {
		if issue.Path == path && issue.Code == code {
			return issue, true
		}
	}
	return validate.Issue{}, false
}
