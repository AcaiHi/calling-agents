# 各家 CLI 原生參數與特性速查 (CLI Cheatsheet)

本文件整理各 Coding Agent CLI（Antigravity `agy`、Claude Code `claude`、OpenAI Codex `codex`）的原生參數、交付策略、任務治理與退出碼處理。

---

## 1. 原生參數對照表

| 功能需求 | Antigravity (`agy`) | Claude Code (`claude`) | Codex (`codex`) |
|---|---|---|---|
| 非互動執行 | `-p`, `--print "prompt"` | `-p`, `--print "prompt"` | `codex exec "prompt"` |
| 指定模型 | `--model <name>` | `--model <name>` | `-m <name>` |
| 推理強度 / Effort | `--effort <low\|medium\|high\|max>` | 依模型原生決定 | `-c model_reasoning_effort="high"` |
| 結構化 JSON 輸出 | `--output-format json` | `--output-format json` | `--json` |
| JSON Schema 強制 | `--json-schema <path>` | 需在 prompt 中提示 | `--output-schema <path>` |
| 執行逾時設定 | `--print-timeout <duration>` | 由 `call-agent -timeout` 控管 | 由 `call-agent -timeout` 控管 |
| 接續歷史工作階段 | `--conversation <id>` 或 `-c` | `--resume <id>` 或 `-c` | `codex exec resume --last` |
| 免確認執行 (Dangerous) | `--dangerously-skip-permissions` | `--dangerously-skip-permissions` | `--sandbox`（視需求指定） |

---

## 2. 接續對話 (Resume) 核心技巧

### Antigravity (`agy`)
- 原生支援 `--conversation <uuid>` 接續特定對話，或是 `-c`（`--continue`）接續該工作區最新對話。
- **工作區綁定特性**：Antigravity 的對話與工作目錄關聯。跨目錄接續時透過 `-cwd <path>` 切換至目標目錄即可。

### Claude Code (`claude`)
- **依標籤綁定專屬 Session UUID**：`adapters.json` 宣告 `"session_id_flag": "--session-id"` 後，`call-agent` 啟動新的 `claude` 任務時會自動產生 RFC 4122 v4 UUID、帶入 `--session-id <uuid>` 並存入任務註冊表 `session_id` 欄位。
- **精確斷點續跑（避免同目錄並行串台）**：執行 `call-agent resume -tag <tag>` 時，若紀錄內含 `session_id`，核心會優先轉譯為 `--resume <session_id>`（並於新紀錄延續同一個 `session_id` 支援連續多次續跑），不再誤用泛用的 `-c` 撞進同目錄另一筆並行任務。
- **顯式覆寫與舊紀錄回退**：若 `-raw-args` 已自行帶入 `--session-id`、`--resume`/`-r` 或 `-c`/`--continue`，核心不會重複注入衝突旗標，並會記錄顯式傳入的 ID；僅針對升級前無 `session_id` 的舊紀錄（或手動傳 `-c`）回退 `-c` 並於 stderr 提醒（舊任務如需精確接續，可用另行安裝的 `parsing-sessions` CLI `parse-session scan --engine claude --limit 5` 查出 UUID 後，執行 `claude -p --resume <uuid> "接續處理此問題"` 或 `call-agent -target claude -cwd "<dir>" -timeout 0 -raw-args "--resume <uuid>" -prompt "接續處理此問題"`，同目錄仍有並行任務時加 `-force`）。
- 高推理深度或大型繪圖任務建議於啟動時即指定 `-timeout 0`，避免在預設 `600` 秒門檻中斷。

### OpenAI Codex (`codex`)
- 使用 `call-agent resume -tag <tag>` 或 `-c` 時，核心會自動組裝 `codex exec resume --last`，接續該工作目錄最近一次 Codex 執行脈絡。

---

## 3. 結構化輸出與 Schema

- **`agy`**：搭配 `-json`（`--output-format json`）輸出單次 Turn 完整 JSON；另可透過 `-raw-args "--json-schema schema.json"` 強制輸出結構。
- **`claude`**：搭配 `-json` 將回應文字、Token 消耗量與耗時封裝為 JSON。
- **`codex`**：搭配 `-json`（`--json`）輸出 JSONL 事件串流。

---

## 4. 管道輸入合併、長 Prompt 交付與 Git 檢查

