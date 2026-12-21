package manifest_test

// Ported from the TC-numbered acceptance suites tests/acceptance/SDK-TC-4 and
// tests/acceptance/SDK-TC-5 (SDK-AC-4, SDK-TC-4, SDK-TC-5). The core-group read
// scope case of SDK-TC-4 exercises packaging.Pack and is covered by the
// packaging tests instead.

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/manifest"
	"github.com/tsic404/kos-sdk/validate"
)

// frameworkDeclarationFields is the declaration's field set as the framework
// fixes it (KOSD-C-18); the SDK may neither add nor drop an entry.
var frameworkDeclarationFields = []string{
	"identifier",
	"version",
	"frameworkVersion",
	"apiGroup",
	"contributions",
	"dependencies",
	"permissions",
	"configuration",
	"retention",
}

type manifestTarget int

const (
	targetExtension manifestTarget = iota
	targetApp
)

type missingFieldCase struct {
	name   string
	target manifestTarget
	path   string
	remove func() any
}

func withoutKey(key string) any {
	extension := sdktest.MinimalExtension()
	delete(extension, key)
	return extension
}

func withoutPermissionKey(key string) any {
	extension := sdktest.MinimalExtension()
	permissions := extension["permissions"].([]any)
	delete(permissions[0].(map[string]any), key)
	return extension
}

func withoutAppKey(key string) any {
	app := sdktest.MinimalApp()
	delete(app, key)
	return app
}

func withoutWindowKey(key string) any {
	app := sdktest.MinimalApp()
	delete(app["window"].(map[string]any), key)
	return app
}

// missingFieldCases covers all 23 required sites: 8 extension fields, one
// permission entry, 7 App fields and 7 window fields (KOSD-C-18, KOSD-C-73).
func missingFieldCases() []missingFieldCase {
	return []missingFieldCase{
		{"extension identifier", targetExtension, "$.identifier", func() any { return withoutKey("identifier") }},
		{"extension version", targetExtension, "$.version", func() any { return withoutKey("version") }},
		{"extension frameworkVersion", targetExtension, "$.frameworkVersion", func() any { return withoutKey("frameworkVersion") }},
		{"extension contributions", targetExtension, "$.contributions", func() any { return withoutKey("contributions") }},
		{"extension dependencies", targetExtension, "$.dependencies", func() any { return withoutKey("dependencies") }},
		{"extension permissions", targetExtension, "$.permissions", func() any { return withoutKey("permissions") }},
		{"extension configuration", targetExtension, "$.configuration", func() any { return withoutKey("configuration") }},
		{"extension retention", targetExtension, "$.retention", func() any { return withoutKey("retention") }},
		{"extension permission contribution", targetExtension, "$.permissions[0].contribution", func() any { return withoutPermissionKey("contribution") }},
		{"app id", targetApp, "$.id", func() any { return withoutAppKey("id") }},
		{"app name", targetApp, "$.name", func() any { return withoutAppKey("name") }},
		{"app version", targetApp, "$.version", func() any { return withoutAppKey("version") }},
		{"app icon", targetApp, "$.icon", func() any { return withoutAppKey("icon") }},
		{"app entry", targetApp, "$.entry", func() any { return withoutAppKey("entry") }},
		{"app window", targetApp, "$.window", func() any { return withoutAppKey("window") }},
		{"app permissions", targetApp, "$.permissions", func() any { return withoutAppKey("permissions") }},
		{"app window width", targetApp, "$.window.width", func() any { return withoutWindowKey("width") }},
		{"app window height", targetApp, "$.window.height", func() any { return withoutWindowKey("height") }},
		{"app window minWidth", targetApp, "$.window.minWidth", func() any { return withoutWindowKey("minWidth") }},
		{"app window minHeight", targetApp, "$.window.minHeight", func() any { return withoutWindowKey("minHeight") }},
		{"app window resizable", targetApp, "$.window.resizable", func() any { return withoutWindowKey("resizable") }},
		{"app window mode", targetApp, "$.window.mode", func() any { return withoutWindowKey("mode") }},
		{"app window defaultState", targetApp, "$.window.defaultState", func() any { return withoutWindowKey("defaultState") }},
	}
}

