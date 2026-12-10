package packaging_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/packaging"
	"github.com/tsic404/kos-sdk/validate"
)

func systemAssets() []packaging.Asset {
	return []packaging.Asset{
		{Path: "assets/icon.svg", Content: []byte("<svg></svg>")},
		{Path: "assets/app.html", Content: []byte("<!doctype html>")},
	}
}

func hasIssue(issues []validate.Issue, path string, code validate.Code) bool {
	for _, issue := range issues {
		if issue.Path == path && issue.Code == code {
			return true
		}
	}
	return false
}

func TestPack__rejects_an_invalid_declaration(t *testing.T) {
	declaration := sdktest.MinimalPageExtension()
	delete(declaration, "identifier")

	pkg, archive, err := packaging.Pack(declaration, nil)
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("invalid declaration error = %v, want a rejection", err)
	}
	if archive != nil || pkg.Digest != "" {
		t.Fatal("a rejected declaration produced an artifact")
	}
	if !hasIssue(invalid.Issues, "$.identifier", validate.CodeMissingField) {
		t.Fatalf("expected a missing-field issue for $.identifier, got %v", invalid.Issues)
	}
}

func TestPack__rejects_unusable_asset_paths(t *testing.T) {
	cases := []struct {
		name   string
		assets []packaging.Asset
		index  int
	}{
		{name: "outside the asset namespace", assets: []packaging.Asset{{Path: "icon.svg"}}, index: 0},
		{name: "parent traversal", assets: []packaging.Asset{{Path: "assets/../icon.svg"}}, index: 0},
		{name: "namespace root only", assets: []packaging.Asset{{Path: "assets/"}}, index: 0},
		{
			name: "declared twice",
			assets: []packaging.Asset{
				{Path: "assets/notes.js", Content: []byte("v1")},
				{Path: "assets/notes.js", Content: []byte("v2")},
			},
			index: 1,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, archive, err := packaging.Pack(sdktest.ThirdPartyExtension(), testCase.assets)
			var invalid *validate.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("asset set error = %v, want a rejection", err)
			}
			if archive != nil {
				t.Fatal("a rejected asset set produced an artifact")
			}
			wantPath := fmt.Sprintf("$.assets[%d].path", testCase.index)
			if !hasIssue(invalid.Issues, wantPath, validate.CodeInvalidValue) {
				t.Fatalf("expected an invalid-value issue for %s, got %v", wantPath, invalid.Issues)
			}
		})
	}
}

func TestPack__rejects_an_icon_the_package_does_not_carry(t *testing.T) {
	_, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), []packaging.Asset{
		{Path: "assets/app.html", Content: []byte("<!doctype html>")},
	})
	var invalid *validate.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("missing icon asset error = %v, want a rejection", err)
	}
	if archive != nil {
		t.Fatal("a missing icon asset produced an artifact")
	}
	if !hasIssue(invalid.Issues, "$.contributions.apps[0].icon", validate.CodeInvalidValue) {
		t.Fatalf("expected an invalid-value issue for the icon, got %v", invalid.Issues)
	}
}

func TestPack__same_input_yields_the_same_bytes(t *testing.T) {
	declaration := sdktest.ThirdPartyExtension()
	first := []packaging.Asset{
		{Path: "assets/index.html", Content: []byte("<html></html>")},
		{Path: "assets/notes.js", Content: []byte("export {}")},
	}
	second := []packaging.Asset{first[1], first[0]}

	firstPackage, firstArchive, err := packaging.Pack(declaration, first)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	secondPackage, secondArchive, err := packaging.Pack(declaration, second)
	if err != nil {
		t.Fatalf("pack reordered assets: %v", err)
	}
	if firstPackage.Digest != secondPackage.Digest {
		t.Fatalf("digest depends on asset order: %s vs %s", firstPackage.Digest, secondPackage.Digest)
	}
	if !bytes.Equal(firstArchive, secondArchive) {
		t.Fatal("the same declaration and assets produced different archive bytes")
	}
}

func TestDigest__covers_the_manifest_and_every_asset(t *testing.T) {
	declaration := sdktest.SystemApp()
	base, _, err := packaging.Pack(declaration, systemAssets())
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	changedAsset := systemAssets()
	changedAsset[1].Content = []byte("<!doctype html><title>Files</title>")
	if pkg, _, err := packaging.Pack(declaration, changedAsset); err != nil {
		t.Fatalf("pack changed asset: %v", err)
	} else if pkg.Digest == base.Digest {
		t.Fatal("changing an asset left the digest unchanged")
	}

	changedDeclaration := sdktest.SystemApp()
	changedDeclaration["version"] = "1.0.1"
	if pkg, _, err := packaging.Pack(changedDeclaration, systemAssets()); err != nil {
		t.Fatalf("pack changed declaration: %v", err)
	} else if pkg.Digest == base.Digest {
		t.Fatal("changing the manifest left the digest unchanged")
	}

	moreAssets := append(systemAssets(), packaging.Asset{Path: "assets/extra.css", Content: []byte("body{}")})
	if pkg, _, err := packaging.Pack(declaration, moreAssets); err != nil {
		t.Fatalf("pack added asset: %v", err)
	} else if pkg.Digest == base.Digest {
		t.Fatal("adding an asset left the digest unchanged")
	}
}

