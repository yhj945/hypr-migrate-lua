# hypr-migrate-lua

Go CLI for migrating Hyprland hyprlang configuration to the Lua configuration API introduced in Hyprland 0.55.

`hypr-migrate-lua` analyzes existing `.conf` files, converts individual files or complete configuration trees, validates the generated Lua, and provides guarded workflows for runtime checks, installation, and rollback. Ambiguous input remains visible as a manual-review note instead of being silently guessed.

English | [简体中文](README.zh-CN.md)

## Features

- Analyze a Hyprland configuration without writing output.
- Convert one file or preserve a complete modular directory structure.
- Validate Lua syntax, generated imports, and the main config through Hyprland.
- Compare an existing Lua configuration with a new conversion and keep hand-written Lua in a separate file across releases.
- Check legacy `hyprctl` calls in Hyprland, Hypridle, and custom scripts, with optional scanning of other desktop components and patch output.
- Inspect an existing or temporary nested Hyprland session.
- Install a verified migration beside the existing configuration and roll it back safely.
- Report conversion coverage and manual-review items separately.

## Goals

- Preserve the existing `~/.config/hypr` module structure.
- Generate Lua files in a separate output directory by default.
- Never overwrite or enable the live Hyprland config unless explicitly requested.
- Mark uncertain conversions with manual-review notes instead of guessing.
- Report unsupported directives and validate generated Lua before enabling migrated configs.

## Build

Build a local executable:

```bash
mkdir -p bin
go build -o ./bin/hypr-migrate-lua ./cmd/hypr-migrate-lua
```

Or install it into your Go binary path:

```bash
go install ./cmd/hypr-migrate-lua
```

## Usage

### Run the CLI

From the source tree:

```bash
# Check the version first
go run ./cmd/hypr-migrate-lua --version

# Analyze the current Hyprland config; this only prints a report and writes no Lua
go run ./cmd/hypr-migrate-lua analyze ~/.config/hypr

# Convert one file to a separate output file
go run ./cmd/hypr-migrate-lua convert ~/.config/hypr/hyprland.conf --out ./out/hyprland.lua

# Convert the whole config directory to a separate output directory
go run ./cmd/hypr-migrate-lua convert-dir ~/.config/hypr --out ./out

# Validate generated Lua syntax and require references
go run ./cmd/hypr-migrate-lua validate ./out

# Also ask Hyprland to verify the generated main config
go run ./cmd/hypr-migrate-lua validate ./out --hyprland

# Review potential losses before applying the new configuration
go run ./cmd/hypr-migrate-lua compare ./out

# Separately check legacy commands in the desktop configuration
go run ./cmd/hypr-migrate-lua check-hyprctl

# Inspect an already-running Hyprland instance without changing it
go run ./cmd/hypr-migrate-lua runtime-check --instance 1

# Start a temporary nested Hyprland with autostart modules disabled, inspect it, and exit it
go run ./cmd/hypr-migrate-lua runtime-check --config ./out/hyprland.lua --launch-nested

# Validate and install the converted output for the next real Hyprland start
go run ./cmd/hypr-migrate-lua apply ./out

# Restore the previous root hyprland.lua entrypoint
go run ./cmd/hypr-migrate-lua rollback
```

After building to `./bin`:

```bash
# Check the version first
./bin/hypr-migrate-lua --version

# Analyze the current Hyprland config; this only prints a report and writes no Lua
./bin/hypr-migrate-lua analyze ~/.config/hypr

# Convert one file to a separate output file
./bin/hypr-migrate-lua convert ~/.config/hypr/hyprland.conf --out ./out/hyprland.lua

# Convert the whole config directory to a separate output directory
./bin/hypr-migrate-lua convert-dir ~/.config/hypr --out ./out

# Validate generated Lua syntax and require references
./bin/hypr-migrate-lua validate ./out

# Also ask Hyprland to verify the generated main config
./bin/hypr-migrate-lua validate ./out --hyprland

# Review potential losses before applying the new configuration
./bin/hypr-migrate-lua compare ./out

# Separately check legacy commands in the desktop configuration
./bin/hypr-migrate-lua check-hyprctl

# Inspect an already-running Hyprland instance without changing it
./bin/hypr-migrate-lua runtime-check --instance 1

# Safely launch and inspect a temporary nested Hyprland
./bin/hypr-migrate-lua runtime-check --config ./out/hyprland.lua --launch-nested

# Install or roll back the converted output
./bin/hypr-migrate-lua apply ./out
./bin/hypr-migrate-lua rollback
```

