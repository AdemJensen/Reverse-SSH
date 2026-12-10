//go:build !darwin && !windows

package diagnostics

func (*SystemInfo) populatePlatform() {}
