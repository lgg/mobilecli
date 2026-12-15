package devices

import (
	"os"
	"strings"
)

// IOSAgentBundleIDOverride returns the optional exact runner identifier for the
// given device type. Real devices and simulators are configured independently.
func IOSAgentBundleIDOverride(deviceType string) string {
	switch deviceType {
	case DeviceTypeReal:
		return strings.TrimSpace(os.Getenv("MOBILECLI_IOS_REAL_AGENT_BUNDLE_ID"))
	case DeviceTypeSimulator:
		return strings.TrimSpace(os.Getenv("MOBILECLI_IOS_SIMULATOR_AGENT_BUNDLE_ID"))
	default:
		return ""
	}
}

// MatchesIOSAgentBundleID preserves the original suffix match and also accepts
// a runner identifier followed by a ten-character Apple team ID.
func MatchesIOSAgentBundleID(deviceType, installed, expected string) bool {
	if override := IOSAgentBundleIDOverride(deviceType); override != "" {
		return installed == override
	}
	if strings.HasSuffix(installed, expected) {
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
