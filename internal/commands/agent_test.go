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
	t.Setenv("MOBILECLI_IOS_REAL_AGENT_BUNDLE_ID", "")
	t.Setenv("MOBILECLI_IOS_SIMULATOR_AGENT_BUNDLE_ID", "")
	for _, deviceType := range []string{devices.DeviceTypeReal, devices.DeviceTypeSimulator} {
		t.Run(deviceType, func(t *testing.T) {
			assert.True(t, agentMatchesApp("ios", deviceType, iosRunnerBundleID, iosRunnerBundleID))
			assert.True(t, agentMatchesApp("ios", deviceType, "TEAM123."+iosRunnerBundleID, iosRunnerBundleID))
			assert.True(t, agentMatchesApp("ios", deviceType, "custom"+iosRunnerBundleID, iosRunnerBundleID))
			assert.True(t, agentMatchesApp("ios", deviceType, iosRunnerBundleID+".ABC123DE45", iosRunnerBundleID))
			assert.False(t, agentMatchesApp("ios", deviceType, iosRunnerBundleID+".invalid", iosRunnerBundleID))
			assert.False(t, agentMatchesApp("ios", deviceType, iosRunnerBundleID+".ABC123DE45.extra", iosRunnerBundleID))
			assert.False(t, agentMatchesApp("ios", deviceType, "com.example.other", iosRunnerBundleID))
		})
	}
	assert.False(t, agentMatchesApp("android", devices.DeviceTypeReal, "x.com.example.app", "com.example.app"))
	assert.True(t, agentMatchesApp("android", devices.DeviceTypeReal, "com.example.app", "com.example.app"))
}

func TestAgentMatchesAppIndependentIOSOverrides(t *testing.T) {
	for _, tc := range []struct {
		name, real, simulator string
	}{
		{"neither", "", ""},
		{"real only", "com.example.real", ""},
		{"simulator only", "", "com.example.simulator"},
		{"both", "com.example.real", "com.example.simulator"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MOBILECLI_IOS_REAL_AGENT_BUNDLE_ID", tc.real)
			t.Setenv("MOBILECLI_IOS_SIMULATOR_AGENT_BUNDLE_ID", tc.simulator)
			for _, target := range []struct {
				deviceType, override, other string
			}{
				{devices.DeviceTypeReal, tc.real, "com.example.simulator"},
				{devices.DeviceTypeSimulator, tc.simulator, "com.example.real"},
			} {
				assert.Equal(t, target.override == "", agentMatchesApp("ios", target.deviceType, iosRunnerBundleID, iosRunnerBundleID))
				assert.Equal(t, target.override == "", agentMatchesApp("ios", target.deviceType, iosRunnerBundleID+".ABC123DE45", iosRunnerBundleID))
				assert.False(t, agentMatchesApp("ios", target.deviceType, target.other, iosRunnerBundleID))
				if target.override != "" {
					assert.True(t, agentMatchesApp("ios", target.deviceType, target.override, iosRunnerBundleID))
					assert.False(t, agentMatchesApp("ios", target.deviceType, target.override+".extra", iosRunnerBundleID))
				}
			}
			assert.True(t, agentMatchesApp("android", devices.DeviceTypeReal, "com.example.app", "com.example.app"))
			assert.False(t, agentMatchesApp("android", devices.DeviceTypeReal, "com.example.real", "com.example.app"))
		})
	}
}

func TestValidateAgentInstallOverride(t *testing.T) {
	t.Setenv("MOBILECLI_IOS_REAL_AGENT_BUNDLE_ID", "com.example.real")
	t.Setenv("MOBILECLI_IOS_SIMULATOR_AGENT_BUNDLE_ID", "")
	assert.Error(t, validateAgentInstallOverride(&fakeAgentDevice{deviceType: devices.DeviceTypeReal}))
	assert.NoError(t, validateAgentInstallOverride(&fakeAgentDevice{deviceType: devices.DeviceTypeSimulator}))
	t.Setenv("MOBILECLI_IOS_REAL_AGENT_BUNDLE_ID", iosRunnerBundleID)
	t.Setenv("MOBILECLI_IOS_SIMULATOR_AGENT_BUNDLE_ID", "com.example.simulator")
	assert.NoError(t, validateAgentInstallOverride(&fakeAgentDevice{deviceType: devices.DeviceTypeReal}))
	assert.Error(t, validateAgentInstallOverride(&fakeAgentDevice{deviceType: devices.DeviceTypeSimulator}))
}
