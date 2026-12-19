package packaging_test

// Covers SDK-C-3, SDK-C-4, SDK-TC-1, SDK-TC-4, SDK-TC-5: the packer encodes
// JSON numbers a float64 decode cannot hold, such as 1e400, so Verify must
// read the same manifest back and apply the same validation instead of failing
// at decode. A number that overflows a typed field is rejected by both entries
// for the same reason, and a rejected manifest yields no partial package.

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/framedhash"
	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/packaging"
	"github.com/tsic404/kos-sdk/validate"
)

// archiveWithManifest wraps manifestJSON and assets in the fixed package
// structure with the digest that matches them, so Verify reaches the manifest
// checks instead of stopping at a digest mismatch.
func archiveWithManifest(t *testing.T, manifestJSON []byte, assets []packaging.Asset) ([]byte, packaging.Digest) {
	t.Helper()
	ordered := append([]packaging.Asset(nil), assets...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Path < ordered[j].Path })

	hasher := framedhash.New()
	hasher.Add(packaging.ManifestEntry, manifestJSON)
	for _, asset := range ordered {
		hasher.Add(asset.Path, asset.Content)
	}
	digest := packaging.Digest(hasher.Sum())

	entries := []sdktest.Entry{{Name: packaging.ManifestEntry, Content: manifestJSON}}
	for _, asset := range ordered {
		entries = append(entries, sdktest.Entry{Name: asset.Path, Content: asset.Content})
	}
	entries = append(entries, sdktest.Entry{Name: packaging.DigestEntry, Content: []byte(digest + "\n")})
	archive, err := sdktest.WriteArchive(entries)
	if err != nil {
		t.Fatalf("write archive: %v", err)
	}
	return archive, digest
}

// TestPack__keeps_manifest_numbers_beyond_float64_and_verify_reads_them_back
// covers SDK-C-3, SDK-C-4, SDK-TC-1 and SDK-TC-5: a compliant declaration whose
// payload holds a JSON number float64 cannot hold packs, Verify reads the same
// manifest and digest back, the number keeps its exact literal, and changing
// it changes the digest.
func TestPack__keeps_manifest_numbers_beyond_float64_and_verify_reads_them_back(t *testing.T) {
	cases := []struct {
		name    string
		number  json.Number
		changed json.Number
	}{
		{name: "exponent above float64", number: json.Number("1e400"), changed: json.Number("1e401")},
		{name: "negative exponent below float64", number: json.Number("-1e400"), changed: json.Number("-1e401")},
		{
			name:    "integer beyond float64 precision",
			number:  json.Number("9007199254740993"),
			changed: json.Number("9007199254740992"),
		},
		{
			name:    "fraction beyond float64 precision",
			number:  json.Number("1.0000000000000001"),
			changed: json.Number("1.0000000000000002"),
		},
		{name: "underflow below float64", number: json.Number("1e-400"), changed: json.Number("1e-401")},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.MinimalPageExtension()
			declaration["contributions"].(map[string]any)["settings"] = []any{
				map[string]any{"weight": testCase.number},
			}

			built, archive, err := packaging.Pack(declaration, pageAssets())
			if err != nil {
				t.Fatalf("pack a payload holding %s: %v", testCase.number, err)
			}
			if len(archive) == 0 || built.Digest == "" {
				t.Fatal("a packed declaration produced no archive or digest")
			}
			if kept := built.Manifest.Contributions.Settings[0]["weight"]; kept != testCase.number {
				t.Fatalf("packed payload weight = %v (%T), want %s", kept, kept, testCase.number)
			}

			entries, err := sdktest.ReadArchive(archive)
			if err != nil {
				t.Fatalf("read archive: %v", err)
			}
			manifestEntry, ok := sdktest.Find(entries, packaging.ManifestEntry)
			if !ok {
				t.Fatal("archive carries no manifest entry")
			}
			if !bytes.Contains(manifestEntry.Content, []byte(`"weight":`+string(testCase.number))) {
				t.Fatalf("archived manifest %s does not carry weight %s", manifestEntry.Content, testCase.number)
			}

			loaded, err := packaging.Verify(archive, built.Digest)
			if err != nil {
				t.Fatalf("verify a package holding %s: %v", testCase.number, err)
			}
			if loaded.Digest != built.Digest {
				t.Fatalf("verified digest = %s, want %s", loaded.Digest, built.Digest)
			}
			if !reflect.DeepEqual(loaded, built) {
				t.Fatalf("verified package = %+v, want the packed %+v", loaded, built)
			}
			if kept := loaded.Manifest.Contributions.Settings[0]["weight"]; kept != testCase.number {
				t.Fatalf("verified payload weight = %v (%T), want %s", kept, kept, testCase.number)
			}

			otherDigest := packaging.Digest("sha256:" + strings.Repeat("0", 64))
			if _, err := packaging.Verify(archive, otherDigest); !errors.Is(err, packaging.ErrDigestMismatch) {
				t.Fatalf("verify under an unrelated digest = %v, want ErrDigestMismatch", err)
			}

			changed := sdktest.MinimalPageExtension()
			changed["contributions"].(map[string]any)["settings"] = []any{
				map[string]any{"weight": testCase.changed},
			}
			changedPackage, _, err := packaging.Pack(changed, pageAssets())
			if err != nil {
				t.Fatalf("pack the changed number %s: %v", testCase.changed, err)
			}
			if changedPackage.Digest == built.Digest {
				t.Fatalf("changing the payload number from %s to %s left the digest unchanged",
					testCase.number, testCase.changed)
			}
		})
	}
}

