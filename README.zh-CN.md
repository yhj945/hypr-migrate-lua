# hypr-migrate-lua

用于将 Hyprland hyprlang 配置迁移到 Hyprland 0.55 引入的 Lua 配置 API 的 Go CLI。

`hypr-migrate-lua` 可以分析现有 `.conf` 文件、转换单个文件或完整配置目录、校验生成的 Lua，并通过受控流程完成运行时检查、安装和回滚。遇到语义不明确的输入时，工具会保留醒目的人工复核提示，而不会静默猜测。

[English](README.md) | 简体中文

## 功能

- 只分析 Hyprland 配置，不写入任何转换结果。
- 转换单个文件，或保留完整的模块化目录结构。
- 校验 Lua 语法、生成的引用以及 Hyprland 主配置。
- 对比现有 Lua 配置与新转换结果，用独立文件跨版本保留手写 Lua。
- 检查 Hyprland、Hypridle 和自定义脚本中的旧 `hyprctl` 调用，可按需扫描其他桌面组件并输出补丁。
- 检查现有 Hyprland 实例，或启动临时嵌套会话进行验证。
- 将通过校验的迁移结果安装到现有配置旁，并支持安全回滚。
- 分别报告成功转换的配置项和需要人工复核的问题。

## 目标

- 保留现有的 `~/.config/hypr` 模块结构。
- 默认将 Lua 文件生成到独立的输出目录。
- 除非明确要求，否则绝不覆盖或启用当前正在使用的 Hyprland 配置。
- 对不确定的转换标记 manual-review notes，而不是猜测转换结果。
- 报告不支持的 directive，并在启用迁移后的配置前校验生成的 Lua。

## 构建

构建本地可执行文件：

```bash
mkdir -p bin
go build -o ./bin/hypr-migrate-lua ./cmd/hypr-migrate-lua
```

或安装到 Go 的二进制目录：

```bash
go install ./cmd/hypr-migrate-lua
```

## 使用方法

### 运行命令

在源码目录中直接运行：

```bash
# 先看版本
go run ./cmd/hypr-migrate-lua --version

# 先分析当前 Hyprland 配置，只输出 report，不写 Lua
go run ./cmd/hypr-migrate-lua analyze ~/.config/hypr

# 转换单个文件到独立输出文件
go run ./cmd/hypr-migrate-lua convert ~/.config/hypr/hyprland.conf --out ./out/hyprland.lua

# 转换整个配置目录到独立输出目录
go run ./cmd/hypr-migrate-lua convert-dir ~/.config/hypr --out ./out

# 校验生成的 Lua 语法和 require 引用
go run ./cmd/hypr-migrate-lua validate ./out

# 再让 Hyprland 校验生成的主配置
go run ./cmd/hypr-migrate-lua validate ./out --hyprland

# 应用前检查可能丢失的自定义配置
go run ./cmd/hypr-migrate-lua compare ./out

# 单独检查桌面配置中的旧命令
go run ./cmd/hypr-migrate-lua check-hyprctl

# 只读检查一个已经运行的 Hyprland 实例
go run ./cmd/hypr-migrate-lua runtime-check --instance 1

# 启动临时嵌套 Hyprland，并禁用生成的自启动模块
go run ./cmd/hypr-migrate-lua runtime-check --config ./out/hyprland.lua --launch-nested

# 安装转换结果，或恢复上一个入口配置
go run ./cmd/hypr-migrate-lua apply ./out
go run ./cmd/hypr-migrate-lua rollback
```

构建到 `./bin` 后运行：

```bash
# 先看版本
./bin/hypr-migrate-lua --version

# 先分析当前 Hyprland 配置，只输出 report，不写 Lua
./bin/hypr-migrate-lua analyze ~/.config/hypr

# 转换单个文件到独立输出文件
./bin/hypr-migrate-lua convert ~/.config/hypr/hyprland.conf --out ./out/hyprland.lua

# 转换整个配置目录到独立输出目录
./bin/hypr-migrate-lua convert-dir ~/.config/hypr --out ./out

# 校验生成的 Lua 语法和 require 引用
./bin/hypr-migrate-lua validate ./out

# 再让 Hyprland 校验生成的主配置
./bin/hypr-migrate-lua validate ./out --hyprland

# 应用前检查可能丢失的自定义配置
./bin/hypr-migrate-lua compare ./out

# 单独检查桌面配置中的旧命令
./bin/hypr-migrate-lua check-hyprctl

# 运行时检查、安装和回滚
./bin/hypr-migrate-lua runtime-check --instance 1
./bin/hypr-migrate-lua runtime-check --config ./out/hyprland.lua --launch-nested
./bin/hypr-migrate-lua apply ./out
./bin/hypr-migrate-lua rollback
```

