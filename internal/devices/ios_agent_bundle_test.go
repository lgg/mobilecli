package devices

import "testing"

func TestMatchesDeviceKitProcess(t *testing.T) {
	devicePath := "/Library/Developer/CoreSimulator/Devices/ABC"
	runner := devicePath + "/data/Containers/Bundle/Application/first/devicekit-iosUITests-Runner.app"
	custom := devicePath + "/data/Containers/Bundle/Application/second/Custom.app"
	oldCommand := runner + "/devicekit-iosUITests-Runner DEVICEKIT_LISTEN_PORT=13180"
	newCommand := custom + "/devicekit-iosUITests-Runner DEVICEKIT_LISTEN_PORT=13181"
	if !matchesDeviceKitProcess(oldCommand, devicePath, "") {
		t.Fatal("default runner was not found")
	}
	if matchesDeviceKitProcess(oldCommand, devicePath, custom) {
		t.Fatal("explicit bundle path matched another runner")
	}
	if !matchesDeviceKitProcess(newCommand, devicePath, custom) {
		t.Fatal("explicit runner was not found")
	}
	if matchesDeviceKitProcess(newCommand, devicePath, custom+"-other") {
		t.Fatal("unrelated bundle path matched")
	}
}
