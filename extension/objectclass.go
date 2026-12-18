// Package extension is the author-side declaration surface for extension
// object classes and controllers (KOSD-C-19, KOSD-C-20).
package extension

import (
	"encoding/json"
	"strings"

	"github.com/tsic404/kos-sdk/validate"
)

// CoreObjectKinds are the kernel kinds closed by KOSD-C-01.
var CoreObjectKinds = []string{
	"Application",
	"ApplicationDefinition",
	"Volume",
	"Endpoint",
	"Provider",
	"SystemComponent",
	"BackupPolicy",
	"RestoreJob",
	"NodeDevice",
	"VolumeMigration",
}

// GroupKindFields is the class reference's closed field set.
var GroupKindFields = []string{"group", "kind"}

// GroupKind names one object class. An empty group is the run kernel's core
// group, so a controller may name a core-group object without inventing one.
type GroupKind struct {
	Group string `json:"group,omitempty"`
	Kind  string `json:"kind"`
}

// ObjectClassFields is the declaration's closed field set.
var ObjectClassFields = []string{"group", "kind", "resource", "versions", "namespaced", "references"}

// ObjectClassDeclaration declares one extension object class. The class belongs
// to the extension's own API group and is served only while its component is
// installed (KOSD-C-19).
type ObjectClassDeclaration struct {
	Group      string      `json:"group"`
	Kind       string      `json:"kind"`
	Resource   string      `json:"resource"`
	Versions   []string    `json:"versions"`
	Namespaced bool        `json:"namespaced,omitempty"`
	References []Reference `json:"references,omitempty"`
}

// ReferenceFields is one reference entry's closed field set.
var ReferenceFields = []string{"path", "group", "kind", "matchTargetUID"}

// Reference is one declarative reference an object class carries (KOSD-C-98):
// the field path inside objects of the class and the referenced object class.
// An entry that names neither group nor kind is the path-only form
// already-published packages carry; its referenced class is read from each
// value, so it is kept rather than rewritten. MatchTargetUID enables UID
// matching for the path (KOSD-C-19) and is carried on the object form, which
// must also name the referenced class.
type Reference struct {
	// Path is the dotted spec path the reference value lives at.
	Path string `json:"path"`
	// Group and Kind name the referenced object class.
	Group string `json:"group,omitempty"`
	Kind  string `json:"kind,omitempty"`
	// MatchTargetUID opts this path into matching the target's UID as well as
	// its group, kind, namespace and name (KOSD-C-98). Enabling it requires the
	// entry to name the target class; the path-only string form cannot carry it.
	MatchTargetUID bool `json:"matchTargetUID,omitempty"`
}

// MarshalJSON keeps the form the entry carries: a path-only reference stays a
// string, so re-packing an already-published declaration does not change its
// bytes, and an entry naming its class or enabling UID matching stays the
// object form.
func (r Reference) MarshalJSON() ([]byte, error) {
	if r.Group == "" && r.Kind == "" && !r.MatchTargetUID {
		return json.Marshal(r.Path)
	}
	type plain Reference
	return json.Marshal(plain(r))
}

// UnmarshalJSON reads both declaration forms: the object form that names the
// referenced class, and the path-only string form already-published packages
// carry.
func (r *Reference) UnmarshalJSON(data []byte) error {
	var path string
	if err := json.Unmarshal(data, &path); err == nil {
		*r = Reference{Path: path}
		return nil
	}
	type plain Reference
	var parsed plain
	if err := json.Unmarshal(data, &parsed); err != nil {
		return err
	}
	*r = Reference(parsed)
	return nil
}

// CheckGroupKind validates one class reference at path.
func CheckGroupKind(c *validate.Checker, value any, path string) GroupKind {
	record, ok := c.Record(value, path)
	if !ok {
		return GroupKind{}
	}
	c.RejectUnknown(record, GroupKindFields, path)

	reference := GroupKind{}
	reference.Kind, _ = c.RequireString(record, "kind", path)
	reference.Group = checkOptionalGroup(c, record, path)
	return reference
}

// checkOptionalGroup reads a group that may be empty: the empty group is the
// core group the kernel declares for Node, Event and the other baseline kinds.
func checkOptionalGroup(c *validate.Checker, record map[string]any, path string) string {
	raw, present := c.Optional(record, "group")
	if !present {
		return ""
	}
	group, ok := raw.(string)
	if !ok || strings.TrimSpace(group) != group {
		c.Add(validate.Join(path, "group"), validate.CodeInvalidType,
			"expected a string with no surrounding whitespace; the empty string is the core group")
		return ""
	}
	return group
}

// CheckObjectClass validates a declaration at path.
func CheckObjectClass(c *validate.Checker, value any, path string) ObjectClassDeclaration {
	record, ok := c.Record(value, path)
	if !ok {
		return ObjectClassDeclaration{}
	}
	c.RejectUnknown(record, ObjectClassFields, path)

	declaration := ObjectClassDeclaration{}
	declaration.Group, _ = c.RequireString(record, "group", path)
	declaration.Kind = checkKind(c, record, path)
	declaration.Resource, _ = c.RequireString(record, "resource", path)
	declaration.Versions, _ = c.RequireStringArray(record, "versions", path)
	if raw, present := c.Optional(record, "namespaced"); present {
		declaration.Namespaced, _ = c.Boolean(raw, validate.Join(path, "namespaced"))
	}
	if raw, present := c.Optional(record, "references"); present {
		declaration.References = checkReferences(c, raw, validate.Join(path, "references"))
	}
	return declaration
}

