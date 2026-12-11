---
name: calling-agents
description: 以非互動模式呼叫其他 Coding Agent CLI，包含 Antigravity (agy -p)、Claude Code (claude -p) 與 OpenAI Codex (codex exec)。用於獨立第二意見、程式碼交叉審查、對抗式測試產生、成本分流或跨目錄接續工作。當使用者提到「問問 claude」「叫 codex 看看」「問 agy」「呼叫代理人」「calling-agents」「第二意見」「第二視角」「透過 -p 跑」時載入。授權規則：使用者主動指示調用時直接執行；僅在 Agent 自行主動提議尋求第二意見時須先取得使用者明確同意。邊界：檔案事件喚醒用 waking-agents；互動式終端機 Remote Control 用 using-rc。
---

# Calling Agents (Go Core & Declarative Adapters)

採用 Unix 哲學設計：**「Do one thing and do it well」**。原生 Go 1.24 核心執行檔（零依賴、毫秒級啟動、跨 Windows / macOS / Linux）負責參數轉譯、管道與長 Prompt 交付、工作區互斥鎖、心跳追蹤與逾時控管；各 CLI 旗標與特性拆至 `references/`，協作模式拆至 `examples/`。

## 執行檔位置（勿用相對路徑 `bin/call-agent.exe`）

代理人工作目錄通常在專案根目錄而非本技能目錄，請一律以完整路徑呼叫：
- **PowerShell (Windows)**：`$EXE = "$HOME\.agents-hub\skills\calling-agents\bin\call-agent.exe"`（若未安裝 `.agents-hub`，改用 `"$HOME\.claude\skills\calling-agents\bin\call-agent.exe"`）
- **Bash / macOS / Linux**：`EXE="$HOME/.claude/skills/calling-agents/bin/call-agent"`（Git Bash on Windows 為 `call-agent.exe`）

若本機尚無編譯檔，於本技能 `src/` 目錄執行 `go build -ldflags "-s -w" -o ../bin/call-agent.exe .`（Unix 為 `../bin/call-agent`）。

---

## 執行授權規則 (Permission Rules)

1. **使用者主動指定（直接執行）**：只要使用者明確指示調用（例如「問問 claude」、「叫 codex 看看」、「問 agy」、「透過 -p 跑」、「用 calling-agents」），**即視為已授權，嚴禁反覆詢問二次確認，直接執行並回報結果**。
2. **Agent 主動提議（須先同意）**：唯有在 Agent 察覺盲點而**自行主動提議**尋求外部第二意見時，才須先說明目標 Agent、模型、工作目錄與 Prompt 摘要，取得使用者明確同意後再執行。
3. 查詢狀態或說明（`list`、`--version`、`--help`）不呼叫外部模型，無需詢問。

---

## 常用旗標與子指令速查（無需額外執行 `-h`）

| 旗標 / 子指令 | 預設值 | 說明 |
|---|---|---|
| `-target <agy\|claude\|codex>` | （必填） | 目標 Coding Agent CLI |
| `-prompt "<text>"` | （選填） | 提示詞；若同時有管道 STDIN，會自動將 `-prompt` 與管道內容合併送出 |
| `-tag "<name>"` | 自動命名 | 任務標籤，供 `list`、`resume`、`kill` 追蹤 |
| `-model "<name>"` | CLI 預設 | 指定目標模型 |
| `-cwd "<path>"` | 當前目錄 | 指定子行程工作目錄（內建工作區互斥鎖） |
| `-timeout <sec>` | `600` | 逾時秒數（10 分鐘）；傳 `0` 代表不設逾時上限 |
| `-force` | `false` | 略過同目錄工作區互斥鎖檢查，強制並行 |
| `-danger` | `true` | 自動帶入目標 CLI 的免確認旗標（可傳 `-danger=false` 關閉） |
| `-json` | `false` | 要求目標 CLI 輸出結構化 JSON |
| `-c` | `false` | 接續該工作區最近一次對話（`agy`/`claude` 用 `-c`，`codex` 用 `exec resume --last`） |
| `-raw-args "<flags>"` | 空 | 原生旗標直通（如 `"--effort high --output-format json"`） |
| `list` / `ps` | — | 檢視活躍中與近期歷史任務（PID、標籤、狀態、耗時、心跳） |
| `resume -tag <tag> [-timeout <sec>]` | — | 依標籤接續已中斷或完成的任務（支援 `-timeout 0` 不限時、`-prompt` 與 `-force`） |
| `kill -tag <tag> \| -pid <pid> \| --all` | — | 終止活躍任務行程樹 |
| `prune [-keep 200] [-legacy=true]` | — | 清理過量歷史紀錄與舊版扁平 `.runs/*.json` |
| `--version` / `version` | — | 印出目前版本號 |

```bash
# 基本呼叫（預設自動帶入免確認與 600 秒逾時）
"$EXE" -target claude -prompt "請檢查此函式的邊界條件..."

# 管道輸入長文本（-prompt 與管道內容會自動合併，超過 8 KB 自動轉 stdin / 暫存檔）
cat diff.txt | "$EXE" -target claude -tag "pr-review" -prompt "進行代碼審查並列出高風險項目"

# 指定標籤、模型與長工時無逾時限制
"$EXE" -target agy -tag "refactor-auth" -cwd "/path/to/project" -timeout 0 -prompt "重構驗證模組"

# 觀測、斷點續跑、終止與清理
"$EXE" list
"$EXE" resume -tag "refactor-auth"
"$EXE" kill -tag "refactor-auth"
"$EXE" prune -keep 200
```

---

## 參考文件與食譜導引 (Progressive Disclosure)

- **[references/adapters.json](references/adapters.json)**：各 CLI 聲明式旗標映射表（改版只需更新 JSON）。
- **[references/cli-cheatsheet.md](references/cli-cheatsheet.md)**：各 CLI 原生參數、長 Prompt 交付、註冊表治理與退出碼對照。
- **[examples/collab-review-second-opinion.md](examples/collab-review-second-opinion.md)**：獨立第二意見與架構交叉審查。
- **[examples/collab-route-cost.md](examples/collab-route-cost.md)**：任務成本分流（長文本交由輕量模型）。
- **[examples/collab-test-adversarial.md](examples/collab-test-adversarial.md)**：對抗式測試產生器（紅隊找碴寫測試）。
- **[examples/collab-resume-handoff.md](examples/collab-resume-handoff.md)**：脈絡接棒與跨目錄接續工作流。
