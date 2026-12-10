package diagnostics

import (
	"debug/pe"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var diagnosticsKernel32 = windows.NewLazySystemDLL("kernel32.dll")

type memoryStatusEx struct {
	Length        uint32
	MemoryLoad    uint32
	TotalPhys     uint64
	AvailPhys     uint64
	TotalPageFile uint64
	AvailPageFile uint64
	TotalVirtual  uint64
	AvailVirtual  uint64
	AvailExtended uint64
}

func (info *SystemInfo) populatePlatform() {
	info.OS = "Windows"
	version := windows.RtlGetVersion()
	info.OSVersion = fmt.Sprintf("%d.%d", version.MajorVersion, version.MinorVersion)
	info.OSBuild = fmt.Sprint(version.BuildNumber)
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
		defer key.Close()
		info.OSDisplayVersion, _, _ = key.GetStringValue("DisplayVersion")
		if info.OSDisplayVersion == "" {
			info.OSDisplayVersion, _, _ = key.GetStringValue("ReleaseId")
		}
		if revision, _, err := key.GetIntegerValue("UBR"); err == nil {
			info.OSBuild += fmt.Sprintf(".%d", revision)
		}
	}
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE); err == nil {
		defer key.Close()
		cpu, _, _ := key.GetStringValue("ProcessorNameString")
		info.CPUModel = strings.TrimSpace(cpu)
	}
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE); err == nil {
		defer key.Close()
		model, _, _ := key.GetStringValue("SystemProductName")
		info.HardwareModel = strings.TrimSpace(model)
	}
	if diagnosticsKernel32.NewProc("IsWow64Process2").Find() == nil {
		var processMachine, nativeMachine uint16
		if err := windows.IsWow64Process2(windows.CurrentProcess(), &processMachine, &nativeMachine); err == nil {
			switch nativeMachine {
			case pe.IMAGE_FILE_MACHINE_AMD64:
				info.Architecture = "amd64"
			case pe.IMAGE_FILE_MACHINE_ARM64:
				info.Architecture = "arm64"
			}
		}
	}
	memory := memoryStatusEx{}
	memory.Length = uint32(unsafe.Sizeof(memory))
	status, _, _ := diagnosticsKernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&memory)))
	if status != 0 {
		info.TotalMemoryBytes = memory.TotalPhys
		info.AvailableMemoryBytes = memory.AvailPhys
	}
}
