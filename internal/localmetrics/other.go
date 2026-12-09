//go:build !linux

package localmetrics

func readPlatform() rawSample {
	u := unavailable("Local OS", "OS not supported")
	stall := unknownStall("Local OS", "OS not supported")
	return rawSample{ram: u, gpu: u, disk: u, resources: allUnknownCapacity("OS not supported"), pressure: rawPressure{cpu: stall, memory: stall, io: stall, pagingSource: "Local OS"}}
}
