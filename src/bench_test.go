package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// BenchmarkCheckCollision_5000History 量測 history/ 含 5,000 筆歷史紀錄時，checkCollision 僅掃 active/ 的啟動耗時。
func BenchmarkCheckCollision_5000History(b *testing.B) {
	home := b.TempDir()
	b.Setenv("CALL_AGENT_HOME", home)
	_, _, historyDir, err := getRunsDirs()
	if err != nil {
		b.Fatalf("getRunsDirs: %v", err)
	}
	for i := 0; i < 5000; i++ {
		h := &TaskRun{
			ID:        fmt.Sprintf("run-%010d", i),
			Tag:       fmt.Sprintf("hist-%d", i),
			Status:    "COMPLETED",
			Cwd:       home,
			StartTime: time.Now().Add(-time.Hour),
			EndTime:   time.Now().Add(-59 * time.Minute),
		}
		if err := writeRunFileAtomic(historyDir, h); err != nil {
			b.Fatalf("seed history: %v", err)
		}
	}
	// 放一筆不同工作目錄的活躍任務，驗證常規碰撞掃描耗時
	otherCwd := b.TempDir()
	if err := saveRun(&TaskRun{
		ID:        "run-active-bench",
		Tag:       "active-bench",
		PID:       os.Getpid(),
		Target:    "claude",
		Cwd:       otherCwd,
		Status:    "RUNNING",
		StartTime: time.Now(),
		Heartbeat: time.Now(),
	}); err != nil {
		b.Fatalf("save active: %v", err)
	}

	targetCwd := b.TempDir()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := checkCollision(targetCwd, false); err != nil {
			b.Fatalf("unexpected collision: %v", err)
		}
	}
}

// BenchmarkChoosePromptDeliveryAndArgs 量測長 Prompt 交付判斷與參數組裝吞吐量。
func BenchmarkChoosePromptDeliveryAndArgs(b *testing.B) {
	adapters, err := loadAdapters()
	if err != nil {
		b.Fatalf("loadAdapters: %v", err)
	}
	claude := adapters["claude"]
	longPrompt := strings.Repeat("程式碼審查段落\n", 1024)
	b.SetBytes(int64(len(longPrompt)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mode := choosePromptDelivery(claude, longPrompt, "claude")
		args, stdin := promptArgs(claude, mode, longPrompt, "")
		if len(args) == 0 || len(stdin) == 0 {
			b.Fatal("unexpected empty delivery")
		}
	}
}

// BenchmarkCombinePromptAndStdin_64KB 量測 -prompt 與 64 KB 管道輸入合併的吞吐量。
func BenchmarkCombinePromptAndStdin_64KB(b *testing.B) {
	piped := strings.Repeat("diff --git a/main.go b/main.go\n+line\n", 1800)
	b.SetBytes(int64(len(piped)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := combinePromptAndStdin("請執行嚴格代碼審查", piped)
		if len(out) < len(piped) {
			b.Fatal("combined output truncated")
		}
	}
}