After `go install`, when the Go binary directory is in `PATH`:

```bash
hypr-migrate-lua analyze ~/.config/hypr
hypr-migrate-lua convert-dir ~/.config/hypr --out ./out
hypr-migrate-lua validate ./out
hypr-migrate-lua validate ./out --hyprland
hypr-migrate-lua compare ./out
hypr-migrate-lua check-hyprctl
hypr-migrate-lua runtime-check --instance 1
hypr-migrate-lua runtime-check --config ./out/hyprland.lua --launch-nested
hypr-migrate-lua apply ./out
hypr-migrate-lua rollback
```

### Recommended migration flow

1. Run `analyze` to review coverage without writing Lua.
2. Run `convert-dir` to create a separate output tree.
3. Run `validate`, optionally with `--hyprland`.
4. Review the conversion warnings and `TODO` comments. Run `check-hyprctl` separately to inspect commands in configuration files and scripts.
5. Run `compare ./out` and review any customizations you want to keep.
6. Use `apply` only after the generated configuration is ready.

Directory conversion skips these paths by default:

- Companion configs `hypridle.conf`, `hyprlock.conf`, and `hyprpaper.conf`
- descendant `hypr/` directories
- `backup/`, `backups/`, and `.backup/`

This reduces noise from non-Hyprland main configs and backups. Conversion does not overwrite or enable the live configuration by default.

### Validate generated Lua

- `validate` runs `luac -p` on every generated `.lua` file.
- Generated `require("./path.lua")` targets must exist.
- Explicit `./` imports resolve from the main Hyprland config directory and preserve names containing dots, such as `conf.d`.
- `validate --hyprland` also runs `Hyprland --config ./out/hyprland.lua --verify-config`.

The Hyprland verification command checks configuration; it does not launch a compositor session.

### Compare with the current Lua configuration

`compare <out-dir> [--config-root <dir>]` reads the current `hyprland.lua` on disk and the candidate entrypoint in the output directory. The default configuration root is `~/.config/hypr`.

- The comparison follows statically resolvable imports from each entrypoint. It skips unreferenced releases and backups. If there is no current entrypoint, the report says so.
- The report flags missing or changed window rules, bindings, event handlers, autostart entries and plugin settings. It also highlights potential duplicates and additional autostart entries. These warnings do not change the exit status.
- A binding moved between a submap and the global scope is reported even if its action is unchanged. The comparison distinguishes key presses from releases.
- Review both locations in a conflict warning. An extension may override a plugin setting or assign another action to the same trigger. Existing multi-action bindings in the same order are preserved without a new warning.
- Review dynamic imports, conditional code and helper functions separately. For example, a registered callback can keep the same name while its implementation changes.
- The command never executes Lua, writes files or merges changes. Matching counts alone cannot establish equivalent runtime behavior.

### Keep hand-written Lua across releases

To keep customizations outside the generated tree, create `custom/hypr-migrate.lua` under the configuration root **before running `apply`**. Use a trusted regular file and avoid symlinks.

Copy only the Lua you want to keep. The tool does not extract or rewrite it. Check for duplicate event handlers if your converted configuration loads a script that handles the same events.

- `compare` includes this file on the candidate side when present. Standalone `validate ./out` checks only the output directory.
- `apply` verifies the combined configuration. The managed root entrypoint loads the versioned configuration first, then the extension. Later edits take effect at the next config load without another `apply`.
- If a plugin is optional, check that it is available before configuring it. An unknown plugin setting can fail Hyprland verification even inside `pcall`.
- `rollback` restores the previous entrypoint. The extension itself is never backed up or rolled back.
- If the previous managed entrypoint needs the extension and the file is missing, linked or not a regular file, rollback stops without changing the entrypoint or history. Restore the file and retry. An empty regular file disables the extension while keeping older entrypoints usable.

### Check legacy hyprctl commands

Run `check-hyprctl` separately from `analyze` and `convert-dir`. By default it scans `hypr/` under your user configuration directory. Use `--config-home` to select a different configuration root. Use `--include` for each additional configuration file or directory you want to inspect. Relative paths are resolved from the selected configuration root, and absolute paths must be inside it.

```bash
config_home="${XDG_CONFIG_HOME:-$HOME/.config}"
hypr-migrate-lua check-hyprctl
# Optional example for a user who has Waybar configured
hypr-migrate-lua check-hyprctl --include waybar
hypr-migrate-lua check-hyprctl --config-home "$config_home" --patch > ./hyprctl.patch
```

