package packaging_test

// Covers SDK-AC-4 / SDK-AC-5: the one pack entry refuses a role declaration the
// page action contract disallows, reports it at the page, action and field it
// sits on, and yields no artifact or digest; a compliant package keeps the three
// requiredRoles forms and the legacy single role as the declaration wrote them
// (SDK-C-3, SDK-C-4, KOSD-C-16, KOSD-C-18).

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/manifest"
	"github.com/tsic404/kos-sdk/packaging"
	"github.com/tsic404/kos-sdk/validate"
)

const pageActionPath = "$.contributions.pages[0].actions[0]"

// TestPack__rejects_an_illegal_page_action_role covers KOSD-TC-229's
// illegal-action inputs through the public pack entry: every case is refused, the
// diagnostic locates the page, action and field, and nothing is produced.
func TestPack__rejects_an_illegal_page_action_role(t *testing.T) {
	cases := []struct {
		name        string
		framework   string
		action      map[string]any
		path        string
		code        validate.Code
		messagePart string
	}{
		{
			name: "null role set", framework: ">=1.2 <2.0",
			action: map[string]any{"requiredRoles": nil},
			path:   pageActionPath + ".requiredRoles", code: validate.CodeInvalidType,
		},
		{
			name: "role set is not an array", framework: ">=1.2 <2.0",
			action: map[string]any{"requiredRoles": map[string]any{"Owner": true}},
			path:   pageActionPath + ".requiredRoles", code: validate.CodeInvalidType,
		},
		{
			name: "role is out of the set", framework: ">=1.2 <2.0",
			action: map[string]any{"requiredRoles": []any{"owner"}},
			path:   pageActionPath + ".requiredRoles[0]", code: validate.CodeInvalidValue, messagePart: "owner",
		},
		{
			name: "role appears twice", framework: ">=1.2 <2.0",
			action: map[string]any{"requiredRoles": []any{"Owner", "Owner"}},
			path:   pageActionPath + ".requiredRoles[1]", code: validate.CodeInvalidValue, messagePart: "twice",
		},
		{
			name: "both keys with an empty legacy value", framework: ">=1.2 <2.0",
			action: map[string]any{"requiredRoles": []any{"Owner"}, "requiredRole": ""},
			path:   pageActionPath + ".requiredRoles", code: validate.CodeInvalidValue, messagePart: "requiredRole",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(testCase.framework, sdktest.PageAction(testCase.action))

			pkg, archive, err := packaging.Pack(declaration, nil)
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("pack = %v, want a rejection", err)
			}
			if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
				t.Fatal("a rejected role declaration produced an artifact or a digest")
			}
			if !hasIssue(invalid.Issues, testCase.path, testCase.code) {
				t.Fatalf("expected a %s issue at %s, got %v", testCase.code, testCase.path, invalid.Issues)
			}
			if testCase.messagePart == "" {
				return
			}
			for _, issue := range invalid.Issues {
				if issue.Path == testCase.path && strings.Contains(issue.Message, testCase.messagePart) {
					return
				}
			}
			t.Fatalf("no diagnostic at %s names %q: %v", testCase.path, testCase.messagePart, invalid.Issues)
		})
	}
}

// TestPack__rejects_a_role_set_below_the_framework_floor covers SDK-AC-5's
// low-range cases through the pack entry: both role-set forms are refused at
// $.frameworkVersion, the diagnostic names the declared range, requiredRoles and
// the 1.2 floor, and neither yields an artifact or a digest.
func TestPack__rejects_a_role_set_below_the_framework_floor(t *testing.T) {
	cases := map[string]map[string]any{
		"declared empty set": {"requiredRoles": []any{}},
		"non-empty set":      {"requiredRoles": []any{"Owner", "Member"}},
	}
	for name, action := range cases {
		t.Run(name, func(t *testing.T) {
			declaration := sdktest.ActionPageExtension(">=1.0 <2.0", sdktest.PageAction(action))

			pkg, archive, err := packaging.Pack(declaration, nil)
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("pack = %v, want a rejection", err)
			}
			if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
				t.Fatal("a rejected role set produced an artifact or a digest")
			}
			issue, ok := findIssue(invalid.Issues, "$.frameworkVersion", validate.CodeInvalidValue)
			if !ok {
				t.Fatalf("expected an invalid-value issue at $.frameworkVersion, got %v", invalid.Issues)
			}
			for _, want := range []string{">=1.0 <2.0", "requiredRoles", "1.2"} {
				if !strings.Contains(issue.Message, want) {
					t.Fatalf("diagnostic %q does not state %q", issue.Message, want)
				}
			}
		})
	}
}

