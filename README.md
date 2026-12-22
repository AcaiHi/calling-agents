# calling-agents：讓你的 AI 隨時找另一個模型一起看

[![CI](https://github.com/AcaiHi/calling-agents/actions/workflows/ci.yml/badge.svg)](https://github.com/AcaiHi/calling-agents/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AcaiHi/calling-agents)](https://github.com/AcaiHi/calling-agents/releases)
[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)](src/go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

**繁體中文** | [English](README.en.md)

寫程式寫到一半，你可能也常想：「要是有人幫我再看一眼就好了。」也許是一段剛改好的 diff 想請另一個模型找碴，也許是一個怪 bug 想聽聽不同家族模型的第二意見，又或是一份十幾萬字的 log 想分流給輕量模型整理，省下主對話的上下文與額度。

這些事在終端機敲 `claude -p`、`agy -p` 或 `codex exec` 都做得到，但真正在高頻開發裡用起來很快就會撞牆：各家旗標不一樣、Windows 命令列超過 8,191 字元直接爆炸、兩個背景 Agent 同時改同一個目錄互蓋檔案、跑長工時任務時 log 一直是 0 bytes 不知道死活，中斷了還得手動重組接棒。

這個專案同時是一個**零依賴 Go 原生 CLI 工具（`call-agent`）**與 **跨引擎 Agent Skill**，做的事很單純：**用一個極簡、跨平台的 Go 核心，統一調度 `agy`、`claude`、`codex` 非互動任務，同時把互斥鎖、長 Prompt 交付、心跳監控與斷點續跑一次處理好。**

**目錄**：[它能幫你做什麼](#它能幫你做什麼) · [它怎麼運作](#它怎麼運作) · [授權與安全邊界](#授權與安全邊界) · [實戰演化與實測數據](#實戰演化與實測數據) · [該叫哪一個引擎](#該叫哪一個引擎) · [進階：自己跑 CLI](#進階自己跑-cli) · [常見問題](#常見問題) · [檔案結構](#檔案結構) · [安裝](#安裝) · [版本演進](CHANGELOG.md)

---

## 它能幫你做什麼

| 你想做的事 | 直接這樣跟 Agent 說 |
|---|---|
| 聽聽不同模型的第二意見 | 「問問 claude，這個併發快取設計有沒有競態條件？」 |
| 把剛改好的 diff 丟出去審查 | 「把這份 diff 透過管道送給 codex 或 claude 做嚴格審查」 |
| 指派紅隊專門寫破壞性測試 | 「叫 claude 幫這個 parser 設計 5 個會讓它崩潰的邊界測試」 |
| 把繁瑣的 log 整理分流給輕量模型 | 「用 agy 輕量模型把這份 40 KB 報錯日誌轉成標準 JSON」 |
| 在背景長工時重構、可查進度可中斷 | 「透過 -p 在背景跑重構，標記成 refactor-auth，不設逾時上限」 |
| 接續剛剛中斷或逾時的外部任務 | 「查一下 refactor-auth 狀態，從斷點繼續跑完」 |

不用背任何旗標或各家 CLI 差異，平常怎麼說話就怎麼交代。

---

## 它怎麼運作

本專案貫徹 Unix 哲學：**「Do one thing and do it well」**。底層以零外部依賴的 Go 1.24 編譯成單一靜態執行檔（跨 Windows / macOS / Linux），只負責確定性的指令轉譯、管道與長 Prompt 安全交付、工作區互斥鎖與生命週期治理；CLI 旗標宣告沉澱於 `references/adapters.json`，高階多 Agent 協作模式則拆成 `examples/collab-*.md` 食譜：

![calling-agents 跨引擎非互動調度與任務治理流程](docs/diagrams/architecture-zh.png)

> 本架構流程圖由原生 Go 繪圖工具 `actflow` 依宣告式 YAML 編譯產生（[查看純向量 SVG](docs/diagrams/architecture-zh.svg) · [YAML 流程定義](docs/diagrams/architecture-zh.yaml)）。

### 它幫你擋掉了哪些實戰大坑

- **管道與 `-prompt` 自動合併，不丟資料**：執行 `cat diff.txt | call-agent -target claude -prompt "進行審查"` 時，會把指令與管道全文完整合併後再決定交付方式，不再靜默吃掉 STDIN。
- **自動繞開 Windows 8,191 / 32K 命令列上限**：一旦合併後的 Prompt 超過 8 KB，或目標執行檔解析為 `.cmd`/`.bat` 批次檔，`claude`/`codex` 自動改走子行程 STDIN，`agy` 自動寫入專屬暫存檔並掛載 `--add-dir`、結束即自動清理。
- **工作區互斥鎖與分區註冊表（次毫秒啟動）**：執行中任務記在 `active/`，結束後自動移往 `history/`（截斷保留前 500 字 UTF-8 摘要，自動保留最新 200 筆）。同一目錄預設禁止兩個 Agent 同時改檔（刻意並行可加 `-force`），且即使累積 5,000 筆歷史紀錄，啟動鎖檢查仍只需 **80 微秒**。
- **無競爭心跳與跨平台行程樹終止**：每 15 秒受 `sync.Mutex` 與 `sync.WaitGroup` 保護更新原子心跳，避免長工時 0-byte log 誤判卡死；`kill` 在 Windows 走 `taskkill /F /T`，在 Linux/macOS 走 process group `SIGKILL`。

---

## 授權與安全邊界

叫外部 AI 會消耗額度，也可能依指令修改檔案，因此規則分得很清楚：

- **你主動開口指定（直接執行）**：當你明確說「問問 claude」「叫 codex 看看」「問 agy」「透過 -p 跑」，代表已充分授權，Agent 會直接執行並回報結果，不再浪費對話來回問你二次確認。
- **Agent 自己想找幫手（先問過你）**：唯有 Agent 在工作過程中主動提議尋求第二意見時，必須先講清楚目標引擎、模型、工作目錄與 Prompt 摘要，等你點頭才會跑。
- **純查詢免確認**：`list`、`--version`、`--help` 不呼叫任何模型，隨時可用。

---

## 實戰演化與實測數據

這套工具不是紙上談兵，而是在一個多月內歷經 **6,356 次真實生產調度**（涵蓋 `agy` 6,090 次、`claude` 263 次、`codex` 3 次，單筆最大 Prompt 達 170 KB、超過 8 KB 共 406 筆）反覆打磨出來的。詳見 [CHANGELOG.md](CHANGELOG.md)。

`v1.2.0` 針對 6,356 筆遙測與 89 個實戰對話的取證結果進行系統性硬化，所有缺陷均以 Red -> Green 回歸測試鎖定（`src/main_test.go`、`src/bench_test.go`），並整理為實測紀錄（[evals/eval-record.json](evals/eval-record.json)）：

| 指標 | v1.0.0（重構基線） | v1.2.0（硬化後） | 改善幅度 |
|---|---|---|---|
| 啟動衝突檢查耗時（5,000 筆歷史） | 全量讀取解析全部歷史 JSON（~38.5 MB） | **80.3 us/op**（僅掃 `active/`） | **量級下降（O(N) -> O(active)）** |
| `cat file \| call-agent -prompt` 管道保留 | 靜默丟棄全部 STDIN | **100% 合併並自動長文分流** | 修復 P0 資料遺失 |
| 單元與整合測試覆蓋率（`-race`） | 12.6%（5 項測試） | **71.3%**（16 項含真實子行程測試） | **+58.7 個百分點** |
| 跨平台編譯支援 | 僅 Windows（Linux/macOS 失敗） | **Windows / macOS / Linux 四平台全綠** | 完整跨平台 |
| 預設逾時容錯 | 180s（實戰累積 109 次超時，Claude 16.7%） | **600s（且支援 `-timeout 0` 不限時）** | 消除長任務頻繁斷線 |

### 微基準測試（Intel Core i7-14700F, Windows amd64, Go 1.24）

```text
BenchmarkCheckCollision_5000History-28        13750       80305 ns/op      6232 B/op    46 allocs/op
BenchmarkChoosePromptDeliveryAndArgs-28    55858119       22.65 ns/op        16 B/op     1 allocs/op
BenchmarkCombinePromptAndStdin_64KB-28       166461        8011 ns/op   8313.47 MB/s     1 alloc/op
```

---

## 該叫哪一個引擎

- **Antigravity (`agy`)**：適合大批量非同步任務、結構化 JSON Schema 輸出（`--json-schema`）或成本分流；配額耗盡時會回傳退出碼 `3` 與結構化 `AGY_ERROR` 供上層決策。
- **Claude Code (`claude`)**：適合深度程式碼審查、跨檔重構與對抗式測試；用 `claude -p` 呼叫的實例屬於主對話，在訂閱方案下快取存活時間預設為 1 小時（高於 subagent 預設的 5 分鐘），且不動到全域 subagent 費率設定。每次啟動自動綁定獨立 `session_id` UUID，`resume -tag` 會轉譯為 `--resume <uuid>` 避免同目錄並行 `-c` 串台。
- **OpenAI Codex (`codex`)**：適合取得異質模型的獨立第二意見與程式碼審查；非 Git 目錄自動補上 `--skip-git-repo-check`，`resume` 自動轉譯為 `codex exec resume --last`。

---

## 進階：自己跑 CLI

編譯或從 [Releases](https://github.com/AcaiHi/calling-agents/releases) 下載對應平台的執行檔後，也能直接寫進腳本或終端機使用：

```bash
# 基本非互動呼叫
call-agent -target claude -prompt "說明這段函式的時間複雜度"

# 透過管道傳入大型 diff 並搭配指令（超過 8 KB 自動轉安全管道）
git diff main | call-agent -target claude -tag "pr-review" -prompt "請找出邏輯漏洞與競態條件"

# 指定工作目錄、模型與不設逾時上限
call-agent -target agy -tag "refactor-auth" -cwd "/path/to/project" -timeout 0 -prompt "重構驗證模組"

# 檢視任務進度、斷點續跑、強制終止與清理歷史
call-agent list
call-agent resume -tag "refactor-auth"
call-agent kill -tag "refactor-auth"
call-agent prune -keep 200
call-agent --version
```

---

## 常見問題

**Q：執行中同一個目錄被擋住（退出碼 2）怎麼辦？**
代表該 `cwd` 已有另一個存活中的 `call-agent` 任務。先跑 `call-agent list` 確認是否重複派送；若確定只是唯讀分析、刻意並行，加上 `-force` 即可放行。

**Q：為什麼預設 `-timeout` 從 180 秒改成 600 秒？**
實戰中跨檔重構與深入審查常超過 3 分鐘，舊預設導致超過一成的 Claude 任務被硬砍。現在預設給足 10 分鐘，超大型任務可直接傳 `-timeout 0` 不限時，萬一中途被停也能用 `call-agent resume -tag <tag>` 接續跑完。

**Q：怎麼自訂註冊表目錄，避免跟其他工作區混在一起？**
預設儲存於系統使用者快取目錄（`os.UserCacheDir()/call-agent/runs`）；可設定環境變數 `CALL_AGENT_RUNS_DIR=/your/runs/dir` 直接指定註冊表目錄，或以 `CALL_AGENT_HOME=/your/state/dir` 寫入 `$CALL_AGENT_HOME/runs/`。

**Q：目標 CLI 改版換了旗標名稱需要重編 Go 嗎？**
多數情況不需要。直接修改 `references/adapters.json` 對應欄位即可生效。

---

## 檔案結構

```text
calling-agents/
├── SKILL.md                  Agent 技能規範、授權邊界、PATH 命令契約與旗標速查
├── README.md                 繁體中文說明（本檔）
├── README.en.md              English documentation
├── CHANGELOG.md              版本演進與實戰改動動機
├── LICENSE                   MIT 授權
├── docs/diagrams/            actflow 編譯之中英文架構圖（YAML / SVG / 2x PNG）
├── references/
│   ├── adapters.json         三引擎聲明式參數映射表
│   └── cli-cheatsheet.md     原生旗標、交付規則、註冊表與退出碼手冊
├── examples/                 四大高階協作食譜（審查、分流、紅隊測試、接棒）
├── evals/                    評測題庫與 Fresh Eval 實測紀錄
└── src/
    ├── go.mod                零外部依賴 Go 1.24 模組
    ├── main.go               核心 CLI、管道合併、分區註冊表與心跳守護
    ├── proc_windows.go       Windows 行程存活與 taskkill 行程樹清理
    ├── proc_unix.go          Linux / macOS 行程存活與 process group 清理
    ├── main_test.go          16 項單元與真實子行程整合測試（71.3% 覆蓋率）
    └── bench_test.go         衝突檢查、交付路由與 64 KB 管道合併基準測試
```

---

## 安裝

### 方式一：從 GitHub Releases 下載執行檔並加入 `PATH`（推薦）

1. 從 [GitHub Releases](https://github.com/AcaiHi/calling-agents/releases) 下載對應作業系統（Windows / macOS arm64 / macOS amd64 / Linux amd64）的執行檔，重新命名為 `call-agent`（Windows 為 `call-agent.exe`），放入任一已在系統 `PATH` 中的目錄（例如 Linux/macOS 的 `~/.local/bin` 或 Windows 的 `%USERPROFILE%\bin`），並以 `call-agent --version` 確認生效。
2. 將此 skill 放進你的 Agent 技能目錄（例如 `~/.claude/skills/calling-agents`）：
   ```bash
   git clone https://github.com/AcaiHi/calling-agents.git ~/.claude/skills/calling-agents
   ```

### 方式二：從原始碼編譯並安裝至 `PATH`

需要 Go 1.24+，零外部依賴：

```bash
git clone https://github.com/AcaiHi/calling-agents.git ~/.claude/skills/calling-agents
cd ~/.claude/skills/calling-agents/src

# 編譯並安裝至 $(go env GOPATH)/bin（請確認該目錄已加入 PATH）
go build -ldflags "-s -w -X main.version=v1.3.0" -o "$(go env GOPATH)/bin/call-agent" .
# Windows PowerShell：
# go build -ldflags "-s -w -X main.version=v1.3.0" -o "$(go env GOPATH)\bin\call-agent.exe" .
```

同時確認本機已安裝並登入你想調度的目標 CLI（`claude`、`agy` 或 `codex`），開啟新對話後直接說「問問 claude，這個設計有什麼盲點」即可開始使用。
