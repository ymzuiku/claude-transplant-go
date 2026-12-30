# claude-transplant-go

用 `claude-tg` 在同一台电脑的 Claude Desktop 账号之间移动本地 Code 侧边栏记录。纯 Go，运行时不访问网络。参考 [Vitaliy Hayda 的 claude-transplant](https://github.com/vitaliyhayda/claude-transplant)，保留 MIT 许可。

## 安装

需要 Go 1.25+ 和支持硬链接的本地文件系统。

```sh
go install github.com/ymzuiku/claude-transplant-go/cmd/claude-tg@latest
claude-tg accounts
claude-tg
```

确保 GOBIN（默认 GOPATH/bin）在 PATH 中。Windows 自动搜索 Claude-Data、MSIX 和 Roaming 目录，macOS 使用 Application Support。多个目录时用 `--root` 指向具体的 claude-code-sessions。自定义对话路径用 `--projects` 指向 projects。

## 使用

1. 先在目标账号的 Desktop Code 中新建一条会话，确认目录存在。完全退出 Claude Desktop 及相关 CLI、后台任务，外部备份重要数据。
2. 运行 `claude-tg accounts` 查看账号 UUID / 组织 UUID 及记录数。标记 [CLI] 仅表示本机 ~/.claude.json 的账号信息匹配。Desktop 登录可能不同，空目录可能是无效组合。
3. 运行 `claude-tg`，依次输入源、目标编号。检查预览，确认允许向目标账号及组织共享相关内容后输入 YES。重新打开 Desktop 查看结果。

以下编号仅为示例。自动化时建议使用完整的账号 UUID/组织 UUID，目录增减会影响编号。

```sh
claude-tg --from 1 --to 2 --dry-run
claude-tg --from 1 --to 2
claude-tg undo
```

`--yes` 跳过确认，迁移时必须指定两端。程序不会检测或关闭运行中的进程。

## 范围和恢复

- 处理 local_UUID.json，要求 ~/.claude/projects 下存在唯一同 ID 的 JSONL。保留原会话 ID、标题、星标和归档状态，清空记录中的 bridgeSessionIds 及旧账号错误字段。不会改写对话文件、附件或对话中的远端连接信息。恢复对话时请检查所用账号和权限。
- 跳过已识别的任务、分支、SSH、重复 ID、文件名冲突和不支持的源记录。无法解析的目标记录仅按文件名避让。不会合并不同版本、迁移任务注册、处理云端历史或安装菜单栏应用。
- 每次写入前在会话根目录的 .claude-tg 下保存清单和原始记录。备份包含私密信息，请妥善保管。创建目标后校验两端再移除源记录。整个批次逐条执行，失败时可能只完成一部分。
- 完全退出客户端后用 `claude-tg undo` 撤销最近一批。遇到已变更记录会停止，保留备份。异常退出后先确认没有 claude-tg 进程，再移除残留的空目录 .claude-tg/lock。若在目标创建和写入 .placed 标记之间中断，撤销会保留未标记的目标副本，需人工核对。
- 本项目独立于 Anthropic，依赖 Desktop 内部文件格式。运行 `go test ./...` 可在临时目录验证迁移和撤销。
