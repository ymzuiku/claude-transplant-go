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
3. Run `claude-tg` for English or `claude-tg --zh` for Chinese. Select the source and destination accounts. The CLI and Desktop account labels can differ.
4. Use **↑ ↓** to select and **Enter** to continue. Choose plain text, full copy or move, then skip existing copies or back up and overwrite. Choose a range. **← →** or typing digits changes the number of days or sessions. The defaults copy plain text for the last 2 days and skip duplicates. **Esc** goes back, **q** exits.
5. Review the direction, counts and titles. **← →** pages through the list. The initial choice lets you revise the selection. Select the action below it and press Enter to start. With no matches you can adjust the range or preview the latest five when offered. If standard input or output is redirected, the numbered fallback uses `YES` for confirmation.
6. Wait for the completed count, percentage and elapsed time. Reopen Desktop in the destination account. Completion confirms local file operations. Check the project and archive filters in Desktop to verify visibility.

### Select individual sessions

Choose **Select sessions manually** in the range menu to browse all eligible sessions, regardless of age. Use **↑ ↓** to move, **← →** to page and **Space** to toggle a session. Press **/** to search titles or project paths and **Enter** to finish searching. **Esc** clears filters. Your selections survive searches and page changes. **Tab** toggles selected sessions only. Press **Enter** to preview all selections, including hidden ones. **Esc** from preview lets you edit the selection. With redirected input, enter comma-separated session numbers.

Archived sessions are skipped before the latest-N limit, even when you choose all eligible sessions. Archived destination copies are protected from overwrite by default. Press **Space** on the range screen or pass `--include-archived` to include them. A copied archived session stays archived.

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

### Handling duplicates

| Guide option | Behavior |
| --- | --- |
| 1. Copy as plain text (default) | Keep the latest 3 turns of text in a fresh session. |
| 2. Copy full history | Retain the original conversation format, thinking blocks and companion files. |
| 3. Move | Remove the source entry after verification. The default format is clean. |

Then choose **1. Skip** (default) or **2. Back up and overwrite**. This choice applies to all three actions. Skipped sessions stay in the source account.

```sh
claude-tg --from 1 --to 4 --replace --limit 40 --dry-run
claude-tg --from 1 --to 4 --replace --limit 40
```

`--replace` implies `--copy` and defaults to clean mode. Add `--keep-think` for full history. Use the guide to move with overwrite. With no range the direct command selects the latest 10. The guide defaults to 2 days. Check both the new and overwrite counts. A limit selects the latest source sessions, not a fixed previous batch.

Only copies matching a local receipt, both accounts and the destination session IDs can be overwritten. Ambiguous copies are skipped. Before any replacement, the CLI backs up the entire selected set of previous copies (sidebar records, transcripts and companion folders) under `.claude-tg/<batch>/previous` and verifies the backups. Allow enough free space. A backup error stops the batch before placement. Destination-only messages are not merged. New copies use fresh IDs and old transcript files stay on disk. `claude-tg undo` restores the prior sidebar entries and removes unchanged new entries. Close Claude first.

New and replacement copies request **Auto** permission mode in Desktop. This does not change existing sessions, move behavior or global settings. Desktop can fall back to Manual if Auto is unavailable. [Claude Code permission modes](https://code.claude.com/docs/en/permission-modes)

### History format

**Clean is the default for both copy and move**, including the guide. By default it keeps the **last 3 turns per session**. One turn is a user message and the assistant text that follows. Use `--turns 5` to change the count. Each session has a 48,000 UTF-8 byte text budget. Earlier turns are dropped first. If the latest turn alone exceeds the budget, only the first and last messages are kept and may be shortened. This is a local size limit, not a model token count. Clean mode creates new Desktop and CLI IDs and rebuilds a text-only conversation. It retains ordinary user and assistant text, the title and project location. It excludes thinking and signatures, tools and results, attachments, companion folders and remote bridge events. A text-only transcript can still contain sensitive content. Review it before sharing. If no usable text remains the transfer stops without removing that source record.

- **Copy** keeps the original. By default, repeating the transfer skips existing copies identified by source markers or local receipts and destination records. Later edits do not sync. Changing modes does not replace earlier copies.
- **Move** removes the source sidebar entry after verification. The original record is backed up and the original transcript remains on disk. Use `undo` to restore the entry.
- **Keep thinking** with `claude-tg --keep-think` in the guide or `claude-tg --from 1 --to 4 --copy --keep-think --dry-run` for a preview. This keeps the full history format without the clean turn and byte limits. Copies retain thinking blocks and companion files and clear bridge routing. Moves reuse the original transcript and IDs. Project files and external paths remain shared in both modes.

Retaining thinking does not grant access to another organization's reasoning. Claude may reject or ignore it. Neither mode guarantees that Desktop will display a session or that Remote Control will show earlier messages. See [Anthropic's preserved thinking documentation](https://platform.claude.com/docs/en/build-with-claude/preserved-thinking).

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
3. 运行 `claude-tg --zh` 打开中文向导，或用 `claude-tg` 打开英文向导。用方向键选择来源和接收账号。「当前命令行」与「桌面版上次使用」可能不同。
4. 用 **↑ ↓** 选择，**Enter** 继续。先选普通文本复制、完整复制或移动，再选跳过或备份后覆盖。选择范围时，用 **← →** 调整天数或条数，也可直接输入数字。默认复制最近 2 天的普通文本并跳过已有副本。**Esc** 返回上一步，**q** 退出。
5. 核对方向、数量和标题，用 **← →** 翻页。默认返回修改选择，按 **↓** 选中执行项，再按 **Enter** 才会开始。没有匹配时可以改范围，也可在出现提示时直接预览最新 5 条。输入或输出被重定向时，程序改用编号提示，输入 `YES` 才会执行。
6. 进度条显示完成条数、百分比和耗时。完成后重新打开桌面版，登录接收账号。进度达到 100% 表示本地文件操作完成，还需在桌面版核对项目分组、归档状态和筛选条件。

### 手动多选

在范围菜单选 **手动多选**，可以从全部符合条件的会话里挑选，不受天数或条数限制。用 **↑ ↓** 移动，**← →** 翻页，**空格** 勾选或取消。按 **/** 搜索标题或项目路径，按 **Enter** 完成搜索。**Esc** 清除筛选。搜索和翻页会保留勾选，**Tab** 切换「仅看已选」。按 **Enter** 预览全部已选会话，包括搜索结果之外的勾选项。预览时按 **Esc** 可返回修改。输入重定向时，用逗号分隔多个会话编号。

