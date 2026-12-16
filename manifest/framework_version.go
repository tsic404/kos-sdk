package manifest

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/tsic404/kos-sdk/validate"
)

// frameworkAPIForRoleSets is the framework API version that first carries a
// page action role set (KOSD-C-16). A declaration whose actions declare
// requiredRoles must target this version or above on the major.minor axis.
const frameworkAPIForRoleSets = "1.2"

// roleSetFloor is frameworkAPIForRoleSets as a comparable version.
var roleSetFloor = frameworkVersion{1, 2}

// checkFrameworkVersion reads the declared target framework range. A manifest
// without a role set only needs the required field; one whose actions carry
// requiredRoles must declare a range that is present, readable, satisfiable and
// admits nothing below frameworkAPIForRoleSets on the major.minor axis
// (KOSD-C-16, SDK-C-3).
func checkFrameworkVersion(c *validate.Checker, record map[string]any, path string, roleSet bool) string {
	if !roleSet {
		version, _ := c.RequireString(record, "frameworkVersion", path)
		return version
	}

	fieldPath := validate.Join(path, "frameworkVersion")
	value, present := record["frameworkVersion"]
	if !present {
		c.Add(fieldPath, validate.CodeMissingField,
			"missing required field %q; requiredRoles needs framework API %s or above (KOSD-C-16)",
			"frameworkVersion", frameworkAPIForRoleSets)
		return ""
	}
	declared, ok := value.(string)
	if !ok {
		// Name the value that is there: null, a number and an array are
		// different mistakes and a bare "expected a string" hides which one.
		if value == nil {
			c.Add(fieldPath, validate.CodeInvalidValue,
				"frameworkVersion is null; requiredRoles needs framework API %s or above (KOSD-C-16)",
				frameworkAPIForRoleSets)
			return ""
		}
		c.Add(fieldPath, validate.CodeInvalidValue,
			"frameworkVersion %s is not a version range; requiredRoles needs framework API %s or above (KOSD-C-16)",
			describeValue(value), frameworkAPIForRoleSets)
		return ""
	}
	if declared == "" {
		c.Add(fieldPath, validate.CodeInvalidValue,
			"frameworkVersion is declared empty; requiredRoles needs framework API %s or above (KOSD-C-16)",
			frameworkAPIForRoleSets)
		return ""
	}
	target, ok := parseFrameworkRange(declared)
	switch {
	case !ok:
		c.Add(fieldPath, validate.CodeInvalidValue,
			"frameworkVersion %q is not a version range; requiredRoles needs framework API %s or above (KOSD-C-16)",
			declared, frameworkAPIForRoleSets)
	case !target.satisfiable():
		c.Add(fieldPath, validate.CodeInvalidValue,
			"frameworkVersion %q admits no framework API version on the major.minor axis; requiredRoles needs %s or above (KOSD-C-16)",
			declared, frameworkAPIForRoleSets)
	case target.admitsBelow(roleSetFloor):
		c.Add(fieldPath, validate.CodeInvalidValue,
			"frameworkVersion %q admits framework API versions below %s; requiredRoles needs %s or above (KOSD-C-16)",
			declared, frameworkAPIForRoleSets, frameworkAPIForRoleSets)
	}
	return declared
}

// describeValue renders a non-string frameworkVersion value so the diagnostic
// says what was declared instead of only that its type is wrong.
func describeValue(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("of type %T", value)
	}
	return string(encoded)
}

// frameworkVersion is a framework API version: dot-separated numbers with an
// optional leading v. A missing segment reads as zero, so 1.2 and 1.2.0 are the
// same version.
type frameworkVersion []int

// frameworkRange is a target range: space-separated comparators with the
// operators the kernel reads, a bare version meaning equality.
type frameworkRange struct {
	comparators []versionComparator
}

type versionComparator struct {
	operator string
	version  frameworkVersion
}

