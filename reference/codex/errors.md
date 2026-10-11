# 錯誤測試（codex exec）

以下都在 PowerShell 實測過（2026-10-12）。除了第 8 項，其餘在呼叫模型前就失敗，不產生費用。
腳本中請檢查退出碼，不要只看輸出文字。

| # | 情境 | 指令 | 訊息 | 退出碼 | 處理 |
|---|---|---|---|---|---|
| 1 | 沒有 prompt | `codex exec` | `No prompt provided via stdin.` | 1 | 補上 prompt 或 stdin |
| 2 | 非 Git 目錄 | `codex exec -s read-only "say hi"` | `Not inside a trusted directory and --skip-git-repo-check was not specified.` | 1 | 加 `--skip-git-repo-check` 或換到 Git 目錄 |
| 3 | 非法 sandbox | `-s bogus` | `invalid value 'bogus' for '--sandbox' [possible values: read-only, workspace-write, danger-full-access]` | 2 | 改用列出的值 |
| 4 | 不存在的選項 | `--bogus-flag` | `unexpected argument '--bogus-flag' found` | 2 | 查 `codex exec --help` |
| 5 | 不存在的 session | `resume 00000000-0000-0000-0000-000000000000 "hi"` | `thread/resume failed: no rollout found for thread id ... (code -32600)` | 1 | 用 `--last`，或確認 id 與目錄 |
| 6 | schema 檔案不存在 | `--output-schema nofile.json` | `Failed to read output schema file nofile.json: ... (os error 2)` | 1 | 確認路徑 |
| 7 | 非法 config 值 | `-c sandbox_mode=bogus` | `Error loading config.toml: unknown variant 'bogus', expected one of ...` | 1 | 改用有效值 |
| 8 | 不存在或不支援的模型 | `-m not-a-model`、`-m luna6` | `The '<model>' model is not supported when using Codex with a ChatGPT account.` | 1 | 不指定 `-m`，使用預設模型 |
| 9 | review 在非 Git 目錄 | `codex exec review --uncommitted` | `Not inside a trusted directory and --skip-git-repo-check was not specified.` | 1 | 換到 Git 目錄 |

## 需要特別注意

- **退出碼**：參數解析錯誤（第 3、4 項）是 2，執行期錯誤是 1。
- **第 8 項**：會先建立 session 再回報模型錯誤，訊息出現兩次屬正常現象。
- **slash command**：`/review` 這類指令不會被 `codex exec` 當成內建指令，要審查請用 `codex exec review`。

## 排查順序

1. `codex exec --help`（或對應子指令的 `--help`）確認選項與可用值。
2. 用最小指令 `codex exec --skip-git-repo-check -s read-only "say hi"` 確認登入與模型可用。
3. 逐一加回選項，找出造成錯誤的那一個。
