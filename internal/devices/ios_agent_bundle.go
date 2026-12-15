package devices

import (
	"os"
	"strings"
)

// MatchesIOSAgentBundleID recognizes the original runner, a legacy signing
// prefix, or the ten-character Apple team ID appended by AltStore.
// An explicit override is useful for other manually re-signed runners.
func MatchesIOSAgentBundleID(installed, expected string) bool {
	if override := strings.TrimSpace(os.Getenv("MOBILECLI_IOS_AGENT_BUNDLE_ID")); override != "" {
		return installed == override
	}
	if installed == expected || strings.HasSuffix(installed, "."+expected) {
		return true
	}
	team, ok := strings.CutPrefix(installed, expected+".")
	if !ok || len(team) != 10 {
		return false
	}
	for _, c := range team {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
