package framedhash_test

import (
	"regexp"
	"testing"

	"github.com/tsic404/kos-sdk/internal/framedhash"
)

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func digestOf(records [][2]string) string {
	hasher := framedhash.New()
	for _, record := range records {
		hasher.Add(record[0], []byte(record[1]))
	}
	return hasher.Sum()
}

func TestDigest__has_sha256_wire_form(t *testing.T) {
	for _, records := range [][][2]string{
		nil,
		{{"name", ""}},
		{{"manifest", "apiVersion: v1"}, {"cases", "abc"}},
	} {
		got := digestOf(records)
		if !digestPattern.MatchString(got) {
			t.Fatalf("digest %q does not match sha256:<64 lowercase hex>", got)
		}
	}
}

func TestDigest__no_records_is_sha256_of_empty_input(t *testing.T) {
	const emptySHA256 = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if got := framedhash.New().Sum(); got != emptySHA256 {
		t.Fatalf("empty digest = %q, want %q", got, emptySHA256)
	}
}

func TestDigest__same_records_in_same_order_match(t *testing.T) {
	first := digestOf([][2]string{{"a", "alpha"}, {"b", "beta"}})
	second := digestOf([][2]string{{"a", "alpha"}, {"b", "beta"}})
	if first != second {
		t.Fatalf("equal inputs produced different digests: %q vs %q", first, second)
	}

	// Separate hasher instances must be independent: a digest taken mid-way
	// must not be affected by records added afterwards.
	hasher := framedhash.New()
	hasher.Add("a", []byte("alpha"))
	early := hasher.Sum()
	hasher.Add("b", []byte("beta"))
	if early == hasher.Sum() {
		t.Fatal("Sum() ignored the record added after it")
	}
	if early != digestOf([][2]string{{"a", "alpha"}}) {
		t.Fatalf("early Sum() = %q, does not match an equivalent single-record hasher", early)
	}
}

func TestDigest__changes_when_a_record_is_added(t *testing.T) {
	base := digestOf([][2]string{{"a", "alpha"}, {"b", "beta"}})
	extended := digestOf([][2]string{{"a", "alpha"}, {"b", "beta"}, {"c", ""}})
	if base == extended {
		t.Fatalf("adding a record left the digest unchanged: %q", base)
	}
}

func TestDigest__changes_when_a_record_is_renamed(t *testing.T) {
	first := digestOf([][2]string{{"a", "content"}})
	second := digestOf([][2]string{{"b", "content"}})
	if first == second {
		t.Fatalf("renaming a record with identical content kept the digest: %q", first)
	}
}

func TestDigest__changes_when_content_boundary_shifts(t *testing.T) {
	// Same record names in the same order, same concatenated content bytes,
	// different boundary between the two records.
	first := digestOf([][2]string{{"x", "a"}, {"y", "bc"}})
	second := digestOf([][2]string{{"x", "ab"}, {"y", "c"}})
	if first == second {
		t.Fatalf("shifted content boundary kept the digest: %q", first)
	}

	emptyFirst := digestOf([][2]string{{"x", ""}, {"y", "abc"}})
	if first == emptyFirst {
		t.Fatalf("empty first record kept the digest of a non-empty one: %q", first)
	}
}
