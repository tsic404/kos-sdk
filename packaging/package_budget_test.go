package packaging_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/packaging"
)

// TestVerify__refuses_a_truncated_over_budget_package_at_the_bound covers
// SDK-TC-8: the byte budget is decided from the entry header, so a stream cut
// inside the over-budget entry is still refused with the budget, not a short
// read.
func TestVerify__refuses_a_truncated_over_budget_package_at_the_bound(t *testing.T) {
	built, archive := packageWithAssets(t, packaging.Asset{
		Path:    "assets/bundle.bin",
		Content: make([]byte, 4<<20),
	})

	// Cut the stream inside the over-budget entry: a reader that materializes
	// the entry fails with a short read, while a reader that stops at the bound
	// reports the budget before touching it.
	truncated := truncateEntry(t, archive, "assets/bundle.bin", 1<<10)
	limits := packaging.Limits{Entries: 64, UncompressedBytes: 1 << 20}

	pkg, err := packaging.VerifyWithLimits(truncated, built.Digest, limits)
	if !errors.Is(err, packaging.ErrMalformedPackage) {
		t.Fatalf("verify a truncated over-budget package = %v, want ErrMalformedPackage", err)
	}
	if !strings.Contains(err.Error(), "1048576") {
		t.Fatalf("the refusal did not happen at the bound: %v", err)
	}
	if !reflect.DeepEqual(pkg, packaging.Package{}) {
		t.Fatalf("a refused package returned partial content: %+v", pkg)
	}
}

// TestVerify__a_package_inside_the_budget_still_passes covers SDK-TC-8: an
// archive within an explicit entry and byte budget loads its declaration and
// assets.
func TestVerify__a_package_inside_the_budget_still_passes(t *testing.T) {
	built, archive := packageWithAssets(t)

	loaded, err := packaging.VerifyWithLimits(archive, built.Digest, packaging.Limits{
		Entries:           64,
		UncompressedBytes: 16 << 20,
	})
	if err != nil {
		t.Fatalf("verify a package inside the budget: %v", err)
	}
	if loaded.Manifest.Identifier != built.Manifest.Identifier || len(loaded.Assets) != len(built.Assets) {
		t.Fatalf("loaded package = %+v, want %+v", loaded, built)
	}
}

// truncateEntry rewrites an archive so the named entry keeps its declared size
// while the stream ends after keep bytes of its content.
func truncateEntry(t *testing.T, archive []byte, name string, keep int) []byte {
	t.Helper()
	entries, err := sdktest.ReadArchive(archive)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}

	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(compressed)
	for _, entry := range entries {
		header := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     entry.Name,
			Mode:     0o644,
			Size:     int64(len(entry.Content)),
		}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatalf("write header for %q: %v", entry.Name, err)
		}
		if entry.Name == name {
			if _, err := writer.Write(entry.Content[:keep]); err != nil {
				t.Fatalf("write short entry %q: %v", entry.Name, err)
			}
			break
		}
		if _, err := writer.Write(entry.Content); err != nil {
			t.Fatalf("write entry %q: %v", entry.Name, err)
		}
	}
	// The tar writer is deliberately left open: the stream must end inside the
	// truncated entry.
	if err := compressed.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return buffer.Bytes()
}