// TestPack__reads_ordinary_numbers_back_as_float64 covers the caller
// compatibility half of SDK-C-3 and SDK-C-4: a payload number declared as
// float64 keeps that type and value through Pack and Verify, while a number
// beyond float64 beside it keeps its exact literal.
func TestPack__reads_ordinary_numbers_back_as_float64(t *testing.T) {
	cases := []struct {
		name    string
		value   float64
		literal string
	}{
		{name: "dyadic fraction", value: 1.25, literal: "1.25"},
		{name: "decimal fraction", value: 0.1, literal: "0.1"},
		{name: "whole number", value: 1024, literal: "1024"},
		{name: "negative fraction", value: -2.5, literal: "-2.5"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.MinimalPageExtension()
			declaration["contributions"].(map[string]any)["settings"] = []any{
				map[string]any{"weight": testCase.value, "limit": json.Number("1e400")},
			}

			built, archive, err := packaging.Pack(declaration, pageAssets())
			if err != nil {
				t.Fatalf("pack weight %v: %v", testCase.value, err)
			}
			entries, err := sdktest.ReadArchive(archive)
			if err != nil {
				t.Fatalf("read archive: %v", err)
			}
			manifestEntry, ok := sdktest.Find(entries, packaging.ManifestEntry)
			if !ok {
				t.Fatal("archive carries no manifest entry")
			}
			if !bytes.Contains(manifestEntry.Content, []byte(`"weight":`+testCase.literal)) {
				t.Fatalf("archived manifest %s does not carry weight %s", manifestEntry.Content, testCase.literal)
			}

			loaded, err := packaging.Verify(archive, built.Digest)
			if err != nil {
				t.Fatalf("verify weight %v: %v", testCase.value, err)
			}
			weight, ok := loaded.Manifest.Contributions.Settings[0]["weight"].(float64)
			if !ok {
				t.Fatalf("verified weight = %v (%T), want float64",
					loaded.Manifest.Contributions.Settings[0]["weight"],
					loaded.Manifest.Contributions.Settings[0]["weight"])
			}
			if weight != testCase.value {
				t.Fatalf("verified weight = %v, want %v", weight, testCase.value)
			}
			limit, ok := loaded.Manifest.Contributions.Settings[0]["limit"].(json.Number)
			if !ok || limit != "1e400" {
				t.Fatalf("verified limit = %v (%T), want json.Number(1e400)",
					loaded.Manifest.Contributions.Settings[0]["limit"],
					loaded.Manifest.Contributions.Settings[0]["limit"])
			}
			if !reflect.DeepEqual(loaded, built) {
				t.Fatalf("verified package = %+v, want the packed %+v", loaded, built)
			}
		})
	}
}

