package packaging_test

// Covers SDK-TC-4's framework API 1.3 step (SDK-C-3, SDK-C-4, KOSD-C-16):
// declarations that request runtime.sharedClassDelete or enable matchTargetUID
// pack only when frameworkVersion admits nothing below 1.3. A compliant
// package keeps the fields and their digest follows the manifest.

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/packaging"
	"github.com/tsic404/kos-sdk/validate"
)

func sharedClassDeleteDeclaration(frameworkVersion string) map[string]any {
	return sdktest.RuntimeControllerExtension(frameworkVersion, map[string]any{
		"image": sdktest.RuntimeImage,
		"sharedClassDelete": []any{
			map[string]any{"group": "desktop.kos.example", "resource": "desktopentries"},
		},
	})
}

func matchTargetUIDDeclaration(frameworkVersion string) map[string]any {
	return sdktest.UIDReferenceExtension(frameworkVersion, map[string]any{
		"path":           "spec.applicationRef",
		"group":          "apps.kos.example",
		"kind":           "Application",
		"matchTargetUID": true,
	})
}

func emptySharedClassDeleteDeclaration(frameworkVersion string) map[string]any {
	return sdktest.RuntimeControllerExtension(frameworkVersion, map[string]any{
		"image":             sdktest.RuntimeImage,
		"sharedClassDelete": []any{},
	})
}

// withUnrelatedPayload adds a contribution value the packer can encode but a
// float64 decode cannot hold, beside the runtime field under test.
func withUnrelatedPayload(declaration map[string]any) map[string]any {
	contributions := declaration["contributions"].(map[string]any)
	contributions["settings"] = []any{map[string]any{"weight": json.Number("1e400")}}
	return declaration
}

// TestPack__rejects_runtime_fields_below_framework_1_3 covers SDK-TC-4: each
// field used alone on a >=1.2 target is refused at $.frameworkVersion with the
// field and the 1.3 floor named, and neither yields an artifact or a digest.
func TestPack__rejects_runtime_fields_below_framework_1_3(t *testing.T) {
	cases := map[string]map[string]any{
		"runtime.sharedClassDelete": sharedClassDeleteDeclaration(">=1.2 <2.0"),
		"matchTargetUID":            matchTargetUIDDeclaration(">=1.2 <2.0"),
	}
	for field, declaration := range cases {
		t.Run(field, func(t *testing.T) {
			pkg, archive, err := packaging.Pack(declaration, nil)
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("pack = %v, want a rejection", err)
			}
			if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
				t.Fatal("a rejected runtime field produced an artifact or a digest")
			}
			issue, ok := findIssue(invalid.Issues, "$.frameworkVersion", validate.CodeInvalidValue)
			if !ok {
				t.Fatalf("expected an invalid-value issue at $.frameworkVersion, got %v", invalid.Issues)
			}
			for _, want := range []string{">=1.2 <2.0", field, "1.3"} {
				if !strings.Contains(issue.Message, want) {
					t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
				}
			}
		})
	}
}

// TestPack__rejects_runtime_fields_below_framework_1_3_beside_unrelated_payload
// keeps the version gate from depending on the whole contributions block
// decoding: an unrelated payload the packer can encode must not let a runtime
// field slip through on an older range, and still yields no artifact or digest
// while a 1.3 target packs (SDK-C-3, SDK-C-4, SDK-TC-4).
func TestPack__rejects_runtime_fields_below_framework_1_3_beside_unrelated_payload(t *testing.T) {
	cases := map[string]map[string]any{
		"runtime.sharedClassDelete": withUnrelatedPayload(sharedClassDeleteDeclaration(">=1.2 <2.0")),
		"matchTargetUID":            withUnrelatedPayload(matchTargetUIDDeclaration(">=1.2 <2.0")),
	}
	compliantCases := map[string]map[string]any{
		"runtime.sharedClassDelete": withUnrelatedPayload(sharedClassDeleteDeclaration(">=1.3 <2.0")),
		"matchTargetUID":            withUnrelatedPayload(matchTargetUIDDeclaration(">=1.3 <2.0")),
	}
	for field, declaration := range cases {
		t.Run(field+"/below 1.3", func(t *testing.T) {
			pkg, archive, err := packaging.Pack(declaration, nil)
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("pack = %v, want a rejection", err)
			}
			if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
				t.Fatal("a runtime field beside an unrelated payload below 1.3 produced an artifact or a digest")
			}
			issue, ok := findIssue(invalid.Issues, "$.frameworkVersion", validate.CodeInvalidValue)
			if !ok {
				t.Fatalf("expected an invalid-value issue at $.frameworkVersion, got %v", invalid.Issues)
			}
			for _, want := range []string{">=1.2 <2.0", field, "1.3"} {
				if !strings.Contains(issue.Message, want) {
					t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
				}
			}
		})
		t.Run(field+"/on 1.3", func(t *testing.T) {
			pkg, archive, err := packaging.Pack(compliantCases[field], nil)
			if err != nil {
				t.Fatalf("pack beside an unrelated payload on >=1.3 <2.0: %v", err)
			}
			if len(archive) == 0 || pkg.Digest == "" {
				t.Fatal("a compliant runtime field beside an unrelated payload produced no package")
			}
		})
	}
}

