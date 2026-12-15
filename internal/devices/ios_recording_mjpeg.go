package devices

import "fmt"

// ScreenRecordMJPEGURL selects the screenshot stream only when the separate
// DeviceKit H.264 broadcast app is not installed. The normal AVC path remains
// unchanged for devices with the broadcast app.
func (d *IOSDevice) ScreenRecordMJPEGURL(fps int) (string, bool, error) {
	apps, err := d.ListApps(true)
	if err != nil {
		return "", false, err
	}
	if _, err := findScreenCaptureAppBundleId(apps); err == nil {
		return "", false, nil
	}
	d.mu.Lock()
	port := d.deviceKitClient.Port()
	d.mu.Unlock()
	if port <= 0 {
		return "", false, fmt.Errorf("DeviceKit screenshot stream is not ready")
	}
	return buildMjpegURL(port, fps, 1) + "&quality=60", true, nil
}
