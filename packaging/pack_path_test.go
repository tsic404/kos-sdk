package packaging_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/manifest"
	"github.com/tsic404/kos-sdk/packaging"
)

// pageAssets and windowAssets are the smallest author-supplied asset sets.
func pageAssets() []packaging.Asset {
	return []packaging.Asset{
		{Path: "assets/reports.html", Content: []byte("<!doctype html><title>Reports</title>")},
	}
}

func windowAssets() []packaging.Asset {
	return []packaging.Asset{
		{Path: "assets/icon.svg", Content: []byte("<svg><!-- notes --></svg>")},
		{Path: "assets/index.html", Content: []byte("<!doctype html><title>Notes</title>")},
	}
}

func thirdPartyAssets() []packaging.Asset {
	return []packaging.Asset{
		{Path: "assets/index.html", Content: []byte("<!doctype html><title>Notes</title>")},
		{Path: "assets/notes.js", Content: []byte("console.log('notes')")},
	}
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

func decode(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var record map[string]any
	if err := json.Unmarshal(content, &record); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	return record
}

// normalised renders a declaration fragment the way it reads back from the
// archive: JSON types, no Go ints or named types. The expectation comes from the
// case's own input, never from the validator or the packer.
func normalised(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode the expected value: %v", err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode the expected value: %v", err)
	}
	return decoded
}

func assetPaths(assets []packaging.Asset) []string {
	paths := make([]string, 0, len(assets))
	for _, asset := range assets {
		paths = append(paths, asset.Path)
	}
	sort.Strings(paths)
	return paths
}

func readEntries(t *testing.T, archive []byte) []sdktest.Entry {
	t.Helper()
	entries, err := sdktest.ReadArchive(archive)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	return entries
}

func packDeclaration(t *testing.T, declaration map[string]any, assets []packaging.Asset) (packaging.Package, []byte) {
	t.Helper()
	pkg, archive, err := packaging.Pack(declaration, assets)
	if err != nil {
		t.Fatalf("pack %v: %v", declaration["identifier"], err)
	}
	return pkg, archive
}

// roots returns the top-level names of an archive: the fixed structural entries
// plus the asset namespace.
func roots(entries []sdktest.Entry) []string {
	found := make(map[string]bool, len(entries))
	for _, entry := range entries {
		found[strings.SplitN(entry.Name, "/", 2)[0]] = true
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// headerShapes returns the distinct ways the packer stamped an entry: every
// entry must use the same shape, whoever the author is.
func headerShapes(entries []sdktest.Entry) []string {
	found := make(map[string]bool, len(entries))
	for _, entry := range entries {
		found[fmt.Sprintf("%c mode=%o uid=%d gid=%d mtime=%d",
			entry.Type, entry.Mode, entry.UID, entry.GID, entry.ModTime.Unix())] = true
	}
	shapes := make([]string, 0, len(found))
	for shape := range found {
		shapes = append(shapes, shape)
	}
	sort.Strings(shapes)
	return shapes
}

// TestPack__minimal_declarations_pack_and_verify covers SDK-TC-1: the smallest
// page extension and window application both pack and load with their declared
// identifier and assets.
func TestPack__minimal_declarations_pack_and_verify(t *testing.T) {
	cases := []struct {
		name        string
		declaration map[string]any
		assets      []packaging.Asset
	}{
		{name: "minimal page extension", declaration: sdktest.MinimalPageExtension(), assets: pageAssets()},
		{name: "minimal window application", declaration: sdktest.MinimalWindowApp(), assets: windowAssets()},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			built, archive, err := packaging.Pack(testCase.declaration, testCase.assets)
			if err != nil {
				t.Fatalf("pack: %v", err)
			}

			// The loader is what a system component runs before it takes the
			// artifact: structure, digest, and declaration are checked there.
			loaded, err := packaging.Verify(archive, built.Digest)
			if err != nil {
				t.Fatalf("load package: %v", err)
			}
			if loaded.Manifest.Identifier != testCase.declaration["identifier"] {
				t.Fatalf("loaded id = %q, want %v", loaded.Manifest.Identifier, testCase.declaration["identifier"])
			}
			if len(loaded.Assets) != len(testCase.assets) {
				t.Fatalf("loaded %d assets, want %d", len(loaded.Assets), len(testCase.assets))
			}
			if !slices.Equal(assetPaths(loaded.Assets), assetPaths(testCase.assets)) {
				t.Fatalf("loaded assets = %v, want %v", assetPaths(loaded.Assets), assetPaths(testCase.assets))
			}
		})
	}
}

