package extension_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tsic404/kos-sdk/extension"
	"github.com/tsic404/kos-sdk/validate"
)

func hasIssue(issues []validate.Issue, path string, code validate.Code) bool {
	for _, issue := range issues {
		if issue.Path == path && issue.Code == code {
			return true
		}
	}
	return false
}

func TestDeclareObjectClass(t *testing.T) {
	declared, err := extension.DeclareObjectClass(map[string]any{
		"group":      "files.kos.example",
		"kind":       "FileShare",
		"resource":   "fileshares",
		"versions":   []any{"v1alpha1"},
		"namespaced": true,
	})
	if err != nil {
		t.Fatalf("valid object class rejected: %v", err)
	}
	if declared.Kind != "FileShare" || !declared.Namespaced || len(declared.Versions) != 1 {
		t.Fatalf("unexpected declaration %+v", declared)
	}
}

func TestObjectClassRejectsKernelKind(t *testing.T) {
	_, err := extension.DeclareObjectClass(map[string]any{
		"group":    "example.kos",
		"kind":     "Application",
		"resource": "applications",
		"versions": []any{"v1"},
	})

	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.kind", validate.CodeInvalidValue) {
		t.Fatalf("expected an invalid-value issue for $.kind, got %v", invalid.Issues)
	}
}

func TestObjectClassRequiresResourceAndVersions(t *testing.T) {
	_, err := extension.DeclareObjectClass(map[string]any{
		"group": "example.kos",
		"kind":  "Widget",
	})

	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.resource", validate.CodeMissingField) {
		t.Fatalf("expected a missing-field issue for $.resource, got %v", invalid.Issues)
	}
	if !hasIssue(invalid.Issues, "$.versions", validate.CodeMissingField) {
		t.Fatalf("expected a missing-field issue for $.versions, got %v", invalid.Issues)
	}
}

func TestGroupKindAllowsTheCoreGroup(t *testing.T) {
	c := &validate.Checker{}
	reference := extension.CheckGroupKind(c, map[string]any{"kind": "Event"}, "$")
	if len(c.Issues) > 0 {
		t.Fatalf("a core-group kind was rejected: %v", c.Issues)
	}
	if reference.Group != "" || reference.Kind != "Event" {
		t.Fatalf("unexpected class reference %+v", reference)
	}
}

func TestControllerRejectsKernelKind(t *testing.T) {
	_, err := extension.DeclareController(map[string]any{
		"id": "widget-controller",
		"scope": map[string]any{
			"kinds": []any{map[string]any{"kind": "Volume"}},
		},
	})

	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.scope.kinds[0]", validate.CodeInvalidValue) {
		t.Fatalf("expected an invalid-value issue for the kernel kind, got %v", invalid.Issues)
	}
}

func TestControllerAcceptsDeclaredClassesAndDownstreamScope(t *testing.T) {
	declared, err := extension.DeclareController(map[string]any{
		"id":      "widget-controller",
		"manages": []any{map[string]any{"group": "example.kos", "kind": "Widget"}},
		"scope": map[string]any{
			"groups":     []any{"example.kos", "apps"},
			"kinds":      []any{map[string]any{"group": "apps", "kind": "Deployment"}},
			"namespaces": []any{"widgets"},
		},
	})
	if err != nil {
		t.Fatalf("valid controller rejected: %v", err)
	}
	if len(declared.Manages) != 1 || len(declared.Scope.Kinds) != 1 || len(declared.Scope.Namespaces) != 1 {
		t.Fatalf("unexpected declaration %+v", declared)
	}
}

// referenceClass builds one object class whose references are the given
// entries, so a case can judge the reference declaration alone.
func referenceClass(references ...any) map[string]any {
	return map[string]any{
		"group":      "desktop.kos.example",
		"kind":       "DesktopEntry",
		"resource":   "desktopentries",
		"versions":   []any{"v1"},
		"namespaced": true,
		"references": references,
	}
}

func TestObjectClassReference__NamesTheReferencedClass(t *testing.T) {
	declared, err := extension.DeclareObjectClass(referenceClass(map[string]any{
		"path": "spec.applicationRef", "group": "kos.example", "kind": "Application",
	}))
	if err != nil {
		t.Fatalf("a reference naming its class was rejected: %v", err)
	}
	if len(declared.References) != 1 {
		t.Fatalf("references = %+v, want one entry", declared.References)
	}
	reference := declared.References[0]
	if reference.Path != "spec.applicationRef" || reference.Group != "kos.example" || reference.Kind != "Application" {
		t.Fatalf("reference = %+v, want the declared path and class", reference)
	}
}

func TestObjectClassReference__KeepsThePathOnlyForm(t *testing.T) {
	declared, err := extension.DeclareObjectClass(referenceClass("spec.applicationRef"))
	if err != nil {
		t.Fatalf("a path-only reference of an already-published package was rejected: %v", err)
	}
	if len(declared.References) != 1 {
		t.Fatalf("references = %+v, want one entry", declared.References)
	}
	if reference := declared.References[0]; reference.Path != "spec.applicationRef" || reference.Group != "" || reference.Kind != "" {
		t.Fatalf("reference = %+v, want the path alone", reference)
	}
}

