package commands

import (
	"encoding/json"
	"testing"

	"github.com/mobile-next/mobilecli/internal/devices"
	"github.com/stretchr/testify/assert"
)

func TestAgentCommandsFailCleanlyForUnknownDevice(t *testing.T) {
	reg := CLIRegistry()
	for _, method := range []string{"cli.agent.status", "cli.agent.install", "cli.agent.uninstall"} {
		resp := reg[method](json.RawMessage(`{"deviceId":"__nope__"}`))
		assert.Equal(t, "error", resp.Status, method)
		assert.Contains(t, resp.Error, "__nope__", method)
	}
}

type fakeAgentDevice struct {
	devices.ControllableDevice
	deviceType string
}

func (d *fakeAgentDevice) DeviceType() string {
	return d.deviceType
}

func TestRealDeviceNeedsAProvisioningProfile(t *testing.T) {
	realDevice := &fakeAgentDevice{deviceType: devices.DeviceTypeReal}

	assert.Error(t, requireProvisioningProfile(realDevice, ""))
	assert.NoError(t, requireProvisioningProfile(realDevice, "/path/to/profile.mobileprovision"))
}

func TestSimulatorDoesNotNeedAProvisioningProfile(t *testing.T) {
	simulator := &fakeAgentDevice{deviceType: devices.DeviceTypeSimulator}

	assert.NoError(t, requireProvisioningProfile(simulator, ""))
}

func TestAgentMatchesAppSigningVariants(t *testing.T) {
	t.Setenv("MOBILECLI_IOS_AGENT_BUNDLE_ID", "")
	assert.True(t, agentMatchesApp("ios", iosRunnerBundleID, iosRunnerBundleID))
	assert.True(t, agentMatchesApp("ios", "TEAM123.com.mobilenext.devicekit-iosUITests.xctrunner", iosRunnerBundleID))
	assert.True(t, agentMatchesApp("ios", iosRunnerBundleID+".ABC123DE45", iosRunnerBundleID))
	assert.False(t, agentMatchesApp("ios", iosRunnerBundleID+".invalid", iosRunnerBundleID))
	assert.False(t, agentMatchesApp("ios", iosRunnerBundleID+".ABC123DE45.extra", iosRunnerBundleID))
	assert.False(t, agentMatchesApp("ios", "unrelated"+iosRunnerBundleID, iosRunnerBundleID))
	assert.False(t, agentMatchesApp("android", "x.com.example.app", "com.example.app"))
	assert.True(t, agentMatchesApp("android", "com.example.app", "com.example.app"))
}

func TestAgentMatchesAppExplicitIOSOverride(t *testing.T) {
	t.Setenv("MOBILECLI_IOS_AGENT_BUNDLE_ID", "com.example.runner")
	assert.True(t, agentMatchesApp("ios", "com.example.runner", iosRunnerBundleID))
	assert.False(t, agentMatchesApp("ios", iosRunnerBundleID, iosRunnerBundleID))
	assert.False(t, agentMatchesApp("android", "com.example.runner", "com.example.app"))
	assert.True(t, agentMatchesApp("android", "com.example.app", "com.example.app"))
}
