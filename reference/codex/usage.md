# 用法（codex exec）

選項來自 `codex exec --help`、`codex exec resume --help`、`codex exec review --help`。

## 基本語法

```
codex exec "指示"
codex exec -s read-only -C <目錄> "指示"
codex exec resume --last "後續指示"
codex exec review --uncommitted
```

## 選項

| 功能 | 選項 |
|---|---|
| stdin 輸入 | `-` 或管線；與 PROMPT 並用時，stdin 會附加為 `<stdin>` 區塊 |
| 只存最後回覆 | `-o, --output-last-message <FILE>` |
| JSONL 事件 | `--json` |
| 結構化輸出 | `--output-schema <FILE>` |
| 模型 | `-m, --model` |
| 覆寫設定 | `-c key=value`（例如 `-c model_reasoning_effort=low`） |
| 設定檔 profile | `-p, --profile <name>` |
| sandbox | `-s read-only\|workspace-write\|danger-full-access` |
| 工作目錄 | `-C, --cd <DIR>`、`--add-dir <DIR>` |
| 圖片 | `-i, --image <FILE>...` |
| 獨立 worktree | `--worktree` |
| 不持久化 | `--ephemeral` |
| 非 Git 目錄 | `--skip-git-repo-check` |
| 忽略設定 | `--ignore-user-config`、`--ignore-rules` |
| 高風險 | `--dangerously-bypass-approvals-and-sandbox`、`--dangerously-bypass-hook-trust` |

## 子指令

| 子指令 | 用途 | 重要選項 |
|---|---|---|
| `resume [SESSION_ID] [PROMPT]` | 接續 session | `--last`、`--all`（關閉目前目錄過濾） |
| `fork` | 從既有 session 分支 | 同 resume |
| `review [PROMPT]` | 審查儲存庫 | `--uncommitted`、`--base <BRANCH>`、`--commit <SHA>`、`--title` |

## 模型

- 未指定模型時，使用 `~/.codex/config.toml` 的預設值。
- 以 ChatGPT 帳號登入時，`luna6` 與不存在的模型名稱都會被拒絕（見 errors.md 第 8 項）。

## 適用範圍

- 與 Claude 的分析交叉比對：第二意見、診斷。
- 對目前儲存庫做程式碼審查（`codex exec review`）。
- 腳本中的單次任務，用 `-o` 或 `--json` 取得結果。
- 範圍明確的修改任務，優先用 read-only 或 workspace-write。

## 風險

- workspace-write、danger-full-access 會改檔或執行指令；workspace-write 也不代表所有指令都能成功。
- prompt 會送到 OpenAI；含機密時先提醒使用者。
- sandbox 與核准政策是兩件事；`exec` 是非互動式，執行中無法等人批准權限。
