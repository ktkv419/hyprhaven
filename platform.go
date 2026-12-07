package main

import (
	"fmt"
	"os"
	"runtime"
)

// platformDetails describes the parts of the environment that change how a
// wallpaper is applied, so a log file alone is enough to diagnose a report.
func platformDetails() string {
	switch runtime.GOOS {
	case "linux":
		return fmt.Sprintf("desktop=%q mode=%q",
			os.Getenv("XDG_CURRENT_DESKTOP"), os.Getenv("HYPRHAVEN_MODE"))
	case "windows":
		return "backend=SystemParametersInfoW lockScreen=registry"
	case "darwin":
		return "backend=NSWorkspace"
	default:
		return "backend=unknown"
	}
}
