# claude-transplant-go

[English](#english) · [简体中文](#简体中文)

Copy or move local Claude Desktop **Code** sessions between accounts on the same computer.

在同一台电脑的不同账号之间复制或移动 Claude 桌面版 **Code** 会话。

## English

[Install](#install) · [Interactive guide](#interactive-guide) · [Commands](#commands) · [Recovery](#recovery)

### Install

Install [Go 1.25 or later](https://go.dev/dl/). Use a local filesystem with hard-link support. Run the following in PowerShell or a terminal to install or update the CLI.

```sh
go install github.com/ymzuiku/claude-transplant-go/cmd/claude-tg@latest
claude-tg --version
claude-tg --help
```

If the command is missing, run `go env GOBIN GOPATH`. Add the first path to your user PATH. If GOBIN is empty, add the `bin` directory under GOPATH. Reopen the terminal. Typical locations are `%USERPROFILE%\go\bin` on Windows and `$HOME/go/bin` on macOS.

To build from source instead, run these commands in a new checkout.

```sh
git clone https://github.com/ymzuiku/claude-transplant-go.git
cd claude-transplant-go
go test ./...
go install ./cmd/claude-tg
```

### Interactive guide

1. Open Code in each account and create a session in the destination so its folder is recognizable. Back up important data. Verify that the destination account and organization may access the conversations.
2. Finish active work and **fully quit Claude Desktop and the CLI** before previewing. On Windows, check the system tray. Closing a window can leave the app running.
3. Run `claude-tg` for English or `claude-tg --zh` for Chinese. Choose the source and destination by number. The CLI and Desktop account labels can differ.
4. Press Enter at the action, range and day prompts to **copy the last 2 days** (48 hours). You can also move sessions, choose all eligible sessions or select the latest N.
5. Review the direction, count and sample titles. Enter `YES` to apply. Enter alone cancels, `r` changes the range, `b` restarts and `q` exits. If nothing matches, press `5` when offered to preview the latest five.
6. Wait for the completed count, percentage and elapsed time. Reopen Desktop in the destination account. Completion confirms local file operations. Check the project and archive filters in Desktop to verify visibility.

### Commands

Account numbers below are examples. Check them before every transfer. Empty folders are hidden by default and numbering can change. For scripts use the full account/organization UUID pair shown by `accounts --all`.

```sh
claude-tg accounts
claude-tg accounts --all
claude-tg name 4 "Work"
claude-tg name 4 -
```

Preview a copy from account 1 to 4, then run it with confirmation.

```sh
claude-tg --from 1 --to 4 --copy --days 2 --dry-run
claude-tg --from 1 --to 4 --copy --days 2
```

| Goal | Command |
| --- | --- |
| Copy the latest 5 | `claude-tg --from 1 --to 4 --copy --limit 5` |
| Copy up to 10 from the past 48 hours | `claude-tg --from 1 --to 4 --copy --days 2 --limit 10` |
| Preview moving the latest 5 | `claude-tg move --from 1 --to 4 --limit 5 --dry-run` |
| Undo the latest batch | `claude-tg undo` |

**Direct commands have different defaults.** With no range, `--copy` selects the latest 10. Omitting `--copy` moves records, and a move without filters selects **all eligible sessions**. Use the guide to copy all. `--yes` skips confirmation and requires both endpoints for transfers.

- **Copy** creates new Desktop and CLI IDs, copies the JSONL transcript and its companion folder, and keeps the original. Project files and external paths are still shared. Repeated copies skip matches found by source markers or local receipts plus a matching destination record. Later edits do not sync.
- **Move** keeps the original IDs and transcript. It backs up the source sidebar record and removes it after verifying the destination.
- **Filters** use last activity, falling back to creation time. One day means 24 hours. Records without dates are excluded from time and count filters. Duplicate copies are skipped after applying the limit, so the result can be smaller than requested.

### Recovery

- **Missing sessions** — Fully quit and reopen Desktop. Check the destination organization, project, archive status and filters. Account labels use local metadata and can be stale. If a copy is missing, check these before repeating the transfer.
- **Paths** — The CLI looks for Windows Claude-Data, MSIX and Roaming folders or macOS Application Support. Use `--root "PATH"` for the actual `claude-code-sessions` folder and `--projects "PATH"` for the transcript directory (default `~/.claude/projects`).
- **Skipped sessions** — A supported local record needs one matching JSONL. Recognized task, fork and SSH records, conflicting names or IDs, missing transcripts and unsupported formats can be skipped. Unreadable destination records are checked by filename only.
- **Interrupted batch** — Operations run one session at a time. Close Claude and run `claude-tg undo` to reverse the most recent batch. It stops on changed records. Undoing a copy removes unchanged sidebar entries and keeps copied transcript files. If a crash leaves an empty `.claude-tg/lock`, verify that no transfer is running before removing it. Inspect any target created before its `.placed` marker manually.
- **Privacy** — Keep the `.claude-tg` backup folder under the sessions root private. The CLI works locally and does not migrate cloud history or scheduled tasks. This independent tool relies on Desktop's internal file formats.

## 简体中文

[安装](#安装) · [交互向导](#交互向导) · [常用命令](#常用命令) · [常见问题与恢复](#常见问题与恢复)

### 安装

先安装 [Go 1.25 或更高版本](https://go.dev/dl/)，使用支持硬链接的本地文件系统。在 PowerShell 或终端中执行以下命令即可安装或更新。

```sh
go install github.com/ymzuiku/claude-transplant-go/cmd/claude-tg@latest
claude-tg --version
claude-tg --zh --help
```

如果系统找不到命令，运行 `go env GOBIN GOPATH`。将 GOBIN 加入用户的 PATH。若 GOBIN 为空，加入 GOPATH 下的 `bin` 目录，然后重新打开终端。Windows 常用路径为 `%USERPROFILE%\go\bin`，macOS 为 `$HOME/go/bin`。

也可以从源码安装。

```sh
git clone https://github.com/ymzuiku/claude-transplant-go.git
cd claude-transplant-go
go test ./...
go install ./cmd/claude-tg
```

### 交互向导

1. 分别登录两个账号，在接收账号的 Code 中新建一条会话，方便识别目标目录。先备份重要数据，确认接收账号和组织有权访问这些对话。
2. 等待任务结束，**在预览前完全退出 Claude 桌面版和命令行**。Windows 用户请检查系统托盘，关闭窗口后程序可能仍在后台运行。
3. 运行 `claude-tg --zh` 打开中文向导，或用 `claude-tg` 打开英文向导。按编号选择来源和接收账号。「当前命令行」与「桌面版上次使用」可能不同。
4. 在操作、范围、天数三处按回车，默认**复制最近 2 天**（过去 48 小时）的会话。也可选择移动、全部符合条件的会话或最新若干条。
5. 核对方向、数量和预览标题。输入 `YES` 执行，直接回车取消，`r` 重选范围，`b` 重新开始，`q` 退出。若未匹配到会话，可在出现提示时按 `5` 预览最新 5 条。
6. 进度条显示完成条数、百分比和耗时。完成后重新打开桌面版，登录接收账号。进度达到 100% 表示本地文件操作完成，还需在桌面版核对项目分组、归档状态和筛选条件。

### 常用命令

下面的账号编号仅为示例，执行前请核对。默认隐藏空目录，目录增减可能影响编号。自动化脚本建议使用 `accounts --all` 显示的完整账号/组织 UUID 组合。

```sh
claude-tg --zh accounts
claude-tg --zh accounts --all
claude-tg --zh name 4 "工作账号"
claude-tg --zh name 4 -
```

从 1 号复制到 4 号。第一行只预览，第二行确认后执行。

```sh
claude-tg --zh --from 1 --to 4 --copy --days 2 --dry-run
claude-tg --zh --from 1 --to 4 --copy --days 2
```

| 用途 | 命令 |
| --- | --- |
| 复制最新 5 条 | `claude-tg --zh --from 1 --to 4 --copy --limit 5` |
| 复制最近 48 小时内最新的 10 条 | `claude-tg --zh --from 1 --to 4 --copy --days 2 --limit 10` |
| 预览移动最新 5 条 | `claude-tg --zh move --from 1 --to 4 --limit 5 --dry-run` |
| 撤销最近一批操作 | `claude-tg --zh undo` |

**直接执行命令时，默认范围与向导不同。** 单独使用 `--copy` 默认复制最新 10 条。省略 `--copy` 会执行移动，未加筛选时会移动**全部符合条件的会话**。要复制全部，请在向导中选「复制」和「全部」。`--yes` 跳过确认，迁移时必须明确指定来源和接收账号。

- **复制**会生成新的桌面版和 CLI 会话 ID，复制 JSONL 对话文件及同名关联目录，保留源记录。两个会话仍共用项目文件和外部路径。工具根据来源标记，或本地清单与目标记录的匹配结果跳过已有副本。后续聊天不会自动同步。
- **移动**保留会话 ID 和原对话文件。工具会备份源侧边栏记录，校验目标后再移除源记录。
- **筛选**按最后活动时间排序，缺失时使用创建时间。一天按 24 小时计算。按时间或条数筛选时会排除没有时间的记录。先限制条数再跳过已有副本，因此实际复制数可能更少。

### 常见问题与恢复

- **看不到副本**。先完全退出再重开桌面版，核对接收账号、组织、项目分组、归档状态和筛选条件。账号标签来自本地缓存，可能过期。建议核实后再决定是否重复操作。
- **找不到目录**。工具会检查 Windows 的 Claude-Data、MSIX、Roaming 路径和 macOS 的 Application Support。可用 `--root "路径"` 指定实际的 `claude-code-sessions` 目录，用 `--projects "路径"` 指定对话目录，默认是 `~/.claude/projects`。
- **记录被跳过**。本地记录需对应唯一的 JSONL 文件。工具会跳过识别出的任务、分支、SSH 会话、文件名或 ID 冲突、对话文件缺失及不支持的格式。无法解析的目标记录仅按文件名检查冲突。
- **操作中断**。每批逐条执行，可能已完成一部分。完全退出 Claude 后运行 `claude-tg --zh undo` 撤销最近一批，遇到记录变更时会停止。撤销复制只移除未变化的侧边栏记录，保留副本对话文件。若异常退出后残留空的 `.claude-tg/lock` 目录，先确认没有迁移进程再移除。若目标写入后尚未来得及创建 `.placed` 标记，需人工核对。
- **隐私与兼容性**。会话根目录中的 `.claude-tg` 备份包含私密信息，请妥善保管。工具在本机运行，不迁移云端历史或定时任务。项目独立于 Anthropic，依赖桌面版内部文件格式。

---

Inspired by / 参考 [Vitaliy Hayda’s claude-transplant](https://github.com/vitaliyhayda/claude-transplant) · [MIT License](LICENSE)