// checkReferences validates the reference list and rejects a path declared
// twice: the kernel follows each declared path once (KOSD-C-98).
func checkReferences(c *validate.Checker, raw any, path string) []Reference {
	entries, ok := c.Array(raw, path)
	if !ok {
		return nil
	}
	references := make([]Reference, 0, len(entries))
	seen := map[string]bool{}
	for index, entry := range entries {
		entryPath := validate.Index(path, index)
		reference := CheckReference(c, entry, entryPath)
		if reference.Path != "" {
			if seen[reference.Path] {
				c.Add(validate.Join(entryPath, "path"), validate.CodeInvalidValue,
					"reference path %q is declared twice", reference.Path)
			}
			seen[reference.Path] = true
		}
		references = append(references, reference)
	}
	return references
}

// CheckReference validates one reference entry at path. Both forms are
// accepted: a bare path string, as already-published packages shipped it, and
// the object form that names the referenced class (KOSD-C-98).
func CheckReference(c *validate.Checker, value any, path string) Reference {
	if text, ok := value.(string); ok {
		reference := Reference{Path: text}
		checkReferencePath(c, reference.Path, path)
		return reference
	}
	record, ok := c.Record(value, path)
	if !ok {
		return Reference{}
	}
	c.RejectUnknown(record, ReferenceFields, path)

	reference := Reference{}
	reference.Path, _ = c.RequireString(record, "path", path)
	checkReferencePath(c, reference.Path, validate.Join(path, "path"))
	reference.Group = checkOptionalGroup(c, record, path)
	if raw, present := c.Optional(record, "kind"); present {
		reference.Kind, _ = c.String(raw, validate.Join(path, "kind"))
	}
	if raw, present := c.Optional(record, "matchTargetUID"); present {
		reference.MatchTargetUID, _ = c.Boolean(raw, validate.Join(path, "matchTargetUID"))
	}
	switch {
	case reference.Group == "" && reference.Kind == "" && reference.MatchTargetUID:
		c.Add(validate.Join(path, "group"), validate.CodeMissingField,
			"a reference that enables matchTargetUID names the referenced object's group and kind (KOSD-C-98)")
	case reference.Group == "" && reference.Kind != "":
		c.Add(validate.Join(path, "group"), validate.CodeMissingField,
			"a reference names both the referenced object's group and kind, or neither")
	case reference.Group != "" && reference.Kind == "":
		c.Add(validate.Join(path, "kind"), validate.CodeMissingField,
			"a reference names both the referenced object's group and kind, or neither")
	case reference.Group != "":
		if !isGroupName(reference.Group) {
			c.Add(validate.Join(path, "group"), validate.CodeInvalidValue,
				"expected a lowercase DNS subdomain")
		}
		if !isKindName(reference.Kind) {
			c.Add(validate.Join(path, "kind"), validate.CodeInvalidValue,
				"expected a kind: a letter followed by letters and digits")
		}
	}
	return reference
}

// checkReferencePath judges the one form both reference declarations share: a
// plain dotted field path under spec. The kernel walks object fields only, so a
// path it cannot follow is rejected here rather than silently disabling the
// reference (KOSD-C-98).
func checkReferencePath(c *validate.Checker, path, at string) {
	if strings.TrimSpace(path) != path || path == "" {
		c.Add(at, validate.CodeInvalidValue,
			"expected a non-empty path with no surrounding whitespace")
		return
	}
	segments := strings.Split(path, ".")
	if len(segments) < 2 || segments[0] != "spec" {
		c.Add(at, validate.CodeInvalidValue, "expected a path starting with spec.")
		return
	}
	for _, segment := range segments {
		if !isFieldName(segment) {
			c.Add(at, validate.CodeInvalidValue,
				"expected plain object fields; segment %q cannot be read", segment)
			return
		}
	}
}

// isFieldName reports whether a path segment is a plain field name: a letter or
// underscore followed by letters, digits and underscores. An index segment is
// not a field the reader can walk.
func isFieldName(segment string) bool {
	if segment == "" {
		return false
	}
	for index, character := range segment {
		switch {
		case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z', character == '_':
		case character >= '0' && character <= '9' && index > 0:
		default:
			return false
		}
	}
	return true
}

// isKindName reports whether a name has the shape of a kind: a letter followed
// by letters and digits.
func isKindName(name string) bool {
	if name == "" {
		return false
	}
	for index, character := range name {
		switch {
		case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z':
		case character >= '0' && character <= '9' && index > 0:
		default:
			return false
		}
	}
	return true
}

// isGroupName reports whether a name is a lowercase DNS subdomain, the shape
// the kernel accepts for an API group (KOSD-C-19).
func isGroupName(name string) bool {
	if name == "" || len(name) > 253 {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for index, character := range label {
			switch {
			case character >= 'a' && character <= 'z', character >= '0' && character <= '9':
			case character == '-' && index > 0 && index < len(label)-1:
			default:
				return false
			}
		}
	}
	return true
}

// DeclareObjectClass builds a declaration, rejecting one the author must not hold.
func DeclareObjectClass(input any) (ObjectClassDeclaration, error) {
	c := &validate.Checker{}
	declaration := CheckObjectClass(c, input, "$")
	if len(c.Issues) > 0 {
		return ObjectClassDeclaration{}, &validate.InvalidError{
			What:   "object class declaration",
			Issues: c.Issues,
		}
	}
	return declaration, nil
}

func checkKind(c *validate.Checker, record map[string]any, path string) string {
	kind, ok := c.RequireString(record, "kind", path)
	if !ok {
		return ""
	}
	if isCoreKind(kind) {
		c.Add(validate.Join(path, "kind"), validate.CodeInvalidValue,
			"%q is a kernel kind closed by KOSD-C-01; an extension declares its own kind", kind)
		return ""
	}
	return kind
}

func isCoreKind(kind string) bool {
	for _, core := range CoreObjectKinds {
		if core == kind {
			return true
		}
	}
	return false
}
