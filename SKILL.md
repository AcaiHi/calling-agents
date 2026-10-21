---
name: calling-agents
description: 以非互動模式呼叫其他 Coding Agent CLI，包含 Antigravity (agy -p)、Claude Code (claude -p) 與 OpenAI Codex (codex exec)。用於獨立第二意見、程式碼交叉審查、對抗式測試產生、成本分流或跨目錄接續工作。當使用者提到「問問 claude」「叫 codex 看看」「問 agy」「呼叫代理人」「calling-agents」「第二意見」「第二視角」時載入。注意：每次實際執行前必須先取得使用者明確同意。
---

# Calling Agents (Go Core & Declarative Adapters)

採用 Unix 哲學設計：**「Do one thing and do it well」**。Core 執行檔僅負責底層指令轉譯、逾時控管與乾淨輸出管道；旗標宣告與特性沉澱於參考文件；協作模式則透過食譜導引。

二進位執行檔路徑：`bin/call-agent.exe`（Go 1.24 原生編譯，零依賴，毫秒級啟動）。

---

## 執行授權與使用規範 (Permission Rules)

1. **使用者指定豁免（最高優先順序）**：只要是使用者主動指定或指示調用（例如「問問 claude」、「叫 codex 看看」、「問 agy」、「透過 -p 跑」、「calling-agents」），**即視為已獲充分授權，嚴禁反覆詢問二次確認，直接執行並回報結果**。
2. **主動提議需經同意**：唯有在 Agent 察覺思維盲點而**自行主動提議**尋求第二意見時，才需向使用者說明預計呼叫的目標 Agent、模型與 Prompt 摘要，並取得正面同意後執行。
3. 唯有單純查看說明（`--help`）不呼叫模型的操作不需詢問。

---

## 核心執行指令 (Core CLI)

```bash
# 基本呼叫（預設自動帶入 --dangerously-skip-permissions 免確認執行）
bin/call-agent.exe -target agy -prompt "請評估此架構設計..."

# 指定自訂標籤 (Tag)、模型與工作目錄（內建工作區防撞保護）
bin/call-agent.exe -target claude -tag "code-review" -cwd "/path/to/project" -prompt "實作演算法"

# 觀測所有背景 Agent 任務狀態（PID、標籤、已耗時、心跳與目錄）
bin/call-agent.exe list

# 斷點續跑：接續先前中斷或完成的任務（自動帶入 -c 喚醒對話記憶與接棒提示詞）
bin/call-agent.exe resume -tag "code-review"

# 依標籤終結任務行程樹（或使用 --all 清理全部）
bin/call-agent.exe kill -tag "code-review"

# 管道輸入長文本
cat diff.txt | bin/call-agent.exe -target claude -prompt "進行代碼審查"

# 原生直通旗標 (Raw Passthrough)
bin/call-agent.exe -target agy -raw-args "--effort high --output-format json" -prompt "深度推理並輸出 JSON"
```

---

## 參考文件與食譜導引 (Progressive Disclosure)

- **[references/adapters.json](references/adapters.json)**：各 CLI 底層旗標對照表（改版只需更新 JSON）。
- **[references/cli-cheatsheet.md](references/cli-cheatsheet.md)**：各 CLI 特性速查、Resume 技巧與錯誤碼處理。
- **[examples/collab-review-second-opinion.md](examples/collab-review-second-opinion.md)**：獨立第二意見與架構交叉審查。
- **[examples/collab-route-cost.md](examples/collab-route-cost.md)**：任務成本分流（長文本交由輕量模型）。
- **[examples/collab-test-adversarial.md](examples/collab-test-adversarial.md)**：對抗式測試產生器（找碴寫測試）。
- **[examples/collab-resume-handoff.md](examples/collab-resume-handoff.md)**：脈絡接棒與跨目錄接續工作流。
