# 協作食譜：脈絡接棒與跨目錄接續 (Resume Handoff)

## 何時使用
需要將上一階段的上下文成果傳遞給另一個專案目錄，或跨 Agent 進行長程任務接續時。

## 管道指令 (Pipeline)

先設定 `$EXE` 為 `call-agent` 完整路徑（參閱 `SKILL.md`）：

```bash
# 1. 依標籤直接續跑先前中斷的任務（支援 agy / claude / codex）
"$EXE" resume -tag "refactor-auth"

# 2. Claude：使用原生 Session ID 跨目錄接續
"$EXE" -target claude -raw-args "--resume <SESSION_ID>" -prompt "接續修復剩餘問題"

# 3. Antigravity：切換至目標工作區並以 -c 接續最新脈絡
"$EXE" -target agy -cwd "/path/to/project" -c -prompt "繼續上一輪進度"
```

## 代理人提示詞食譜 (Prompt Recipe)

```text
你正在接棒由上一位代理人處理的任務。
請讀取當前工作區最新進度，並確認：
1. 上一輪任務目前停留在哪一個步驟。
2. 檢查檔案是否已完成修改且編譯無誤。
3. 接續執行下一項待辦清單。
```
