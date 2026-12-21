package extension_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tsic404/kos-sdk/extension"
	"github.com/tsic404/kos-sdk/validate"
)

// TestDeclareControllerAcceptsDigestPinnedRuntime verifies KOSD-C-106's runtime
// declaration: an image pinned by digest is accepted and carried on the
// declaration.
func TestDeclareControllerAcceptsDigestPinnedRuntime(t *testing.T) {
	declared, err := extension.DeclareController(map[string]any{
		"id":      "delivery",
		"manages": []any{map[string]any{"group": "notification.kos.tsic.top", "kind": "DeliveryRecord"}},
		"runtime": map[string]any{"image": "registry.kos.tsic.top/kos-notification-controller@sha256:" + digest},
	})
	if err != nil {
		t.Fatalf("a digest-pinned runtime was rejected: %v", err)
	}
	if declared.Runtime == nil || declared.Runtime.Image != "registry.kos.tsic.top/kos-notification-controller@sha256:"+digest {
		t.Fatalf("unexpected runtime declaration %+v", declared.Runtime)
	}
}

// TestDeclareControllerRejectsTagOnlyRuntime verifies the other half of
// KOSD-C-106: a tag cannot identify the approved backend, so the declaration is
// rejected rather than run.
func TestDeclareControllerRejectsTagOnlyRuntime(t *testing.T) {
	_, err := extension.DeclareController(map[string]any{
		"id":      "delivery",
		"runtime": map[string]any{"image": "registry.kos.tsic.top/kos-notification-controller:1.0.0"},
	})

	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.runtime.image", validate.CodeInvalidValue) {
		t.Fatalf("expected an invalid-value issue for the tag-only image, got %v", invalid.Issues)
	}
}

// TestDeclareControllerRejectsMalformedDigest pins the digest shape, so a
// truncated or uppercase digest cannot pass as a pinned image.
func TestDeclareControllerRejectsMalformedDigest(t *testing.T) {
	for _, image := range []string{
		"registry.kos.tsic.top/kos-notification-controller@sha256:abc123",
		"registry.kos.tsic.top/kos-notification-controller@sha256:ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789",
		"registry.kos.tsic.top/kos-notification-controller",
	} {
		_, err := extension.DeclareController(map[string]any{
			"id":      "delivery",
			"runtime": map[string]any{"image": image},
		})
		var invalid *validate.InvalidError
		if !errors.As(err, &invalid) {
			t.Fatalf("image %q was accepted", image)
		}
		if !hasIssue(invalid.Issues, "$.runtime.image", validate.CodeInvalidValue) {
			t.Fatalf("image %q produced %v", image, invalid.Issues)
		}
	}
}

// TestDeclareControllerRuntimeRejectsUnknownField keeps the runtime declaration
// closed, so a package cannot smuggle a second runtime setting past the
// installer.
func TestDeclareControllerRuntimeRejectsUnknownField(t *testing.T) {
	_, err := extension.DeclareController(map[string]any{
		"id": "delivery",
		"runtime": map[string]any{
			"image":   "registry.kos.tsic.top/kos-notification-controller@sha256:" + digest,
			"command": "run",
		},
	})
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.runtime.command", validate.CodeUnknownField) {
		t.Fatalf("expected an unknown-field issue, got %v", invalid.Issues)
	}
}

// TestDeclareControllerWithoutRuntimeStaysValid keeps older packages loadable:
// a missing runtime declaration is not a load error; the kernel reports it as
// unavailable instead (KOSD-C-106, KOSD-C-110).
func TestDeclareControllerWithoutRuntimeStaysValid(t *testing.T) {
	declared, err := extension.DeclareController(map[string]any{"id": "legacy"})
	if err != nil {
		t.Fatalf("a controller without a runtime was rejected: %v", err)
	}
	if declared.Runtime != nil {
		t.Fatalf("unexpected runtime %+v", declared.Runtime)
	}
}

// digest is one well-formed sha256 digest body.
const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// TestDeclareControllerAcceptsObservationSet verifies KOSD-C-79's trigger
// source: a controller may observe kernel kinds such as Event together with
// the extension classes it serves, and observation is carried on the
// declaration without granting a write.
func TestDeclareControllerAcceptsObservationSet(t *testing.T) {
	declared, err := extension.DeclareController(map[string]any{
		"id":      "delivery",
		"manages": []any{map[string]any{"group": "notification.kos.tsic.top", "kind": "DeliveryRecord"}},
		"observes": []any{
			// A kernel class the kernel actually serves: the observation set
			// names real classes, and the kernel rejects a kernel group with a
			// kind it does not serve (KOSD-C-78).
			map[string]any{"group": "kos.tsic.top", "kind": "Application"},
			map[string]any{"group": "notification.kos.tsic.top", "kind": "Channel"},
			map[string]any{"group": "notification.kos.tsic.top", "kind": "Subscription"},
		},
	})
	if err != nil {
		t.Fatalf("an observation set was rejected: %v", err)
	}
	if len(declared.Observes) != 3 || declared.Observes[0].Kind != "Application" || declared.Observes[1].Kind != "Channel" {
		t.Fatalf("unexpected observation set %+v", declared.Observes)
	}
	if len(declared.Manages) != 1 {
		t.Fatalf("observing a class must not add it to manages: %+v", declared.Manages)
	}
}

