//go:build windows
// +build windows

package wallpaper

import (
	"errors"
	"fmt"
	"log"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// https://msdn.microsoft.com/en-us/library/windows/desktop/ms724947.aspx
const (
	spiSetDeskWallpaper = 0x0014

	uiParam = 0x0000

	spifUpdateINIFile = 0x01
	spifSendChange    = 0x02
)

// https://msdn.microsoft.com/en-us/library/windows/desktop/ms724947.aspx
var (
	user32               = syscall.NewLazyDLL("user32.dll")
	systemParametersInfo = user32.NewProc("SystemParametersInfoW")
)

// isAdmin checks if the process runs with Administrator privileges. The answer
// cannot change while the process runs, so it is cached instead of spawning a
// `net session` child on every rotation.
var (
	adminOnce sync.Once
	admin     bool
)

func isAdmin() bool {
	adminOnce.Do(func() {
		cmd := exec.Command("net", "session")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		admin = cmd.Run() == nil
	})
	return admin
}

func checkRegistryValues(filename string) bool {
	expectedValues := map[string]interface{}{
		`SOFTWARE\Policies\Microsoft\Windows\Personalization`: map[string]interface{}{
			"LockScreenImage": filename,
		},
		`SOFTWARE\Microsoft\Windows\CurrentVersion\PersonalizationCSP`: map[string]interface{}{
			"LockScreenImageStatus": uint32(1),
			"LockScreenImagePath":   filename,
			"LockScreenImageUrl":    filename,
		},
	}

	for keyPath, values := range expectedValues {
		// Open registry key
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE)
		if err != nil {
			return false
		}
		defer key.Close()

		// Iterate through expected values
		for valueName, expected := range values.(map[string]interface{}) {
			switch expected := expected.(type) {
			case string:
				val, _, err := key.GetStringValue(valueName)
				if err != nil || val != expected {
					return false
				}
			case uint32:
				val, _, err := key.GetIntegerValue(valueName)
				if err != nil || val != uint64(expected) {
					return false
				}
			}
		}
	}

	return true
}

func setLockscreen(filename string) error {
	// Set lockscreen
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `SOFTWARE\Policies\Microsoft\Windows\Personalization`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.SetStringValue("LockScreenImage", filename); err != nil {
		return err
	}

	// Set PersonalizationCSP settings
	cspKey, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\PersonalizationCSP`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer cspKey.Close()

	if err := cspKey.SetDWordValue("LockScreenImageStatus", 1); err != nil {
		return err
	}
	if err := cspKey.SetStringValue("LockScreenImagePath", filename); err != nil {
		return err
	}
	if err := cspKey.SetStringValue("LockScreenImageUrl", filename); err != nil {
		return err
	}
	return nil
}

// syncLockScreen mirrors the wallpaper to the lock screen when the process has
// the rights to write the HKLM policy keys. It never relaunches the process:
// the old elevation path spawned a duplicate daemon on every rotation, and
// those duplicates could not always be stopped by the next launch.
func syncLockScreen(filename string) error {
	if !isAdmin() {
		return errors.New("administrator rights are required")
	}
	if checkRegistryValues(filename) {
		return nil
	}
	return setLockscreen(filename)
}

// SetFromFile sets the wallpaper for the current user and mirrors it to the
// lock screen when possible. It always returns in the same process.
func SetFromFile(filename string) error {
	filenameUTF16, err := syscall.UTF16PtrFromString(filename)
	if err != nil {
		return fmt.Errorf("encode wallpaper path: %w", err)
	}

	if err := syncLockScreen(filename); err != nil {
		log.Printf("lock screen not updated: %v", err)
	}

	ok, _, callErr := systemParametersInfo.Call(
		uintptr(spiSetDeskWallpaper),
		uintptr(uiParam),
		uintptr(unsafe.Pointer(filenameUTF16)),
		uintptr(spifUpdateINIFile|spifSendChange),
	)
	if ok == 0 {
		if errno, isErrno := callErr.(syscall.Errno); isErrno && errno == 0 {
			return errors.New("SystemParametersInfoW failed without a Windows error code")
		}
		return fmt.Errorf("SystemParametersInfoW: %w", callErr)
	}
	return nil
}
