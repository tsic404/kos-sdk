package extension

import (
	"regexp"
	"strings"

	"github.com/tsic404/kos-sdk/validate"
)

// ControllerFields is the controller declaration's closed field set.
var ControllerFields = []string{"id", "manages", "observes", "scope", "runtime"}

// ControllerRuntimeFields is the runtime declaration's closed field set.
var ControllerRuntimeFields = []string{"image", "sharedClassDelete"}

// SharedClassDeleteFields is one shared-class delete request's closed field set.
var SharedClassDeleteFields = []string{"group", "resource"}

// ControllerScopeFields is one write scope's closed field set.
var ControllerScopeFields = []string{"groups", "kinds", "namespaces"}

// ControllerScope is the declared reach of one controller: API groups,
// downstream kinds and namespaces (KOSD-C-04, KOSD-C-18, KOSD-C-20).
type ControllerScope struct {
	Groups     []string    `json:"groups,omitempty"`
	Kinds      []GroupKind `json:"kinds,omitempty"`
	Namespaces []string    `json:"namespaces,omitempty"`
}

// ControllerDeclaration declares an extension controller, the object classes it
// serves and the write scope it was granted. It never writes kernel objects
// (KOSD-C-03, KOSD-C-20).
type ControllerDeclaration struct {
	ID      string      `json:"id"`
	Manages []GroupKind `json:"manages,omitempty"`
	// Observes names the classes whose changes trigger the controller. Unlike
	// manages it may name kernel kinds, because observation grants no write
	// (KOSD-C-79, KOSD-C-106).
	Observes []GroupKind        `json:"observes,omitempty"`
	Scope    ControllerScope    `json:"scope,omitempty"`
	Runtime  *ControllerRuntime `json:"runtime,omitempty"`
}

// ControllerRuntime declares the independent backend the installation runs for
// this controller (KOSD-C-106). Image is an OCI reference pinned by digest; a
// tag cannot identify the approved package. SharedClassDelete asks for
// single-object delete on named shared classes once the installation approves
// it (KOSD-C-107, ADR-059). A declared empty list requests nothing, but it is
// still a declaration, so the artifact keeps it apart from an omitted field.
// The optional list is a pointer so existing consumers can still compare
// ControllerRuntime values and use them as map keys: nil omits the field and a
// non-nil pointer keeps even a declared empty list as [].
type ControllerRuntime struct {
	Image             string                     `json:"image"`
	SharedClassDelete *SharedClassDeleteRequests `json:"sharedClassDelete,omitempty"`
}

// SharedClassDeleteRequests is a declared shared-class delete list. A nil
// pointer on ControllerRuntime is the omitted field; a pointer to a list with no
// requests is a declared empty one, which the artifact keeps as [].
type SharedClassDeleteRequests []SharedClassDeleteRequest

// SharedClassDeleteRequest names one shared object class whose objects the
// controller may delete individually. Both fields match exactly; wildcards,
// subresources and repeats name no single class (KOSD-C-107).
type SharedClassDeleteRequest struct {
	Group    string `json:"group"`
	Resource string `json:"resource"`
}

// digestPinnedImage matches an OCI reference whose digest replaces any tag.
var digestPinnedImage = regexp.MustCompile(`^[^@\s]+@sha256:[a-f0-9]{64}$`)

// CheckController validates a controller declaration at path.
func CheckController(c *validate.Checker, value any, path string) ControllerDeclaration {
	record, ok := c.Record(value, path)
	if !ok {
		return ControllerDeclaration{}
	}
	c.RejectUnknown(record, ControllerFields, path)

	declaration := ControllerDeclaration{}
	declaration.ID, _ = c.RequireString(record, "id", path)
	declaration.Manages = checkManages(c, record, path)
	declaration.Observes = checkObserves(c, record, path)
	declaration.Scope = checkControllerScope(c, record, path)
	declaration.Runtime = checkControllerRuntime(c, record, path)
	return declaration
}

// checkControllerRuntime reads the optional runtime declaration. A tag-only
// image is rejected: the installation may only start an approved digest
// (KOSD-C-106).
func checkControllerRuntime(c *validate.Checker, record map[string]any, path string) *ControllerRuntime {
	value, ok := c.Optional(record, "runtime")
	if !ok {
		return nil
	}
	runtimePath := validate.Join(path, "runtime")
	declared, ok := c.Record(value, runtimePath)
	if !ok {
		return nil
	}
	c.RejectUnknown(declared, ControllerRuntimeFields, runtimePath)
	image, ok := c.RequireString(declared, "image", runtimePath)
	if !ok {
		return nil
	}
	if !digestPinnedImage.MatchString(image) {
		c.Add(validate.Join(runtimePath, "image"), validate.CodeInvalidValue,
			"image %q must be pinned by digest as repository@sha256:<64 hex>; a tag cannot identify an approved controller backend", image)
	}
	return &ControllerRuntime{
		Image:             image,
		SharedClassDelete: checkSharedClassDelete(c, declared, runtimePath),
	}
}