func TestObjectClass__RejectsReferenceNamingOnlyOneOfGroupAndKind(t *testing.T) {
	for name, entry := range map[string]map[string]any{
		"group only": {"path": "spec.applicationRef", "group": "kos.example"},
		"kind only":  {"path": "spec.applicationRef", "kind": "Application"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := extension.DeclareObjectClass(referenceClass(entry))
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("expected an InvalidError, got %v", err)
			}
			missing := "$.references[0].kind"
			if entry["group"] == nil {
				missing = "$.references[0].group"
			}
			if !hasIssue(invalid.Issues, missing, validate.CodeMissingField) {
				t.Fatalf("expected a missing-field issue for %s, got %v", missing, invalid.Issues)
			}
		})
	}
}

func TestObjectClass__RejectsReferenceOutsideTheSpecPath(t *testing.T) {
	for name, path := range map[string]string{
		"no spec prefix": "applicationRef",
		"empty segment":  "spec..applicationRef",
		"index segment":  "spec.entries.0",
		"blank path":     " ",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := extension.DeclareObjectClass(referenceClass(map[string]any{
				"path": path, "group": "kos.example", "kind": "Application",
			}))
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("expected an InvalidError, got %v", err)
			}
			if !hasIssue(invalid.Issues, "$.references[0].path", validate.CodeInvalidValue) {
				t.Fatalf("expected an invalid-value issue for the reference path, got %v", invalid.Issues)
			}
		})
	}
}

func TestObjectClass__RejectsDuplicateReferencePaths(t *testing.T) {
	_, err := extension.DeclareObjectClass(referenceClass(
		map[string]any{"path": "spec.applicationRef", "group": "kos.example", "kind": "Application"},
		map[string]any{"path": "spec.applicationRef", "group": "kos.example", "kind": "Application"},
	))
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.references[1].path", validate.CodeInvalidValue) {
		t.Fatalf("expected an invalid-value issue for the second path, got %v", invalid.Issues)
	}
}

// TestReference__MarshalsTheFormItCarries keeps a re-packed package in the shape
// its author declared: a path-only entry stays a string so an already-published
// artifact is byte-identical, and an entry naming its class stays an object.
func TestReference__MarshalsTheFormItCarries(t *testing.T) {
	encoded, err := json.Marshal([]extension.Reference{
		{Path: "spec.applicationRef"},
		{Path: "spec.volumeRef", Group: "kos.example", Kind: "Volume"},
	})
	if err != nil {
		t.Fatalf("marshal references: %v", err)
	}
	want := `["spec.applicationRef",{"path":"spec.volumeRef","group":"kos.example","kind":"Volume"}]`
	if string(encoded) != want {
		t.Fatalf("encoded references = %s, want %s", encoded, want)
	}
}

func TestObjectClassReference__CarriesMatchTargetUID(t *testing.T) {
	declared, err := extension.DeclareObjectClass(referenceClass(map[string]any{
		"path": "spec.applicationRef", "group": "kos.example", "kind": "Application", "matchTargetUID": true,
	}))
	if err != nil {
		t.Fatalf("a UID-matched reference was rejected: %v", err)
	}
	if len(declared.References) != 1 || !declared.References[0].MatchTargetUID {
		t.Fatalf("unexpected references %+v", declared.References)
	}
}

func TestObjectClassReference__RejectsNonBooleanMatchTargetUID(t *testing.T) {
	_, err := extension.DeclareObjectClass(referenceClass(map[string]any{
		"path": "spec.applicationRef", "group": "kos.example", "kind": "Application", "matchTargetUID": "true",
	}))
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.references[0].matchTargetUID", validate.CodeInvalidType) {
		t.Fatalf("expected an invalid-type issue for matchTargetUID, got %v", invalid.Issues)
	}
}

// TestObjectClassReference__RejectsMatchTargetUIDWithoutTargetClass refuses the
// object form that enables UID matching without naming the referenced class,
// while the legacy path-only string reference remains accepted (KOSD-C-98).
func TestObjectClassReference__RejectsMatchTargetUIDWithoutTargetClass(t *testing.T) {
	_, err := extension.DeclareObjectClass(referenceClass(map[string]any{
		"path": "spec.applicationRef", "matchTargetUID": true,
	}))
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.references[0].group", validate.CodeMissingField) {
		t.Fatalf("expected a missing-field issue for the target class, got %v", invalid.Issues)
	}
}

// TestReference__MarshalsTheObjectFormForUIDMatching keeps a named reference
// that enables UID matching in the object form, since the string form cannot
// carry the flag, while a path-only entry stays a string (KOSD-C-98).
func TestReference__MarshalsTheObjectFormForUIDMatching(t *testing.T) {
	encoded, err := json.Marshal([]extension.Reference{
		{Path: "spec.applicationRef"},
		{Path: "spec.volumeRef", Group: "kos.example", Kind: "Volume", MatchTargetUID: true},
	})
	if err != nil {
		t.Fatalf("marshal references: %v", err)
	}
	want := `["spec.applicationRef",{"path":"spec.volumeRef","group":"kos.example","kind":"Volume","matchTargetUID":true}]`
	if string(encoded) != want {
		t.Fatalf("encoded references = %s, want %s", encoded, want)
	}
}
