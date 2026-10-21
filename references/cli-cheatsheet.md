# 各家 CLI 原生參數與特性速查 (CLI Cheatsheet)

本文件整理各 Coding Agent CLI（Antigravity `agy`、Claude Code `claude`、OpenAI Codex `codex`）的原生參數、特殊行為與避坑指南。

---

## 1. 原生參數對照表

| 功能需求 | Antigravity (`agy`) | Claude Code (`claude`) | Codex (`codex`) |
|---|---|---|---|
| 非互動執行 | `-p`, `--print "prompt"` | `-p`, `--print "prompt"` | `codex exec "prompt"` |
| 指定模型 | `--model <name>` | `--model <name>` | `-m <name>` |
| 推理強度 / Effort | `--effort <low\|medium\|high\|max>` | 依模型原生決定 | `-c model_reasoning_effort="high"` |
| 結構化 JSON 輸出 | `--output-format json` | `--output-format json` | `--json` |
| JSON Schema 強制 | `--json-schema <path>` | 需在 prompt 中提示 | `--schema <path>` |
| 執行逾時設定 | `--print-timeout <duration>` | 需透過外部行程控管 | `--timeout <sec>` |
| 接續歷史工作階段 | `--conversation <id>` 或 `-c` | `--resume <id>` | `codex resume <id>` |
| 免確認執行 (Dangerous) | `--dangerously-skip-permissions` | `--dangerously-skip-permissions` | `--sandbox` |

---

## 2. 接續對話 (Resume) 核心技巧

### Antigravity (`agy`)
- 原生支援 `--conversation <uuid>` 接續特定對話，或是 `-c`（`--continue`）接續該工作區最新對話。
- **工作區綁定特性**：Antigravity 的對話與目前所在工作目錄強關聯。若要在特定專案目錄接續對話，請在執行指令時搭配 `--cwd <path>` 切換目錄，或透過 `cd <dir> && agy -c -p "..."` 達成。

### Claude Code (`claude`)
- 原生支援跨目錄的全域 Session ID：
  ```bash
  claude --resume <session-id> -p "接續處理此問題"
  ```
- 當未指定 session-id 時，`claude --continue` 會自動接續目前專案最新的對話。

### OpenAI Codex (`codex`)
- 原生支援子命令 resume：
  ```bash
  codex resume <session-id> "接續指令"
  ```

---

## 3. 結構化輸出與 Schema

### agy 結構化輸出
- 配合 `--output-format json` 會輸出單次 Turn 的完整 JSON 紀錄。
- 支援 `--json-schema schema.json`，強制模型回傳符合 Schema 的合法 JSON 物件，適合腳本消費。

### claude 結構化輸出
- `--output-format json` 會將回應文字、Token 消耗量、耗時等資訊封裝在 JSON 結構中。

---

## 4. 長 Prompt 交付與 git 檢查

Windows 命令列上限約 32K 字元（經 cmd.exe 的 `.cmd`/`.bat` 只有 8191），所以 `call-agent` 依 `adapters.json` 的 `long_prompt` 決定 prompt 怎麼交給子程序：

| target | prompt 超過 8 KB（或執行檔為 `.cmd`/`.bat`）時 |
|---|---|
| `claude` | 走 stdin，命令列只留 `-p` 開關 |
| `codex` | 走 stdin，命令列帶 `-`（`codex exec -`） |
| `agy` | `agy --help` 未記載 text 模式可從 stdin 讀 prompt，因此寫成暫存檔，以 `--add-dir` 開放該暫存目錄，`-p` 只放「讀這個檔」的短指令；執行結束後刪除暫存檔 |

`codex exec` 在非 git 目錄會拒絕執行；工作目錄往上找不到 `.git` 時自動補 `--skip-git-repo-check`（`-raw-args` 已帶時不重複）。

---

## 5. 任務治理與生命週期管理 (Task Lifecycle & Mutex)

`call-agent` 內建全域註冊表（`~/.agents-hub/.runs/`），提供生產級的後台 Agent 治理能力：

1. **工作區防撞保護 (Workspace Mutex)**：
   同一 `cwd` 目錄下預設禁止多個 Agent 同時改檔。若有執行中任務，第二個發起者會被立即攔截（可帶 `--force` 強制並行）。
2. **標籤追蹤 (-tag)**：
   每次呼叫可指定 `-tag <名稱>`（未提供則自動依目錄與時間命名）。
3. **即時心跳 (Heartbeat)**：
   每 15 秒自動刷新心跳戳記，徹底解決長工時 0-byte log 無法判定死活的盲區。
4. **管理子指令**：
   - `bin/call-agent.exe list`（或 `ps`）：檢視所有任務進度。
   - `bin/call-agent.exe resume -tag <tag>`：依標籤一鍵斷點恢復，自動喚醒對話 Session 並注入接棒提示詞。
   - `bin/call-agent.exe kill -tag <tag>`：依標籤直接終結行程樹。


- **退出碼 0**：正常執行完畢。
- **退出碼 1**：參數無效、工作目錄不存在或外部終端中斷。
- **退出碼 3 (agy 特有)**：API / 模型失敗。當配額耗盡時，`agy` 會在 `stderr` 輸出一行標準錯誤：
  ```json
  AGY_ERROR: {"canonical_status": "RESOURCE_EXHAUSTED", "error_code": 429, "short_error": "quota exceeded", "retryable": true}
  ```
  主 Agent 讀取到此訊號應執行退避重試或切換模型。