func TestVerify__accepts_the_built_package(t *testing.T) {
	built, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), systemAssets())
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	loaded, err := packaging.Verify(archive, built.Digest)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if loaded.Digest != built.Digest {
		t.Fatalf("digest = %s, want %s", loaded.Digest, built.Digest)
	}
	if loaded.Manifest.Identifier != built.Manifest.Identifier || len(loaded.Assets) != len(built.Assets) {
		t.Fatalf("loaded package = %+v, want %+v", loaded, built)
	}
}

func TestVerify__rejects_another_digest(t *testing.T) {
	_, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), systemAssets())
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	unrelated := packaging.Digest("sha256:" + strings.Repeat("0", 64))
	if _, err := packaging.Verify(archive, unrelated); !errors.Is(err, packaging.ErrDigestMismatch) {
		t.Fatalf("verify against another digest = %v, want ErrDigestMismatch", err)
	}
}

func TestVerify__rejects_tampered_content(t *testing.T) {
	_, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), systemAssets())
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	tampered := rewriteArchive(t, archive, func(entries []sdktest.Entry) []sdktest.Entry {
		for index, entry := range entries {
			if entry.Name == "assets/app.html" {
				entries[index].Content = []byte("<script>alert(1)</script>")
			}
		}
		return entries
	})
	if _, err := packaging.Verify(tampered, ""); !errors.Is(err, packaging.ErrDigestMismatch) {
		t.Fatalf("verify tampered package = %v, want ErrDigestMismatch", err)
	}
}

func TestVerify__rejects_an_undeclared_entry(t *testing.T) {
	_, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), systemAssets())
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	extra := rewriteArchive(t, archive, func(entries []sdktest.Entry) []sdktest.Entry {
		return append(entries, sdktest.Entry{Name: "notes.txt", Content: []byte("undeclared")})
	})
	if _, err := packaging.Verify(extra, ""); !errors.Is(err, packaging.ErrUndeclaredEntry) {
		t.Fatalf("verify package with an undeclared entry = %v, want ErrUndeclaredEntry", err)
	}
}

func TestVerify__accepts_the_promised_digest_in_any_case(t *testing.T) {
	built, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), systemAssets())
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	upper := packaging.Digest(strings.ToUpper(string(built.Digest)))
	if _, err := packaging.Verify(archive, upper); err != nil {
		t.Fatalf("verify with an uppercase promised digest: %v", err)
	}
}

func TestVerify__rejects_a_malformed_promised_digest(t *testing.T) {
	_, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), systemAssets())
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	if _, err := packaging.Verify(archive, "sha256:not-a-digest"); !errors.Is(err, packaging.ErrInvalidDigest) {
		t.Fatalf("verify with a malformed promised digest = %v, want ErrInvalidDigest", err)
	}
}

func packageWithAssets(t *testing.T, extra ...packaging.Asset) (packaging.Package, []byte) {
	t.Helper()
	assets := append(systemAssets(), extra...)
	built, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), assets)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	return built, archive
}

func TestVerify__refuses_a_package_over_the_byte_budget(t *testing.T) {
	built, archive := packageWithAssets(t, packaging.Asset{
		Path:    "assets/bundle.bin",
		Content: make([]byte, 4<<20),
	})

	limits := packaging.Limits{Entries: 64, UncompressedBytes: 1 << 20}
	pkg, err := packaging.VerifyWithLimits(archive, built.Digest, limits)
	if !errors.Is(err, packaging.ErrMalformedPackage) {
		t.Fatalf("verify over the byte budget = %v, want ErrMalformedPackage", err)
	}
	if !strings.Contains(err.Error(), "1048576") {
		t.Fatalf("the refusal does not name the byte budget: %v", err)
	}
	if pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
		t.Fatal("a refused package returned partial content")
	}

	// Only the budget stands between this artifact and acceptance, so removing
	// the budget logic would make this test red.
	if _, err := packaging.Verify(archive, built.Digest); err != nil {
		t.Fatalf("the package is not valid at the default budget: %v", err)
	}
}

func TestVerify__refuses_a_package_over_the_entry_budget(t *testing.T) {
	extra := make([]packaging.Asset, 0, 7)
	for index := range 7 {
		extra = append(extra, packaging.Asset{
			Path:    fmt.Sprintf("assets/file-%d", index),
			Content: []byte("x"),
		})
	}
	built, archive := packageWithAssets(t, extra...)

	limits := packaging.Limits{Entries: 8, UncompressedBytes: 16 << 20}
	pkg, err := packaging.VerifyWithLimits(archive, built.Digest, limits)
	if !errors.Is(err, packaging.ErrMalformedPackage) {
		t.Fatalf("verify over the entry budget = %v, want ErrMalformedPackage", err)
	}
	if !strings.Contains(err.Error(), "8 entries") {
		t.Fatalf("the refusal does not name the entry budget: %v", err)
	}
	if pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
		t.Fatal("a refused package returned partial content")
	}

	if _, err := packaging.Verify(archive, built.Digest); err != nil {
		t.Fatalf("the package is not valid at the default budget: %v", err)
	}
}