// TestPack__keeps_runtime_fields_on_framework_1_3 covers the positive half of
// SDK-TC-4: the same fields pack on >=1.3 <2.0, Verify accepts the package, and
// the archived manifest carries each declaration exactly.
func TestPack__keeps_runtime_fields_on_framework_1_3(t *testing.T) {
	pkg, archive, err := packaging.Pack(sharedClassDeleteDeclaration(">=1.3 <2.0"), nil)
	if err != nil {
		t.Fatalf("pack sharedClassDelete: %v", err)
	}
	if _, err := packaging.Verify(archive, pkg.Digest); err != nil {
		t.Fatalf("verify sharedClassDelete package: %v", err)
	}
	produced := decode(t, archiveManifest(t, archive))
	controllers := produced["contributions"].(map[string]any)["controllers"].([]any)
	runtime := controllers[0].(map[string]any)["runtime"].(map[string]any)
	wantRequests := normalised(t, []any{
		map[string]any{"group": "desktop.kos.example", "resource": "desktopentries"},
	})
	if !reflect.DeepEqual(runtime["sharedClassDelete"], wantRequests) {
		t.Fatalf("archived sharedClassDelete = %v, want %v", runtime["sharedClassDelete"], wantRequests)
	}

	changed := sharedClassDeleteDeclaration(">=1.3 <2.0")
	changedRuntime := changed["contributions"].(map[string]any)["controllers"].([]any)[0].(map[string]any)["runtime"].(map[string]any)
	changedRuntime["sharedClassDelete"].([]any)[0].(map[string]any)["resource"] = "desktopentries2"
	changedPackage, _, err := packaging.Pack(changed, nil)
	if err != nil {
		t.Fatalf("pack the changed shared class delete: %v", err)
	}
	if changedPackage.Digest == pkg.Digest {
		t.Fatal("changing a shared-class delete request left the digest unchanged")
	}

	pkg, archive, err = packaging.Pack(matchTargetUIDDeclaration(">=1.3 <2.0"), nil)
	if err != nil {
		t.Fatalf("pack matchTargetUID: %v", err)
	}
	if _, err := packaging.Verify(archive, pkg.Digest); err != nil {
		t.Fatalf("verify matchTargetUID package: %v", err)
	}
	produced = decode(t, archiveManifest(t, archive))
	classes := produced["contributions"].(map[string]any)["objectClasses"].([]any)
	references := classes[0].(map[string]any)["references"].([]any)
	wantReference := normalised(t, map[string]any{
		"path": "spec.applicationRef", "group": "apps.kos.example", "kind": "Application", "matchTargetUID": true,
	})
	if len(references) != 1 || !reflect.DeepEqual(references[0], wantReference) {
		t.Fatalf("archived references = %v, want [%v]", references, wantReference)
	}
}

// TestPack__rejects_declared_empty_shared_class_delete_below_framework_1_3
// keeps [] apart from an omitted field: [] requests no permission, but its
// declaration still requires framework API 1.3 and yields no artifact or
// digest on an older range.
func TestPack__rejects_declared_empty_shared_class_delete_below_framework_1_3(t *testing.T) {
	pkg, archive, err := packaging.Pack(emptySharedClassDeleteDeclaration(">=1.2 <2.0"), nil)
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("pack = %v, want a rejection", err)
	}
	if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
		t.Fatal("a declared empty sharedClassDelete below 1.3 produced an artifact or a digest")
	}
	issue, ok := findIssue(invalid.Issues, "$.frameworkVersion", validate.CodeInvalidValue)
	if !ok {
		t.Fatalf("expected an invalid-value issue at $.frameworkVersion, got %v", invalid.Issues)
	}
	for _, want := range []string{">=1.2 <2.0", "runtime.sharedClassDelete", "1.3"} {
		if !strings.Contains(issue.Message, want) {
			t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
		}
	}
}