// TestValidateManifests__reject_every_missing_required_field keeps SDK-TC-4's
// missing-field table: a required field absent at any of the 23 contract sites
// must be reported and must yield no artifact.
func TestValidateManifests__reject_every_missing_required_field(t *testing.T) {
	for _, testCase := range missingFieldCases() {
		t.Run(testCase.name, func(t *testing.T) {
			input := testCase.remove()

			var issues []validate.Issue
			var produced bool
			switch testCase.target {
			case targetExtension:
				result := manifest.ValidateExtensionManifest(input)
				issues, produced = result.Issues, result.Manifest != nil
			case targetApp:
				result := manifest.ValidateAppManifest(input)
				issues, produced = result.Issues, result.Manifest != nil
			}

			if produced {
				t.Fatal("a rejected manifest must not yield an artifact")
			}
			if !hasIssue(issues, testCase.path, validate.CodeMissingField) {
				t.Fatalf("expected a missing-field issue at %s, got %v", testCase.path, issues)
			}
		})
	}
}

func TestValidateApp__rejects_a_permission_outside_the_fixed_set(t *testing.T) {
	app := sdktest.MinimalApp()
	app["permissions"] = []any{"clipboard-read", "camera"}

	result := manifest.ValidateAppManifest(app)

	if result.OK() {
		t.Fatal("an App requesting an undeclared permission was accepted")
	}
	if !hasIssue(result.Issues, "$.permissions[1]", validate.CodePermissionNotInSet) {
		t.Fatalf("expected a permission-not-in-set issue at $.permissions[1], got %v", result.Issues)
	}
	for _, issue := range result.Issues {
		if issue.Code == validate.CodePermissionNotInSet && !strings.Contains(issue.Message, "camera") {
			t.Fatalf("issue does not name the offending permission: %v", issue)
		}
	}
}

func TestValidateExtension__rejects_an_embedded_app_with_an_undeclared_permission(t *testing.T) {
	extension := sdktest.MinimalExtension()
	app := sdktest.MinimalApp()
	app["permissions"] = []any{"camera"}
	extension["contributions"].(map[string]any)["apps"] = []any{app}

	result := manifest.ValidateExtensionManifest(extension)

	if result.OK() {
		t.Fatal("an extension carrying an undeclared permission was accepted")
	}
	if !hasIssue(result.Issues, "$.contributions.apps[0].permissions[0]", validate.CodePermissionNotInSet) {
		t.Fatalf("expected the embedded App to be rejected at its own path, got %v", result.Issues)
	}
}

func TestValidateManifests__accept_valid_declarations(t *testing.T) {
	extension := manifest.ValidateExtensionManifest(sdktest.MinimalExtension())
	if !extension.OK() {
		t.Fatalf("valid extension rejected: %v", extension.Issues)
	}
	if extension.Manifest.Identifier != "kos.example.files" {
		t.Fatalf("unexpected extension identifier %q", extension.Manifest.Identifier)
	}
	if len(extension.Manifest.Contributions.ObjectClasses) != 1 {
		t.Fatalf("expected one object class, got %d", len(extension.Manifest.Contributions.ObjectClasses))
	}

	app := manifest.ValidateAppManifest(sdktest.MinimalApp())
	if !app.OK() {
		t.Fatalf("valid App rejected: %v", app.Issues)
	}
	if app.Manifest.Entry != "https://files.apps.kos.example/" {
		t.Fatalf("unexpected entry %q", app.Manifest.Entry)
	}
}