默认跳过已归档的会话，选「全部」也会跳过，归档会话不占最新 N 条的名额。默认也不会覆盖目标账号里已归档的副本。如需包含归档，在范围菜单按 **空格** 切换，或添加 `--include-archived`。归档会话复制后仍处于归档状态。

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

### 如何处理重复会话

| 向导选项 | 行为 |
| --- | --- |
| 1. 复制并且清理成普通文本（默认） | 生成新会话，默认只保留最近 3 轮文字。 |
| 2. 复制 | 保留完整历史格式、推理块和关联文件。 |
| 3. 移动 | 校验成功后移除来源记录，默认使用 clean 格式。 |

接着选择 **1. 跳过**（默认）或 **2. 备份后覆盖**。三种操作都支持这两种处理方式。移动时，跳过的会话仍保留在来源账号。

```sh
claude-tg --zh --from 1 --to 4 --replace --limit 40 --dry-run
claude-tg --zh --from 1 --to 4 --replace --limit 40
```

`--replace` 默认使用 clean 复制，可加 `--keep-think` 保留完整历史。如需移动并覆盖，请使用交互向导。命令行不指定范围时选最新 10 条，向导仍默认最近 2 天。请核对预览中的新增和覆盖数量。`--limit 40` 按当前来源账号的活动时间选最新 40 条，不锁定某个历史批次。

只有本机复制清单、来源和接收账号、目标会话 ID 都能对应的旧副本才会被覆盖，无法核实的副本会跳过。程序先把本批待覆盖的旧记录、对话文件和关联目录全部备份到 `.claude-tg/<批次>/previous` 并校验，再开始写入。请预留备份空间。备份失败会停止本批操作。目标端新增消息不会合并进新副本。新副本使用独立 ID，旧对话文件仍留在本机。退出 Claude 后可用 `claude-tg --zh undo` 恢复旧侧边栏记录，并移除未变化的新记录。

