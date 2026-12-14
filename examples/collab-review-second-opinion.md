# 協作食譜：獨立第二意見與架構交叉審查 (Second Opinion)

## 何時使用
當主代理人針對重構方案、資安風險或技術選型產生不確定性，需要第三方 Agent 扮演客觀或嚴苛的資深架構師進行交叉審查時。

## 管道指令 (Pipeline)

```bash
# 呼叫另一模型進行獨立架構審查（可選擇指定 -model）
cat proposal.md | call-agent -target claude -tag "arch-review" -prompt "請扮演資深架構師嚴苛審查這份設計草案..."

# 或指定特定模型
call-agent -target agy -model "<model>" -prompt "請評估此架構設計是否存在單點故障..."
```

## 代理人提示詞食譜 (Prompt Recipe)

```text
請扮演資深軟體架構師與安全性專家。
針對以下提出的系統架構變更草案，請不要給予敷衍的讚美，而是嚴苛檢視並提供第二意見：
1. 本方案是否存在重大的單點故障 (SPOF) 或擴展性瓶頸？
2. 是否有被忽視的邊界條件 (Edge Cases) 或資料競爭問題？
3. 列出你認為最需要調整的 2 個優先改善項目。

[貼上當前方案與代碼片段]
```
