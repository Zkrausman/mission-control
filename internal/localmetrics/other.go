//go:build !linux

package localmetrics

func readPlatform() rawSample {
	u := unavailable("Local OS", "OS not supported")
	return rawSample{ram: u, gpu: u, disk: u}
}