// TestVerify__compares_huge_exponents_within_the_literal_length covers
// SDK-C-3 and SDK-C-4 for untrusted manifests: literals such as 1e-1000000
// underflow to zero in float64, and deciding whether they keep their exact
// literal must cost only the literal's text length. Verify keeps each literal
// and allocates no more for 1e-1000000 than for the nearby 1e-400 underflow,
// where expanding the decimal exponent would allocate megabytes of powers of
// five.
func TestVerify__compares_huge_exponents_within_the_literal_length(t *testing.T) {
	packAndVerify := func(t *testing.T, number json.Number) ([]byte, packaging.Digest) {
		t.Helper()
		declaration := sdktest.MinimalPageExtension()
		declaration["contributions"].(map[string]any)["settings"] = []any{
			map[string]any{"weight": number},
		}
		built, archive, err := packaging.Pack(declaration, pageAssets())
		if err != nil {
			t.Fatalf("pack weight %s: %v", number, err)
		}
		loaded, err := packaging.Verify(archive, built.Digest)
		if err != nil {
			t.Fatalf("verify weight %s: %v", number, err)
		}
		kept, ok := loaded.Manifest.Contributions.Settings[0]["weight"].(json.Number)
		if !ok || kept != number {
			t.Fatalf("verified weight = %v (%T), want json.Number(%s)",
				loaded.Manifest.Contributions.Settings[0]["weight"],
				loaded.Manifest.Contributions.Settings[0]["weight"], number)
		}
		if !reflect.DeepEqual(loaded, built) {
			t.Fatalf("verified package = %+v, want the packed %+v", loaded, built)
		}
		return archive, built.Digest
	}

	cases := []struct {
		name   string
		number json.Number
	}{
		{name: "exponent at the decimal expansion limit", number: json.Number("1e-1000000")},
		{name: "negative exponent at the decimal expansion limit", number: json.Number("-1e-1000000")},
		{name: "exponent beyond int64", number: json.Number("1e-99999999999999999999")},
		{name: "overflowing exponent beyond int64", number: json.Number("1e+99999999999999999999")},
		{
			name:   "long fraction beyond float64 precision",
			number: json.Number("1." + strings.Repeat("0", 1000) + "1"),
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			packAndVerify(t, testCase.number)
		})
	}

	t.Run("allocation does not grow with the exponent", func(t *testing.T) {
		control, controlDigest := packAndVerify(t, json.Number("1e-400"))
		huge, hugeDigest := packAndVerify(t, json.Number("1e-1000000"))
		allocated := func(archive []byte, digest packaging.Digest) uint64 {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			if _, err := packaging.Verify(archive, digest); err != nil {
				t.Fatalf("verify during allocation measurement: %v", err)
			}
			runtime.ReadMemStats(&after)
			return after.TotalAlloc - before.TotalAlloc
		}
		// Warm up before measuring so one-time runtime setup is not charged to
		// either literal.
		allocated(control, controlDigest)
		allocated(huge, hugeDigest)
		controlAlloc := allocated(control, controlDigest)
		hugeAlloc := allocated(huge, hugeDigest)
		const budget = 64 << 10
		if hugeAlloc > controlAlloc+budget {
			t.Fatalf("verifying 1e-1000000 allocated %d bytes, control 1e-400 allocated %d bytes; difference exceeds %d bytes",
				hugeAlloc, controlAlloc, uint64(budget))
		}
	})
}

// TestPack__verifies_runtime_fields_beside_an_oversized_payload_on_1_3 covers
// SDK-C-3, SDK-C-4 and SDK-TC-4's compliant half: the runtime fields pack on
// >=1.3 <2.0 beside an encodable 1e400 payload, and Verify reads that same
// manifest and digest back.
func TestPack__verifies_runtime_fields_beside_an_oversized_payload_on_1_3(t *testing.T) {
	cases := map[string]map[string]any{
		"runtime.sharedClassDelete": withUnrelatedPayload(sharedClassDeleteDeclaration(">=1.3 <2.0")),
		"matchTargetUID":            withUnrelatedPayload(matchTargetUIDDeclaration(">=1.3 <2.0")),
	}
	for field, declaration := range cases {
		t.Run(field, func(t *testing.T) {
			built, archive, err := packaging.Pack(declaration, nil)
			if err != nil {
				t.Fatalf("pack %s beside 1e400: %v", field, err)
			}
			loaded, err := packaging.Verify(archive, built.Digest)
			if err != nil {
				t.Fatalf("verify %s beside 1e400: %v", field, err)
			}
			if loaded.Digest != built.Digest {
				t.Fatalf("verified digest = %s, want %s", loaded.Digest, built.Digest)
			}
			if !reflect.DeepEqual(loaded.Manifest, built.Manifest) {
				t.Fatalf("verified manifest = %+v, want %+v", loaded.Manifest, built.Manifest)
			}
		})
	}
}

