# Changelog

All notable changes to Nova Run will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.19] - 2026-12-04

### Added
- `nova upgrade` 下载并校验正式 CLI 制品。
- `nova token create` 输出可分享的 `nova token load` 命令，接收方可导入项目凭据。
- 状态表显示运行版本和实际监听端口。远端 HOST 显示项目配置的业务域名。

## [0.2.18] - 2026-12-04

### Added
- Nova Agent 支持按项目签发、列出和撤销具名部署令牌，操作使用现有运维令牌。
- 令牌只在签发时交付明文，既有项目令牌显示为 `legacy`。撤销对后续请求立即生效。


## [0.2.17] - 2026-11-24

### Changed
- 纠正产品职责说明：Nova 只提供不透明的 Build 命令通道、Artifact 交付和部署生命周期，不拥有或解释任何外部构建系统、Runtime、版本组合或制品内部身份。

## [0.2.16] - 2026-11-24

### Changed
- 文档明确同一项目可以通过两个独立 selector 交付 standalone Service Artifact 与静态 Artifact；具体构建命令和制品语义完全属于项目选择的外部构建系统。

## [0.2.15] - 2026-11-24

### Added
- Service 可声明通用 `platform: linux-x64`，Nova Agent 在替换当前健康版本前拒绝目标平台不匹配的 standalone 制品。
- 文档明确同一项目可用独立 selector 分别发布静态 Web Artifact 和 standalone API Service Artifact，Nova 不解析外部产品清单。

## [0.2.14] - 2026-11-17

### Changed
- Service 部署只有在生产进程连续稳定运行后才提交版本；立即退出或进入 systemd 自动重试会停止重试并返回失败，修复运行环境后可重新部署同一版本。

## [0.2.13] - 2026-11-17

### Changed
- 恢复机器级 Nova Agent 目标：客户端默认复用 `~/.nova/client.env` 中的 Endpoint 与访问令牌，新项目不再要求重复绑定。
- 远端操作恢复使用 `/v1/apps/...` 与 `/etc/nova/token`；`nova.yaml` 的项目身份不再参与连接凭据选择。

## [0.2.12] - 2026-11-17

### Changed
- Init 与 Doctor 明确利用 Nova supervisor 的端口发现能力，不再为本地监督写入固定端口、地址或其他产品的私有宿主控制。
- Doctor 区分单纯转调公开开发命令的冗余包装器与同时建立应用状态、凭据或身份的必要包装器，避免把后者误删并暴露缺失的公开开发入口。

## [0.2.11] - 2026-11-16

### Changed
- Init 与 Doctor 依据公开命令的阶段所有权区分构建、开发和生产入口，拒绝泄漏内部编译或二次打包步骤。
- Plugin 以通用不透明命令边界描述外部产品，不再点名或暗示与特定产品存在适配关系。

## [0.2.10] - 2026-11-16

### Changed
- 目录型 Service Artifact 由 Nova 在部署时通用包装到独立 `artifact/` 工作目录，项目不再需要为 Nova 元数据暴露第二条打包命令。
- 明确 EV 等外部产品的构建和生产启动命令仍由产品自身拥有；Nova 只执行公开命令并保持不可变 Artifact 闭包。

## [0.2.9] - 2026-11-16

### Changed
- Plugin 与 Skill 使用和 EV 一致的命名空间：Codex 通过 `$nova:init`、`$nova:doctor` 调用，Claude Code 通过 `/nova:init`、`/nova:doctor` 调用。

### Fixed
- 修复 supervisor 强制停止测试的启动竞态，等待测试进程安装 TERM trap 后再验证 grace period，避免 Release CI 偶发失败。

## [0.2.8] - 2026-11-16

### Added
- 新增可由 Codex 与 Claude Code 安装的 Nova Run Plugin，并从同一份 `skills/` 分发项目初始化与诊断能力。
- 新增独立、平台无关的 Plugin Release 归档及清单、Skill 和版本一致性验证。

### Changed
- Release 在上传前运行完整测试，并要求发布 tag、`VERSION`、Plugin 清单与 Skill 版本一致。
- 项目初始化与诊断边界写入产品 Skill：初始化只建立项目配置与按需本地凭证绑定；Doctor 默认只读，任何本地修复都需逐项明确授权，且不会隐式部署或变更云资源。

## [0.2.7] - 2026-10-12

### Added
- 新增 Windows amd64/arm64 客户端 Release 产物及 PowerShell 安装脚本；支持配置、部署、日志和远端生命周期操作。
- 新增项目级远端授权：`nova auth set <project>` 为单个项目创建或覆盖唯一凭证，旧凭证立即失效。
- 新增 `/v2/projects/{project}/apps/...` API，使应用列表、部署、日志与远端生命周期操作绑定到项目作用域。

### Changed
- Windows 构建命令通过 `cmd.exe` 执行；依赖 Unix 进程组的本地 supervisor 在 Windows 上会明确提示仅支持远端操作。
- `nova.yaml` 的远端操作要求声明 `project` 项目名称。
- `nova init` 按项目名称把 Endpoint 和 token 保存到系统用户配置目录，不再复用全局客户端凭证。
- Agent 安装改用 `/etc/nova/auth/projects` 项目授权目录，不再生成机器级客户端 token。

## [0.2.6] - 2026-08-26

### Removed
- 删除语义重复的 `nova list` 命令及客户端方法；应用及运行状态统一通过本地 `nova status` 或远端 `nova status -r` 查看。
- 未知命令会在 bootstrap 前直接显示帮助并退出，不再触发配置初始化或 Agent 访问。

## [0.2.5] - 2026-08-26

