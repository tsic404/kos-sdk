package manifest

import (
	"bytes"
	"encoding/json"

	"github.com/tsic404/kos-sdk/validate"
)

// A page action carries role admission (KOSD-C-18): the exact role set
// requiredRoles, or the older single role requiredRole. Pages are author
// payloads, so the SDK reads only these two keys and leaves every other action
// field to the page contract the kernel parses.

// checkPageActionRoles judges the role declaration of every page action and
// reports whether any action declares requiredRoles. That key needs framework
// API 1.2 or above, so the caller raises the manifest's framework target floor
// (KOSD-C-16, SDK-C-3).
func checkPageActionRoles(c *validate.Checker, record map[string]any, path string) bool {
	contributions, ok := record["contributions"].(map[string]any)
	if !ok {
		return false
	}
	pages, ok := contributions["pages"].([]any)
	if !ok {
		return false
	}
	pagesPath := validate.Join(validate.Join(path, "contributions"), "pages")
	declaresRoleSet := false
	for pageIndex, entry := range pages {
		page, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if checkPageActions(c, page, validate.Index(pagesPath, pageIndex)) {
			declaresRoleSet = true
		}
	}
	return declaresRoleSet
}

func checkPageActions(c *validate.Checker, page map[string]any, path string) bool {
	rawActions, present := page["actions"]
	if !present {
		return false
	}
	value, encodable := jsonValue(rawActions)
	if !encodable {
		// A payload the packer cannot encode fails the pack itself, so it never
		// becomes an artifact Verify has to judge.
		return false
	}
	actions, ok := value.([]any)
	if !ok {
		return false
	}
	actionsPath := validate.Join(path, "actions")
	declaresRoleSet := false
	for actionIndex, entry := range actions {
		action, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if checkActionRoles(c, action, validate.Index(actionsPath, actionIndex)) {
			declaresRoleSet = true
		}
	}
	return declaresRoleSet
}

func checkActionRoles(c *validate.Checker, action map[string]any, path string) bool {
	rawRoles, declaresRoleSet := action["requiredRoles"]
	rawRole, hasRole := action["requiredRole"]
	if declaresRoleSet {
		checkRequiredRoles(c, rawRoles, validate.Join(path, "requiredRoles"))
	}
	if declaresRoleSet && hasRole {
		// KOSD-C-18 refuses both keys together, the legacy one even when empty:
		// one form must be dropped rather than left ambiguous.
		c.Add(validate.Join(path, "requiredRoles"), validate.CodeInvalidValue,
			"requiredRoles and requiredRole cannot both be declared (KOSD-C-18)")
	}
	if hasRole {
		checkActionRole(c, rawRole, validate.Join(path, "requiredRole"))
	}
	return declaresRoleSet
}

// checkRequiredRoles judges the exact role set. An absent key and an explicit
// empty array are different declarations, so null and every other non-array are
// refused instead of being read as the empty set (KOSD-C-18).
func checkRequiredRoles(c *validate.Checker, value any, path string) {
	items, ok := value.([]any)
	if !ok {
		c.Add(path, validate.CodeInvalidType,
			"requiredRoles must be an array of roles %v; null is not the empty set (KOSD-C-18)", KosRoles)
		return
	}
	seen := make(map[string]bool, len(items))
	for index, item := range items {
		itemPath := validate.Index(path, index)
		name, ok := item.(string)
		if !ok {
			c.Add(itemPath, validate.CodeInvalidType, "expected a role string")
			continue
		}
		if !isKosRole(name) {
			c.Add(itemPath, validate.CodeInvalidValue,
				"unknown role %q; roles are case-sensitive and are one of %v (KOSD-C-18)", name, KosRoles)
			continue
		}
		if seen[name] {
			c.Add(itemPath, validate.CodeInvalidValue,
				"role %q appears twice; requiredRoles is a set (KOSD-C-18)", name)
			continue
		}
		seen[name] = true
	}
}

// checkActionRole judges the older single role. An empty value limits no role,
// so it stays legal; every other value must name one role exactly (KOSD-C-18).
func checkActionRole(c *validate.Checker, value any, path string) {
	name, ok := value.(string)
	if !ok {
		c.Add(path, validate.CodeInvalidType, "expected a role string")
		return
	}
	if name == "" {
		return
	}
	if !isKosRole(name) {
		c.Add(path, validate.CodeInvalidValue,
			"unknown role %q; roles are case-sensitive and are one of %v (KOSD-C-18)", name, KosRoles)
	}
}

// jsonValue returns value as the package will write it. The packer marshals the
// declaration, so a Go caller's typed slices and nil slices must be judged by
// the bytes that reach manifest.json rather than by their Go types: only a
// non-nil empty slice becomes [], and a nil slice becomes null (SDK-C-3,
// SDK-C-4). Numbers stay json.Number because a float64 decode refuses values
// such as 1e400 that the packer encodes, which would hide unrelated fields
// from the checks that read this view.
func jsonValue(value any) (any, bool) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, false
	}
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return nil, false
	}
	return decoded, true
}
