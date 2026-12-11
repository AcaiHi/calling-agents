# 協作食譜：任務成本分流 (Cost Routing)

## 何時使用
面對大量文字清洗、正則轉換、日誌整理或初級語法檢查等單純但消耗長 Context 的任務時，將其分流給輕量、低延遲、低成本的模型，保留主模型的推理額度。

## 管道指令 (Pipeline)

先設定 `$EXE` 為 `call-agent` 完整路徑（參閱 `SKILL.md`）：

```bash
# 管道輸入長文本（-prompt 與 STDIN 會自動合併，超過 8 KB 自動轉安全交付管道）
cat raw_log.txt | "$EXE" -target agy -model "<fast-model>" -prompt "整理成標準 JSON 陣列"
```

## 代理人提示詞食譜 (Prompt Recipe)

```text
你現在是資料格式化管道。
請將下方由標準輸入提供的日誌或程式碼文字進行結構化提取：
1. 忽略所有無關的除錯贅字。
2. 提取出核心欄位並整理為標準 JSON 陣列。
3. 嚴格不要輸出任何額外解釋或 Markdown 標記以外的文字。
```
