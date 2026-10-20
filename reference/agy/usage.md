# agy -p（Antigravity / Gemini CLI）非互動模式

## 基本語法

```bash
agy -p "prompt"
# 管道輸入：
cat file.txt | agy -p "prompt"
```

## 常用參數

| 參數 | 說明 | 範例 |
|---|---|---|
| `-p`, `--print`, `--prompt` | 單次非互動執行並輸出回覆 | `agy -p "說明這段代碼"` |
| `--model <model>` | 指定使用的模型 | `agy -p "..." --model "<model>"` |
| `--effort <level>` | 指定推理強度 (`low|medium|high|xhigh|max`) | `--effort high` |
| `--mode <mode>` | 執行模式 (`accept-edits|auto|plan`) | `--mode plan` |
| `--output-format` | 輸出格式 (`text|json|stream-json`) | `--output-format json` |
| `--json-schema` | 強制輸出符合結構化 JSON Schema | `--json-schema schema.json` |
| `--dangerously-skip-permissions` | 自動批准所有工具權限（非隔離環境慎用） | `--dangerously-skip-permissions` |
| `--print-timeout` | 設定執行逾時限制（預設 0s 為無限制） | `--print-timeout 120s` |
| `-c`, `--continue` | 接續工作區最新的對話 | `agy -c -p "繼續修改"` |
| `--conversation <id>` | 接續特定對話 ID | `--conversation <uuid>` |

## 退出碼與結構化錯誤 (AGY_ERROR)

- `0`：執行成功。
- `1`：參數或配置錯誤。
- `3`：API / 模型失敗。當退出碼為 3 時，`agy` 會在 `stderr` 輸出一行結構化錯誤訊息：
  ```json
  AGY_ERROR: {"canonical_status": "RESOURCE_EXHAUSTED", "error_code": 429, "short_error": "quota exceeded", "retryable": true}
  ```
