package diagnostics

import "runtime"

// SystemInfo describes the OS and hardware relevant to a diagnostic report.
// Platform-specific values are omitted when they are unavailable.
type SystemInfo struct {
	OS                   string `json:"os"`
	OSVersion            string `json:"osVersion,omitempty"`
	OSBuild              string `json:"osBuild,omitempty"`
	OSDisplayVersion     string `json:"osDisplayVersion,omitempty"`
	Architecture         string `json:"architecture"`
	HardwareModel        string `json:"hardwareModel,omitempty"`
	CPUModel             string `json:"cpuModel,omitempty"`
	LogicalCPUs          int    `json:"logicalCPUs"`
	PhysicalCPUs         int    `json:"physicalCPUs,omitempty"`
	TotalMemoryBytes     uint64 `json:"totalMemoryBytes,omitempty"`
	AvailableMemoryBytes uint64 `json:"availableMemoryBytes,omitempty"`
}

func CurrentSystemInfo() SystemInfo {
	info := SystemInfo{OS: runtime.GOOS, Architecture: runtime.GOARCH, LogicalCPUs: runtime.NumCPU()}
	info.populatePlatform()
	return info
}
