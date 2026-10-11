# 錯誤測試（claude -p）

以下都在 PowerShell 實測過（2026-10-12）。除了第 4、6、8 項，其餘在呼叫模型前就失敗，不產生費用。
腳本中請檢查退出碼，不要只看輸出文字。

| # | 情境 | 指令 | 訊息 | 退出碼 | 處理 |
|---|---|---|---|---|---|
| 1 | 沒有 prompt | `claude -p` | `Input must be provided either through stdin or as a prompt argument when using --print` | 1 | 補上 prompt 或 stdin |
| 2 | 非法輸出格式 | `--output-format xml` | `argument 'xml' is invalid. Allowed choices are text, json, stream-json.` | 1 | 改用列出的值 |
| 3 | 非法權限模式 | `--permission-mode bogus` | `Allowed choices are acceptEdits, auto, bypassPermissions, manual, dontAsk, plan.` | 1 | 改用列出的值 |
| 4 | 不存在的模型 | `--model not-a-model` | `There's an issue with the selected model (not-a-model). It may not exist or you may not have access to it.` | 1 | 改用有效的模型名稱 |
| 5 | 不存在的 session | `--resume 00000000-0000-0000-0000-000000000000` | `No conversation found with session ID: ...` | 1 | 用 `claude --resume` 確認 id |
| 6 | 不存在的 skill | `claude -p "/no-such-skill-xyz"` | `... isn't installed in this session, so it didn't run.` | **0** | 檢查輸出文字，不能靠退出碼 |
| 7 | 不存在的選項 | `--bogus-flag` | `error: unknown option '--bogus-flag'` | 1 | 查 `claude --help` |
| 8 | 費用超過上限 | `--max-budget-usd 0.0001` | `Error: Exceeded USD budget (0.0001)` | 1 | 提高上限或縮小任務 |
| 9 | 非法 JSON Schema | `--json-schema "{bad"` | `--json-schema is not valid JSON: JSON Parse error: Expected '}'` | 1 | 修正 schema |

## 需要特別注意

- **skill 不存在時退出碼為 0**：不能用退出碼判斷 `/skill-name` 是否真的執行。
- **plan 模式在 -p 中只會提案**：它無法核准計畫，回覆會說明「無法離開 plan 模式」，這不是錯誤。要改檔需換權限模式。

## 排查順序

1. `claude --help` 確認選項與可用值。
2. 用最小指令 `claude -p "say hi"` 確認登入與模型可用。
3. 逐一加回選項，找出造成錯誤的那一個。
