package cli

import (
	"debug/buildinfo"
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

// shortRevision trims a git revision to the twelve hex digits used in logs.
func shortRevision(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

// revisionFromBuildInfo extracts the VCS revision Go embeds in a build.
func revisionFromBuildInfo(info *debug.BuildInfo) string {
	if info == nil {
		return "unknown"
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			if rev := shortRevision(setting.Value); rev != "" {
				return rev
			}
		}
	}
	if version := strings.TrimSpace(info.Main.Version); version != "" && version != "(devel)" {
		return version
	}
	return "unknown"
}

// buildRevision is the revision of the running anytty binary.
func buildRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return revisionFromBuildInfo(info)
}

// binaryRevision reads the revision embedded in another Go binary, so
// `anytty version` can report what a new launch will actually run.
func binaryRevision(path string) string {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	return revisionFromBuildInfo(info)
}

// uiBinaries locates the host and layout program the CLI will launch.
func uiBinaries() (host, shell string) {
	host, err := tui2Executable()
	if err != nil {
		return "", ""
	}
	return host, tui2ShellPath(host)
}

// versionSummary is the UI part of `anytty --version`: the binaries a new
// launch will run, so "is this the latest build" does not require guessing
// which process is running. The CLI's own version stays in cmd.Version so
// scripts that parse it keep working.
func versionSummary() string {
	parts := make([]string, 0, 2)
	host, shell := uiBinaries()
	if host == "" {
		return "tui2: not found"
	}
	parts = append(parts, "tui2 "+binaryRevision(host))
	if shell != "" {
		parts = append(parts, "tui2-shell "+binaryRevision(shell))
	} else {
		parts = append(parts, "tui2-shell: not found")
	}
	return strings.Join(parts, " · ")
}

// versionTemplate is the cobra template for `anytty --version`.
func versionTemplate() string {
	return "anytty version {{.Version}} (rev " + buildRevision() + ") · " + versionSummary() + "\n"
}

// versionReport is the detailed form printed by `anytty version`.
func versionReport() string {
	var b strings.Builder
	fmt.Fprintf(&b, "anytty %s (rev %s)\n", version, buildRevision())
	host, shell := uiBinaries()
	if host == "" {
		b.WriteString("tui2: not found\n")
		return b.String()
	}
	fmt.Fprintf(&b, "tui2       rev=%s path=%s\n", binaryRevision(host), host)
	if shell == "" {
		b.WriteString("tui2-shell: not found\n")
		return b.String()
	}
	fmt.Fprintf(&b, "tui2-shell rev=%s path=%s\n", binaryRevision(shell), shell)
	return b.String()
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the CLI and UI (tui2/tui2-shell) build revisions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprint(cmd.OutOrStdout(), versionReport())
			return err
		},
	}
}
