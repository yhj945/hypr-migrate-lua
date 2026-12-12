package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yhj945/hypr-migrate-lua/internal/converter"
	"github.com/yhj945/hypr-migrate-lua/internal/project"
)

var version = "0.1.0-dev"

var runCommand = defaultRunCommand

func defaultRunCommand(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

var dofilePattern = regexp.MustCompile(`dofile\((?:\(debug\.getinfo\(1, "S"\)\.source:match\("\^@\(\.\*/\)"\) or ""\) \.\. )?"([^"]+)"\)`)
var requirePattern = regexp.MustCompile(`require\("([^"]+)"\)`)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("hypr-migrate-lua", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	showVersion := flags.Bool("version", false, "print version")

	if err := flags.Parse(args); err != nil {
		return err
	}

	if *showVersion {
		fmt.Println(version)
		return nil
	}

	if flags.NArg() == 0 {
		printUsage()
		return nil
	}

	switch flags.Arg(0) {
	case "convert":
		return runConvert(flags.Args()[1:])
	case "convert-dir":
		return runConvertDir(flags.Args()[1:])
	case "analyze":
		return runAnalyze(flags.Args()[1:])
	case "check-hyprctl":
		return runCheckHyprctl(flags.Args()[1:], os.Stdout, os.Stderr)
	case "validate":
		return runValidate(flags.Args()[1:])
	case "runtime-check":
		return runRuntimeCheck(flags.Args()[1:])
	case "compare":
		return runCompare(flags.Args()[1:])
	case "apply":
		return runApply(flags.Args()[1:])
	case "rollback":
		return runRollback(flags.Args()[1:])
	case "help":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q", flags.Arg(0))
	}
}

func runConvert(args []string) error {
	inputPath, outputPath, err := parseConvertArgs(args)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	report, err := convertFile(inputPath, outputPath, conversionRoot(inputPath))
	if err != nil {
		return err
	}
	printReport(report)
	return nil
}

func runAnalyze(args []string) error {
	inputRoot, err := parseAnalyzeArgs(args)
	if err != nil {
		return err
	}
	report, err := analyzeDir(inputRoot)
	if err != nil {
		return err
	}
	printReport(report)
	return nil
}

func runConvertDir(args []string) error {
	inputRoot, outputRoot, err := parseConvertDirArgs(args)
	if err != nil {
		return err
	}
	report, err := walkConfFiles(inputRoot, func(path string) (converter.Report, error) {
		outputPath := project.LuaOutputPath(inputRoot, outputRoot, path)
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
			return converter.Report{}, fmt.Errorf("create output directory: %w", err)
		}
		return convertFile(path, outputPath, inputRoot)
	})
	if err != nil {
		return err
	}
	printReport(report)
	return nil
}

func runValidate(args []string) error {
	outputRoot, hyprland, err := parseValidateArgs(args)
	if err != nil {
		return err
	}
	count, err := validateLuaOutput(outputRoot)
	if err != nil {
		return err
	}
	if hyprland {
		configPath := filepath.Join(outputRoot, "hyprland.lua")
		if output, err := runCommand("Hyprland", "--config", configPath, "--verify-config"); err != nil {
			return fmt.Errorf("hyprland verify-config: %w: %s", err, bytes.TrimSpace(output))
		}
	}
	fmt.Printf("validated Lua files: %d\n", count)
	return nil
}

func runRuntimeCheck(args []string) error {
	options, err := parseRuntimeCheckArgs(args)
	if err != nil {
		return err
	}
	if options.launchNested {
		return runNestedRuntimeCheck(options.configPath)
	}
	return checkRuntimeInstance(options.instance)
}

