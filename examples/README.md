# 協作食譜導引 (Recipes Catalog)

本目錄存放跨代理人協作食譜，貫徹 Unix 哲學：Core 腳本提供純粹的呼叫管道，高階模式透過 Few-shot 提示詞食譜靈活搭建。

## 命名規範
採用 `collab-<action>-<target>.md` 語意前綴：
- **[collab-review-second-opinion.md](collab-review-second-opinion.md)**：獨立第二意見，針對架構進行交叉審查。
- **[collab-route-cost.md](collab-route-cost.md)**：成本分流，將繁瑣整理交由輕量模型。
- **[collab-test-adversarial.md](collab-test-adversarial.md)**：對抗測試，指派外部 Agent 專門找碴寫測試。
- **[collab-resume-handoff.md](collab-resume-handoff.md)**：脈絡接棒，利用 Session ID 或工作目錄無縫接續進度。