// checkSharedClassDelete reads the optional per-class delete requests. Missing
// and [] request nothing; null, non-arrays, wildcards, subresources and repeats
// are invalid (KOSD-C-107). A declared list returns a non-nil pointer even when
// empty, so packing keeps [] apart from an omitted field.
func checkSharedClassDelete(c *validate.Checker, record map[string]any, path string) *SharedClassDeleteRequests {
	raw, present := c.Optional(record, "sharedClassDelete")
	if !present {
		return nil
	}
	listPath := validate.Join(path, "sharedClassDelete")
	entries, ok := c.Array(raw, listPath)
	if !ok {
		return nil
	}
	requests := make(SharedClassDeleteRequests, 0, len(entries))
	seen := make(map[SharedClassDeleteRequest]bool, len(entries))
	for index, entry := range entries {
		entryPath := validate.Index(listPath, index)
		declared, ok := c.Record(entry, entryPath)
		if !ok {
			continue
		}
		c.RejectUnknown(declared, SharedClassDeleteFields, entryPath)
		group, groupOK := c.RequireString(declared, "group", entryPath)
		resource, resourceOK := c.RequireString(declared, "resource", entryPath)
		if groupOK && strings.ContainsAny(group, "*/") {
			c.Add(validate.Join(entryPath, "group"), validate.CodeInvalidValue,
				"group %q must name one API group exactly, without a wildcard or resource (KOSD-C-107)", group)
			groupOK = false
		}
		if resourceOK && strings.ContainsAny(resource, "*/") {
			c.Add(validate.Join(entryPath, "resource"), validate.CodeInvalidValue,
				"resource %q must name one resource exactly, without a wildcard or subresource (KOSD-C-107)", resource)
			resourceOK = false
		}
		request := SharedClassDeleteRequest{Group: group, Resource: resource}
		if groupOK && resourceOK {
			if seen[request] {
				c.Add(entryPath, validate.CodeInvalidValue,
					"shared class %q %q is requested twice; each request names one class (KOSD-C-107)", group, resource)
			}
			seen[request] = true
		}
		requests = append(requests, request)
	}
	return &requests
}

// DeclareController builds a declaration, rejecting one the author must not hold.
func DeclareController(input any) (ControllerDeclaration, error) {
	c := &validate.Checker{}
	declaration := CheckController(c, input, "$")
	if len(c.Issues) > 0 {
		return ControllerDeclaration{}, &validate.InvalidError{
			What:   "controller declaration",
			Issues: c.Issues,
		}
	}
	return declaration, nil
}

func checkManages(c *validate.Checker, record map[string]any, path string) []GroupKind {
	items, ok := c.OptionalArray(record, "manages", path)
	if !ok {
		return nil
	}
	managesPath := validate.Join(path, "manages")
	managed := make([]GroupKind, 0, len(items))
	for index, item := range items {
		reference := CheckGroupKind(c, item, validate.Index(managesPath, index))
		if isCoreKind(reference.Kind) || isCoreEvent(reference) {
			c.Add(validate.Index(managesPath, index), validate.CodeInvalidValue,
				"%q is not a declared object class; a controller serves declared classes only", reference.Kind)
		}
		managed = append(managed, reference)
	}
	return managed
}

// checkObserves reads the optional observation set. Kernel kinds are accepted
// here: observing an event starts a round but never writes it (KOSD-C-79).
func checkObserves(c *validate.Checker, record map[string]any, path string) []GroupKind {
	items, ok := c.OptionalArray(record, "observes", path)
	if !ok {
		return nil
	}
	observesPath := validate.Join(path, "observes")
	observed := make([]GroupKind, 0, len(items))
	for index, item := range items {
		reference := CheckGroupKind(c, item, validate.Index(observesPath, index))
		// Core Event is the one empty-group observation a controller may name;
		// every other empty-group class is rejected rather than carried to an
		// install that would not resolve it (KOSD-C-78).
		if reference.Group == "" && !isCoreEvent(reference) {
			c.Add(validate.Index(observesPath, index), validate.CodeInvalidValue,
				"the empty group names only the core Event observation; other classes name their API group")
		}
		observed = append(observed, reference)
	}
	return observed
}

// isCoreEvent reports whether a class reference is the core v1 Event
// observation special case (KOSD-C-78).
func isCoreEvent(reference GroupKind) bool {
	return reference.Group == "" && reference.Kind == "Event"
}

func checkControllerScope(c *validate.Checker, record map[string]any, path string) ControllerScope {
	value, ok := c.Optional(record, "scope")
	if !ok {
		return ControllerScope{}
	}
	scopePath := validate.Join(path, "scope")
	declared, ok := c.Record(value, scopePath)
	if !ok {
		return ControllerScope{}
	}
	c.RejectUnknown(declared, ControllerScopeFields, scopePath)

	scope := ControllerScope{}
	scope.Groups = checkGroupList(c, declared, "groups", scopePath)
	scope.Namespaces, _ = c.OptionalStringArray(declared, "namespaces", scopePath)
	if items, ok := c.OptionalArray(declared, "kinds", scopePath); ok {
		kindsPath := validate.Join(scopePath, "kinds")
		scope.Kinds = make([]GroupKind, 0, len(items))
		for index, item := range items {
			reference := CheckGroupKind(c, item, validate.Index(kindsPath, index))
			if isCoreKind(reference.Kind) {
				c.Add(validate.Index(kindsPath, index), validate.CodeInvalidValue,
					"a controller may not write the kernel kind %q (KOSD-C-03, KOSD-C-20)", reference.Kind)
			}
			scope.Kinds = append(scope.Kinds, reference)
		}
	}
	return scope
}

// checkGroupList reads API groups that may name the core group as the empty
// string, the way the kernel does.
func checkGroupList(c *validate.Checker, record map[string]any, key, path string) []string {
	items, ok := c.OptionalArray(record, key, path)
	if !ok {
		return nil
	}
	listPath := validate.Join(path, key)
	groups := make([]string, 0, len(items))
	for index, item := range items {
		group, ok := item.(string)
		if !ok {
			c.Add(validate.Index(listPath, index), validate.CodeInvalidType, "expected a string")
			continue
		}
		groups = append(groups, group)
	}
	return groups
}