func checkRuntimeInstance(instance string) error {
	checks := []struct {
		label     string
		args      []string
		summarize func([]byte) (string, error)
	}{
		{label: "configuration errors", args: []string{"configerrors"}, summarize: summarizeConfigErrors},
		{label: "registered binds", args: []string{"-j", "binds"}, summarize: summarizeJSONArray},
		{label: "loaded plugins", args: []string{"plugin", "list"}, summarize: summarizeText},
		{label: "windows", args: []string{"-j", "clients"}, summarize: summarizeJSONArray},
		{label: "rolling log", args: []string{"rollinglog"}, summarize: summarizeRollingLog},
	}

	failures := 0
	fmt.Printf("runtime check instance: %s\n", instance)
	for _, check := range checks {
		commandArgs := append([]string{"--instance", instance}, check.args...)
		output, commandErr := runCommand("hyprctl", commandArgs...)
		if commandErr != nil {
			failures++
			fmt.Printf("[error] %s: %v: %s\n", check.label, commandErr, bytes.TrimSpace(output))
			continue
		}
		summary, summaryErr := check.summarize(output)
		if summaryErr != nil {
			failures++
			fmt.Printf("[error] %s: %v\n", check.label, summaryErr)
			continue
		}
		fmt.Printf("[ok] %s: %s\n", check.label, summary)
	}

	fmt.Printf("runtime checks: %d succeeded, %d failed\n", len(checks)-failures, failures)
	fmt.Println("manual verification still required: shortcut actions, window-rule effects, plugin UI, and autostart behavior")
	if failures > 0 {
		return fmt.Errorf("runtime-check could not complete: %d of %d checks failed", failures, len(checks))
	}
	return nil
}

func summarizeConfigErrors(output []byte) (string, error) {
	if strings.TrimSpace(string(output)) == "" {
		return "none reported", nil
	}
	return summarizeText(output)
}

func summarizeJSONArray(output []byte) (string, error) {
	var entries []json.RawMessage
	if err := json.Unmarshal(output, &entries); err != nil {
		return "", fmt.Errorf("invalid JSON response: %w", err)
	}
	return fmt.Sprintf("%d", len(entries)), nil
}

func summarizeText(output []byte) (string, error) {
	text := strings.TrimSpace(string(output))
	if text == "" {
		return "none reported", nil
	}
	return text, nil
}

func summarizeRollingLog(output []byte) (string, error) {
	const maxLines = 100
	lines := strings.Split(strings.TrimRight(string(output), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return "empty", nil
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return fmt.Sprintf("last %d line(s)\n%s", len(lines), strings.Join(lines, "\n")), nil
}

func analyzeDir(inputRoot string) (converter.Report, error) {
	return walkConfFiles(inputRoot, func(path string) (converter.Report, error) {
		return analyzeFile(path, inputRoot)
	})
}

func walkConfFiles(inputRoot string, convert func(string) (converter.Report, error)) (converter.Report, error) {
	info, err := os.Stat(inputRoot)
	if err != nil {
		return converter.Report{}, fmt.Errorf("stat input directory: %w", err)
	}
	if !info.IsDir() {
		return converter.Report{}, fmt.Errorf("requires input directory")
	}
	var combined converter.Report
	err = filepath.WalkDir(inputRoot, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk input: %w", err)
		}
		if entry.IsDir() {
			if shouldSkipConfigDir(inputRoot, path) {
				return filepath.SkipDir
			}
			return nil
		}
		if shouldSkipConfigFile(path) || filepath.Ext(path) != ".conf" {
			return nil
		}
		report, err := convert(path)
		if err != nil {
			return err
		}
		combined.Translated += report.Translated
		combined.Flagged += report.Flagged
		combined.Notes = append(combined.Notes, report.Notes...)
		return nil
	})
	if err != nil {
		return converter.Report{}, err
	}
	return combined, nil
}

func shouldSkipConfigDir(inputRoot string, path string) bool {
	if path == inputRoot {
		return false
	}
	name := filepath.Base(path)
	switch name {
	case "hypr", "backup", "backups", ".backup":
		return true
	default:
		return false
	}
}

func shouldSkipConfigFile(path string) bool {
	return converter.IsNonHyprlandToolConfig(path)
}

