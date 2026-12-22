# Changelog

本檔案記錄 `calling-agents` 的主要版本演進與每一次實戰驅動改動背後的真實原因，格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-TW/1.1.0/)。

---

## [1.3.0] - 2026-12-23

為 `claude` 任務新增每標籤獨立 `session_id` UUID 綁定與精確 `--resume <session_id>` 續跑轉譯，根治同工作目錄並行 `-force` 任務逾時後 `resume -tag` 誤撞 `-c` 導致對話串台的問題（[#13](https://github.com/AcaiHi/calling-agents/issues/13)）。

### Added
- **每標籤 Session UUID 自動綁定（`src/main.go`、`references/adapters.json`）**：`AdapterConfig` 新增選填 `session_id_flag`（`claude` 預設為 `--session-id`），`TaskRun` 新增 `session_id` 欄位；啟動新任務時以純 Go 標準庫 `crypto/rand` 產生 RFC 4122 v4 UUID 寫入註冊表，零第三方依賴。
- **精確斷點續跑與防衝突保護**：`call-agent resume -tag <tag>` 命中含 `session_id` 的紀錄時，優先轉譯為 `--resume <session_id>` 並沿用同一 ID 支援連續多次續跑；若 `-raw-args` 已顯式帶入 `--session-id`、`--resume`/`-r` 或 `-c`/`--continue`，自動略過注入避免旗標衝突；升級前無 `session_id` 的舊紀錄則優雅回退 `-c` 並印出 stderr 提示。
- **回歸測試與文件更新（`src/main_test.go`、`SKILL.md`、`references/cli-cheatsheet.md`、`evals/`）**：新增 UUID 格式／唯一性、同目錄並行 `-force` 雙任務獨立續跑、連鎖續跑、舊紀錄回退與顯式 `-raw-args` 覆寫測試；並於 `SKILL.md` 提醒高推理深度任務啟動時即帶入 `-timeout 0`。

---

## [1.2.1] - 2026-12-14

接入跨倉庫靜態品質守門員 `AcaiHi/skill-ci`（`skill-hygiene.yml@v1`）並全面升級預設註冊表路徑與文件為跨平台無耦合架構（[#9](https://github.com/AcaiHi/calling-agents/issues/9)）。

### Changed
- **跨平台預設註冊表路徑**：將 `src/main.go` 預設 runs 目錄從寫死的個人中樞路徑升級為標準 `os.UserCacheDir()/call-agent/runs`，並新增 `CALL_AGENT_RUNS_DIR` 環境變數直接覆寫（同時保留 `CALL_AGENT_HOME` 向後相容）與優先序回歸測試 `TestGetRunsDirsPrecedence`。
- **移除多餘引擎路徑 fallback**：刪除 `loadAdapters()` 中硬編碼的 `.gemini` 路徑回退（已具備 `os.Executable()` 相鄰查找與內嵌 `defaultAdaptersJSON`）。
- **CI 接入 `hygiene` 品質閘道**：於 `.github/workflows/ci.yml` 新增獨立 `hygiene` job。
- **跨平台 `PATH` 命令契約與測試路徑中立化**：移除 `SKILL.md`、`references/cli-cheatsheet.md` 與 `examples/*.md` 的 `$EXE` 探測樣板，改以 `call-agent` 直接呼叫，更新 `README.md` / `README.en.md` 安裝至 `PATH` 指南，並清理 `evals/eval-record.json` 與 `src/main_test.go` 中的本機磁碟範例路徑。

---

## [1.2.0] - 2026-12-11

基於 **6,356 筆真實生產執行紀錄（38.49 MB）** 與 89 個跨引擎實戰對話的深度取證結果，對 Go 核心進行安全性、效能、跨平台相容性與文件一致性的全面硬化。

### Fixed
- **修復管道 STDIN 與 `-prompt` 並用遭靜默丟棄的缺陷（[#1](https://github.com/AcaiHi/calling-agents/issues/1)）**：新增 `readPipedStdin` 與 `combinePromptAndStdin`，確保 `cat diff.txt | call-agent -target claude -prompt "審查"` 完整保留指示與管道本文，且合併超過 8 KB 時自動改道 `stdin` 或暫存檔交付。
- **消除心跳背景 goroutine 資料競爭與狀態覆寫風險（[#1](https://github.com/AcaiHi/calling-agents/issues/1)）**：以 `sync.Mutex` 與 `sync.WaitGroup`（`startHeartbeat`）保護 `taskRecord` 讀寫並改用原子寫檔（temp + rename），確保結束寫入 `COMPLETED`/`FAILED`/`TIMEOUT` 前所有心跳皆已安全退出，全數通過 `go test -race`。
- **修復跨平台編譯阻斷（[#1](https://github.com/AcaiHi/calling-agents/issues/1)）**：將 Windows 專屬 `syscall.OpenProcess` / `taskkill` 與 Unix `syscall.Kill` / process group 拆至 `src/proc_windows.go` 與 `src/proc_unix.go`，正式支援 Linux / macOS / Windows 交叉編譯。
- **修復 `codex resume` 與 `list`/`resume` 查詢範圍（[#1](https://github.com/AcaiHi/calling-agents/issues/1), [#5](https://github.com/AcaiHi/calling-agents/issues/5)）**：抽出 `buildCommandArgs` 正確組裝 `codex exec resume --last` 與 `--json`，並確保 `list`/`resume` 同時查詢 `active/` 與 `history/`。
- **根治 `SKILL.md` 同意規範自相矛盾與相對路徑報錯（[#7](https://github.com/AcaiHi/calling-agents/issues/7)）**：統一 frontmatter 與正文規則（使用者主動指示直接執行；唯有 Agent 主動提議時須先同意），全面改用完整 `$EXE` 路徑並內建速查旗標表。

### Performance & Added
- **活躍／歷史註冊表分區與自動裁剪（[#3](https://github.com/AcaiHi/calling-agents/issues/3)）**：將 `.runs/` 拆為 `active/`（僅存活躍任務）與 `history/`（截斷前 500 字合法 UTF-8 Prompt 摘要並自動保留最新 200 筆），使 `checkCollision()` 從掃描數千檔降至 **80.3 us/op**（實測 5,000 筆歷史）；新增 `call-agent prune` 清理工具與 `CALL_AGENT_HOME` 環境變數覆寫。
- **調優預設逾時與支援無上限模式（[#3](https://github.com/AcaiHi/calling-agents/issues/3)）**：針對實戰中 109 次 `TIMEOUT (rc=124)`（Claude 超時率達 16.7%），將預設 `-timeout` 由 `180` 秒調升為 `600` 秒，並修正 `-timeout 0` 為真正不限時。
- **版本注入、整合測試與基準測試（[#3](https://github.com/AcaiHi/calling-agents/issues/3), [#5](https://github.com/AcaiHi/calling-agents/issues/5)）**：新增 `--version`/`version`（`-ldflags "-X main.version=..."`）、透過 `TestHelperProcess` 將測試覆蓋率自 **12.6% 提升至 71.3%**，並新增 `src/bench_test.go`。
- **CI/CD 與雙語開源門面（[#1](https://github.com/AcaiHi/calling-agents/issues/1), [#7](https://github.com/AcaiHi/calling-agents/issues/7)）**：新增 `.github/workflows/ci.yml`（Ubuntu + Windows `go vet`/`go test -race` + 四平台交叉編譯）與 `release.yml`（四平台 stripped 執行檔與 `checksums.txt`）；以 `actflow` 產出中英文雙版架構圖並完成 `README.md`、`README.en.md` 與 `evals/`。

---

## [1.0.0] - 2026-10-21

**Go Unix Core 大重構**：將純提示詞手冊重寫為零依賴 Go 1.24 原生 CLI 核心，外移聲明式適配器與高階協作食譜，並歷經多輪實戰補齊任務治理與長 Prompt 交付。

### Added & Changed
- 以 Go 1.24 純標準庫實作 `src/main.go`，支援 `agy`、`claude`、`codex` 統一轉譯、`-danger`、`-tag`、`-cwd`、`-raw-args`、`-json` 與 `-c`。
- 將各 CLI 參數抽離至 `references/adapters.json` 與 `references/cli-cheatsheet.md`，並將四大高階協作模式（第二意見、成本分流、對抗測試、脈絡接棒）模組化至 `examples/collab-*.md`。
- 補齊工作區互斥鎖、`list`/`ps`、`resume -tag`、`kill`、15 秒心跳、Windows 8 KB / `.cmd` 長 Prompt 自動分流（`stdin` / `agy` 暫存檔＋`--add-dir`）、非 Git 目錄自動補 `--skip-git-repo-check` 與首批 5 項單元測試。

---

## [0.2.0] - 2026-10-20

納入 Antigravity（`agy -p`）支援，跨出雙引擎成為三引擎協作手冊。

### Added
- 新增 `reference/agy/usage.md`，涵蓋 `agy -p`、`--effort`、`--json-schema`、`--conversation` 與 `AGY_ERROR`（退出碼 3）結構化錯誤處理。

---

## [0.1.0] - 2026-10-11

首次公開發佈（原名 `AcaiHi/calling-agents-skills`），解決開發時請另一個 AI 幫忙看程式碼、給第二意見時指令繁雜與誤操作風險。

### Added
- 純 Markdown Agent Skill，支援 `claude -p` 與 `codex exec`，附實測整理之 `reference/{claude,codex}/{usage,scenarios,errors}.md` 與場景導向 `README.md`。