func TestValidateApp__turns_null_permissions_into_an_empty_set(t *testing.T) {
	app := sdktest.MinimalApp()
	app["permissions"] = nil

	result := manifest.ValidateAppManifest(app)
	if !result.OK() {
		t.Fatalf("an App declaring null permissions was rejected: %v", result.Issues)
	}
	if result.Manifest.Permissions == nil {
		t.Fatal("null permissions must produce an empty set, not a nil slice")
	}

	encoded, err := json.Marshal(result.Manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	var produced map[string]any
	if err := json.Unmarshal(encoded, &produced); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	permissions, ok := produced["permissions"].([]any)
	if !ok || len(permissions) != 0 {
		t.Fatalf("produced permissions = %v, want []", produced["permissions"])
	}
}

// The helpers below mirror SDK-TC-5's shape assertions.

func jsonObject(t *testing.T, value any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	return decoded
}

func keys(record map[string]any) []string {
	found := make([]string, 0, len(record))
	for key := range record {
		found = append(found, key)
	}
	sort.Strings(found)
	return found
}

func sortedCopy(values []string) []string {
	copied := append([]string(nil), values...)
	sort.Strings(copied)
	return copied
}

func firstEntry(t *testing.T, value any) map[string]any {
	t.Helper()
	entries, ok := value.([]any)
	if !ok || len(entries) == 0 {
		t.Fatalf("expected at least one entry, got %T", value)
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		t.Fatalf("entry is not an object: %T", entries[0])
	}
	return entry
}

func assertFieldsWithin(t *testing.T, what string, record map[string]any, allowed []string) {
	t.Helper()
	for _, key := range keys(record) {
		if !slices.Contains(allowed, key) {
			t.Fatalf("%s carries the field %q outside the framework's set %v", what, key, allowed)
		}
	}
}

func TestValidateExtension__produces_only_the_contract_field_set(t *testing.T) {
	result := manifest.ValidateExtensionManifest(sdktest.MinimalExtension())
	if !result.OK() {
		t.Fatalf("valid extension rejected: %v", result.Issues)
	}

	produced := jsonObject(t, result.Manifest)
	for _, key := range keys(produced) {
		if !slices.Contains(frameworkDeclarationFields, key) {
			t.Fatalf("the manifest carries the field %q outside the framework's set", key)
		}
	}
	for _, key := range []string{"identifier", "version", "frameworkVersion", "contributions", "dependencies", "permissions", "configuration", "retention"} {
		if _, ok := produced[key]; !ok {
			t.Fatalf("required field %q is missing from the produced manifest", key)
		}
	}

	contributions, ok := produced["contributions"].(map[string]any)
	if !ok {
		t.Fatalf("contributions is not an object: %T", produced["contributions"])
	}
	for _, key := range keys(contributions) {
		if !slices.Contains(manifest.ContributionClasses, key) {
			t.Fatalf("contributions carries an undefined class %q", key)
		}
	}
	for _, key := range []string{"objectClasses", "controllers", "capabilities", "pages"} {
		if _, ok := contributions[key]; !ok {
			t.Fatalf("declared contribution class %q is missing from the produced manifest", key)
		}
	}
}

// TestValidateExtension__matches_the_framework_declaration_shape checks every
// nested block the SDK writes against the framework's field set, so a re-added
// SDK field fails here rather than at the kernel reader.
func TestValidateExtension__matches_the_framework_declaration_shape(t *testing.T) {
	result := manifest.ValidateExtensionManifest(sdktest.MinimalExtension())
	if !result.OK() {
		t.Fatalf("valid extension rejected: %v", result.Issues)
	}
	produced := jsonObject(t, result.Manifest)

	contributions := produced["contributions"].(map[string]any)
	assertFieldsWithin(t, "object class", firstEntry(t, contributions["objectClasses"]),
		[]string{"group", "kind", "resource", "versions", "namespaced", "references"})
	assertFieldsWithin(t, "controller", firstEntry(t, contributions["controllers"]),
		[]string{"id", "manages", "scope"})

	permissions := produced["permissions"].([]any)
	permission := permissions[0].(map[string]any)
	assertFieldsWithin(t, "permission", permission,
		[]string{"contribution", "readScope", "requiredRole", "objectWriters"})
	readScope := permission["readScope"].(map[string]any)
	assertFieldsWithin(t, "read scope", readScope, []string{"groups", "kinds"})
	for _, key := range keys(readScope) {
		if key == "apiGroup" || key == "resources" {
			t.Fatalf("read scope carries the SDK shape %q, not the framework's groups and kinds", key)
		}
	}
	kind := readScope["kinds"].([]any)[0].(map[string]any)
	assertFieldsWithin(t, "read scope kind", kind, []string{"group", "kind"})

	assertFieldsWithin(t, "configuration", produced["configuration"].(map[string]any),
		[]string{"schema", "statusWriters", "conditions"})
	assertFieldsWithin(t, "dependencies", produced["dependencies"].(map[string]any),
		[]string{"capabilities", "components"})
	retention := produced["retention"].([]any)
	assertFieldsWithin(t, "retention", retention[0].(map[string]any),
		[]string{"resource", "keep", "externalReference"})

	for _, key := range []string{"id", "config", "status", "uninstallRetention"} {
		if _, ok := produced[key]; ok {
			t.Fatalf("the manifest carries the SDK field %q the framework does not define", key)
		}
	}
}

func TestValidateApp__produces_only_the_contract_field_set(t *testing.T) {
	result := manifest.ValidateAppManifest(sdktest.MinimalApp())
	if !result.OK() {
		t.Fatalf("valid App rejected: %v", result.Issues)
	}

	produced := jsonObject(t, result.Manifest)
	if !slices.Equal(keys(produced), sortedCopy(manifest.AppManifestFields)) {
		t.Fatalf("App field set = %v, want %v", keys(produced), manifest.AppManifestFields)
	}

	window, ok := produced["window"].(map[string]any)
	if !ok {
		t.Fatalf("window is not an object: %T", produced["window"])
	}
	if !slices.Equal(keys(window), sortedCopy(manifest.AppWindowFields)) {
		t.Fatalf("window field set = %v, want %v", keys(window), manifest.AppWindowFields)
	}
}

func TestValidateApp__leaves_absent_optional_fields_unset(t *testing.T) {
	app := sdktest.MinimalApp()
	delete(app, "backend")
	delete(app, "deepLinks")

	result := manifest.ValidateAppManifest(app)
	if !result.OK() {
		t.Fatalf("valid UI-only App rejected: %v", result.Issues)
	}

	produced := jsonObject(t, result.Manifest)
	required := []string{"id", "name", "version", "icon", "entry", "window", "permissions"}
	if !slices.Equal(keys(produced), sortedCopy(required)) {
		t.Fatalf("App field set = %v, want %v", keys(produced), required)
	}
}

func TestValidateManifests__reject_fields_outside_the_contract(t *testing.T) {
	app := sdktest.MinimalApp()
	app["sdkVersion"] = "0.1.0"
	appResult := manifest.ValidateAppManifest(app)
	if appResult.OK() {
		t.Fatal("an App carrying an SDK-specific field was accepted")
	}
	if !hasIssue(appResult.Issues, "$.sdkVersion", validate.CodeUnknownField) {
		t.Fatalf("expected an unknown-field issue for $.sdkVersion, got %v", appResult.Issues)
	}

	extension := sdktest.MinimalExtension()
	extension["sdkVersion"] = "0.1.0"
	extensionResult := manifest.ValidateExtensionManifest(extension)
	if extensionResult.OK() {
		t.Fatal("an extension carrying an SDK-specific field was accepted")
	}
	if !hasIssue(extensionResult.Issues, "$.sdkVersion", validate.CodeUnknownField) {
		t.Fatalf("expected an unknown-field issue for $.sdkVersion, got %v", extensionResult.Issues)
	}

	extension = sdktest.MinimalExtension()
	extension["contributions"].(map[string]any)["widgets"] = []any{}
	classResult := manifest.ValidateExtensionManifest(extension)
	if classResult.OK() {
		t.Fatal("an undefined contribution class was accepted")
	}
	if !hasIssue(classResult.Issues, "$.contributions.widgets", validate.CodeUnknownField) {
		t.Fatalf("expected an unknown-field issue for $.contributions.widgets, got %v", classResult.Issues)
	}
}

func TestValidateExtension__rejects_sdk_only_fields(t *testing.T) {
	extension := sdktest.MinimalExtension()
	extension["config"] = map[string]any{}
	extension["status"] = map[string]any{}
	extension["uninstallRetention"] = map[string]any{}

	result := manifest.ValidateExtensionManifest(extension)
	if result.OK() {
		t.Fatal("a declaration carrying the SDK's own fields was accepted")
	}
	for _, path := range []string{"$.config", "$.status", "$.uninstallRetention"} {
		if !hasIssue(result.Issues, path, validate.CodeUnknownField) {
			t.Fatalf("expected an unknown-field issue at %s, got %v", path, result.Issues)
		}
	}
}

func TestValidateExtension__requiresExactReadScopeForCoreEventObservation(t *testing.T) {
	extension := sdktest.MinimalExtension()
	controllers := extension["contributions"].(map[string]any)["controllers"].([]any)
	controllers[0].(map[string]any)["observes"] = []any{
		map[string]any{"group": "", "kind": "Event"},
	}
	if result := manifest.ValidateExtensionManifest(extension); !result.OK() {
		t.Fatalf("core Event observation with a read scope was rejected: %v", result.Issues)
	}

	permissions := extension["permissions"].([]any)
	readScope := permissions[0].(map[string]any)["readScope"].(map[string]any)
	readScope["kinds"] = []any{
		map[string]any{"group": "storage.kos.example", "kind": "Volume"},
	}
	result := manifest.ValidateExtensionManifest(extension)
	if result.OK() {
		t.Fatal("core Event observation without a read scope was accepted")
	}
	if !hasIssue(result.Issues, "$.contributions.controllers[0].observes[0]", validate.CodeInvalidValue) {
		t.Fatalf("expected an invalid-value issue at the Event observation, got %v", result.Issues)
	}

	readScope["kinds"] = []any{
		map[string]any{"group": "example.kos.tsic.top", "kind": "Event"},
	}
	result = manifest.ValidateExtensionManifest(extension)
	if result.OK() {
		t.Fatal("a non-core Event read scope satisfied the core Event observation")
	}
}
