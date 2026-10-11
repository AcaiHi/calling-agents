# 用法（claude -p）

選項來自 `claude --help`。`-p` / `--print` 輸出回應後直接結束，不進入互動介面。

## 基本語法

```
claude -p "問題"
Get-Content log.txt | claude -p "指示"
claude -p "/skill-name 參數"
```

沒有 prompt 也沒有 stdin 時會報錯（見 errors.md 第 1 項）。

## 選項

| 功能 | 選項 |
|---|---|
| 輸出格式 | `--output-format text\|json\|stream-json` |
| 輸入格式 | `--input-format text\|stream-json`（僅 `--print`） |
| 串流部分訊息 | `--include-partial-messages`（需 `--print` 與 stream-json） |
| 結構化輸出 | `--json-schema <schema>` |
| 模型 | `--model <model>`、`--fallback-model <model>` |
| 費用上限 | `--max-budget-usd <amount>`（僅 `--print`） |
| 權限模式 | `--permission-mode acceptEdits\|auto\|bypassPermissions\|manual\|dontAsk\|plan` |
| 工具限制 | `--allowedTools`、`--disallowedTools` |
| 額外目錄 | `--add-dir <dirs...>` |
| 系統提示 | `--system-prompt`（取代）、`--append-system-prompt`（附加） |
| 自訂代理 | `--agents <json-or-file>` |
| 接續 session | `-c/--continue`、`-r/--resume <id>` |
| 精簡模式 | `--bare`（跳過 hooks、CLAUDE.md 自動搜尋、auto-memory；認證僅限 ANTHROPIC_API_KEY） |
| skill 開關 | `--disable-slash-commands`（停用所有 skill）、`--safe-mode`（停用所有自訂項目） |
| 臨時插件 | `--plugin-dir <path>` |

## 適用範圍

- 腳本、CI、排程中讓 Claude 分析內容，例如 diff 審查、日誌摘要。
- 輸出交給其他程式解析（`--output-format json`、`--json-schema`）。
- 批次處理多個檔案或文字。
- 不適合需要多輪人工確認的工作，改用互動模式。

## Prompt cache TTL

Claude Code 把請求分成兩桶，各自有不同的預設 TTL（來源：官方 prompt caching 文件）。

| 請求 | 訂閱（方案額度內） | 用量額度、API key、雲端供應商 |
|---|---|---|
| 主對話：互動、`-p`、Agent SDK | 1 小時 | 5 分鐘 |
| 其他：subagent、workflow、teammate、fork、compaction | 5 分鐘 | 5 分鐘 |

- `claude -p` 屬於主對話，訂閱下預設就是 1 小時；派 subagent 則是 5 分鐘。需要較長的 cache、又不想動全域設定時，可以用 `-p`。
- 改 subagent 的 TTL 是全域的，所有 subagent 的 cache 寫入都會改用 1 小時費率，單次短任務也一樣會變貴。
- 設定（需 v2.1.242 以上，值只接受 `5m` 或 `1h`）：主對話用 `promptCacheTtl` 或 `CLAUDE_CODE_PROMPT_CACHE_TTL`；subagent 等其他請求用 `subagentPromptCacheTtl` 或 `CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL`。`ENABLE_PROMPT_CACHING_1H=1` 讓兩桶都要求 1 小時，`FORCE_PROMPT_CACHING_5M=1` 強制兩桶都用 5 分鐘且優先級最高。
- 只想改單一 subagent：在它的 frontmatter 的 `experimental` 欄位設 `cacheTtl`（需 v2.1.248 以上）。用量額度用完後，這裡的 `1h` 會被忽略。
- 確認實際用了哪種 TTL：`claude -p "hello" --output-format json`，看 `usage.cache_creation` 的 `ephemeral_1h_input_tokens` 與 `ephemeral_5m_input_tokens`。

## 風險

- 非互動模式無法回答權限提示，需事先用 `--allowedTools` 或 `--permission-mode` 設定。
- 會產生 API 費用；prompt 含機密時先提醒使用者。
- plan 模式不改檔，但會把計畫寫到 `~\.claude\plans\`。
