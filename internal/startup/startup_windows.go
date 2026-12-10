package startup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runKey        = `Software\Microsoft\Windows\CurrentVersion\Run`
	appRegistryID = "Reverse SSH"
)

// Enabled reports whether the current executable is registered for login.
func Enabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	installed, kind, err := key.GetStringValue(appRegistryID)
	if errors.Is(err, registry.ErrNotExist) || errors.Is(err, registry.ErrUnexpectedType) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	executable, err := os.Executable()
	if err != nil {
		return false, err
	}
	return currentRunCommand(runArguments(installed, kind), executable), nil
}

// SetEnabled updates login registration or returns the conflicts to confirm first.
func SetEnabled(enabled bool, confirmation string) (*Conflict, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, disableRunCommand(executable)
	}

	// Windows filenames cannot contain double quotes.
	command := `"` + executable + `" ` + loginArgument
	// Windows limits Run entries to a 260-character command line.
	if len(utf16.Encode([]rune(command))) > 260 {
		return nil, errors.New("开机启动路径过长，请将程序移到路径更短的文件夹")
	}
	access := uint32(registry.QUERY_VALUE | registry.SET_VALUE)
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, access)
	if errors.Is(err, registry.ErrNotExist) {
		key, _, err = registry.CreateKey(registry.CURRENT_USER, runKey, access)
	}
	if err != nil {
		return nil, err
	}
	defer key.Close()
	entries, err := findRunConflicts(key, executable)
	if err != nil {
		return nil, err
	}
	if conflict := unconfirmed(entries, confirmation); conflict != nil {
		return conflict, nil
	}
	return nil, installRunCommand(key, command, entries)
}

func disableRunCommand(executable string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	installed, kind, err := key.GetStringValue(appRegistryID)
	if errors.Is(err, registry.ErrNotExist) || errors.Is(err, registry.ErrUnexpectedType) {
		return nil
	}
	if err != nil || !currentRunCommand(runArguments(installed, kind), executable) {
		return err
	}
	err = key.DeleteValue(appRegistryID)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

func findRunConflicts(key registry.Key, executable string) ([]registration, error) {
	names, err := key.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	var entries []registration
	for _, name := range names {
		command, kind, err := key.GetStringValue(name)
		if errors.Is(err, registry.ErrNotExist) || errors.Is(err, registry.ErrUnexpectedType) {
			continue
		}
		if err != nil {
			return nil, err
		}
		args := runArguments(command, kind)
		canonical := strings.EqualFold(name, appRegistryID)
		if canonical && currentRunCommand(args, executable) {
			continue
		}
		if canonical || len(args) != 0 && reverseSSHExecutable(args[0], executable) {
			var target string
			if len(args) != 0 {
				target = args[0]
			}
			entries = append(entries, registration{
				ConflictEntry: ConflictEntry{Name: name, Target: target}, contents: command,
			})
		}
	}
	return entries, nil
}

func installRunCommand(key registry.Key, command string, conflicts []registration) (err error) {
	type removedValue struct {
		name, command string
		kind          uint32
	}
	var removed []removedValue
	defer func() {
		if err == nil {
			return
		}
		for _, value := range removed {
			restore := key.SetStringValue
			if value.kind == registry.EXPAND_SZ {
				restore = key.SetExpandStringValue
			}
			err = errors.Join(err, restore(value.name, value.command))
		}
	}()
	for _, entry := range conflicts {
		if strings.EqualFold(entry.Name, appRegistryID) {
			continue
		}
		value, kind, err := key.GetStringValue(entry.Name)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if value != entry.contents {
			return fmt.Errorf("开机启动项 %q 已更改，请重试", entry.Name)
		}
		if err := key.DeleteValue(entry.Name); err != nil {
			return err
		}
		removed = append(removed, removedValue{entry.Name, value, kind})
	}
	return key.SetStringValue(appRegistryID, command)
}

func runArguments(command string, kind uint32) []string {
	if kind == registry.EXPAND_SZ {
		command, _ = registry.ExpandString(command)
	}
	args, _ := windows.DecomposeCommandLine(strings.TrimSpace(command))
	return args
}

func currentRunCommand(args []string, executable string) bool {
	return len(args) == 2 && args[1] == loginArgument && sameExecutable(args[0], executable)
}

func reverseSSHExecutable(path, current string) bool {
	switch strings.ToLower(filepath.Base(path)) {
	case "reverse ssh.exe", "reversessh.exe", "reverse-ssh.exe":
		return true
	default:
		return sameExecutable(path, current)
	}
}

func sameExecutable(path, current string) bool {
	return strings.EqualFold(filepath.Clean(path), filepath.Clean(current))
}
