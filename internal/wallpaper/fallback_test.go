//go:build linux
// +build linux

package wallpaper

import "testing"

func TestFallbackMode(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{name: "default", value: "", want: "fill"},
		{name: "fill", value: "fill", want: "fill"},
		{name: "fit", value: "fit", want: "fit"},
		{name: "stretch", value: "stretch", want: "stretch"},
		{name: "center", value: "center", want: "center"},
		{name: "tile", value: "tile", want: "tile"},
		{name: "mixed case", value: " Fill ", want: "fill"},
		{name: "invalid", value: "zoom", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HYPRHAVEN_MODE", tt.value)
			got, err := fallbackMode()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("fallbackMode() = %q, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("fallbackMode() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("fallbackMode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFallbackModesCoverEveryMode(t *testing.T) {
	// Every accepted mode must have a feh flag; the map is also the list of
	// valid mode names.
	for mode, flag := range fallbackModes {
		if flag == "" {
			t.Errorf("mode %q has no feh flag", mode)
		}
	}
	if len(fallbackModes) != 5 {
		t.Fatalf("fallbackModes has %d entries, want 5", len(fallbackModes))
	}
}