// TestPack__core_group_read_scope_keeps_the_group_absent covers SDK-TC-4: a
// read scope naming a core-group kind leaves group empty instead of inventing
// a group, and the packaged read scope carries only the framework's fields.
func TestPack__core_group_read_scope_keeps_the_group_absent(t *testing.T) {
	built, archive, err := packaging.Pack(sdktest.CoreGroupReadExtension(), nil)
	if err != nil {
		t.Fatalf("pack a manifest reading a core-group kind: %v", err)
	}
	if built.Manifest.Permissions[0].ReadScope.Kinds[0].Group != "" {
		t.Fatalf("core-group read scope invented the group %q", built.Manifest.Permissions[0].ReadScope.Kinds[0].Group)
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

	permissions, ok := produced["permissions"].([]any)
	if !ok || len(permissions) != 1 {
		t.Fatalf("permissions = %v, want one entry", produced["permissions"])
	}
	readScope, ok := permissions[0].(map[string]any)["readScope"].(map[string]any)
	if !ok {
		t.Fatalf("permission carries no read scope: %v", permissions[0])
	}
	for _, key := range keys(readScope) {
		if key != "groups" && key != "kinds" {
			t.Fatalf("read scope carries the field %q outside the framework's set", key)
		}
	}
	kinds, ok := readScope["kinds"].([]any)
	if !ok || len(kinds) != 1 {
		t.Fatalf("read scope kinds = %v, want one entry", readScope["kinds"])
	}
	kind, ok := kinds[0].(map[string]any)
	if !ok {
		t.Fatalf("read scope kind is not an object: %T", kinds[0])
	}
	if _, present := kind["group"]; present {
		t.Fatalf("core-group kind carries a group: %v", kind)
	}
	if kind["kind"] != "Event" {
		t.Fatalf("read scope kind = %v, want Event", kind["kind"])
	}
}

// TestVerify__default_entry_budget_refuses_a_package_over_it covers SDK-AC-7:
// a caller that passes no budget gets the implementation's entry limit. The
// package is otherwise valid, so only the default stands between it and a
// successful load; the same artifact loads once the caller raises the limit.
func TestVerify__default_entry_budget_refuses_a_package_over_it(t *testing.T) {
	assets := make([]packaging.Asset, 0, packaging.MaxEntries)
	for index := 0; index < packaging.MaxEntries; index++ {
		assets = append(assets, packaging.Asset{
			Path:    fmt.Sprintf("assets/f-%d", index),
			Content: []byte("x"),
		})
	}
	built, archive, err := packaging.Pack(sdktest.MinimalPageExtension(), assets)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	pkg, err := packaging.Verify(archive, built.Digest)
	if !errors.Is(err, packaging.ErrMalformedPackage) {
		t.Fatalf("verify over the default entry budget = %v, want ErrMalformedPackage", err)
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("more than %d entries", packaging.MaxEntries)) {
		t.Fatalf("the refusal does not name the default entry budget: %v", err)
	}
	if pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
		t.Fatal("a refused package returned partial content")
	}

	// Raising the limit is the only change, so the refusal above came from the
	// default and not from the package.
	loaded, err := packaging.VerifyWithLimits(archive, built.Digest, packaging.Limits{
		Entries:           packaging.MaxEntries + 2,
		UncompressedBytes: packaging.MaxUncompressedBytes,
	})
	if err != nil {
		t.Fatalf("the same package was refused under a larger entry budget: %v", err)
	}
	if len(loaded.Assets) != len(assets) {
		t.Fatalf("loaded %d assets, want %d", len(loaded.Assets), len(assets))
	}
}

// TestVerify__default_byte_budget_refuses_an_entry_over_it covers SDK-AC-7: a
// caller that passes no budget gets the implementation's byte limit. The entry
// header alone states a size over that limit while the stream is cut short, so
// a reader without a default would fail on the short read instead of naming
// the budget.
func TestVerify__default_byte_budget_refuses_an_entry_over_it(t *testing.T) {
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(compressed)
	header := &tar.Header{
		Typeflag: tar.TypeReg,
		Name:     "assets/huge.bin",
		Mode:     0o644,
		Size:     packaging.MaxUncompressedBytes + 1,
	}
	if err := writer.WriteHeader(header); err != nil {
		t.Fatalf("write header: %v", err)
	}
	// The content is deliberately left unwritten: the budget must be decided
	// from the header, before any of it is read.
	if err := compressed.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}

	pkg, err := packaging.Verify(buffer.Bytes(), "")
	if !errors.Is(err, packaging.ErrMalformedPackage) {
		t.Fatalf("verify over the default byte budget = %v, want ErrMalformedPackage", err)
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%d byte budget", packaging.MaxUncompressedBytes)) {
		t.Fatalf("the refusal does not name the default byte budget: %v", err)
	}
	if pkg.Digest != "" || pkg.Manifest.Identifier != "" || len(pkg.Assets) != 0 {
		t.Fatal("a refused package returned partial content")
	}
}