// TestDeclareControllerAcceptsCoreEventObservation pins KOSD-C-78's one
// empty-group observation: the core v1 Event.
func TestDeclareControllerAcceptsCoreEventObservation(t *testing.T) {
	declared, err := extension.DeclareController(map[string]any{
		"id":       "delivery",
		"observes": []any{map[string]any{"group": "", "kind": "Event"}},
	})
	if err != nil {
		t.Fatalf("the core Event observation was rejected: %v", err)
	}
	if len(declared.Observes) != 1 || declared.Observes[0] != (extension.GroupKind{Group: "", Kind: "Event"}) {
		t.Fatalf("observed classes = %+v, want core Event", declared.Observes)
	}
}

// TestDeclareControllerRejectsOtherEmptyObservationGroups pins the other half
// of KOSD-C-78: only core Event may use the empty group.
func TestDeclareControllerRejectsOtherEmptyObservationGroups(t *testing.T) {
	for _, kind := range []string{"Node", "ConfigMap", "Application"} {
		_, err := extension.DeclareController(map[string]any{
			"id":       "delivery",
			"observes": []any{map[string]any{"group": "", "kind": kind}},
		})
		var invalid *validate.InvalidError
		if !errors.As(err, &invalid) {
			t.Fatalf("empty-group %s observation was accepted", kind)
		}
		if !hasIssue(invalid.Issues, "$.observes[0]", validate.CodeInvalidValue) {
			t.Fatalf("expected an invalid-value issue for empty-group %s, got %v", kind, invalid.Issues)
		}
	}
}

// TestDeclareControllerRejectsCoreEventAsManagedClass pins KOSD-C-78: Event is
// an observation special case and cannot be declared as a managed class.
func TestDeclareControllerRejectsCoreEventAsManagedClass(t *testing.T) {
	_, err := extension.DeclareController(map[string]any{
		"id":      "delivery",
		"manages": []any{map[string]any{"group": "", "kind": "Event"}},
	})
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("managing core Event was accepted")
	}
	if !hasIssue(invalid.Issues, "$.manages[0]", validate.CodeInvalidValue) {
		t.Fatalf("expected an invalid-value issue for managing core Event, got %v", invalid.Issues)
	}
}

// TestDeclareControllerRejectsMalformedObservationSet pins the closed entry
// shape: an observation entry with an unknown field is rejected rather than
// silently narrowed.
func TestDeclareControllerRejectsMalformedObservationSet(t *testing.T) {
	_, err := extension.DeclareController(map[string]any{
		"id": "delivery",
		"observes": []any{
			map[string]any{"group": "", "kind": "Event", "verbs": []any{"watch"}},
		},
	})
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.observes[0].verbs", validate.CodeUnknownField) {
		t.Fatalf("expected an unknown-field issue for the observation entry, got %v", invalid.Issues)
	}
}

func TestDeclareControllerAcceptsSharedClassDeleteRequests(t *testing.T) {
	declared, err := extension.DeclareController(map[string]any{
		"id": "desktop-entry",
		"runtime": map[string]any{
			"image": "registry.kos.tsic.top/kos-desktop-controller@sha256:" + digest,
			"sharedClassDelete": []any{
				map[string]any{"group": "desktop.kos.tsic.top", "resource": "desktopentries"},
			},
		},
	})
	if err != nil {
		t.Fatalf("a shared-class delete request was rejected: %v", err)
	}
	if declared.Runtime == nil || declared.Runtime.SharedClassDelete == nil {
		t.Fatalf("a shared-class delete request was not kept: %+v", declared.Runtime)
	}
	requests := *declared.Runtime.SharedClassDelete
	if len(requests) != 1 || requests[0].Group != "desktop.kos.tsic.top" || requests[0].Resource != "desktopentries" {
		t.Fatalf("unexpected shared-class delete requests %+v", requests)
	}
}

