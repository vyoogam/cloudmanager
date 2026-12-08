package release

import "strings"

// DisplayVersion decorates stable module versions with their release nickname.
// The nickname is presentation metadata; tags remain ordinary semver versions.
func DisplayVersion(version string) string {
	clean := strings.TrimPrefix(strings.TrimSpace(version), "v")
	switch clean {
	case "1.0.3":
		return "v1.0.3-Snickers"
	case "1.0.4":
		return "v1.0.4-LavaCake"
	default:
		return "v" + clean
	}
}
