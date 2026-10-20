---
name: calling-agents
description: 以非互動模式呼叫其他 coding agent CLI，包含 Antigravity (`agy -p`)、Claude Code (`claude -p` / `--print`) 與 OpenAI Codex (`codex exec`)，用於單次指令、獨立第二意見、程式碼審查、診斷、結構化輸出、resume 接續，或在腳本中呼叫。使用者提到 hello claude、hello codex、hello agy、hello agent、agy -p、claude -p、codex exec、問 agy、叫 codex 看看、非互動呼叫時載入。每次實際執行前須先取得使用者明確同意。
---

# calling-agents（agy -p / claude -p / codex exec）

## 使用前規範

1. 每次實際執行前先詢問使用者，並說明：prompt 摘要、模型、權限或 sandbox 設定、工作目錄、是否會寫檔或執行指令。各 CLI 另有必說項目，見各自的 usage.md。
2. 必須取得明確的正面回覆（例如「好」「可以」「執行」）才可執行；沉默或模糊回覆不算同意。
3. 同意只適用於該次指令，新的指令要重新詢問。
4. 查看說明（`--help`）、版本等不呼叫模型的動作不需詢問。
5. 不使用繞過權限的旗標（`--dangerously-skip-permissions`、`--dangerously-bypass-approvals-and-sandbox`），除非使用者明確要求且環境已隔離。
6. 未指定模型時使用預設模型；要指定模型前先問使用者。

## 內容導覽

Antigravity / Gemini CLI（`agy -p`）：
- [reference/agy/usage.md](reference/agy/usage.md)：語法、選項、結構化輸出（`--json-schema`）、`AGY_ERROR` 錯誤處理。

Claude Code（`claude -p`）：
- [reference/claude/usage.md](reference/claude/usage.md)：語法、選項、適用範圍與風險。
- [reference/claude/scenarios.md](reference/claude/scenarios.md)：問答、審查 diff、結構化輸出、呼叫 skill 等場景。
- [reference/claude/errors.md](reference/claude/errors.md)：實測錯誤訊息、退出碼與處理方式。

Codex（`codex exec`）：
- [reference/codex/usage.md](reference/codex/usage.md)：語法、選項、子指令、模型、適用範圍與風險。
- [reference/codex/scenarios.md](reference/codex/scenarios.md)：寫程式、review、第二意見、resume 等場景。
- [reference/codex/errors.md](reference/codex/errors.md)：實測錯誤訊息、退出碼與處理方式。
