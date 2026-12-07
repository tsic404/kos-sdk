package extension_test

import (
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

// TestDeclareControllerRejectsEmptyObservationGroup pins KOSD-C-78: the kernel
// names a kernel class by the kernel group, so the SDK rejects the empty group
// rather than accepting a manifest the install would refuse.
func TestDeclareControllerRejectsEmptyObservationGroup(t *testing.T) {
	_, err := extension.DeclareController(map[string]any{
		"id":       "delivery",
		"observes": []any{map[string]any{"group": "", "kind": "Event"}},
	})
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected an InvalidError, got %v", err)
	}
	if !hasIssue(invalid.Issues, "$.observes[0]", validate.CodeInvalidValue) {
		t.Fatalf("expected an invalid-value issue for the empty group, got %v", invalid.Issues)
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