- The default scan covers `.conf` and `.lua` files under `hypr/`, including `hypridle.conf` and inline `exec` commands, plus common script files and extensionless scripts with a `#!` line under `hypr/custom/scripts/`. Included directories are scanned for common text configuration and script formats. Symbolic links, backup directories, and common dependency directories are skipped.
- Each finding includes a file, line number, and replacement guidance. This is a static scan, so commands built from variables or generated at runtime may require further inspection.
- The usage label identifies current config, an inactive plugin, old config, a test example, or unknown usage and explains the evidence. Static entrypoints and references identify configured calls. Actual execution requires runtime observation. When the current Hyprland session can be matched to the scanned configuration, the check queries its loaded plugins. Unknown usage is flagged for manual review.
- `--patch` writes a unified diff to standard output and the report to standard error. Literal `hyprctl dispatch dpms off/on` calls in supported Hypridle command fields or standalone Hyprland `exec` assignments can get a patch. Findings involving shell composition or other uncertain cases require manual review. An empty diff means no findings could be patched.
- The check only reads the configuration and never executes detected commands. Review the diff before using it. To test a nonempty diff against its source tree, run `patch --dry-run -p1 -d "$config_home" < ./hyprctl.patch`. Findings alone do not make the check fail.

### Check a running Hyprland instance

Use the signature or numeric index shown by `hyprctl instances`:

```bash
hyprctl instances
hypr-migrate-lua runtime-check --instance 1
hypr-migrate-lua runtime-check --instance 0b26d6c18f61
```

`runtime-check` performs read-only `hyprctl` queries and reports:

- configuration errors;
- registered bind and window counts;
- loaded plugins; and
- the last 100 rolling-log lines.

It continues after an individual query fails and returns an unsuccessful exit status if any query could not be completed.

The report proves only that Hyprland exposes the observed state. It does not press shortcuts, launch matching applications, verify plugin UI behavior, or attribute shared user-session processes to one compositor instance.

### Launch a nested validation session

Run nested validation from an existing Wayland session with `WAYLAND_DISPLAY` and `XDG_RUNTIME_DIR` set. The command:

1. copies the directory containing the selected `hyprland.lua` to a private temporary directory;
2. comments out generated `require("./conf.d/execs.lua")` and `require("./custom/execs.lua")` lines in that copy;
3. refuses to launch if another enabled Lua file contains an unrecognized `hyprland.start` handler or imports either generated autostart module;
4. launches `Hyprland --config` against the temporary copy and finds the new instance by its exact process ID;
5. runs the same read-only runtime checks; and
6. exits only that instance with `hyprctl --instance <signature> dispatch 'hl.dsp.exit()'`, falling back to signals sent only to the recorded child PID if necessary.

- The original generated output is never edited.
- Temporary configuration and log files are removed after success or failure.
- A failed launch includes the last 40 nested-log lines.
- `SIGINT` and `SIGTERM` trigger cleanup limited to the recorded child.
- Full autostart is deliberately unsupported because nested and outer compositors share the user D-Bus and systemd environment.

Nested mode verifies that a real Hyprland process can load the copied Lua configuration and expose runtime state. Manual testing is still required for:

- physical shortcut actions;
- application-specific window-rule effects;
- plugins whose `hyprpm reload` command lives in a disabled autostart file;
- DRM and portal integration; and
- lock, suspend, and full-session lifecycle behavior.

### Apply and roll back a converted config

**Run `compare` first if you want to review changes before installation.** `apply` prints comparison warnings before writing files and continues without waiting for confirmation. Validation failures and existing safeguards still block installation.

1. `apply <out-dir>` validates the converted tree with `luac`.
2. It copies the output into a versioned directory under `~/.config/hypr/lua/`.
3. It rewrites generated root-relative `require("./...")` calls for that location.
4. It runs `Hyprland --verify-config` against a temporary root loader that includes the optional extension.
5. Only after validation passes does it atomically replace `~/.config/hypr/hyprland.lua` and update `~/.config/hypr/lua/state.json`.

Installed files use this layout:

```text
~/.config/hypr/
├── hyprland.lua
├── lua/
│   ├── 20260819T120000Z/
│   ├── backups/20260819T120000Z/
│   └── state.json
├── custom/
│   ├── scripts/
│   └── hypr-migrate.lua    # optional, user-managed
└── existing .conf files and directories
```