func validateLuaOutput(outputRoot string) (int, error) {
	info, err := os.Stat(outputRoot)
	if err != nil {
		return 0, fmt.Errorf("stat output directory: %w", err)
	}
	if !info.IsDir() {
		return 0, fmt.Errorf("validate requires output directory")
	}
	count := 0
	err = filepath.WalkDir(outputRoot, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk output: %w", err)
		}
		if entry.IsDir() || filepath.Ext(path) != ".lua" {
			return nil
		}
		count++
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read lua: %w", err)
		}
		if output, err := runCommand("luac", "-p", path); err != nil {
			return fmt.Errorf("lua syntax: %s: %w: %s", path, err, bytes.TrimSpace(output))
		}
		return validateLuaReferences(outputRoot, path, data)
	})
	return count, err
}

func validateDofileTargets(path string, data []byte) error {
	for _, match := range dofilePattern.FindAllSubmatch(data, -1) {
		target := string(match[1])
		if filepath.IsAbs(target) {
			continue
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), filepath.FromSlash(target))); err != nil {
			return fmt.Errorf("missing dofile target: %s referenced from %s", target, path)
		}
	}
	return nil
}

func validateLuaReferences(outputRoot string, path string, data []byte) error {
	if err := validateDofileTargets(path, data); err != nil {
		return err
	}
	for _, match := range requirePattern.FindAllSubmatch(data, -1) {
		target := string(match[1])
		if !strings.HasPrefix(target, "./") {
			continue
		}
		targetPath := strings.TrimPrefix(target, "./")
		if filepath.Ext(targetPath) == "" {
			targetPath += ".lua"
		}
		if _, err := os.Stat(filepath.Join(outputRoot, filepath.FromSlash(targetPath))); err != nil {
			return fmt.Errorf("missing require target: %s referenced from %s", target, path)
		}
	}
	return nil
}

func convertFile(inputPath string, outputPath string, configRoot string) (converter.Report, error) {
	lua, report, err := convertInput(inputPath, configRoot)
	if err != nil {
		return converter.Report{}, err
	}
	if err := writeNewOutput(outputPath, lua); err != nil {
		return converter.Report{}, err
	}
	return report, nil
}

func analyzeFile(inputPath string, configRoot string) (converter.Report, error) {
	_, report, err := convertInput(inputPath, configRoot)
	if err != nil {
		return converter.Report{}, err
	}
	return report, nil
}

func convertInput(inputPath string, configRoot string) (string, converter.Report, error) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return "", converter.Report{}, fmt.Errorf("read input: %w", err)
	}
	lua, report, err := converter.Convert(converter.ConversionInput{File: inputPath, ConfigRoot: configRoot, Source: string(data)})
	if err != nil {
		return "", converter.Report{}, fmt.Errorf("convert input: %w", err)
	}
	return lua, report, nil
}

func conversionRoot(inputPath string) string {
	cleaned := filepath.Clean(inputPath)
	marker := string(filepath.Separator) + ".config" + string(filepath.Separator) + "hypr" + string(filepath.Separator)
	if before, _, ok := strings.Cut(cleaned, marker); ok {
		return before + marker[:len(marker)-1]
	}
	return filepath.Dir(cleaned)
}

type outputFile interface {
	WriteString(string) (int, error)
	Close() error
}

func writeNewOutput(path string, content string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("write output: %s already exists", path)
		}
		return fmt.Errorf("write output: %w", err)
	}
	return writeCreatedOutput(path, file, content)
}