### Added
- 常用参数增加短写：`-v` 对应 `--version`、`-r` 对应 `--remote`，安装器的 `-f` 对应 `--force`。
- `nova logs` 增加 `--follow`，与现有 `-f` 等价；`-h` 与 `--help` 继续作为帮助参数。

## [0.2.4] - 2026-08-26

### Added
- 新增 `nova version` 和 `nova --version`，Release 构建会把发布 tag 注入二进制。

### Changed
- `install-cli.sh` 在下载二进制前先比较本地与目标版本；版本一致时不再请求 Release 二进制。
- latest 安装只先读取 GitHub Release 版本元数据；`NOVA_VERSION=v...` 直接与指定版本比较，`--force` 跳过比较并强制下载。

## [0.2.3] - 2026-08-26

### Changed
- `install-cli.sh` 下载后会与目标位置现有的可执行文件进行比较；内容相同时提示已是最新版本并退出，不再重复覆盖。
- 安装脚本新增 `--force`，用于即使内容相同也强制重新安装；未知参数会直接报错。

## [0.2.2] - 2026-08-26

### Changed
- `deploy`、`start`、`stop`、`restart`、`run`、`status` 和 `logs` 未指定应用时，统一默认操作 `nova.yaml` 中的全部应用；显式指定应用时仍只操作该应用。
- `nova logs -f` 必须显式指定单个应用，避免隐式跟随多应用日志。

### Removed
- 删除 `nova remove` CLI 及对应客户端方法，应用移除不再作为 Nova Run 的命令能力提供。

## [0.2.1] - 2026-08-26

### Changed
- 本地与远端 `nova status [app|all]` 改为对齐表格，移除配置路径、完整时间戳、空退出码和 sub-state 等干扰信息。
- 本地运行中应用显示实际监听的 TCP 端口；多个端口会排序、去重，无法发现端口时显示 `-`。
- 状态增加 Kubernetes 风格的 `AGE` 列，按本次启动时间显示秒、分、小时或天；错误退出码合并为 `error(<code>)`。
- 远端状态保留 `VERSION` 列；当前 Agent 不提供端口信息，因此远端 `PORT` 显示 `-`。

## [0.2.0] - 2026-08-26

### Added
- 为每个本地应用增加独立的按需 supervisor；没有应用运行时，不保留全局 Nova daemon。
- `nova status [app|all]` 默认读取本地 supervisor 的可信运行状态，`status --remote` 保留 Nova Agent 状态查询。
- 本地运行状态、退出码和日志保存在用户缓存目录；`start` 返回时会输出对应的 `output.log` 路径。
- 使用独占锁、Unix socket、随机 nonce 和原子状态文件确认进程所有权，不根据 PID 文件单独发送信号。

### Changed
- **破坏性变更：** 本地 `start` 必须是持续运行的前台命令；Nova 会将它置于独立进程组并在后台监管。
- **破坏性变更：** 本地 `stop:` 配置已移除；`nova stop` 由 supervisor 依次发送 TERM，并在三秒后升级为 KILL。
- `nova restart` 与 `nova run` 仍完全等价：先停止全部选中应用，再按 YAML 声明顺序启动全部应用。
- 本地 start/stop/restart/run/status 都不读取 Agent Endpoint 或 Token；远端生命周期与状态操作必须显式增加 `--remote`。
- 应用自然退出后 supervisor 会保存最终状态并退出，不执行自动重启。

### Removed
- 删除 v0.1.14 的同步 `internal/localcommand` 执行器和项目自定义本地 stop 命令。

## [0.1.14] - 2026-08-25

### Added
- 在 `nova.yaml` 顶层及 `apps.<selector>` 中支持无状态的本地 `start`、`stop` 生命周期命令。
- 生命周期命令支持 `--remote`，显式选择原有 Nova Agent 操作。
- 修复 `nova-agent` API 路由层编译错误，补齐 `RenderJSON`/`RenderJSONError` 使用方式。
- 修正 `api.go` 中应用列表目录读取逻辑，避免 `[]DirEntry` 与 `[]string` 类型冲突。
- 规范 `internal/deploy/replace.go` 中 `EnsureRunBinary` 的导入与调用。
- 增加 `nova-agent` Linux 交付流程（可直接由本机交付至服务端）与本次上线执行记录。

### Changed
- **破坏性变更：** `nova start`、`nova stop` 和 `nova restart` 默认执行本地配置；控制远端服务必须增加 `--remote`。
- **破坏性变更：** `nova run` 现在与 `nova restart` 等价，固定执行 `stop` 后执行 `start`；旧的 `run: <command>` 配置不再支持。
- Nova 不再监督本地进程或保存生命周期状态。需要后台运行时，项目自己的 `start` 命令必须完成后台化并返回。
- `nova` 安装建议增加无 sudo 场景下的本地用户目录安装方案（用于开发机快速验证）。

### Removed
- 删除本地前台进程 supervisor、进程组清理和自动等待行为。

### Fixed
- 修复 `nova-agent` 在服务器 `<your-domain>` 首次启动报 `status=203/EXEC` 的架构不匹配问题：补充 Linux 目标编译产物。
- 修复并完成远端 `systemd` 服务上线（`nova-agent.service`）后 healthcheck 可用。

---

## 版本号说明

- **[Unreleased]** - 即将发布的变更
- **[1.0.0]** - 第一个稳定版本（待发布）

### 变更类型

- **Added** - 新增功能
- **Changed** - 功能变更
- **Deprecated** - 即将废弃的功能
- **Removed** - 已移除的功能
- **Fixed** - Bug 修复
- **Security** - 安全性修复
