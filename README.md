# claude-transplant-go

Copy or move local Claude Desktop Code sessions between accounts on one computer. Go 1.25+ and a filesystem supporting hard links are required.

```sh
go install github.com/ymzuiku/claude-transplant-go/cmd/claude-tg@latest
claude-tg             # English guide
claude-tg --zh        # 中文向导
claude-tg --help      # Commands and flags
claude-tg --zh --help # 中文帮助
```

Choose the source and destination, then copy or move. The interactive default **copies the last 2 days** (48 hours of activity). You can also select all eligible sessions or the latest N. Check the preview, quit Claude Desktop and CLI, and type YES to apply. At confirmation, Enter cancels, r changes the range, and b starts over. Use q to exit. Confirm your destination is authorized to access these conversations. Back up important files first.

Repeated copies skip existing copies identified by source metadata or a local receipt and a matching destination record. Later changes are not synced.

Direct commands keep their original defaults. With no filter, `--copy` selects the latest 10 and a move selects all eligible records. `claude-tg undo` reverses the most recent batch. For copies it removes unchanged sidebar entries and retains transcript files.

## 中文向导

运行 `claude-tg --zh`，依次选择来源和接收账号。按回车默认选择复制、按天数、最近 2 天（过去 48 小时）。也可以选择全部符合条件的会话或最新若干条。预览时输入 `r` 重选范围、`b` 重新开始、回车取消，只有输入 `YES` 才会执行。没有匹配时按回车退出，按 r 重选范围，若显示 5 则可直接预览最新 5 条。其他命令也支持 `--zh`，例如 `claude-tg --zh accounts`。

用 `claude-tg` 在同一台电脑的 Claude Desktop 账号之间复制或移动本地 Code 侧边栏记录。纯 Go，运行时不访问网络。参考 [Vitaliy Hayda 的 claude-transplant](https://github.com/vitaliyhayda/claude-transplant)，保留 MIT 许可。

## 安装

需要 Go 1.25+ 和支持硬链接的本地文件系统。

```sh
go install github.com/ymzuiku/claude-transplant-go/cmd/claude-tg@latest
claude-tg accounts
claude-tg
```

确保 GOBIN（默认 GOPATH/bin）在 PATH 中。Windows 自动搜索 Claude-Data、MSIX 和 Roaming 目录，macOS 使用 Application Support。多个目录时用 `--root` 指向具体的 claude-code-sessions。自定义对话路径用 `--projects` 指向 projects。

## 只复制最近的会话

先用 `claude-tg accounts` 核对编号。示例从 1 号复制到 4 号。

```sh
# 预览最新 5 条
claude-tg --from 1 --to 4 --copy --limit 5 --dry-run
# 复制最新 5 条，输入 YES 才会写入
claude-tg --from 1 --to 4 --copy --limit 5
# 复制过去 48 小时内最近 10 条
claude-tg --from 1 --to 4 --copy --days 2 --limit 10
```

- `--copy` 保留源记录，不指定范围时默认最新 10 条。指定 `--days` 后没有默认条数限制，可再加 `--limit`。去掉 `--copy` 即移动，移动不加范围时仍会选中全部合格记录。
- 按最后活动时间从新到旧排列，缺失时用创建时间。1 天为滚动 24 小时。筛选时排除无时间的记录。先在符合迁移条件的记录中选取，再跳过目标中有来源标记或能通过本地复制清单确认的副本，不自动补入更早的会话。
- 复制会生成新的 Desktop 和 CLI 会话 ID，复制本地 JSONL 及同名子目录，移除对话的 bridge-session 事件。项目工作区、外部路径和历史消息中引用的文件仍为原路径。预览只统计候选，写入时如遇损坏的对话或不支持的链接会停止。请先退出客户端，确认有足够磁盘空间。
- `claude-tg undo` 对复制只撤回未变化的目标侧边栏记录，副本对话文件和关联目录保留在本机，方便恢复。源会话始终保留。


## 使用

1. 先在目标账号的 Desktop Code 中新建一条会话，确认目录存在。完全退出 Claude Desktop 及相关 CLI、后台任务，外部备份重要数据。
2. 运行 `claude-tg accounts` 查看邮箱、组织和会话数。「当前命令行」来自 ~/.claude.json，「桌面版上次使用」来自 Desktop 的 config.json，两者可能不同。默认隐藏空目录并保留原编号，运行 `claude-tg accounts --all` 可查看完整 UUID 和路径。
3. 运行 `claude-tg --zh`，依次输入源、目标编号。检查预览，确认允许向目标账号及组织共享相关内容后输入 YES。重新打开 Desktop 查看结果。

邮箱和组织名取自本地资料及配置备份，可能过期或缺失。用 `claude-tg name 4 "工作账号"` 添加本机备注，`claude-tg name 4 -` 删除备注。备注按账号与组织组合保存在用户配置目录下的 claude-tg/labels，独立于 Claude 数据。分享终端截图前请遮住邮箱。

以下编号仅为示例。自动化时建议使用完整的账号 UUID/组织 UUID，目录增减会影响编号。

```sh
claude-tg --from 1 --to 2 --dry-run
claude-tg --from 1 --to 2
claude-tg undo
```

`--yes` 跳过确认，迁移时必须指定两端。程序不会检测或关闭运行中的进程。

## 范围和恢复

- 处理 local_UUID.json，要求 ~/.claude/projects 下存在唯一同 ID 的 JSONL。保留原会话 ID、标题、星标和归档状态，清空记录中的 bridgeSessionIds 及旧账号错误字段。移动时不会改写对话文件、附件或对话中的远端连接信息。恢复对话时请检查所用账号和权限。
- 跳过已识别的任务、分支、SSH、重复 ID、文件名冲突和不支持的源记录。无法解析的目标记录仅按文件名避让。不会合并不同版本、迁移任务注册、处理云端历史或安装菜单栏应用。
- 移动时每次写入前在会话根目录的 .claude-tg 下保存清单和原始记录。备份包含私密信息，请妥善保管。创建目标后校验两端再移除源记录。整个批次逐条执行，失败时可能只完成一部分。
- 完全退出客户端后用 `claude-tg undo` 撤销最近一批。遇到已变更记录会停止，保留备份。异常退出后先确认没有 claude-tg 进程，再移除残留的空目录 .claude-tg/lock。若在目标创建和写入 .placed 标记之间中断，撤销会保留未标记的目标副本，需人工核对。
- 本项目独立于 Anthropic，依赖 Desktop 内部文件格式。运行 `go test ./...` 可在临时目录验证迁移和撤销。