使用 `go install` 安装且 Go 二进制目录已加入 `PATH` 后运行：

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

### 推荐迁移流程

1. 运行 `analyze`，在不写入 Lua 的情况下检查适配情况。
2. 运行 `convert-dir`，生成独立的输出目录。
3. 运行 `validate`，并按需增加 `--hyprland`。
4. 检查转换警告和 `TODO` 注释。单独运行 `check-hyprctl` 检查配置文件和脚本中的命令。
5. 运行 `compare ./out`，确认需要保留哪些自定义配置。
6. 确认生成配置可用后，再运行 `apply`。

目录转换默认跳过：

- 配套工具的 `hypridle.conf`、`hyprlock.conf` 和 `hyprpaper.conf`
- 后代目录中的 `hypr/`
- `backup/`、`backups/` 和 `.backup/`

这样可以减少非 Hyprland 主配置和备份文件带来的噪音。转换过程默认不会覆盖或启用正在使用的配置。

### 校验生成的 Lua

- `validate` 会对每个生成的 `.lua` 文件执行 `luac -p`。
- 生成的 `require("./path.lua")` 目标必须存在。
- 显式 `./` 引用以 Hyprland 主配置目录为根解析，并保留 `conf.d` 这类包含点号的目录名。
- `validate --hyprland` 还会执行 `Hyprland --config ./out/hyprland.lua --verify-config`。

Hyprland 的验证命令只检查配置，不会启动 compositor 会话。

### 对比当前 Lua 配置

`compare <out-dir> [--config-root <dir>]` 对比磁盘上的当前 `hyprland.lua` 和输出目录中的候选入口。配置根目录默认为 `~/.config/hypr`。

- 工具从两个入口分别跟踪可静态解析的引用，跳过未引用的旧版本和备份。首次迁移时如果没有当前 Lua 入口，报告会明确说明。
- 报告会标出可能缺失或变化的窗口规则、快捷键、事件回调、自启动项和插件设置，也会提示可能的重复注册和额外的自启动项。这些警告不改变退出状态。
- 快捷键在子映射（`submap`）和全局之间移动时，即使动作相同也会提示。按下和松开分开比较。
- 冲突提示会列出两处位置。请检查扩展是否覆盖了插件设置，或给同一触发条件增加了其他动作。原有的多动作快捷键在顺序和内容不变时不会新增警告。
- 动态引用、条件分支和辅助函数需要单独复核。例如，已注册的回调函数可能名称未变，但实现已经改变。
- 此命令不执行 Lua、不写文件，也不自动合并改动。即使两边的数量相同，实际运行效果也可能不同。

### 跨版本保留手写 Lua

如需将自定义逻辑保存在生成目录之外，请在**运行 `apply` 前**自行创建配置根目录下的 `custom/hypr-migrate.lua`。使用可信的普通文件，避免使用符号链接。

请只复制需要保留的 Lua，工具不会自动提取或改写这些代码。如果转换结果已加载处理相同事件的脚本，请检查是否重复注册了事件回调。

- 文件存在时，`compare` 会将它纳入候选配置。单独执行 `validate ./out` 只检查输出目录。
- `apply` 会校验组合后的配置。受管根入口先加载版本目录中的入口，再加载扩展。以后编辑扩展无需再次执行 `apply`，下次加载配置时即可生效。
- 对于可选插件，请先判断插件是否可用，再设置其选项。即使用了 `pcall`，Hyprland 也可能因未知的插件配置项而拒绝配置。
- `rollback` 恢复上一个入口，扩展文件本身不参与备份或回滚。
- 如果旧的受管入口依赖扩展，而扩展缺失、涉及符号链接或不是普通文件，回滚会停止，当前入口与回滚记录保持不变。恢复文件后可重试。如需停用扩展，可以保留一个空的普通文件，确保旧入口仍能加载。

### 检查旧版 hyprctl 命令

单独运行 `check-hyprctl` 检查旧命令，默认扫描当前用户配置目录下的 `hypr/`。可用 `--config-home` 指定其他配置根目录。要额外检查其他组件，用 `--include` 指定文件或目录，可重复使用。相对路径以配置根目录为基准，绝对路径也须位于该目录内。

```bash
config_home="${XDG_CONFIG_HOME:-$HOME/.config}"
hypr-migrate-lua check-hyprctl
# 可选示例，仅在配置了 Waybar 时加入
hypr-migrate-lua check-hyprctl --include waybar
hypr-migrate-lua check-hyprctl --config-home "$config_home" --patch > ./hyprctl.patch
```

