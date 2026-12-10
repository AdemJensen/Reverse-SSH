package control

import (
	"archive/zip"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"reversessh/internal/appinfo"
	"reversessh/internal/diagnostics"
	"reversessh/internal/tunnel"
)

func TestDiagnosticsAPI(t *testing.T) {
	dir := t.TempDir()
	exportPath := filepath.Join(t.TempDir(), "diagnostics.zip")
	startupPath := filepath.Join(dir, "startup.log")
	startupLog, err := os.OpenFile(startupPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer startupLog.Close()
	if _, err := startupLog.WriteString("startup fixture\n"); err != nil {
		t.Fatal(err)
	}
	cancelExport := true
	c, err := New(dir, false, Dialogs{
		ExportLogs: func(startDir, name string) (string, error) {
			if startDir != "" || !strings.HasPrefix(name, "ReverseSSH-Logs-") || !strings.HasSuffix(name, ".zip") {
				t.Errorf("unexpected save dialog defaults: %q, %q", startDir, name)
			}
			if cancelExport {
				return "", nil
			}
			return exportPath, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)

	c.diagnostics.Record(tunnel.Event{Time: time.Now(), Kind: "ssh_attempt", Level: "info", Message: "detailed fixture event"})
	c.diagnostics.Record(tunnel.Event{Kind: "retry_scheduled", Message: "无法连接 SSH 服务器 archive.example:22（连接超时）。2 秒后重试"})
	c.diagnostics.Record(tunnel.Event{Kind: "tcp_connected", Message: "已建立 TCP 连接 [2001:db8::abc]:22"})
	c.diagnostics.Record(tunnel.Event{Kind: "remote_bind_requested", Message: "正在请求远端监听 backend.example:8080，转发至本机 127.0.1.2:3000"})
	c.diagnostics.Record(tunnel.Event{
		Time: time.Now(), Kind: "connection_failed", Level: "error", State: tunnel.StateError,
		Message: "status fixture event", Status: true,
	})

	var result exportResult
	body := controllerJSON(t, c, http.MethodPost, "api/logs/export", struct{}{}, http.StatusOK)
	if err := json.Unmarshal(body, &result); err != nil || result.Saved {
		t.Fatalf("cancel did not leave export untouched: %s, %v", body, err)
	}
	if _, err := os.Stat(exportPath); !os.IsNotExist(err) {
		t.Fatalf("cancelled export created a file: %v", err)
	}
	cancelExport = false
	body = controllerJSON(t, c, http.MethodPost, "api/logs/export", struct{}{}, http.StatusOK)
	if err := json.Unmarshal(body, &result); err != nil || !result.Saved {
		t.Fatalf("export did not report success: %s, %v", body, err)
	}
	archive, err := zip.OpenReader(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	var content strings.Builder
	for _, file := range archive.File {
		entry, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(&content, entry)
		entry.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, fixture := range []string{"startup fixture", "detailed fixture event", "status fixture event", "arc***ple:22（连接超时）。2 秒后重试", "200***abc:22", "bac***ple:8080，转发至本机 127***1.2:3000"} {
		if !strings.Contains(content.String(), fixture) {
			t.Fatalf("archive is missing %q", fixture)
		}
	}
	for _, address := range []string{"archive.example", "2001:db8::abc", "backend.example", "127.0.1.2"} {
		if strings.Contains(content.String(), address) {
			t.Fatalf("archive exposes the full address %q", address)
		}
	}

	controllerJSON(t, c, http.MethodPut, "api/logs/limit", map[string]int{"maxMiB": 0}, http.StatusBadRequest)
	body = controllerJSON(t, c, http.MethodPut, "api/logs/limit", map[string]int{"maxMiB": 2}, http.StatusOK)
	var state responseState
	if err := json.Unmarshal(body, &state); err != nil {
		t.Fatal(err)
	}
	if state.Diagnostics.MaxMiB != 2 || state.Diagnostics.Bytes == 0 ||
		len(state.Logs) != 1 || state.Logs[0].Level != "error" || state.Logs[0].Message != "status fixture event" {
		t.Fatalf("unexpected state after setting a limit: %s", body)
	}
	body = controllerJSON(t, c, http.MethodPost, "api/logs/clear", struct{}{}, http.StatusOK)
	state = responseState{}
	if err := json.Unmarshal(body, &state); err != nil {
		t.Fatal(err)
	}
	if state.Diagnostics.MaxMiB != 2 || state.Diagnostics.Bytes != 0 || len(state.Logs) != 0 {
		t.Fatalf("unexpected state after clearing logs: %s", body)
	}
	if _, err := startupLog.WriteString("startup after clear\n"); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(startupPath)
	if err != nil || string(saved) != "startup after clear\n" {
		t.Fatalf("clearing logs disconnected the active startup writer: %q, %v", saved, err)
	}
}

func TestDiagnosticsExportReports(t *testing.T) {
	dir := t.TempDir()
	p := defaultProfile()
	p.Host = "example.internal"
	p.Auth = tunnel.AuthPassword
	p.RememberPassword = true
	p.SavedPassword = "archive-secret-fixture"
	p.Forwards[0].LocalHost = "EXAMPLE.INTERNAL"
	if err := saveProfile(filepath.Join(dir, "profile.json"), p); err != nil {
		t.Fatal(err)
	}
	exportPath := filepath.Join(t.TempDir(), "diagnostics.zip")
	c, err := New(dir, false, Dialogs{ExportLogs: func(string, string) (string, error) { return exportPath, nil }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)

	for _, test := range []struct {
		name    string
		options map[string]bool
		config  bool
		system  bool
	}{
		{name: "defaults", config: true, system: true},
		{name: "config only", options: map[string]bool{"includeSystemInfo": false}, config: true},
		{name: "system only", options: map[string]bool{"includeConfig": false}, system: true},
		{name: "no optional files", options: map[string]bool{"includeConfig": false, "includeSystemInfo": false}},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := test.options
			if options == nil {
				options = map[string]bool{}
			}
			controllerJSON(t, c, http.MethodPost, "api/logs/export", options, http.StatusOK)
			archive, err := zip.OpenReader(exportPath)
			if err != nil {
				t.Fatal(err)
			}
			defer archive.Close()
			data, err := fs.ReadFile(&archive.Reader, "app-info.json")
			var info appinfo.Info
			if err != nil || json.Unmarshal(data, &info) != nil || info != appinfo.Current() {
				t.Fatalf("archive application info = %s, %v", data, err)
			}
			data, err = fs.ReadFile(&archive.Reader, "configuration.json")
			if test.config {
				var config diagnosticConfiguration
				if err != nil || json.Unmarshal(data, &config) != nil || config.Host != "exa***nal" ||
					len(config.Forwards) != 1 || config.Forwards[0].LocalHost != config.Host || config.LogLimitMiB == 0 {
					t.Fatalf("archive configuration = %s, %v", data, err)
				}
				for _, private := range []string{p.Host, p.Forwards[0].LocalHost, p.SavedPassword, `"password" :`, `"password":`, `"encryptedPassword"`, `"passphrase"`} {
					if strings.Contains(string(data), private) {
						t.Fatalf("archive configuration contains a private value or credential field")
					}
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("configuration was included: %v", err)
			}
			data, err = fs.ReadFile(&archive.Reader, "system-info.json")
			if test.system {
				var system diagnostics.SystemInfo
				if err != nil || json.Unmarshal(data, &system) != nil || system.OS == "" || system.Architecture == "" || system.LogicalCPUs < 1 {
					t.Fatalf("archive system info = %s, %v", data, err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("system info was included: %v", err)
			}
		})
	}
	if c.profile.Host != p.Host || c.profile.Forwards[0].LocalHost != p.Forwards[0].LocalHost || c.profile.SavedPassword != p.SavedPassword {
		t.Fatal("export changed the active profile")
	}
}