func TestVerify__accepts_a_package_under_an_unbounded_budget(t *testing.T) {
	built, archive := packageWithAssets(t)

	limits := packaging.Limits{Entries: math.MaxInt32, UncompressedBytes: math.MaxInt64}
	if _, err := packaging.VerifyWithLimits(archive, built.Digest, limits); err != nil {
		t.Fatalf("verify under an unbounded budget: %v", err)
	}
}

// rewriteArchive rebuilds an archive from its entries so a case can present the
// install path with content the packer would never produce.
func rewriteArchive(t *testing.T, archive []byte, mutate func([]sdktest.Entry) []sdktest.Entry) []byte {
	t.Helper()
	entries, err := sdktest.ReadArchive(archive)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	rebuilt, err := sdktest.WriteArchive(mutate(entries))
	if err != nil {
		t.Fatalf("write archive: %v", err)
	}
	return rebuilt
}

// TestPack__keeps_the_declared_writer_set_forms checks that packing neither invents a
// writer set nor folds a declared empty one into an absent key (KOSD-C-18,
// KOSD-C-59): the manifest the package carries keeps the key exactly as the
// author declared it.
func TestPack__keeps_the_declared_writer_set_forms(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		roles  []any
		want   []any
		absent bool
	}{
		{name: "declared empty", roles: []any{}, want: []any{}},
		{name: "declared owner and member", roles: []any{"Owner", "Member"}, want: []any{"Owner", "Member"}},
		{name: "absent", absent: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			declaration := sdktest.MinimalExtension()
			first := declaration["permissions"].([]any)[0].(map[string]any)
			if testCase.absent {
				delete(first, "objectWriters")
			} else {
				first["objectWriters"] = testCase.roles
			}

			built, archive, err := packaging.Pack(declaration, nil)
			if err != nil {
				t.Fatalf("pack declaration: %v", err)
			}
			declared := built.Manifest.Permissions[0].ObjectWriters
			if testCase.absent != (declared == nil) {
				t.Fatalf("validated writer set is nil = %v, want absent = %v", declared == nil, testCase.absent)
			}

			entries, err := sdktest.ReadArchive(archive)
			if err != nil {
				t.Fatalf("read archive: %v", err)
			}
			entry, ok := sdktest.Find(entries, packaging.ManifestEntry)
			if !ok {
				t.Fatal("the archive carries no manifest")
			}
			produced := map[string]any{}
			if err := json.Unmarshal(entry.Content, &produced); err != nil {
				t.Fatalf("decode manifest: %v", err)
			}
			permission := produced["permissions"].([]any)[0].(map[string]any)
			roles, present := permission["objectWriters"]
			if testCase.absent {
				if present {
					t.Fatalf("packing invented the writer set %v", roles)
				}
				return
			}
			list, ok := roles.([]any)
			if !ok {
				t.Fatalf("objectWriters = %v (%T), want an array", roles, roles)
			}
			if !reflect.DeepEqual(list, testCase.want) {
				t.Fatalf("objectWriters = %v, want %v", list, testCase.want)
			}
		})
	}
}

// TestPack__carries_the_reference_declaration_form keeps both reference forms an
// author may declare: an entry naming its class reaches the artifact as the
// object form, and the path-only form already-published packages carry keeps
// its string so a re-pack stays byte-identical (KOSD-C-98).
func TestPack__carries_the_reference_declaration_form(t *testing.T) {
	forms := map[string]any{
		"object form": map[string]any{"path": "spec.applicationRef", "group": "kos.tsic.top", "kind": "Application"},
		"path only":   "spec.applicationRef",
	}
	for name, entry := range forms {
		t.Run(name, func(t *testing.T) {
			declaration := sdktest.MinimalExtension()
			classes := declaration["contributions"].(map[string]any)["objectClasses"].([]any)
			classes[0].(map[string]any)["references"] = []any{entry}

			built, archive, err := packaging.Pack(declaration, nil)
			if err != nil {
				t.Fatalf("declaration with a %s reference rejected: %v", name, err)
			}
			verified, err := packaging.Verify(archive, built.Digest)
			if err != nil {
				t.Fatalf("packed artifact did not verify: %v", err)
			}
			references := verified.Manifest.Contributions.ObjectClasses[0].References
			if len(references) != 1 || references[0].Path != "spec.applicationRef" {
				t.Fatalf("references = %+v, want the declared path", references)
			}
			if name == "object form" {
				if reference := references[0]; reference.Group != "kos.tsic.top" || reference.Kind != "Application" {
					t.Fatalf("reference = %+v, want the named class", reference)
				}
			} else if reference := references[0]; reference.Group != "" || reference.Kind != "" {
				t.Fatalf("reference = %+v, want no class on the path-only form", reference)
			}
		})
	}
}