- 默认检查 `hypr/` 下的 `.conf` 和 `.lua`，包括 `hypridle.conf` 和内嵌 `exec`，也检查 `hypr/custom/scripts/` 中的常见脚本和带 `#!` 行的无扩展名脚本。额外指定的目录会扫描常见文本配置与脚本格式。跳过符号链接、备份目录及常见依赖目录。
- 每条结果包含文件名、行号和替换建议。这是静态检查，通过变量拼接或运行时生成的命令可能需要进一步核查。
- 用途标签区分当前配置、未启用插件、旧配置、测试样例和用途未知，并注明判断依据。通过入口和静态引用确认的是配置中已接入的调用，实际执行情况仍需另行验证。若能将当前 Hyprland 会话与扫描的配置对应起来，工具会只读查询已加载插件。无法查询或无法确认归属时，插件用途标为未知。
- `--patch` 将统一 diff 写到标准输出，把报告写到标准错误。Hypridle 支持的命令字段或 Hyprland 独立 `exec` 指令中的字面量 `hyprctl dispatch dpms off/on` 可以生成补丁。含管道、组合命令或语义不确定的项需要人工复核。补丁为空表示没有可生成补丁的项。
- 检查过程只读配置，不执行发现的命令。请先查看补丁内容。补丁非空时，可以用 `patch --dry-run -p1 -d "$config_home" < ./hyprctl.patch` 试应用。发现旧命令本身不算检查失败。

### 检查正在运行的 Hyprland 实例

使用 `hyprctl instances` 显示的签名或数字索引：

```bash
hyprctl instances
hypr-migrate-lua runtime-check --instance 1
hypr-migrate-lua runtime-check --instance 0b26d6c18f61
```

`runtime-check` 只执行只读 `hyprctl` 查询，并报告：

- 配置错误；
- 已注册快捷键和窗口数量；
- 已加载插件；
- 最后 100 行滚动日志。

单项查询失败后工具仍会继续，但只要有任何查询无法完成，最终退出状态就是失败。

这份报告只能证明 Hyprland 暴露了所观察到的状态。它不会实际按下快捷键、启动匹配应用、验证插件界面，也不能把共享用户会话进程归因到某个 compositor 实例。

### 启动嵌套验证会话

请在已经设置 `WAYLAND_DISPLAY` 和 `XDG_RUNTIME_DIR` 的 Wayland 会话中运行。命令会：

1. 将所选 `hyprland.lua` 所在目录复制到私有临时目录；
2. 在副本中注释生成的 `require("./conf.d/execs.lua")` 和 `require("./custom/execs.lua")`；
3. 如果其他启用的 Lua 文件包含无法识别的 `hyprland.start` handler，或导入这两个自启动模块，则拒绝启动；
4. 使用临时副本执行 `Hyprland --config`，并通过精确进程 ID 找到新实例；
5. 运行相同的只读检查；
6. 使用 `hyprctl --instance <signature> dispatch 'hl.dsp.exit()'` 只退出该实例，必要时仅向记录的子进程 PID 发送信号。

- 原始生成结果不会被编辑。
- 成功或失败后都会删除临时配置和日志。
- 启动失败时，错误信息会包含最后 40 行嵌套会话日志。
- `SIGINT` 和 `SIGTERM` 只会触发针对已记录子进程的清理。
- 嵌套和外层 compositor 共享用户 D-Bus 与 systemd 环境，因此嵌套模式不支持完整自启动。

嵌套模式可以验证真实 Hyprland 进程能否加载配置副本并暴露运行状态。以下效果仍需要人工测试：

- 实际快捷键动作；
- 应用特定的窗口规则效果；
- `hyprpm reload` 命令位于已禁用自启动文件中的插件；
- DRM 和 portal 集成；
- 锁屏、休眠和完整会话生命周期。

### 应用和回滚转换配置

**如需在安装前复核差异，请先运行 `compare`。** `apply` 会在写入文件前显示对比警告，随后继续安装，不等待交互确认。校验失败或触发现有保护机制时仍会停止安装。

1. `apply <out-dir>` 使用 `luac` 校验转换目录。
2. 将其复制到 `~/.config/hypr/lua/` 下以版本命名的子目录。
3. 为该目录重写生成的根相对 `require("./...")`。
4. 使用包含可选扩展的临时根入口执行 `Hyprland --verify-config`。
5. 仅在校验通过后，原子替换 `~/.config/hypr/hyprland.lua` 并更新 `~/.config/hypr/lua/state.json`。

安装后的目录结构如下：

```text
~/.config/hypr/
├── hyprland.lua
├── lua/
│   ├── 20260819T120000Z/
│   ├── backups/20260819T120000Z/
│   └── state.json
├── custom/
│   ├── scripts/
│   └── hypr-migrate.lua    # 可选，由用户维护
└── existing .conf files and directories
```

