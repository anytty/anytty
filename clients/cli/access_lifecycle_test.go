package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestDefaultDesktopAccessArgsUsesInstalledScreenHelper(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("managed desktop auto-enable is macOS-only")
	}
	helper := filepath.Join(t.TempDir(), "anytty-screen-capture")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write helper: %v", err)
	}
	t.Setenv("ANYTTY_DESKTOP_SOURCE", "")
	t.Setenv("ANYTTY_DESKTOP_SCREEN_HELPER", helper)

	got := defaultDesktopAccessArgs()
	want := []string{"--desktop-source", "screen", "--desktop-screen-helper", helper}
	if !slices.Equal(got, want) {
		t.Fatalf("defaultDesktopAccessArgs() = %q, want %q", got, want)
	}
}

func TestDefaultDesktopAccessArgsUsesFFmpegOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows managed desktop test")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg.exe"), []byte("stub"), 0o755); err != nil {
		t.Fatalf("write ffmpeg stub: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ANYTTY_DESKTOP_SOURCE", "")

	got := defaultDesktopAccessArgs()
	want := []string{"--desktop-source", "ffmpeg-screen"}
	if !slices.Equal(got, want) {
		t.Fatalf("defaultDesktopAccessArgs() = %q, want %q", got, want)
	}
}

func TestDefaultDesktopAccessArgsAllowsNonScreenOverride(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("managed desktop auto-enable is macOS-only")
	}
	t.Setenv("ANYTTY_DESKTOP_SOURCE", "test")
	t.Setenv("ANYTTY_DESKTOP_SCREEN_HELPER", "")

	got := defaultDesktopAccessArgs()
	want := []string{"--desktop-source", "test"}
	if !slices.Equal(got, want) {
		t.Fatalf("defaultDesktopAccessArgs() = %q, want %q", got, want)
	}
}

func TestDefaultDesktopAccessArgsCanBeDisabled(t *testing.T) {
	t.Setenv("ANYTTY_DESKTOP_SOURCE", "off")
	if got := defaultDesktopAccessArgs(); len(got) != 0 {
		t.Fatalf("defaultDesktopAccessArgs() = %q, want disabled", got)
	}
}

func TestAccessRunArgsPassDesktopFlagsAfterSubcommand(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("managed desktop auto-enable is macOS-only")
	}
	t.Setenv("ANYTTY_DIRECT_LISTEN", "")
	t.Setenv("ANYTTY_DESKTOP_SOURCE", "test")
	t.Setenv("ANYTTY_DESKTOP_SCREEN_HELPER", "")

	got := accessRunArgs("/tmp/anytty.sock", "/tmp/anytty-access.log")
	index := slices.Index(got, "run")
	if index < 0 {
		t.Fatalf("accessRunArgs() = %q, missing run subcommand", got)
	}
	wantSuffix := []string{"--desktop-source", "test"}
	if !slices.Equal(got[index+1:], wantSuffix) {
		t.Fatalf("accessRunArgs() suffix = %q, want %q", got[index+1:], wantSuffix)
	}
}