// TestPack__rejects_an_oversized_number_in_a_typed_field_and_verify_agrees
// covers the rejection direction of SDK-C-3 and SDK-C-4: a 1e400 in a typed
// field is refused by Pack with no artifact or digest, and Verify reports the
// same validation issue on an archived manifest rather than a decode failure.
func TestPack__rejects_an_oversized_number_in_a_typed_field_and_verify_agrees(t *testing.T) {
	declaration := sdktest.MinimalWindowApp()
	app := declaration["contributions"].(map[string]any)["apps"].([]any)[0].(map[string]any)
	app["window"].(map[string]any)["width"] = json.Number("1e400")

	packed, archive, err := packaging.Pack(declaration, windowAssets())
	var packedInvalid *validate.InvalidError
	if !errors.As(err, &packedInvalid) {
		t.Fatalf("pack an oversized typed width = %v, want a rejection", err)
	}
	if len(archive) != 0 || packed.Digest != "" || packed.Manifest.Identifier != "" || len(packed.Assets) != 0 {
		t.Fatal("a rejected oversized typed width produced an artifact or a digest")
	}
	if _, ok := findIssue(packedInvalid.Issues, "$.contributions.apps[0].window.width", validate.CodeInvalidType); !ok {
		t.Fatalf("expected an invalid-type issue at $.contributions.apps[0].window.width, got %v", packedInvalid.Issues)
	}

	manifestJSON, err := json.Marshal(declaration)
	if err != nil {
		t.Fatalf("encode the declaration: %v", err)
	}
	crafted, digest := archiveWithManifest(t, manifestJSON, windowAssets())
	loaded, err := packaging.Verify(crafted, digest)
	var verifiedInvalid *validate.InvalidError
	if !errors.As(err, &verifiedInvalid) {
		t.Fatalf("verify an archived oversized typed width = %v, want a rejection", err)
	}
	if !reflect.DeepEqual(loaded, packaging.Package{}) {
		t.Fatalf("a rejected package returned partial content: %+v", loaded)
	}
	if !reflect.DeepEqual(verifiedInvalid.Issues, packedInvalid.Issues) {
		t.Fatalf("verify issues = %v, want the pack issues %v", verifiedInvalid.Issues, packedInvalid.Issues)
	}
}

// TestVerify__rejects_an_invalid_manifest_beside_an_oversized_number covers
// SDK-C-3 and SDK-C-4: reading a 1e400 payload back must not skip the
// declaration checks. A missing required field beside the payload is still
// refused, with no partial package.
func TestVerify__rejects_an_invalid_manifest_beside_an_oversized_number(t *testing.T) {
	declaration := sdktest.MinimalPageExtension()
	declaration["contributions"].(map[string]any)["settings"] = []any{
		map[string]any{"weight": json.Number("1e400")},
	}
	delete(declaration, "identifier")

	packed, archive, err := packaging.Pack(declaration, nil)
	var packedInvalid *validate.InvalidError
	if !errors.As(err, &packedInvalid) {
		t.Fatalf("pack a declaration missing identifier beside 1e400 = %v, want a rejection", err)
	}
	if len(archive) != 0 || packed.Digest != "" || packed.Manifest.Identifier != "" || len(packed.Assets) != 0 {
		t.Fatal("a rejected declaration beside 1e400 produced an artifact or a digest")
	}
	if _, ok := findIssue(packedInvalid.Issues, "$.identifier", validate.CodeMissingField); !ok {
		t.Fatalf("expected a missing-field issue at $.identifier, got %v", packedInvalid.Issues)
	}

	manifestJSON, err := json.Marshal(declaration)
	if err != nil {
		t.Fatalf("encode the invalid declaration: %v", err)
	}
	crafted, digest := archiveWithManifest(t, manifestJSON, nil)
	loaded, err := packaging.Verify(crafted, digest)
	var verifiedInvalid *validate.InvalidError
	if !errors.As(err, &verifiedInvalid) {
		t.Fatalf("verify an archived invalid manifest beside 1e400 = %v, want a rejection", err)
	}
	if !reflect.DeepEqual(loaded, packaging.Package{}) {
		t.Fatalf("a rejected package returned partial content: %+v", loaded)
	}
	if _, ok := findIssue(verifiedInvalid.Issues, "$.identifier", validate.CodeMissingField); !ok {
		t.Fatalf("verify did not report the missing identifier: %v", verifiedInvalid.Issues)
	}
}

// TestVerify__rejects_a_manifest_with_trailing_content keeps the decoder as
// strict as Unmarshal: the manifest must be one JSON object and nothing after
// it (SDK-C-3, SDK-C-4).
func TestVerify__rejects_a_manifest_with_trailing_content(t *testing.T) {
	valid, err := json.Marshal(sdktest.MinimalPageExtension())
	if err != nil {
		t.Fatalf("encode the minimal declaration: %v", err)
	}
	cases := map[string][]byte{
		"a second JSON value": append(append([]byte(nil), valid...), []byte(` {}`)...),
		"trailing garbage":    append(append([]byte(nil), valid...), []byte(` garbage`)...),
		"truncated object":    valid[:len(valid)-1],
	}
	for name, manifestJSON := range cases {
		t.Run(name, func(t *testing.T) {
			crafted, digest := archiveWithManifest(t, manifestJSON, nil)
			loaded, err := packaging.Verify(crafted, digest)
			if !errors.Is(err, packaging.ErrMalformedPackage) {
				t.Fatalf("verify a manifest with %s = %v, want ErrMalformedPackage", name, err)
			}
			if !reflect.DeepEqual(loaded, packaging.Package{}) {
				t.Fatalf("a malformed manifest returned partial content: %+v", loaded)
			}
		})
	}
}