- `custom/scripts`、已有 `.conf` 文件和已经激活的版本都不会被移动或删除。
- 如果根 `hyprland.lua` 已存在，`apply` 会将其内容和权限备份到 `lua/backups/`。
- `rollback` 会恢复该备份。
- 首次安装前没有 Lua 入口时，回滚只删除工具创建的小型根 loader，并在对应备份目录保留副本。
- 支持重复执行 apply 和 rollback。

重要安全边界：

- 两个命令都不会重载、退出或重启正在运行的 Hyprland 会话。
- 变更会在下次启动 Hyprland 时生效。
- 如果受管 loader 或已记录备份被编辑，或者状态文件损坏，工具会拒绝回滚。
- 工具不会静默覆盖用户修改。

如需在已有测试目录中尝试以下命令，请为每条命令指定相同的 `--config-root <dir>`。

```bash
hypr-migrate-lua compare ./out --config-root /tmp/test-hypr
hypr-migrate-lua apply ./out --config-root /tmp/test-hypr
hypr-migrate-lua rollback --config-root /tmp/test-hypr
```

### 检查生成的配置

- 生成的 API 调用遵循当前 Hyprland Lua 配置文档。
- 插件配置会用 `hl.plugin.<name> ~= nil` 保护，因此可选插件缺失时仍可继续校验。
- 重复的 hyprbars 按钮会生成独立的 `hl.plugin.hyprbars.add_button(...)` 调用，而不是重复 Lua 表键。

窗口规则的 `size` 只有一个值时：

- 该值会被视为宽度；
- `monitor_w`/`window_w` 会转换为 `monitor_h`/`window_h`，用于推导高度；
- 原值没有坐标轴变量时使用 `window_h`；
- 规则仍保持启用，附近会生成 `TODO` 注释，转换报告中也会显示警告。

其他语义不明确的配置仍会标记为 `TODO: manual review`。

结构化规则采用与官方示例相近的混合格式：

- 简短规则保持单行；
- 带推导注释的规则展开为多行；
- 同时包含嵌套表且字段超过两个的规则展开为多行；
- 单行表示超过 100 个显示字符时，使用嵌套缩进和尾逗号展开。

### 官方参考

官方参考：[Lua 配置入口](https://wiki.hypr.land/Configuring/Start/)、[Lua 变量](https://wiki.hypr.land/Configuring/Basics/Variables/)、[手势](https://wiki.hypr.land/Configuring/Advanced-and-Cool/Gestures/)、[窗口规则](https://wiki.hypr.land/Configuring/Basics/Window-Rules/) 和 [hyprbars Lua 配置](https://github.com/hyprwm/hyprland-plugins/tree/main/hyprbars#buttons-config)。

## 指令转换适配情况

转换器采用保守策略：只有在 hyprlang 语义能够高可信地映射到当前 Lua API 时，才会标记为已支持。

| 状态 | Hyprlang 输入 | 转换行为 |
| --- | --- | --- |
| 已支持 | `source`、section 键值配置、`$name` 变量 | 生成 Lua 加载调用、配置表和可跨模块共享的全局变量。 |
| 已支持 | `env`、`exec`、`exec-once`、`exec-shutdown` | 生成环境变量、直接执行、启动和关闭事件调用。 |
| 已支持 | `monitor`、`bindo`、`bindp`、`submap` | 转换常见显示器定义、长按/绕过应用抑制快捷键和子映射。 |
| 已支持 | `workspace`、`layerrule`、`windowrule`、`windowrulev2` | 生成结构化工作区、Layer 和窗口规则。 |
| 已支持 | `gesture`、`bezier`、`animation`、`permission` | 转换这些指令中常见且已有文档依据的字段。 |
| 部分支持 | `envd` | 生成 `hl.env(...)`，并提示人工检查旧的 systemd/D-Bus 传播语义。 |
| 部分支持 | 其他 `bind*` 形式 | 转换已知 flag 和常用 dispatcher；未知 dispatcher 保留为人工复核项。 |
| 不支持 | `execr-once` | 因尚未确认等价 Lua 语义，原始输入会以 `TODO: manual review` 保留。 |

不支持或语义不确定的输入会保留在生成的注释中，并写入转换报告。应用迁移结果前应检查所有转换警告。

## 发布产物

版本标签会触发 Linux AMD64 和 ARM64 构建，每个 Release 包含压缩后的二进制文件及校验和文件。在某个版本标签实际运行前，本地交叉编译和工作流静态校验不能证明 GitHub Release 发布链路已经端到端执行成功。

## 测试

```bash
go test ./...
go test -race ./...
go test -cover ./...
```

运行单个包或单个测试：

```bash
go test ./cmd/hypr-migrate-lua
go test ./internal/converter -run TestGenerateConfigSection
```

## 开发

```bash
go run ./cmd/hypr-migrate-lua --version
gofmt -w cmd internal
```

## 许可证

本项目采用 [MIT License](LICENSE)。