// TestDeclareControllerKeepsExplicitEmptySharedClassDelete keeps a declared []
// apart from the omitted field: [] requests nothing but is carried as an
// explicit array, while a missing key serializes as absence.
func TestDeclareControllerKeepsExplicitEmptySharedClassDelete(t *testing.T) {
	declared, err := extension.DeclareController(map[string]any{
		"id": "desktop-entry",
		"runtime": map[string]any{
			"image":             "registry.kos.tsic.top/kos-desktop-controller@sha256:" + digest,
			"sharedClassDelete": []any{},
		},
	})
	if err != nil {
		t.Fatalf("an explicit empty shared-class delete list was rejected: %v", err)
	}
	if declared.Runtime == nil || declared.Runtime.SharedClassDelete == nil || len(*declared.Runtime.SharedClassDelete) != 0 {
		t.Fatalf("unexpected shared-class delete list %+v", declared.Runtime)
	}
	encoded, err := json.Marshal(declared.Runtime)
	if err != nil {
		t.Fatalf("marshal runtime: %v", err)
	}
	want := `{"image":"registry.kos.tsic.top/kos-desktop-controller@sha256:` + digest + `","sharedClassDelete":[]}`
	if string(encoded) != want {
		t.Fatalf("encoded runtime = %s, want %s", encoded, want)
	}

	declared, err = extension.DeclareController(map[string]any{
		"id":      "desktop-entry",
		"runtime": map[string]any{"image": "registry.kos.tsic.top/kos-desktop-controller@sha256:" + digest},
	})
	if err != nil {
		t.Fatalf("a runtime without sharedClassDelete was rejected: %v", err)
	}
	if declared.Runtime.SharedClassDelete != nil {
		t.Fatalf("omitted sharedClassDelete = %+v, want nil", declared.Runtime.SharedClassDelete)
	}
	encoded, err = json.Marshal(declared.Runtime)
	if err != nil {
		t.Fatalf("marshal runtime: %v", err)
	}
	want = `{"image":"registry.kos.tsic.top/kos-desktop-controller@sha256:` + digest + `"}`
	if string(encoded) != want {
		t.Fatalf("encoded runtime = %s, want %s", encoded, want)
	}
}

// TestControllerRuntime__RemainsComparableForExistingConsumers pins the public
// contract that adding the optional runtime field does not break existing
// consumers: ControllerRuntime values remain comparable with == and usable as
// map keys when the new field is unset. This does not compile if a
// non-comparable field is added to the struct.
func TestControllerRuntime__RemainsComparableForExistingConsumers(t *testing.T) {
	left := extension.ControllerRuntime{Image: "registry.kos.tsic.top/kos-desktop-controller@sha256:" + digest}
	right := extension.ControllerRuntime{Image: left.Image}
	if left != right {
		t.Fatalf("ControllerRuntime values with the same image differ")
	}
	entries := map[extension.ControllerRuntime]string{left: "desktop-entry"}
	if got := entries[right]; got != "desktop-entry" {
		t.Fatalf("ControllerRuntime map lookup = %q, want %q", got, "desktop-entry")
	}
	withEmpty := extension.ControllerRuntime{Image: left.Image, SharedClassDelete: &extension.SharedClassDeleteRequests{}}
	entries[withEmpty] = "empty-delete-list"
	if got := entries[withEmpty]; got != "empty-delete-list" {
		t.Fatalf("ControllerRuntime map lookup with sharedClassDelete = %q", got)
	}
}

func TestDeclareControllerRejectsMalformedSharedClassDelete(t *testing.T) {
	entry := func(group, resource string) map[string]any {
		return map[string]any{"group": group, "resource": resource}
	}
	cases := []struct {
		name  string
		value any
		path  string
		code  validate.Code
	}{
		{name: "null list", value: nil, path: "$.runtime.sharedClassDelete", code: validate.CodeInvalidType},
		{name: "not a list", value: "desktopentries", path: "$.runtime.sharedClassDelete", code: validate.CodeInvalidType},
		{name: "entry is not an object", value: []any{"desktopentries"}, path: "$.runtime.sharedClassDelete[0]", code: validate.CodeInvalidType},
		{name: "missing group", value: []any{map[string]any{"resource": "desktopentries"}}, path: "$.runtime.sharedClassDelete[0].group", code: validate.CodeMissingField},
		{name: "empty resource", value: []any{entry("desktop.kos.tsic.top", "")}, path: "$.runtime.sharedClassDelete[0].resource", code: validate.CodeInvalidType},
		{name: "unknown entry field", value: []any{map[string]any{"group": "desktop.kos.tsic.top", "resource": "desktopentries", "kind": "DesktopEntry"}}, path: "$.runtime.sharedClassDelete[0].kind", code: validate.CodeUnknownField},
		{name: "repeated class", value: []any{entry("desktop.kos.tsic.top", "desktopentries"), entry("desktop.kos.tsic.top", "desktopentries")}, path: "$.runtime.sharedClassDelete[1]", code: validate.CodeInvalidValue},
		{name: "wildcard resource", value: []any{entry("desktop.kos.tsic.top", "*")}, path: "$.runtime.sharedClassDelete[0].resource", code: validate.CodeInvalidValue},
		{name: "subresource", value: []any{entry("desktop.kos.tsic.top", "desktopentries/delete")}, path: "$.runtime.sharedClassDelete[0].resource", code: validate.CodeInvalidValue},
		{name: "wildcard group", value: []any{entry("desktop.*", "desktopentries")}, path: "$.runtime.sharedClassDelete[0].group", code: validate.CodeInvalidValue},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := extension.DeclareController(map[string]any{
				"id": "desktop-entry",
				"runtime": map[string]any{
					"image":             "registry.kos.tsic.top/kos-desktop-controller@sha256:" + digest,
					"sharedClassDelete": testCase.value,
				},
			})
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("expected an InvalidError, got %v", err)
			}
			if !hasIssue(invalid.Issues, testCase.path, testCase.code) {
				t.Fatalf("expected a %s issue at %s, got %v", testCase.code, testCase.path, invalid.Issues)
			}
		})
	}
}
