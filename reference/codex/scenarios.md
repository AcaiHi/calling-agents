# 範例場景（codex exec）

以下指令僅為範例，實際執行前須先詢問使用者並取得明確同意（見 SKILL.md）。語法已用 `codex exec --help`、`codex exec resume --help`、`codex exec review --help` 核對。未指定模型時使用預設模型。

## 1. 讓 Codex 寫程式碼

- sandbox：`workspace-write`
- 範例：
  ```
  codex exec -s workspace-write -C <專案目錄> "為專案新增 X 功能，遵循既有風格，完成後執行相關測試並摘要變更"
  ```
- 注意：先確認 Git 狀態乾淨，方便比對與復原；需求、限制與驗證方式要寫清楚；網路與套件安裝不一定可用。

## 2. 讓 Codex review 程式碼

- sandbox：`read-only`
- 範例（專用子指令）：
  ```
  codex exec review --uncommitted "優先找出 bug、回歸與安全問題，列出嚴重度與檔案位置"
  codex exec review --base main
  codex exec review --commit <SHA>
  ```
- 注意：`--uncommitted` 含已暫存、未暫存與未追蹤檔案；`--base` 比對分支差異；`--commit` 審查單一提交。

## 3. 第二意見或診斷

- sandbox：`read-only`
- 範例：
  ```
  codex exec -s read-only -o answer.txt "分析登入後偶發 401 的可能原因，區分已確認事實與假設，不修改檔案"
  ```
- 注意：附上錯誤訊息與重現條件；要求引用程式碼證據；可把 Claude 的結論一併給它，請它評估是否有漏洞。

## 4. resume 接續先前 session

- 範例：
  ```
  codex exec resume --last "接續先前工作，先檢查目前檔案狀態再完成剩下的部分"
  codex exec resume <SESSION_ID> "後續任務"
  ```
- 注意：`--last` 預設只找目前目錄的 session，`--all` 可關閉此過濾；resume 延續對話脈絡，不會還原檔案；自動化流程宜明確指定 session id。sandbox 是否沿用未確認，需要時用 `codex exec resume --help` 查看可用選項。

## 5. 交給其他程式處理

- sandbox：`read-only`
- 範例：
  ```
  codex exec -s read-only --json "分析測試覆蓋缺口" > events.jsonl
  codex exec -s read-only --output-schema schema.json -o result.json "..."
  ```
- 注意：`--json` 輸出的是 JSONL 事件串流，不是單一答案；要最終答案用 `-o`，要固定格式用 `--output-schema`。

## 6. 執行測試並修正失敗

- sandbox：`workspace-write`
- 範例：
  ```
  codex exec -s workspace-write "執行與目前變更相關的測試，找出失敗原因並修正，保留測試原本驗證的行為"
  ```
- 注意：限制修正範圍；要求區分程式缺陷與環境問題；不要只以「測試通過」為標準，否則可能出現弱化斷言的修法。

## 7. 在 codex exec 中使用 slash command（已實測）

- `codex exec -s read-only "/review"` 不會觸發內建 slash command。`/review` 只被當成一般文字，模型自行判斷要做 code review，並自己執行 `git diff` 後回覆。結果可用，但不是專用流程。
- 要做正式審查請用 `codex exec review`（場景 2）。