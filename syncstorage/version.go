package syncstorage

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var tagPattern = regexp.MustCompile(
	`^v?(?P<major>\d+)\.(?P<minor>\d+)\.(?P<patch>\d+)(?:-tms-(?P<tms>[\d.]+))?$`,
)

// versionConstraint is floor + channel for Sync Storage release selection.
type versionConstraint struct {
	major, minor, patch int
	tmsChannel          string // empty = numeric-only
	raw                 string
}

func parseVersionConstraint(tag string) (versionConstraint, error) {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return versionConstraint{}, fmt.Errorf("Sync Storage version is empty")
	}
	m := tagPattern.FindStringSubmatch(trimmed)
	if m == nil {
		return versionConstraint{}, fmt.Errorf("unsupported Sync Storage version: %s", trimmed)
	}
	major, _ := strconv.Atoi(m[tagPattern.SubexpIndex("major")])
	minor, _ := strconv.Atoi(m[tagPattern.SubexpIndex("minor")])
	patch, _ := strconv.Atoi(m[tagPattern.SubexpIndex("patch")])
	tms := m[tagPattern.SubexpIndex("tms")]
	raw := trimmed
	if !strings.HasPrefix(raw, "v") {
		raw = "v" + raw
	}
	return versionConstraint{major: major, minor: minor, patch: patch, tmsChannel: tms, raw: raw}, nil
}

func (v versionConstraint) normalizedTag() string {
	base := fmt.Sprintf("v%d.%d.%d", v.major, v.minor, v.patch)
	if v.tmsChannel == "" {
		return base
	}
	return base + "-tms-" + v.tmsChannel
}

func (v versionConstraint) matchesChannel(other versionConstraint) bool {
	return v.tmsChannel == other.tmsChannel
}

func (v versionConstraint) sameMinorLine(other versionConstraint) bool {
	return v.major == other.major && v.minor == other.minor
}

func compareSemver(a, b versionConstraint) int {
	if a.major != b.major {
		return a.major - b.major
	}
	if a.minor != b.minor {
		return a.minor - b.minor
	}
	return a.patch - b.patch
}
