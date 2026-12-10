package startup

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	launchAgentLabel = "com.reversessh.desktop"
	launchAgentName  = launchAgentLabel + ".plist"
)

// Enabled reports whether the current executable is registered for login.
func Enabled() (bool, error) {
	path, err := launchAgentPath()
	if err != nil {
		return false, err
	}
	installed, err := readLaunchAgent(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	executable, err := os.Executable()
	if err != nil {
		return false, err
	}
	return parseLaunchAgent(installed).current(executable), nil
}

// SetEnabled updates login registration or returns the conflicts to confirm first.
func SetEnabled(enabled bool, confirmation string) (*Conflict, error) {
	path, err := launchAgentPath()
	if err != nil {
		return nil, err
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if !enabled {
		installed, err := readLaunchAgent(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil || !parseLaunchAgent(installed).current(executable) {
			return nil, err
		}
		return nil, os.Remove(path)
	}
	if strings.Contains(executable, "/AppTranslocation/") {
		return nil, errors.New("请将应用移到“应用程序”文件夹，重新打开后再开启登录时启动")
	}
	entries, err := findLaunchAgentConflicts(filepath.Dir(path), executable)
	if err != nil {
		return nil, err
	}
	if conflict := unconfirmed(entries, confirmation); conflict != nil {
		return conflict, nil
	}
	return nil, installLaunchAgent(path, executable, entries)
}

func installLaunchAgent(path, executable string, conflicts []registration) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	// Stage the new plist and hold any aliases aside until the replacement succeeds.
	staging, err := os.MkdirTemp(dir, ".reversessh-*")
	if err != nil {
		return err
	}
	var moved []string
	defer func() {
		if err != nil {
			var restoreErr error
			for _, name := range moved {
				restoreErr = errors.Join(restoreErr, os.Rename(filepath.Join(staging, name), filepath.Join(dir, name)))
			}
			if restoreErr != nil {
				err = errors.Join(err, restoreErr)
				return
			}
		}
		_ = os.RemoveAll(staging)
	}()
	newPlist := filepath.Join(staging, "registration")
	if err := os.WriteFile(newPlist, launchAgent(executable), 0600); err != nil {
		return err
	}
	for _, entry := range conflicts {
		if entry.Name == launchAgentName {
			continue
		}
		source := filepath.Join(dir, entry.Name)
		contents, err := readLaunchAgent(source)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if string(contents) != entry.contents {
			return fmt.Errorf("开机启动项 %q 已更改，请重试", entry.Name)
		}
		if err := os.Rename(source, filepath.Join(staging, entry.Name)); err != nil {
			return err
		}
		moved = append(moved, entry.Name)
	}
	return os.Rename(newPlist, path)
}

func launchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentName), nil
}

func findLaunchAgentConflicts(dir, executable string) ([]registration, error) {
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var conflicts []registration
	for _, file := range files {
		name := file.Name()
		if filepath.Ext(name) != ".plist" || file.IsDir() && name != launchAgentName {
			continue
		}
		contents, err := readLaunchAgent(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, errNotRegular) && name != launchAgentName {
			continue
		}
		if err != nil {
			return nil, err
		}
		agent := parseLaunchAgent(contents)
		target := agent.target()
		if name == launchAgentName && agent.current(executable) {
			continue
		}
		if name == launchAgentName || agent.label == launchAgentLabel || reverseSSHExecutable(target) {
			conflicts = append(conflicts, registration{
				ConflictEntry: ConflictEntry{Name: name, Target: target}, contents: string(contents),
			})
		}
	}
	return conflicts, nil
}

var errNotRegular = errors.New("启动项不是普通文件")

func readLaunchAgent(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, &os.PathError{Op: "读取启动项", Path: path, Err: errNotRegular}
	}
	return os.ReadFile(path)
}

func reverseSSHExecutable(path string) bool {
	switch filepath.Base(path) {
	case "ReverseSSH", "Reverse SSH", "Reverse-SSH":
		return true
	default:
		return false
	}
}

type launchAgentInfo struct {
	label, program string
	args           []string
	runAtLoad      bool
}

func (a launchAgentInfo) target() string {
	if a.program != "" {
		return a.program
	}
	if len(a.args) != 0 {
		return a.args[0]
	}
	return ""
}

func (a launchAgentInfo) current(executable string) bool {
	return a.label == launchAgentLabel && a.runAtLoad && a.target() == executable &&
		len(a.args) == 2 && a.args[1] == loginArgument
}

func parseLaunchAgent(contents []byte) launchAgentInfo {
	if bytes.HasPrefix(contents, []byte("bplist")) {
		command := exec.Command("/usr/bin/plutil", "-convert", "xml1", "-o", "-", "--", "-")
		command.Stdin = bytes.NewReader(contents)
		converted, err := command.Output()
		if err != nil {
			return launchAgentInfo{}
		}
		contents = converted
	}
	var plist struct {
		Dict struct {
			Values []struct {
				XMLName xml.Name
				Text    string   `xml:",chardata"`
				Strings []string `xml:"string"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(contents, &plist); err != nil {
		return launchAgentInfo{}
	}
	var info launchAgentInfo
	for i := 0; i+1 < len(plist.Dict.Values); i += 2 {
		key, value := plist.Dict.Values[i], plist.Dict.Values[i+1]
		if key.XMLName.Local != "key" {
			continue
		}
		switch key.Text {
		case "Label":
			info.label = value.Text
		case "Program":
			info.program = value.Text
		case "ProgramArguments":
			info.args = value.Strings
		case "RunAtLoad":
			info.runAtLoad = value.XMLName.Local == "true"
		}
	}
	return info
}

func launchAgent(executable string) []byte {
	var escapedPath bytes.Buffer
	_ = xml.EscapeText(&escapedPath, []byte(executable))
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>%s</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s</string>
        <string>%s</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>LimitLoadToSessionType</key>
    <string>Aqua</string>
</dict>
</plist>
`, launchAgentLabel, escapedPath.String(), loginArgument)
}