// parseFrameworkRange reads a range in the grammar KOSD-C-16's frameworkVersion
// uses, so a range the SDK accepts is one the kernel can read.
func parseFrameworkRange(text string) (frameworkRange, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return frameworkRange{}, false
	}
	target := frameworkRange{comparators: make([]versionComparator, 0, len(fields))}
	for _, field := range fields {
		operator, value := "", field
		for _, candidate := range []string{">=", "<=", "==", ">", "<", "="} {
			if rest, found := strings.CutPrefix(field, candidate); found {
				operator, value = candidate, rest
				break
			}
		}
		parsed, ok := parseFrameworkVersion(value)
		if !ok {
			return frameworkRange{}, false
		}
		target.comparators = append(target.comparators, versionComparator{operator: operator, version: parsed})
	}
	return target, true
}

func parseFrameworkVersion(text string) (frameworkVersion, bool) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(text), "v")
	if trimmed == "" {
		return nil, false
	}
	parts := strings.Split(trimmed, ".")
	parsed := make(frameworkVersion, len(parts))
	for index, part := range parts {
		if part == "" {
			return nil, false
		}
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return nil, false
		}
		parsed[index] = number
	}
	return parsed, true
}

func compareFrameworkVersions(left, right frameworkVersion) int {
	length := max(len(left), len(right))
	for index := range length {
		leftPart, rightPart := 0, 0
		if index < len(left) {
			leftPart = left[index]
		}
		if index < len(right) {
			rightPart = right[index]
		}
		switch {
		case leftPart < rightPart:
			return -1
		case leftPart > rightPart:
			return 1
		}
	}
	return 0
}

// majorMinor returns the version's major and minor components; a missing one is
// zero.
func (v frameworkVersion) majorMinor() (major, minor int) {
	if len(v) > 0 {
		major = v[0]
	}
	if len(v) > 1 {
		minor = v[1]
	}
	return major, minor
}

// onAxis reports whether the version is itself the major.minor axis point.
// Comparison pads a missing segment with zero, so 1.2.0, 1.2.0.0 and 1.2 are
// the same version.
func (v frameworkVersion) onAxis() bool {
	for index := 2; index < len(v); index++ {
		if v[index] != 0 {
			return false
		}
	}
	return true
}

func (c versionComparator) isLower() bool {
	switch c.operator {
	case ">=", ">", "", "=", "==":
		return true
	default:
		return false
	}
}

// allows reports whether version satisfies this comparator.
func (c versionComparator) allows(version frameworkVersion) bool {
	order := compareFrameworkVersions(version, c.version)
	switch c.operator {
	case ">=":
		return order >= 0
	case ">":
		return order > 0
	case "<=":
		return order <= 0
	case "<":
		return order < 0
	default:
		return order == 0
	}
}

// axisFloor returns the smallest major.minor version this comparator can admit.
// The axis is discrete: after 1.2 the next version is 1.3, so an exclusive
// bound or a bound above a non-axis version starts on the next minor version
// (KOSD-C-16).
func (c versionComparator) axisFloor() frameworkVersion {
	major, minor := c.version.majorMinor()
	if c.operator != ">" && c.version.onAxis() {
		return frameworkVersion{major, minor}
	}
	return frameworkVersion{major, minor + 1}
}

// smallestAdmitted returns the lowest major.minor version the range admits, or
// the axis origin when the range has no lower bound.
func (r frameworkRange) smallestAdmitted() frameworkVersion {
	candidate := frameworkVersion{0, 0}
	found := false
	for _, comparator := range r.comparators {
		if !comparator.isLower() {
			continue
		}
		floor := comparator.axisFloor()
		if !found || compareFrameworkVersions(floor, candidate) > 0 {
			candidate = floor
			found = true
		}
	}
	return candidate
}

// satisfiable reports whether one major.minor version meets every comparator.
// Every admitted version is at or above smallestAdmitted, and an upper or
// equality comparator it fails also rejects every larger version, so testing
// that one version is the whole check.
func (r frameworkRange) satisfiable() bool {
	candidate := r.smallestAdmitted()
	for _, comparator := range r.comparators {
		if !comparator.allows(candidate) {
			return false
		}
	}
	return true
}

// admitsBelow reports whether the range admits a version under floor.
func (r frameworkRange) admitsBelow(floor frameworkVersion) bool {
	return compareFrameworkVersions(r.smallestAdmitted(), floor) < 0
}
