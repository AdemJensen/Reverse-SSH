package diagnostics

import "golang.org/x/sys/unix"

func (info *SystemInfo) populatePlatform() {
	info.OS = "macOS"
	info.OSVersion, _ = unix.Sysctl("kern.osproductversion")
	info.OSBuild, _ = unix.Sysctl("kern.osversion")
	if translated, _ := unix.SysctlUint32("sysctl.proc_translated"); translated == 1 {
		info.Architecture = "arm64"
	}
	info.HardwareModel, _ = unix.Sysctl("hw.model")
	info.CPUModel, _ = unix.Sysctl("machdep.cpu.brand_string")
	if logical, _ := unix.SysctlUint32("hw.logicalcpu"); logical != 0 {
		info.LogicalCPUs = int(logical)
	}
	physical, _ := unix.SysctlUint32("hw.physicalcpu")
	info.PhysicalCPUs = int(physical)
	info.TotalMemoryBytes, _ = unix.SysctlUint64("hw.memsize")
}
