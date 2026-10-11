# 範例場景（claude -p）

以下指令僅為範例，實際執行前須先詢問使用者並取得明確同意（見 SKILL.md）。選項已用 `claude --help` 核對。

## 1. 單次問答或摘要

```
claude -p "用三點摘要這個專案的用途"
Get-Content log.txt | claude -p "找出這份日誌中的錯誤並分類"
```

- 注意：管線內容會送到 API，含機密時先提醒使用者。

## 2. 讓 Claude 審查 diff（唯讀）

```
git diff | claude -p "審查這份 diff，列出 bug、回歸與安全問題" --permission-mode plan
```

- 注意：用唯讀或 plan 類權限，避免非互動模式下誤改檔案。可用值見 usage.md。

## 3. 產生結構化結果給程式使用

```
claude -p "列出 README 中提到的所有指令" --output-format json --json-schema '<schema>'
```

- 注意：`json` 輸出含結果與中繼資訊；`--json-schema` 用來固定輸出結構。

## 4. 限定工具與費用的自動化任務

```
claude -p "修正 lint 錯誤" --allowedTools "Edit,Read" --max-budget-usd 1
```

- 注意：非互動模式無法回答權限提示，所需工具要事先列入 `--allowedTools`；`--max-budget-usd` 設定費用上限。

## 5. 接續先前 session

```
claude -p "接續剛才的分析，補上風險評估" --continue
claude -p "後續問題" --resume <session-id>
```

- 注意：`--continue` 接續目前目錄最近的 session；自動化流程宜用明確的 session id。

## 6. 以不同角色或系統提示執行

```
claude -p "檢查這段文字的語氣" --append-system-prompt "你是嚴格的中文編輯"
```

- 注意：`--append-system-prompt` 附加在預設提示之後；`--system-prompt` 則是取代。

## 7. 精簡、可重現的呼叫

```
claude -p "..." --bare
```

- 注意：`--bare` 會跳過 hooks、CLAUDE.md 自動搜尋與 auto-memory，認證僅限 ANTHROPIC_API_KEY，適合需要乾淨環境的腳本。

## 8. 在 -p 中呼叫 skill 或 slash command（已實測）

```
claude -p "/simplify" --permission-mode plan --max-budget-usd 0.5
```

- `/simplify` 在 `-p` 中會被當成 skill 載入並執行，能針對 git diff 提出簡化建議。
- plan 模式不會改檔，但會把計畫寫到 `~\.claude\plans\*.md`，用完可清除。非互動模式無法核准計畫，所以只會停在提案；要實際套用修改，需改用 `--allowedTools "Edit,Read"` 或其他可寫入的權限模式，並先取得使用者同意。
- `--disable-slash-commands` 可停用 skill；`--safe-mode` 會停用所有自訂項目。
- skill 不存在時退出碼仍為 0，見 errors.md。