新建或覆盖生成的副本默认请求 **Auto** 权限模式。不会批量改写已有会话，也不改变移动行为或全局设置。如果 Auto 不可用，客户端可能回退到 Manual。详见 [Claude Code 权限模式](https://code.claude.com/docs/en/permission-modes)。

### 历史记录格式

**复制和移动默认都使用 clean 模式**，向导与直接命令一致。默认每条会话仅保留**最近 3 轮**。一轮包括一条用户提问及后续助手文字。可用 `--turns 5` 改成 5 轮。每条会话正文最多 48,000 个 UTF-8 字节，优先舍弃较早的整轮。最后一轮单独超限时，仅保留首尾消息并按需截短。字节数与模型 token 数不同。工具生成新的桌面版和 CLI 会话 ID，用普通用户消息和助手回复中的文字重建对话，保留标题与项目位置。推理块、签名、工具调用和结果、附件、关联目录和远程连接事件不会进入新会话。普通文字可能包含敏感信息，跨账号分享前请核对。若没有可用文字，工具会停止并保留该条源记录。

- **复制**保留原会话。默认根据来源标记或本机清单与目标记录的匹配结果去重，后续消息不会自动同步。切换模式不会替换之前的副本。
- **移动**在校验成功后移除来源账号的侧边栏记录。工具会备份原记录，原始对话文件仍在本机，可通过 `undo` 恢复原入口。
- **保留推理块**可运行 `claude-tg --zh --keep-think` 进入向导，或运行 `claude-tg --zh --from 1 --to 4 --copy --keep-think --dry-run` 预览。此模式沿用完整历史格式，不受 clean 轮数与字节限制，复制时保留推理块与关联文件，清除远程连接信息。移动时沿用原对话文件和 ID。两种模式都共用项目文件和外部路径。

保留推理块不代表另一组织有权复用它们。Claude 可能忽略这些内容或拒绝请求。两种模式都无法保证桌面版一定显示会话或 Remote Control 同步旧消息。详见 [Anthropic 的推理保留说明](https://platform.claude.com/docs/en/build-with-claude/preserved-thinking)。

- **筛选**按最后活动时间排序，缺失时使用创建时间。一天按 24 小时计算。按时间或条数筛选时会排除没有时间的记录。先限制条数再跳过已有副本，因此实际复制数可能更少。

### 常见问题与恢复

- **看不到副本**。先完全退出再重开桌面版，核对接收账号、组织、项目分组、归档状态和筛选条件。账号标签来自本地缓存，可能过期。建议核实后再决定是否重复操作。
- **找不到目录**。工具会检查 Windows 的 Claude-Data、MSIX、Roaming 路径和 macOS 的 Application Support。可用 `--root "路径"` 指定实际的 `claude-code-sessions` 目录，用 `--projects "路径"` 指定对话目录，默认是 `~/.claude/projects`。
- **记录被跳过**。本地记录需对应唯一的 JSONL 文件。工具会跳过识别出的任务、分支、SSH 会话、文件名或 ID 冲突、对话文件缺失及不支持的格式。无法解析的目标记录仅按文件名检查冲突。
- **操作中断**。每批逐条执行，可能已完成一部分。完全退出 Claude 后运行 `claude-tg --zh undo` 撤销最近一批，遇到记录变更时会停止。撤销复制只移除未变化的侧边栏记录，保留副本对话文件。若异常退出后残留空的 `.claude-tg/lock` 目录，先确认没有迁移进程再移除。若目标写入后尚未来得及创建 `.placed` 标记，需人工核对。
- **隐私与兼容性**。会话根目录中的 `.claude-tg` 备份包含私密信息，请妥善保管。工具在本机运行，不迁移云端历史或定时任务。项目独立于 Anthropic，依赖桌面版内部文件格式。

---

Inspired by / 参考 [Vitaliy Hayda’s claude-transplant](https://github.com/vitaliyhayda/claude-transplant) · [MIT License](LICENSE)