- `custom/scripts`, existing `.conf` files, and activated releases are never moved or deleted.
- An existing root `hyprland.lua` is backed up with its contents and permissions under `lua/backups/`.
- `rollback` restores that backup.
- After a first-time installation with no previous Lua entrypoint, rollback removes only the small tool-created root loader and keeps a copy in the matching backup directory.
- Repeated apply and rollback operations are supported.

Important safety boundaries:

- Neither command reloads, exits, or restarts a running Hyprland session.
- Changes take effect on the next Hyprland start.
- Rollback is refused if the managed loader or recorded backup was edited, or if the state file is corrupt.
- User changes are never silently overwritten.

To try these commands in an existing test directory, pass the same `--config-root <dir>` to each command.

```bash
hypr-migrate-lua compare ./out --config-root /tmp/test-hypr
hypr-migrate-lua apply ./out --config-root /tmp/test-hypr
hypr-migrate-lua rollback --config-root /tmp/test-hypr
```

### Review generated configuration

- Generated API calls follow the current Hyprland Lua configuration documentation.
- Plugin configuration is guarded with `hl.plugin.<name> ~= nil`, so verification can continue when an optional plugin is absent.
- Repeated hyprbars buttons become separate `hl.plugin.hyprbars.add_button(...)` calls instead of duplicate Lua table keys.

For a one-value window-rule `size`:

- the value is treated as width;
- `monitor_w`/`window_w` becomes `monitor_h`/`window_h` for the inferred height;
- `window_h` is used when the original value has no axis variable; and
- the generated rule stays active, with a nearby `TODO` and a warning in the conversion report.

Other ambiguous constructs remain marked with `TODO: manual review`.

Structured rules use a mixed formatting style similar to the official examples:

- short, simple rules stay on one line;
- rules with inference comments expand to multiple lines;
- rules with more than two fields plus a nested table expand to multiple lines; and
- inline forms longer than 100 display characters expand with nested indentation and trailing commas.

### Official references

Official references: [Lua configuration start](https://wiki.hypr.land/Configuring/Start/), [Lua variables](https://wiki.hypr.land/Configuring/Basics/Variables/), [gestures](https://wiki.hypr.land/Configuring/Advanced-and-Cool/Gestures/), [window rules](https://wiki.hypr.land/Configuring/Basics/Window-Rules/), and [hyprbars Lua configuration](https://github.com/hyprwm/hyprland-plugins/tree/main/hyprbars#buttons-config).

## Directive conversion coverage

The converter is intentionally conservative. A directive is reported as supported only when its hyprlang behavior can be represented by the current Lua API with high confidence.

| Status | Hyprlang input | Conversion behavior |
| --- | --- | --- |
| Supported | `source`, section key/value config, `$name` variables | Generates Lua loading, configuration tables, and shared globals. |
| Supported | `env`, `exec`, `exec-once`, `exec-shutdown` | Generates environment, direct execution, startup, and shutdown calls. |
| Supported | `monitor`, `bindo`, `bindp`, `submap` | Converts common monitor definitions, long-press and inhibition-bypass binds, and submaps. |
| Supported | `workspace`, `layerrule`, `windowrule`, `windowrulev2` | Generates structured workspace, layer, and window rules. |
| Supported | `gesture`, `bezier`, `animation`, `permission` | Converts the common documented fields for these directives. |
| Partial | `envd` | Generates `hl.env(...)` and flags the old systemd/D-Bus propagation semantics for review. |
| Partial | other `bind*` forms | Converts known flags and common dispatchers; unknown dispatchers remain manual review. |
| Unsupported | `execr-once` | Preserves the input as a `TODO: manual review` because equivalent Lua semantics are not confirmed. |

Unsupported or uncertain input is retained in generated comments and included in the conversion report. Always review conversion warnings before applying a migration.

## Releases

Version tags trigger release builds for Linux AMD64 and ARM64. Each release contains compressed binaries and a checksum file. Until a tagged workflow has run for a particular revision, local cross-compilation and workflow validation do not prove the hosted GitHub Release path end to end.

## Testing

```bash
go test ./...
go test -race ./...
go test -cover ./...
```

Run a single package or test:

```bash
go test ./cmd/hypr-migrate-lua
go test ./internal/converter -run TestGenerateConfigSection
```

## Development

```bash
go run ./cmd/hypr-migrate-lua --version
gofmt -w cmd internal
```

## License

Licensed under the [MIT License](LICENSE).
