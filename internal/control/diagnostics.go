package control

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"reversessh/internal/appinfo"
	"reversessh/internal/diagnostics"
	"reversessh/internal/startup"
	"reversessh/internal/tunnel"
)

func (c *Controller) recordAutoConnectError(message string) {
	c.diagnostics.Record(tunnel.Event{
		Time: time.Now(), Kind: "auto_connect_failed", Level: "error",
		State: tunnel.StateStopped, Message: message, Status: true,
	})
}

func (c *Controller) exportLogs(w http.ResponseWriter, r *http.Request) {
	req := struct {
		IncludeConfig     bool `json:"includeConfig"`
		IncludeSystemInfo bool `json:"includeSystemInfo"`
	}{IncludeConfig: true, IncludeSystemInfo: true}
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if c.dialogs.ExportLogs == nil {
		writeError(w, http.StatusNotImplemented, errors.New("当前系统无法打开日志导出对话框。"))
		return
	}
	name := "ReverseSSH-Logs-" + time.Now().Format("2006-01-02-150405") + ".zip"
	path, err := c.dialogs.ExportLogs("", name)
	if err == nil && path != "" {
		reports := []diagnostics.ArchiveEntry{{Name: "app-info.json", Data: appinfo.Current()}}
		if req.IncludeConfig {
			reports = append(reports, diagnostics.ArchiveEntry{Name: "configuration.json", Data: c.diagnosticConfiguration()})
		}
		if req.IncludeSystemInfo {
			reports = append(reports, diagnostics.ArchiveEntry{Name: "system-info.json", Data: diagnostics.CurrentSystemInfo()})
		}
		err = c.diagnostics.Export(path, reports...)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("无法导出诊断日志：%w", err))
		return
	}
	writeJSON(w, exportResult{Saved: path != ""})
}

type diagnosticConfiguration struct {
	profile
	AutoStart   *bool `json:"autoStart,omitempty"`
	LogLimitMiB int   `json:"logLimitMiB"`
}

func (c *Controller) diagnosticConfiguration() diagnosticConfiguration {
	c.mu.Lock()
	p := c.profile
	p.Forwards = slices.Clone(p.Forwards)
	c.mu.Unlock()

	// The profile's JSON representation omits the stored credential. Mask any
	// repeated SSH host in the forwards without modifying the active settings.
	host := strings.Trim(p.Host, "[]")
	hostKey := diagnosticHostKey(host)
	p.Host = diagnostics.MaskAddress(host)
	for i, route := range p.Forwards {
		if hostKey != "" && diagnosticHostKey(route.LocalHost) == hostKey {
			p.Forwards[i].LocalHost = p.Host
		}
		if hostKey != "" && diagnosticHostKey(route.RemoteBind) == hostKey {
			p.Forwards[i].RemoteBind = p.Host
		}
	}
	config := diagnosticConfiguration{profile: p, LogLimitMiB: c.diagnostics.Stats().MaxMiB}
	if enabled, err := startup.Enabled(); err == nil {
		config.AutoStart = &enabled
	}
	return config
}

func diagnosticHostKey(host string) string {
	host = strings.Trim(host, "[]")
	if address, err := netip.ParseAddr(host); err == nil {
		return address.Unmap().String()
	}
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

func (c *Controller) changeLogs(w http.ResponseWriter, r *http.Request) {
	var err error
	if r.Method == http.MethodPut {
		var req struct {
			MaxMiB int `json:"maxMiB"`
		}
		if err = decode(r, &req); err == nil {
			err = c.diagnostics.SetLimit(req.MaxMiB)
		}
	} else {
		if err = decode(r, &struct{}{}); err == nil {
			err = c.diagnostics.Clear()
		}
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	writeJSON(w, c.state())
}