// TestPack__keeps_the_three_role_set_forms packs three actions with distinct IDs
// in one archive: the omitted key stays absent, [] stays an empty array, and the
// non-empty set keeps its exact roles and order. Changing only that role value
// changes the digest, so a packer that rewrote the roles would be caught here.
func TestPack__keeps_the_three_role_set_forms(t *testing.T) {
	declaration := sdktest.ActionPageExtension(">=1.2 <2.0",
		sdktest.PageAction(map[string]any{"id": "omitted"}),
		sdktest.PageAction(map[string]any{"id": "empty", "requiredRoles": []any{}}),
		sdktest.PageAction(map[string]any{"id": "set", "requiredRoles": []any{"Member", "Owner"}}))

	pkg, archive, err := packaging.Pack(declaration, nil)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	if _, err := packaging.Verify(archive, pkg.Digest); err != nil {
		t.Fatalf("verify: %v", err)
	}

	actions := archivedActions(t, archive)
	if _, present := actions["omitted"]["requiredRoles"]; present {
		t.Fatalf("the omitted form was written as %v", actions["omitted"]["requiredRoles"])
	}
	if roles, ok := actions["empty"]["requiredRoles"].([]any); !ok || len(roles) != 0 {
		t.Fatalf("the empty form was written as %v", actions["empty"]["requiredRoles"])
	}
	if roles, ok := actions["set"]["requiredRoles"].([]any); !ok || !slices.Equal(roles, []any{"Member", "Owner"}) {
		t.Fatalf("the non-empty form was written as %v", actions["set"]["requiredRoles"])
	}

	changed := sdktest.ActionPageExtension(">=1.2 <2.0",
		sdktest.PageAction(map[string]any{"id": "omitted"}),
		sdktest.PageAction(map[string]any{"id": "empty", "requiredRoles": []any{}}),
		sdktest.PageAction(map[string]any{"id": "set", "requiredRoles": []any{"Owner", "Guest"}}))
	changedPackage, changedArchive, err := packaging.Pack(changed, nil)
	if err != nil {
		t.Fatalf("pack the changed declaration: %v", err)
	}
	if changedPackage.Digest == pkg.Digest {
		t.Fatal("changing one role value left the digest unchanged")
	}
	if roles, ok := archivedActions(t, changedArchive)["set"]["requiredRoles"].([]any); !ok || !slices.Equal(roles, []any{"Owner", "Guest"}) {
		t.Fatalf("the changed declaration was written as %v", roles)
	}
}

// TestPack__packs_an_exact_1_1_legacy_role covers KOSD-TC-229's old single-role
// package: an extension that declares only requiredRole and targets 1.1 packs,
// and the archived manifest keeps that role.
func TestPack__packs_an_exact_1_1_legacy_role(t *testing.T) {
	declaration := sdktest.ActionPageExtension("1.1", sdktest.PageAction(map[string]any{"requiredRole": "Guest"}))

	pkg, archive, err := packaging.Pack(declaration, nil)
	if err != nil {
		t.Fatalf("pack a 1.1 legacy role: %v", err)
	}
	if _, err := packaging.Verify(archive, pkg.Digest); err != nil {
		t.Fatalf("verify the 1.1 package: %v", err)
	}
	action := archivedActions(t, archive)["edit"]
	if role, ok := action["requiredRole"].(string); !ok || role != "Guest" {
		t.Fatalf("the 1.1 package carries requiredRole %v", action["requiredRole"])
	}
	if _, present := action["requiredRoles"]; present {
		t.Fatalf("the 1.1 package gained requiredRoles %v", action["requiredRoles"])
	}
}

