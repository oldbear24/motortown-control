package tray

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue     = "MotorTownFleetAgent"
	windowedName = "MotorTownFleetAgent.exe"
)

// SetAutostart adds or removes the entry of the current user. No administrator rights
// are needed.
func SetAutostart(on bool) error { return setRun(runKey, on) }

// Autostart reports whether the entry exists.
func Autostart() (bool, error) { return getRun(runKey) }

func setRun(key string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// Prefer the build without a console window when it is installed next to the CLI.
	if windowed := filepath.Join(filepath.Dir(exe), windowedName); !strings.EqualFold(exe, windowed) {
		if _, err := os.Stat(windowed); err == nil {
			exe = windowed
		}
	}
	return k.SetStringValue(runValue, `"`+exe+`" tray`)
}

func getRun(key string) (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValue)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// ShowError displays a message box, because the windowed build has no console.
func ShowError(text string) {
	t, err1 := windows.UTF16PtrFromString(text)
	c, err2 := windows.UTF16PtrFromString("Motor Town Fleet Agent")
	if err1 == nil && err2 == nil {
		_, _ = windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONERROR)
	}
}

func openBrowser(url string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}