func writeCreatedOutput(path string, file outputFile, content string) error {
	if _, err := file.WriteString(content); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write output: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func printReport(report converter.Report) {
	fmt.Printf("converted config items: %d\n", report.Translated)
	fmt.Printf("review warnings: %d\n", report.Flagged)
	for _, note := range report.Notes {
		fmt.Printf("%s:%d: %s\n", note.File, note.Line, note.Text)
	}
}

func parseAnalyzeArgs(args []string) (string, error) {
	if len(args) != 1 {
		return "", fmt.Errorf("analyze requires exactly one input directory")
	}
	return args[0], nil
}

func parseValidateArgs(args []string) (string, bool, error) {
	outputRoot := ""
	hyprland := false
	for _, arg := range args {
		switch arg {
		case "--hyprland":
			hyprland = true
		default:
			if outputRoot != "" {
				return "", false, fmt.Errorf("validate requires exactly one output directory")
			}
			outputRoot = arg
		}
	}
	if outputRoot == "" {
		return "", false, fmt.Errorf("validate requires exactly one output directory")
	}
	return outputRoot, hyprland, nil
}

type runtimeCheckOptions struct {
	instance     string
	configPath   string
	launchNested bool
}

func parseRuntimeCheckArgs(args []string) (runtimeCheckOptions, error) {
	var options runtimeCheckOptions
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--instance", "-i":
			if i+1 >= len(args) {
				return runtimeCheckOptions{}, fmt.Errorf("runtime-check requires --instance value")
			}
			if options.instance != "" {
				return runtimeCheckOptions{}, fmt.Errorf("runtime-check accepts --instance only once")
			}
			options.instance = args[i+1]
			i++
		case "--config":
			if i+1 >= len(args) {
				return runtimeCheckOptions{}, fmt.Errorf("runtime-check requires --config value")
			}
			if options.configPath != "" {
				return runtimeCheckOptions{}, fmt.Errorf("runtime-check accepts --config only once")
			}
			options.configPath = args[i+1]
			i++
		case "--launch-nested":
			if options.launchNested {
				return runtimeCheckOptions{}, fmt.Errorf("runtime-check accepts --launch-nested only once")
			}
			options.launchNested = true
		default:
			return runtimeCheckOptions{}, fmt.Errorf("runtime-check unknown argument %q", args[i])
		}
	}
	if options.launchNested {
		if options.configPath == "" {
			return runtimeCheckOptions{}, fmt.Errorf("runtime-check --launch-nested requires --config <hyprland.lua>")
		}
		if options.instance != "" {
			return runtimeCheckOptions{}, fmt.Errorf("runtime-check cannot combine --instance with --launch-nested")
		}
		return options, nil
	}
	if options.configPath != "" {
		return runtimeCheckOptions{}, fmt.Errorf("runtime-check --config requires --launch-nested")
	}
	if options.instance == "" {
		return runtimeCheckOptions{}, fmt.Errorf("runtime-check requires --instance <signature-or-index> or --config <hyprland.lua> --launch-nested")
	}
	return options, nil
}

func parseConvertDirArgs(args []string) (string, string, error) {
	inputRoot, outputRoot, err := parseInputOutArgs("convert-dir", args)
	if err != nil {
		return "", "", err
	}
	return inputRoot, outputRoot, nil
}

func parseConvertArgs(args []string) (string, string, error) {
	return parseInputOutArgs("convert", args)
}

func parseInputOutArgs(command string, args []string) (string, string, error) {
	inputDescription := "input file"
	if command == "convert-dir" {
		inputDescription = "input directory"
	}
	inputPath := ""
	outputPath := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--out" {
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("%s requires --out value", command)
			}
			outputPath = args[i+1]
			i++
			continue
		}
		if inputPath != "" {
			return "", "", fmt.Errorf("%s requires exactly one %s", command, inputDescription)
		}
		inputPath = args[i]
	}
	if inputPath == "" {
		return "", "", fmt.Errorf("%s requires exactly one %s", command, inputDescription)
	}
	if outputPath == "" {
		return "", "", fmt.Errorf("%s requires --out", command)
	}
	return inputPath, outputPath, nil
}

func printUsage() {
	fmt.Println(`hypr-migrate-lua migrates Hyprland hyprlang configs to Lua.

Usage:
  hypr-migrate-lua help
  hypr-migrate-lua --version
  hypr-migrate-lua analyze <path>
  hypr-migrate-lua check-hyprctl [--config-home <dir>] [--include <path>]... [--patch]
  hypr-migrate-lua convert <file> --out <file>
  hypr-migrate-lua convert-dir <dir> --out <dir>
  hypr-migrate-lua validate <out-dir> [--hyprland]
  hypr-migrate-lua runtime-check --instance <signature-or-index>
  hypr-migrate-lua runtime-check --config <hyprland.lua> --launch-nested
  hypr-migrate-lua compare <out-dir> [--config-root <dir>]
  hypr-migrate-lua apply <out-dir> [--config-root <dir>]
  hypr-migrate-lua rollback [--config-root <dir>]`)
}