1. **管道輸入與 `-prompt` 自動合併**：
   當使用 `cat diff.txt | call-agent -target claude -prompt "審查這份變更"` 時，`call-agent` 會同時保留 `-prompt` 指示與 STDIN 管道本文，自動組合成完整提示詞後再進行長 Prompt 交付判斷，不再丟棄管道內容。
2. **長 Prompt 自動改道**：
   Windows 整條命令列上限約 32K 字元（經 `cmd.exe` 的 `.cmd`/`.bat` 僅 8,191 字元），因此 `call-agent` 依 `adapters.json` 的 `long_prompt` 決定交付管道：

   | target | prompt 超過 8 KB（或執行檔為 `.cmd`/`.bat`）時 |
   |---|---|
   | `claude` | 走 stdin，命令列只留 `-p` 開關 |
   | `codex` | 走 stdin，命令列帶 `-`（`codex exec -`） |
   | `agy` | 寫入專屬暫存檔，以 `--add-dir` 開放暫存目錄，`-p` 只放短讀檔指示；執行結束後自動刪除暫存目錄 |

3. **非 Git 目錄自動相容**：
   `codex exec` 在非 git 目錄會拒絕執行；工作目錄往上找不到 `.git`（含 worktree 檔案型 `.git`）時自動補 `--skip-git-repo-check`（若 `-raw-args` 已帶則不重複）。

---

## 5. 任務治理與分區註冊表 (Task Lifecycle & Active/History Partition)

`call-agent` 內建分區註冊表（預設位於系統使用者快取目錄 `os.UserCacheDir()/call-agent/runs`，可透過環境變數 `CALL_AGENT_RUNS_DIR` 直接覆寫，或以 `CALL_AGENT_HOME` 覆寫為 `$CALL_AGENT_HOME/runs/`）：

1. **活躍／歷史分區 (`active/` vs. `history/`)**：
   - 執行中任務寫入 `active/<id>.json`；工作區互斥鎖（`checkCollision`）與 `kill` 只掃描 `active/`，確保即使累積數千筆歷史紀錄，啟動檢查仍維持次毫秒級（實測 5,000 筆歷史下約 80 us/op）。
   - 任務結束後自動移至 `history/<id>.json`，Prompt 依 UTF-8 字元邊界截斷保留前 500 字摘要，並自動保留最新 200 筆歷史。
2. **工作區防撞保護 (Workspace Mutex)**：
   同一 `cwd` 預設禁止多個 Agent 同時改檔；若需刻意並行，可加上 `-force`。
3. **無鎖競爭心跳 (Race-Free Heartbeat)**：
   每 15 秒受 `sync.Mutex` 與 `sync.WaitGroup` 保護更新一次原子心跳檔，結束時先等心跳安全退出再寫入最終狀態，杜絕狀態覆寫競爭。
4. **管理子指令**：
   - `call-agent list`（或 `ps`）：檢視活躍與近期歷史任務，並自動收割已死 PID。
   - `call-agent resume -tag <tag>`：從 `active/` 與 `history/` 定位最新紀錄並一鍵續跑。
   - `call-agent kill -tag <tag> | -pid <pid> | --all`：跨平台終止行程樹（Windows 用 `taskkill /F /T`，Unix 用 process group `SIGKILL`）。
   - `call-agent prune [-keep 200] [-legacy=true]`：手動清理歷史與舊版扁平 `.runs/*.json`。

---

## 6. 退出碼與錯誤訊號處理 (Exit Codes)

- **退出碼 `0`**：正常執行完畢。（注意：`claude -p` 呼叫未安裝的 skill 時仍可能回傳 `0`，自動化腳本應同時檢查輸出文字。）
- **退出碼 `1`**：參數無效、未知目標、工作目錄不存在或外部啟動失敗。
- **退出碼 `2`**：工作區互斥鎖衝突（同 `cwd` 已有活躍任務，可加 `-force` 略過或先 `kill`）。
- **退出碼 `124`**：超過 `-timeout` 時限遭中止（預設 `600` 秒；長工時任務可調大或傳 `-timeout 0` 不限時）。
- **退出碼 `3` (`agy` 特有)**：API / 模型失敗。當配額耗盡時，`agy` 會在 `stderr` 輸出一行結構化錯誤：
  ```json
  AGY_ERROR: {"canonical_status": "RESOURCE_EXHAUSTED", "error_code": 429, "short_error": "quota exceeded", "retryable": true}
  ```
  主 Agent 讀取到此訊號後，應由上層決定退避重試、切換模型或回報使用者。