// TestPack__judges_go_native_role_slices_like_verify covers the Go caller's
// shapes: a typed non-nil slice packs and is written as an array, while a nil
// slice becomes null and is refused before an artifact exists, so Pack cannot
// hand out a package its own Verify rejects (SDK-C-3, SDK-C-4).
func TestPack__judges_go_native_role_slices_like_verify(t *testing.T) {
	pack := func(roles any, action map[string]any) (packaging.Package, []byte, error) {
		declaration := sdktest.ActionPageExtension(">=1.2 <2.0", action)
		page := declaration["contributions"].(map[string]any)["pages"].([]any)[0].(map[string]any)
		page["actions"].([]any)[0].(map[string]any)["requiredRoles"] = roles
		return packaging.Pack(declaration, nil)
	}

	pkg, archive, err := pack([]manifest.Role{manifest.RoleOwner}, map[string]any{"id": "edit"})
	if err != nil {
		t.Fatalf("pack a typed role slice: %v", err)
	}
	if _, err := packaging.Verify(archive, pkg.Digest); err != nil {
		t.Fatalf("verify the typed role slice package: %v", err)
	}
	if roles, ok := archivedActions(t, archive)["edit"]["requiredRoles"].([]any); !ok || !slices.Equal(roles, []any{"Owner"}) {
		t.Fatalf("the typed slice was written as %v", roles)
	}

	nilSlices := map[string]any{
		"untyped nil slice": []any(nil),
		"typed nil slice":   []manifest.Role(nil),
	}
	for name, roles := range nilSlices {
		t.Run(name, func(t *testing.T) {
			pkg, archive, err := pack(roles, map[string]any{"id": "edit"})
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("pack = %v, want a rejection", err)
			}
			if len(archive) != 0 || pkg.Digest != "" || pkg.Manifest.Identifier != "" {
				t.Fatal("a nil role slice produced an artifact or a digest")
			}
			if !hasIssue(invalid.Issues, pageActionPath+".requiredRoles", validate.CodeInvalidType) {
				t.Fatalf("expected a null diagnostic at the action field, got %v", invalid.Issues)
			}
		})
	}

	t.Run("actions built as a typed slice", func(t *testing.T) {
		declaration := sdktest.ActionPageExtension(">=1.2 <2.0", sdktest.PageAction(map[string]any{"requiredRoles": []any{"owner"}}))
		page := declaration["contributions"].(map[string]any)["pages"].([]any)[0].(map[string]any)
		typed := page["actions"].([]any)[0].(map[string]any)
		page["actions"] = []map[string]any{typed}

		pkg, archive, err := packaging.Pack(declaration, nil)
		var invalid *validate.InvalidError
		if !errors.As(err, &invalid) {
			t.Fatalf("pack = %v, want a rejection", err)
		}
		if len(archive) != 0 || pkg.Digest != "" {
			t.Fatal("a typed action slice with an illegal role produced an artifact")
		}
		if !hasIssue(invalid.Issues, pageActionPath+".requiredRoles[0]", validate.CodeInvalidValue) {
			t.Fatalf("expected the illegal role at the action field, got %v", invalid.Issues)
		}
	})
}

// TestPack__reports_the_same_role_diagnostics_for_either_author covers SDK-AC-5:
// the one pack entry serves a first-party and a third-party declaration alike, so
// both are refused with the same field diagnostics and neither yields a digest.
func TestPack__reports_the_same_role_diagnostics_for_either_author(t *testing.T) {
	packIssues := func(identifier string) []validate.Issue {
		declaration := sdktest.ActionPageExtension(">=1.0 <2.0",
			sdktest.PageAction(map[string]any{"requiredRoles": []any{"Owner"}}))
		declaration["identifier"] = identifier

		pkg, archive, err := packaging.Pack(declaration, nil)
		var invalid *validate.InvalidError
		if !errors.As(err, &invalid) {
			t.Fatalf("pack %s = %v, want a rejection", identifier, err)
		}
		if len(archive) != 0 || pkg.Digest != "" {
			t.Fatalf("%s produced an artifact or a digest", identifier)
		}
		return invalid.Issues
	}

	firstParty := packIssues("kos.files")
	thirdParty := packIssues("kos.example.files")
	if !reflect.DeepEqual(firstParty, thirdParty) {
		t.Fatalf("first-party diagnostics %v differ from third-party %v", firstParty, thirdParty)
	}
	if !hasIssue(firstParty, "$.frameworkVersion", validate.CodeInvalidValue) {
		t.Fatalf("expected the framework floor issue for both authors, got %v", firstParty)
	}
}

// archivedActions returns the first page's actions of one archive by ID.
func archivedActions(t *testing.T, archive []byte) map[string]map[string]any {
	t.Helper()
	produced := decode(t, archiveManifest(t, archive))
	pages, ok := produced["contributions"].(map[string]any)["pages"].([]any)
	if !ok || len(pages) == 0 {
		t.Fatalf("archive carries no page: %v", produced["contributions"])
	}
	actions, ok := pages[0].(map[string]any)["actions"].([]any)
	if !ok || len(actions) == 0 {
		t.Fatalf("archive page carries no action: %v", pages[0])
	}
	byID := make(map[string]map[string]any, len(actions))
	for index, entry := range actions {
		action, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("actions[%d] is not an object: %T", index, entry)
		}
		id, _ := action["id"].(string)
		byID[id] = action
	}
	return byID
}

// archiveManifest returns the packaged manifest bytes of one archive.
func archiveManifest(t *testing.T, archive []byte) []byte {
	t.Helper()
	entries := readEntries(t, archive)
	entry, ok := sdktest.Find(entries, packaging.ManifestEntry)
	if !ok {
		t.Fatal("archive carries no manifest entry")
	}
	return entry.Content
}

func findIssue(issues []validate.Issue, path string, code validate.Code) (validate.Issue, bool) {
	for _, issue := range issues {
		if issue.Path == path && issue.Code == code {
			return issue, true
		}
	}
	return validate.Issue{}, false
}