// TestPack__manifest_carries_only_the_contract_fields covers SDK-TC-1: the
// packaged manifest carries exactly the contract's fields, no more.
func TestPack__manifest_carries_only_the_contract_fields(t *testing.T) {
	cases := []struct {
		name        string
		declaration map[string]any
		assets      []packaging.Asset
	}{
		{name: "minimal page extension", declaration: sdktest.MinimalPageExtension(), assets: pageAssets()},
		{name: "minimal window application", declaration: sdktest.MinimalWindowApp(), assets: windowAssets()},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, archive, err := packaging.Pack(testCase.declaration, testCase.assets)
			if err != nil {
				t.Fatalf("pack: %v", err)
			}
			entries, err := sdktest.ReadArchive(archive)
			if err != nil {
				t.Fatalf("read archive: %v", err)
			}
			manifestEntry, ok := sdktest.Find(entries, packaging.ManifestEntry)
			if !ok {
				t.Fatal("archive carries no manifest")
			}

			produced := decode(t, manifestEntry.Content)
			for _, key := range keys(produced) {
				if !slices.Contains(manifest.ExtensionManifestFields, key) {
					t.Fatalf("the packaged manifest carries the field %q outside the contract's set", key)
				}
			}
			for _, key := range []string{"identifier", "version", "frameworkVersion", "contributions", "dependencies", "permissions", "configuration", "retention"} {
				if _, ok := produced[key]; !ok {
					t.Fatalf("the packaged manifest is missing the required field %q", key)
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

			// The expectation is the declaration this case wrote: a
			// contribution the packer drops, invents or rewrites fails here,
			// whether it is a page or an App.
			if want := normalised(t, testCase.declaration["contributions"]); !reflect.DeepEqual(contributions, want) {
				t.Fatalf("packaged contributions = %v, want the declared %v", contributions, want)
			}

			// Each App keeps exactly the contract's fields, and the optional
			// backend and deepLinks stay absent when the declaration omits
			// them.
			apps, _ := contributions["apps"].([]any)
			for index, app := range apps {
				record, ok := app.(map[string]any)
				if !ok {
					t.Fatalf("apps[%d] is not an object: %T", index, app)
				}
				for _, field := range keys(record) {
					if !slices.Contains(manifest.AppManifestFields, field) {
						t.Fatalf("apps[%d] carries a field outside the contract: %q", index, field)
					}
				}
				window, ok := record["window"].(map[string]any)
				if !ok {
					t.Fatalf("apps[%d].window is not an object: %T", index, record["window"])
				}
				if got := keys(window); !slices.Equal(got, sortedCopy(manifest.AppWindowFields)) {
					t.Fatalf("window field set = %v, want %v", got, manifest.AppWindowFields)
				}
			}
		})
	}
}

// TestPack__digest_entry_matches_the_package_digest covers SDK-TC-1: the digest
// is a sha256 wire form, the archive's digest entry states it, and Verify
// accepts it.
func TestPack__digest_entry_matches_the_package_digest(t *testing.T) {
	built, archive, err := packaging.Pack(sdktest.MinimalWindowApp(), windowAssets())
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	if len(built.Digest) != len("sha256:")+64 || built.Digest[:len("sha256:")] != "sha256:" {
		t.Fatalf("digest %q is not a sha256 digest", built.Digest)
	}

	entries, err := sdktest.ReadArchive(archive)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	digestEntry, ok := sdktest.Find(entries, packaging.DigestEntry)
	if !ok {
		t.Fatal("archive carries no digest entry")
	}
	if string(digestEntry.Content) != string(built.Digest)+"\n" {
		t.Fatalf("digest entry = %q, want %q", digestEntry.Content, built.Digest)
	}
	if _, err := packaging.Verify(archive, built.Digest); err != nil {
		t.Fatalf("verify digest: %v", err)
	}
}

// TestVerify__accepts_both_first_party_and_third_party_packages covers
// SDK-TC-6: one packing path serves both authors, both artifacts pass the SDK's
// own verify step, and two different packages carry different digests. Whether
// kosd's install path accepts them is separate contract evidence, not this unit
// test.
func TestVerify__accepts_both_first_party_and_third_party_packages(t *testing.T) {
	systemPackage, systemArchive := packDeclaration(t, sdktest.SystemApp(), systemAssets())
	thirdPackage, thirdArchive := packDeclaration(t, sdktest.ThirdPartyExtension(), thirdPartyAssets())

	cases := []struct {
		name    string
		pkg     packaging.Package
		archive []byte
	}{
		{name: "first-party system application", pkg: systemPackage, archive: systemArchive},
		{name: "third-party extension", pkg: thirdPackage, archive: thirdArchive},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			loaded, err := packaging.Verify(testCase.archive, testCase.pkg.Digest)
			if err != nil {
				t.Fatalf("verify rejected the package: %v", err)
			}
			if loaded.Manifest.Identifier != testCase.pkg.Manifest.Identifier {
				t.Fatalf("loaded manifest id = %q, want %q", loaded.Manifest.Identifier, testCase.pkg.Manifest.Identifier)
			}
			if len(loaded.Assets) != len(testCase.pkg.Assets) {
				t.Fatalf("loaded %d assets, want %d", len(loaded.Assets), len(testCase.pkg.Assets))
			}
		})
	}

	if systemPackage.Digest == thirdPackage.Digest {
		t.Fatal("two different packages share one digest")
	}
}

