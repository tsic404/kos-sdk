package packaging_test

import (
	"errors"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/packaging"
	"github.com/tsic404/kos-sdk/validate"
)

// TestPack__rejects_every_missing_declaration_field covers SDK-TC-4: the public
// pack entry, not only the validator, rejects a declaration that is missing any
// required field and yields no artifact. The table walks the 23 required sites
// of the extension contract (8 top-level fields, one permission entry, 7 App
// fields and 7 window fields).
func TestPack__rejects_every_missing_declaration_field(t *testing.T) {
	cases := []struct {
		name        string
		declaration func() map[string]any
		remove      func(map[string]any)
		path        string
	}{
		{name: "extension identifier", declaration: sdktest.MinimalPageExtension, remove: removeExtensionKey("identifier"), path: "$.identifier"},
		{name: "extension version", declaration: sdktest.MinimalPageExtension, remove: removeExtensionKey("version"), path: "$.version"},
		{name: "extension frameworkVersion", declaration: sdktest.MinimalPageExtension, remove: removeExtensionKey("frameworkVersion"), path: "$.frameworkVersion"},
		{name: "extension contributions", declaration: sdktest.MinimalPageExtension, remove: removeExtensionKey("contributions"), path: "$.contributions"},
		{name: "extension dependencies", declaration: sdktest.MinimalPageExtension, remove: removeExtensionKey("dependencies"), path: "$.dependencies"},
		{name: "extension permissions", declaration: sdktest.MinimalPageExtension, remove: removeExtensionKey("permissions"), path: "$.permissions"},
		{name: "extension configuration", declaration: sdktest.MinimalPageExtension, remove: removeExtensionKey("configuration"), path: "$.configuration"},
		{name: "extension retention", declaration: sdktest.MinimalPageExtension, remove: removeExtensionKey("retention"), path: "$.retention"},
		{
			name:        "permission contribution",
			declaration: sdktest.CoreGroupReadExtension,
			remove: func(declaration map[string]any) {
				delete(declaration["permissions"].([]any)[0].(map[string]any), "contribution")
			},
			path: "$.permissions[0].contribution",
		},
		{name: "app id", declaration: sdktest.MinimalWindowApp, remove: removeAppKey("id"), path: "$.contributions.apps[0].id"},
		{name: "app name", declaration: sdktest.MinimalWindowApp, remove: removeAppKey("name"), path: "$.contributions.apps[0].name"},
		{name: "app version", declaration: sdktest.MinimalWindowApp, remove: removeAppKey("version"), path: "$.contributions.apps[0].version"},
		{name: "app icon", declaration: sdktest.MinimalWindowApp, remove: removeAppKey("icon"), path: "$.contributions.apps[0].icon"},
		{name: "app entry", declaration: sdktest.MinimalWindowApp, remove: removeAppKey("entry"), path: "$.contributions.apps[0].entry"},
		{name: "app window", declaration: sdktest.MinimalWindowApp, remove: removeAppKey("window"), path: "$.contributions.apps[0].window"},
		{name: "app permissions", declaration: sdktest.MinimalWindowApp, remove: removeAppKey("permissions"), path: "$.contributions.apps[0].permissions"},
		{name: "app window width", declaration: sdktest.MinimalWindowApp, remove: removeWindowKey("width"), path: "$.contributions.apps[0].window.width"},
		{name: "app window height", declaration: sdktest.MinimalWindowApp, remove: removeWindowKey("height"), path: "$.contributions.apps[0].window.height"},
		{name: "app window minWidth", declaration: sdktest.MinimalWindowApp, remove: removeWindowKey("minWidth"), path: "$.contributions.apps[0].window.minWidth"},
		{name: "app window minHeight", declaration: sdktest.MinimalWindowApp, remove: removeWindowKey("minHeight"), path: "$.contributions.apps[0].window.minHeight"},
		{name: "app window resizable", declaration: sdktest.MinimalWindowApp, remove: removeWindowKey("resizable"), path: "$.contributions.apps[0].window.resizable"},
		{name: "app window mode", declaration: sdktest.MinimalWindowApp, remove: removeWindowKey("mode"), path: "$.contributions.apps[0].window.mode"},
		{name: "app window defaultState", declaration: sdktest.MinimalWindowApp, remove: removeWindowKey("defaultState"), path: "$.contributions.apps[0].window.defaultState"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := testCase.declaration()
			testCase.remove(declaration)

			pkg, archive, err := packaging.Pack(declaration, windowAssets())
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("pack = %v, want a rejection", err)
			}
			if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
				t.Fatal("a rejected declaration produced an artifact")
			}
			if !hasIssue(invalid.Issues, testCase.path, validate.CodeMissingField) {
				t.Fatalf("expected a missing-field issue at %s, got %v", testCase.path, invalid.Issues)
			}
		})
	}

	// The same inputs without the removal are accepted, so the rejections above
	// come from the missing field and not from the fixtures.
	for _, declaration := range []map[string]any{sdktest.MinimalPageExtension(), sdktest.MinimalWindowApp()} {
		if _, _, err := packaging.Pack(declaration, windowAssets()); err != nil {
			t.Fatalf("the unmodified declaration was rejected: %v", err)
		}
	}
}

// TestPack__rejects_an_app_permission_outside_the_fixed_set covers SDK-TC-3 and
// SDK-TC-4: the pack entry refuses an App that requests a permission outside the
// fixed set, reports it at the App's own path, and produces no artifact. The
// adjacent declaration with the empty set still packs.
func TestPack__rejects_an_app_permission_outside_the_fixed_set(t *testing.T) {
	declaration := sdktest.MinimalWindowApp()
	appOf(declaration)["permissions"] = []any{"clipboard-read", "camera"}

	pkg, archive, err := packaging.Pack(declaration, windowAssets())
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("pack = %v, want a rejection", err)
	}
	if len(archive) != 0 || pkg.Digest != "" || len(pkg.Assets) != 0 {
		t.Fatal("a rejected permission set produced an artifact")
	}
	if !hasIssue(invalid.Issues, "$.contributions.apps[0].permissions[1]", validate.CodePermissionNotInSet) {
		t.Fatalf("expected a permission-not-in-set issue at the App's own path, got %v", invalid.Issues)
	}

	valid := sdktest.MinimalWindowApp()
	appOf(valid)["permissions"] = []any{"clipboard-read"}
	if _, _, err := packaging.Pack(valid, windowAssets()); err != nil {
		t.Fatalf("the declaration with a declared permission was rejected: %v", err)
	}
}

func removeExtensionKey(key string) func(map[string]any) {
	return func(declaration map[string]any) {
		delete(declaration, key)
	}
}

func removeAppKey(key string) func(map[string]any) {
	return func(declaration map[string]any) {
		delete(appOf(declaration), key)
	}
}

func removeWindowKey(key string) func(map[string]any) {
	return func(declaration map[string]any) {
		delete(appOf(declaration)["window"].(map[string]any), key)
	}
}

func appOf(declaration map[string]any) map[string]any {
	return declaration["contributions"].(map[string]any)["apps"].([]any)[0].(map[string]any)
}