// TestPack__rejects_malformed_declared_shared_class_delete_below_framework_1_3
// keeps the version gate separate from parsing: a null list or a declared empty
// list without an image reports both the structural error and the 1.3 floor,
// and yields no artifact or digest.
func TestPack__rejects_malformed_declared_shared_class_delete_below_framework_1_3(t *testing.T) {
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
			declaration := sdktest.RuntimeControllerExtension(">=1.2 <2.0", testCase.runtime)
			pkg, archive, err := packaging.Pack(declaration, nil)
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("pack = %v, want a rejection", err)
			}
			if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
				t.Fatal("a malformed sharedClassDelete below 1.3 produced an artifact or a digest")
			}
			if _, ok := findIssue(invalid.Issues, testCase.path, testCase.code); !ok {
				t.Fatalf("expected a %s issue at %s, got %v", testCase.code, testCase.path, invalid.Issues)
			}
			issue, ok := findIssue(invalid.Issues, "$.frameworkVersion", validate.CodeInvalidValue)
			if !ok {
				t.Fatalf("expected an invalid-value issue at $.frameworkVersion, got %v", invalid.Issues)
			}
			for _, want := range []string{">=1.2 <2.0", "runtime.sharedClassDelete", "1.3"} {
				if !strings.Contains(issue.Message, want) {
					t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
				}
			}
		})
	}
}

// TestPack__keeps_declared_empty_shared_class_delete_on_framework_1_3 checks
// the compliant side: the archived manifest keeps the key as [], and the digest
// follows the manifest rather than folding the empty list into absence.
func TestPack__keeps_declared_empty_shared_class_delete_on_framework_1_3(t *testing.T) {
	pkg, archive, err := packaging.Pack(emptySharedClassDeleteDeclaration(">=1.3 <2.0"), nil)
	if err != nil {
		t.Fatalf("pack an explicit empty sharedClassDelete: %v", err)
	}
	if _, err := packaging.Verify(archive, pkg.Digest); err != nil {
		t.Fatalf("verify an explicit empty sharedClassDelete: %v", err)
	}
	produced := decode(t, archiveManifest(t, archive))
	controllers := produced["contributions"].(map[string]any)["controllers"].([]any)
	runtime := controllers[0].(map[string]any)["runtime"].(map[string]any)
	requests, present := runtime["sharedClassDelete"].([]any)
	if !present || len(requests) != 0 {
		t.Fatalf("archived sharedClassDelete = %v, want a declared empty array", runtime["sharedClassDelete"])
	}

	omitted, _, err := packaging.Pack(sdktest.RuntimeControllerExtension(">=1.3 <2.0", map[string]any{
		"image": sdktest.RuntimeImage,
	}), nil)
	if err != nil {
		t.Fatalf("pack the omitted sharedClassDelete: %v", err)
	}
	if omitted.Digest == pkg.Digest {
		t.Fatal("a declared empty sharedClassDelete and an omitted field produced the same digest")
	}
}

// TestPack__rejects_matchTargetUID_without_target_class covers the new UID
// reference form: enabling UID matching without naming the target class is
// refused at pack time, so no artifact or digest carries that shape.
func TestPack__rejects_matchTargetUID_without_target_class(t *testing.T) {
	declaration := sdktest.UIDReferenceExtension(">=1.3 <2.0", map[string]any{
		"path":           "spec.applicationRef",
		"matchTargetUID": true,
	})
	pkg, archive, err := packaging.Pack(declaration, nil)
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("pack = %v, want a rejection", err)
	}
	if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
		t.Fatal("a UID reference without a target class produced an artifact or a digest")
	}
	if _, ok := findIssue(invalid.Issues, "$.contributions.objectClasses[0].references[0].group", validate.CodeMissingField); !ok {
		t.Fatalf("expected a missing-field issue for the target class, got %v", invalid.Issues)
	}
}