// TestPack__structure_does_not_depend_on_the_author covers SDK-TC-6: both
// artifacts carry the same fixed roots and the same entry header shapes.
func TestPack__structure_does_not_depend_on_the_author(t *testing.T) {
	_, systemArchive := packDeclaration(t, sdktest.SystemApp(), systemAssets())
	_, thirdArchive := packDeclaration(t, sdktest.ThirdPartyExtension(), thirdPartyAssets())

	systemEntries := readEntries(t, systemArchive)
	thirdEntries := readEntries(t, thirdArchive)

	wantRoots := []string{"assets", "digest", "manifest.json"}
	if got := roots(systemEntries); !slices.Equal(got, wantRoots) {
		t.Fatalf("system application roots = %v, want %v", got, wantRoots)
	}
	if got := roots(thirdEntries); !slices.Equal(got, wantRoots) {
		t.Fatalf("third-party roots = %v, want %v", got, wantRoots)
	}
	if got := headerShapes(systemEntries); !slices.Equal(got, headerShapes(thirdEntries)) {
		t.Fatalf("entry headers differ: %v vs %v", got, headerShapes(thirdEntries))
	}
}

// TestVerify__rejects_a_repacked_artifact_under_the_earlier_digest covers
// SDK-TC-6: changing one UI asset changes the digest, the repacked artifact
// verifies under its own digest, and the earlier digest is a mismatch.
func TestVerify__rejects_a_repacked_artifact_under_the_earlier_digest(t *testing.T) {
	thirdPackage, _ := packDeclaration(t, sdktest.ThirdPartyExtension(), thirdPartyAssets())

	changedAssets := thirdPartyAssets()
	changedAssets[1].Content = []byte("console.log('notes v2')")
	changedPackage, changedArchive := packDeclaration(t, sdktest.ThirdPartyExtension(), changedAssets)

	if changedPackage.Digest == thirdPackage.Digest {
		t.Fatal("changing one UI asset left the digest unchanged")
	}
	if _, err := packaging.Verify(changedArchive, changedPackage.Digest); err != nil {
		t.Fatalf("the repacked artifact was rejected: %v", err)
	}
	if _, err := packaging.Verify(changedArchive, thirdPackage.Digest); !errors.Is(err, packaging.ErrDigestMismatch) {
		t.Fatalf("the replaced artifact matched the earlier digest: %v", err)
	}
}

// TestPack__entries_match_the_declarations_exactly covers SDK-TC-6: the archive
// carries the manifest, the digest, and exactly the declared assets, and the
// packaged manifest is the declaration it was built from.
func TestPack__entries_match_the_declarations_exactly(t *testing.T) {
	cases := []struct {
		name        string
		declaration map[string]any
		assets      []packaging.Asset
	}{
		{name: "first-party system application", declaration: sdktest.SystemApp(), assets: systemAssets()},
		{name: "third-party extension", declaration: sdktest.ThirdPartyExtension(), assets: thirdPartyAssets()},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, archive := packDeclaration(t, testCase.declaration, testCase.assets)
			entries := readEntries(t, archive)

			declared := make(map[string]bool, len(testCase.assets)+2)
			declared[packaging.ManifestEntry] = true
			declared[packaging.DigestEntry] = true
			for _, asset := range testCase.assets {
				declared[asset.Path] = true
			}
			if len(entries) != len(declared) {
				t.Fatalf("archive carries %d entries, the declaration accounts for %d", len(entries), len(declared))
			}
			for _, entry := range entries {
				if !declared[entry.Name] {
					t.Fatalf("archive carries an undeclared entry %q", entry.Name)
				}
			}

			manifestEntry, ok := sdktest.Find(entries, packaging.ManifestEntry)
			if !ok {
				t.Fatal("archive carries no manifest")
			}
			// The expected contributions and identity are the case's own
			// input: no validator or packer output stands in for them.
			produced := decode(t, manifestEntry.Content)
			if got, want := produced["identifier"], normalised(t, testCase.declaration["identifier"]); got != want {
				t.Fatalf("packaged identifier = %v, want %v", got, want)
			}
			if got, want := produced["version"], normalised(t, testCase.declaration["version"]); got != want {
				t.Fatalf("packaged version = %v, want %v", got, want)
			}
			if got, want := produced["contributions"], normalised(t, testCase.declaration["contributions"]); !reflect.DeepEqual(got, want) {
				t.Fatalf("packaged contributions = %v, want the declared %v", got, want)
			}

			carried := make([]string, 0, len(testCase.assets))
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name, packaging.AssetPrefix) {
					carried = append(carried, entry.Name)
				}
			}
			sort.Strings(carried)
			if want := assetPaths(testCase.assets); !slices.Equal(carried, want) {
				t.Fatalf("packaged assets = %v, declared assets = %v", carried, want)
			}
		})
	}
}
