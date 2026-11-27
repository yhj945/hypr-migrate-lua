package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yhj945/hypr-migrate-lua/internal/hyprctlcheck"
)

func runCheckHyprctl(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("check-hyprctl", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configHome := flags.String("config-home", "", "configuration root for hypr/ and included paths (default: user configuration directory)")
	var includes []string
	flags.Func("include", "scan an additional file or directory under the configuration root (repeatable)", func(path string) error {
		includes = append(includes, path)
		return nil
	})
	patch := flags.Bool("patch", false, "write a unified diff to stdout and the report to stderr")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("check-hyprctl unexpected argument %q", flags.Arg(0))
	}
	if *configHome == "" {
		defaultHome, err := os.UserConfigDir()
		if err != nil {
			return fmt.Errorf("find user configuration directory: %w", err)
		}
		*configHome = defaultHome
	}
	root, err := filepath.Abs(*configHome)
	if err != nil {
		return fmt.Errorf("resolve configuration directory: %w", err)
	}
	report, err := hyprctlcheck.Scan(root, checkHyprctlRuntime(root), includes...)
	if err != nil {
		return err
	}
	var summary strings.Builder
	patchable, manual := 0, 0
	counts := make(map[hyprctlcheck.Usage]int)
	for _, usage := range []hyprctlcheck.Usage{
		hyprctlcheck.UsageCurrent, hyprctlcheck.UsageUnknown, hyprctlcheck.UsageInactivePlugin,
		hyprctlcheck.UsageLegacy, hyprctlcheck.UsageTest,
	} {
		for _, finding := range report.Findings {
			if finding.Usage != usage {
				continue
			}
			counts[usage]++
			var status string
			if finding.CanPatch() {
				status = "[patch available] "
				patchable++
			} else if usage == hyprctlcheck.UsageCurrent || usage == hyprctlcheck.UsageUnknown {
				status = "[manual review] "
				manual++
			}
			reason := finding.UsageReason
			if usage == hyprctlcheck.UsageUnknown && finding.CanPatch() {
				reason = "review usage manually: " + reason
			}
			fmt.Fprintf(&summary, "%s:%d: %s[%s] %s (%s)\n",
				filepath.Join(root, filepath.FromSlash(finding.Path)), finding.Line, status, usage, finding.Suggestion, reason)
		}
	}
	fmt.Fprintf(&summary, "legacy hyprctl findings: %d (%d patchable, %d manual review)\n", len(report.Findings), patchable, manual)
	fmt.Fprintf(&summary, "usage: current config=%d, unknown=%d, inactive plugin=%d, old config=%d, test example=%d\n",
		counts[hyprctlcheck.UsageCurrent], counts[hyprctlcheck.UsageUnknown], counts[hyprctlcheck.UsageInactivePlugin],
		counts[hyprctlcheck.UsageLegacy], counts[hyprctlcheck.UsageTest])

	reportOutput := stdout
	if *patch {
		reportOutput = stderr
	}
	if _, err := io.WriteString(reportOutput, summary.String()); err != nil {
		return fmt.Errorf("write hyprctl report: %w", err)
	}
	if *patch {
		return report.WritePatch(stdout)
	}
	return nil
}
