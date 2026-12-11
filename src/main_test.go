package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// testAdapters 從內建預設設定取 adapter，確保測試與實際出貨的宣告一致
func testAdapters(t *testing.T) map[string]AdapterConfig {
	t.Helper()
	var adapters map[string]AdapterConfig
	if err := json.Unmarshal([]byte(defaultAdaptersJSON), &adapters); err != nil {
		t.Fatalf("defaultAdaptersJSON 無法解析: %v", err)
	}
	return adapters
}

// TestReferencesAdaptersMatchDefault 確保 references/adapters.json 與內建預設同步（loadAdapters 優先讀該檔，不一致時新欄位不會生效）
func TestReferencesAdaptersMatchDefault(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "references", "adapters.json"))
	if err != nil {
		t.Skipf("找不到 references/adapters.json: %v", err)
	}
	var fromFile map[string]AdapterConfig
	if err := json.Unmarshal(data, &fromFile); err != nil {
		t.Fatalf("references/adapters.json 無法解析: %v", err)
	}
	if !reflect.DeepEqual(fromFile, testAdapters(t)) {
		t.Errorf("references/adapters.json 與 defaultAdaptersJSON 不一致")
	}
}

// TestChoosePromptDelivery 檢查長度門檻、批次檔與各 target 的交付方式
func TestChoosePromptDelivery(t *testing.T) {
	ad := testAdapters(t)
	short := "只回覆 OK"
	atLimit := strings.Repeat("a", longPromptThreshold)
	long := strings.Repeat("a", longPromptThreshold+1)

	cases := []struct {
		name    string
		adapter AdapterConfig
		prompt  string
		bin     string
		want    promptDelivery
	}{
		{"空 prompt", ad["claude"], "", `C:\bin\claude.exe`, deliverArg},
		{"claude 短 prompt 維持參數", ad["claude"], short, `C:\bin\claude.exe`, deliverArg},
		{"claude 剛好門檻維持參數", ad["claude"], atLimit, `C:\bin\claude.exe`, deliverArg},
		{"claude 超過門檻走 stdin", ad["claude"], long, `C:\bin\claude.exe`, deliverStdin},
		{"codex exe 短 prompt 維持參數", ad["codex"], short, `C:\bin\codex.exe`, deliverArg},
		{"codex 長 prompt 走 stdin", ad["codex"], long, `C:\bin\codex.exe`, deliverStdin},
		{"codex.cmd 短 prompt 也走 stdin", ad["codex"], short, `D:\npm\codex.cmd`, deliverStdin},
		{"副檔名大寫的批次檔", ad["codex"], short, `D:\npm\CODEX.BAT`, deliverStdin},
		{"agy 短 prompt 維持參數", ad["agy"], short, `C:\agy\agy.exe`, deliverArg},
		{"agy 長 prompt 走暫存檔", ad["agy"], long, `C:\agy\agy.exe`, deliverFile},
		{"未宣告 long_prompt 的 adapter 維持參數", AdapterConfig{PromptFlag: "-p"}, long, `x.exe`, deliverArg},
		// 門檻以位元組計：中文一字 3 bytes，2731 字已超過 8 KB
		{"中文以位元組計算", ad["claude"], strings.Repeat("中", 2731), `claude.exe`, deliverStdin},
	}
	for _, c := range cases {
		if got := choosePromptDelivery(c.adapter, c.prompt, c.bin); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// TestPromptArgs 檢查各交付方式產生的參數與 stdin 內容
func TestPromptArgs(t *testing.T) {
	ad := testAdapters(t)
	prompt := strings.Repeat("x", 100)

	args, stdin := promptArgs(ad["claude"], deliverArg, prompt, "")
	if !reflect.DeepEqual(args, []string{"-p", prompt}) || stdin != "" {
		t.Errorf("claude 參數模式: args=%q stdin=%q", args, stdin)
	}

	args, stdin = promptArgs(ad["claude"], deliverStdin, prompt, "")
	if !reflect.DeepEqual(args, []string{"-p"}) || stdin != prompt {
		t.Errorf("claude stdin 模式應只留 -p 開關: args=%q stdin 長度=%d", args, len(stdin))
	}

	args, stdin = promptArgs(ad["codex"], deliverArg, prompt, "")
	if !reflect.DeepEqual(args, []string{prompt}) || stdin != "" {
		t.Errorf("codex 參數模式: args=%q", args)
	}

	args, stdin = promptArgs(ad["codex"], deliverStdin, prompt, "")
	if !reflect.DeepEqual(args, []string{"-"}) || stdin != prompt {
		t.Errorf("codex stdin 模式應帶 '-': args=%q", args)
	}

	file := filepath.Join(t.TempDir(), "prompt.md")
	args, stdin = promptArgs(ad["agy"], deliverFile, prompt, file)
	if stdin != "" {
		t.Errorf("agy 檔案模式不應寫 stdin")
	}
	if len(args) != 4 || args[0] != "--add-dir" || args[1] != filepath.Dir(file) || args[2] != "-p" {
		t.Fatalf("agy 檔案模式參數不符: %q", args)
	}
	if !strings.Contains(args[3], file) || strings.Contains(args[3], prompt) {
		t.Errorf("agy 指令應只含檔案路徑、不含原 prompt: %q", args[3])
	}
	if len(args[3]) > 1024 {
		t.Errorf("agy 讀檔指令過長: %d bytes", len(args[3]))
	}
}

// TestWritePromptFile 檢查暫存檔內容與清理
func TestWritePromptFile(t *testing.T) {
	prompt := "第一行\n第二行 % ^ \"quote\""
	path, cleanup, err := writePromptFile(prompt)
	if err != nil {
		t.Fatalf("writePromptFile: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != prompt {
		t.Fatalf("暫存檔內容不符: %q, err=%v", got, err)
	}
	cleanup()
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("cleanup 後暫存目錄仍存在")
	}
}

// TestNeedsSkipGitCheck 檢查 git repo 偵測（含 .git 為檔案的 worktree）與重複旗標
func TestNeedsSkipGitCheck(t *testing.T) {
	ad := testAdapters(t)
	codex := ad["codex"]

	// t.TempDir() 位於系統暫存目錄，正常情況不在任何 git repo 內
	plain := t.TempDir()
	if insideGitRepo(plain) {
		t.Skipf("暫存目錄 %s 位於 git repo 內，無法測試非 repo 情境", plain)
	}
	if !needsSkipGitCheck(codex, plain, "") {
		t.Errorf("非 git 目錄應補上 skip 旗標")
	}
	if needsSkipGitCheck(codex, plain, "--json --skip-git-repo-check") {
		t.Errorf("raw-args 已帶旗標時不應重複補上")
	}
	if needsSkipGitCheck(ad["claude"], plain, "") {
		t.Errorf("未宣告 skip_git_check 的 adapter 不應補旗標")
	}

	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	if needsSkipGitCheck(codex, nested, "") {
		t.Errorf("git repo 的子目錄不應補 skip 旗標")
	}

	worktree := t.TempDir()
	if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: /elsewhere\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if needsSkipGitCheck(codex, worktree, "") {
		t.Errorf(".git 為檔案（worktree）時應視為 git repo")
	}
}

// TestCombinePromptAndStdin 驗證 cat file | call-agent -prompt "..." 不會靜默丟棄 STDIN
func TestCombinePromptAndStdin(t *testing.T) {
	piped, err := readPipedStdin(strings.NewReader("diff --git a/foo.go b/foo.go\n+ok\n"), false)
	if err != nil {
		t.Fatalf("readPipedStdin: %v", err)
	}
	combined := combinePromptAndStdin("進行代碼審查", piped)
	if !strings.Contains(combined, "進行代碼審查") || !strings.Contains(combined, "diff --git a/foo.go") {
		t.Fatalf("combinePromptAndStdin 遺失指示或管道內容: %q", combined)
	}

	// 互動終端（isTTY=true）不應讀取 stdin
	ttyOut, err := readPipedStdin(strings.NewReader("ignored"), true)
	if err != nil || ttyOut != "" {
		t.Fatalf("isTTY=true 應回傳空字串: got=%q err=%v", ttyOut, err)
	}

	// 僅有管道或僅有 -prompt 皆應保留原值
	if got := combinePromptAndStdin("", "  only stdin  "); got != "only stdin" {
		t.Errorf("stdin-only: got=%q", got)
	}
	if got := combinePromptAndStdin("  only prompt  ", ""); got != "only prompt" {
		t.Errorf("prompt-only: got=%q", got)
	}

	// 合併後超過 8 KB 時應自動切換為 stdin/file 交付，避免觸發 Windows 命令行上限
	ad := testAdapters(t)
	bigStdin := strings.Repeat("x", longPromptThreshold+100)
	bigCombined := combinePromptAndStdin("請摘要", bigStdin)
	if got := choosePromptDelivery(ad["claude"], bigCombined, `claude.exe`); got != deliverStdin {
		t.Errorf("合併後長 prompt 給 claude 應走 stdin，got=%d", got)
	}
	if got := choosePromptDelivery(ad["agy"], bigCombined, `agy.exe`); got != deliverFile {
		t.Errorf("合併後長 prompt 給 agy 應走暫存檔，got=%d", got)
	}
}

// TestBuildCommandArgsCodexResume 驗證 codex resume 組裝 exec resume --last，且不影響 claude/agy 的 -c
func TestBuildCommandArgsCodexResume(t *testing.T) {
	ad := testAdapters(t)
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0755); err != nil {
		t.Fatal(err)
	}

	codexResume := buildCommandArgs(ad["codex"], "o3", repo, "", true, true, true)
	wantCodex := []string{"exec", "resume", "--last", "-m", "o3", "--json"}
	if !reflect.DeepEqual(codexResume, wantCodex) {
		t.Errorf("codex resume args 不符: got=%q want=%q", codexResume, wantCodex)
	}

	claudeResume := buildCommandArgs(ad["claude"], "sonnet", repo, "", true, true, false)
	wantClaude := []string{"-c", "--dangerously-skip-permissions", "--model", "sonnet"}
	if !reflect.DeepEqual(claudeResume, wantClaude) {
		t.Errorf("claude resume args 不符: got=%q want=%q", claudeResume, wantClaude)
	}

	agyResume := buildCommandArgs(ad["agy"], "", repo, "--effort high", false, true, true)
	wantAgy := []string{"-c", "--output-format", "json", "--effort", "high"}
	if !reflect.DeepEqual(agyResume, wantAgy) {
		t.Errorf("agy resume args 不符: got=%q want=%q", agyResume, wantAgy)
	}
}

// TestHeartbeatNoDataRaceAndNoStatusOverwrite 在 -race 下高頻觸發心跳並結束任務，確認零競爭且最終狀態不被覆寫
func TestHeartbeatNoDataRaceAndNoStatusOverwrite(t *testing.T) {
	t.Setenv("CALL_AGENT_HOME", t.TempDir())
	var mu sync.Mutex
	rec := &TaskRun{
		ID:        "run-race-check",
		Tag:       "race-test",
		PID:       os.Getpid(),
		Target:    "claude",
		Cwd:       t.TempDir(),
		StartTime: time.Now(),
		Heartbeat: time.Now(),
		Status:    "RUNNING",
	}
	if err := saveRun(rec); err != nil {
		t.Fatalf("initial saveRun: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	beats := 0
	stop := startHeartbeat(ctx, 5*time.Millisecond, func(now time.Time) {
		mu.Lock()
		rec.Heartbeat = now
		beats++
		_ = saveRun(rec)
		mu.Unlock()
	})

	time.Sleep(35 * time.Millisecond)
	stop()

	mu.Lock()
	rec.Status = "COMPLETED"
	rec.EndTime = time.Now()
	if err := saveRun(rec); err != nil {
		mu.Unlock()
		t.Fatalf("final saveRun: %v", err)
	}
	gotBeats := beats
	mu.Unlock()

	if gotBeats == 0 {
		t.Fatalf("預期至少觸發一次心跳，got=0")
	}
	runs, err := loadRuns()
	if err != nil || len(runs) != 1 {
		t.Fatalf("loadRuns 預期 1 筆: len=%d err=%v", len(runs), err)
	}
	if runs[0].Status != "COMPLETED" {
		t.Fatalf("結束狀態遭心跳覆寫: got=%s want=COMPLETED", runs[0].Status)
	}
}

// TestProcessAliveCurrentPID 確認跨平台行程存活偵測對自身 PID 與無效 PID 的行為一致
func TestProcessAliveCurrentPID(t *testing.T) {
	if !isProcessAlive(os.Getpid()) {
		t.Errorf("自身 PID %d 應判定為存活", os.Getpid())
	}
	if isProcessAlive(0) || isProcessAlive(-1) {
		t.Errorf("PID <= 0 不應判定為存活")
	}
}

// TestRunsPartitionActiveHistoryAndCollision 驗證 active/history 分流、Prompt 摘要截斷與互斥鎖僅掃 active/
func TestRunsPartitionActiveHistoryAndCollision(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CALL_AGENT_HOME", home)
	_, activeDir, historyDir, err := getRunsDirs()
	if err != nil {
		t.Fatalf("getRunsDirs: %v", err)
	}

	// 預先塞入 250 筆歷史紀錄（模擬大量歷史檔）
	for i := 0; i < 250; i++ {
		h := &TaskRun{
			ID:        fmt.Sprintf("run-%010d", i),
			Tag:       fmt.Sprintf("hist-%d", i),
			Status:    "COMPLETED",
			Cwd:       t.TempDir(),
			StartTime: time.Now().Add(-time.Hour),
			EndTime:   time.Now().Add(-59 * time.Minute),
		}
		if err := writeRunFileAtomic(historyDir, h); err != nil {
			t.Fatalf("seed history: %v", err)
		}
	}

	workDir := t.TempDir()
	longChinesePrompt := strings.Repeat("程式碼審查測試", 120) // 840 runes > 500
	active := &TaskRun{
		ID:        "run-9999999999",
		Tag:       "live-task",
		PID:       os.Getpid(),
		Target:    "claude",
		Cwd:       workDir,
		Prompt:    longChinesePrompt,
		StartTime: time.Now(),
		Heartbeat: time.Now(),
		Status:    "RUNNING",
	}
	if err := saveRun(active); err != nil {
		t.Fatalf("save active: %v", err)
	}
	if _, err := os.Stat(filepath.Join(activeDir, active.ID+".json")); err != nil {
		t.Fatalf("RUNNING 任務應寫入 active/: %v", err)
	}

	// 同一工作目錄應被互斥鎖攔截，不同目錄或 --force 則放行
	if err := checkCollision(workDir, false); err == nil {
		t.Errorf("相同工作目錄存在活躍任務時應觸發衝突錯誤")
	}
	if err := checkCollision(workDir, true); err != nil {
		t.Errorf("--force 應跳過衝突檢查: %v", err)
	}
	if err := checkCollision(t.TempDir(), false); err != nil {
		t.Errorf("不同工作目錄不應衝突: %v", err)
	}

	// 結束後應移出 active/、寫入 history/、安全截斷中文 Prompt、並自動裁剪 history 至 <= defaultHistoryLimit
	active.Status = "COMPLETED"
	active.EndTime = time.Now()
	if err := saveRun(active); err != nil {
		t.Fatalf("finalize run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(activeDir, active.ID+".json")); !os.IsNotExist(err) {
		t.Errorf("結束後的任務應從 active/ 移除")
	}
	histPath := filepath.Join(historyDir, active.ID+".json")
	data, err := os.ReadFile(histPath)
	if err != nil {
		t.Fatalf("結束後的任務應落盤於 history/: %v", err)
	}
	var saved TaskRun
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("unmarshal history: %v", err)
	}
	if !utf8.ValidString(saved.Prompt) || utf8.RuneCountInString(saved.Prompt) > maxStoredPromptRunes+3 {
		t.Errorf("history Prompt 未安全截斷: valid=%v runes=%d", utf8.ValidString(saved.Prompt), utf8.RuneCountInString(saved.Prompt))
	}
	entries, err := os.ReadDir(historyDir)
	if err != nil {
		t.Fatalf("readdir history: %v", err)
	}
	if len(entries) > defaultHistoryLimit {
		t.Errorf("history 應自動裁剪至 <= %d 筆，實際 %d 筆", defaultHistoryLimit, len(entries))
	}
	if err := checkCollision(workDir, false); err != nil {
		t.Errorf("任務結束後同目錄應解除鎖定: %v", err)
	}
}

// TestMakeRunContextUnlimitedAndTimed 驗證 -timeout 0 不設 deadline、正值正確設定 deadline
func TestMakeRunContextUnlimitedAndTimed(t *testing.T) {
	ctx0, cancel0 := makeRunContext(context.Background(), 0)
	defer cancel0()
	if _, hasDeadline := ctx0.Deadline(); hasDeadline {
		t.Errorf("timeoutSec=0 不應設定 deadline")
	}
	if ctx0.Err() != nil {
		t.Errorf("timeoutSec=0 不應立即過期: %v", ctx0.Err())
	}

	ctxT, cancelT := makeRunContext(context.Background(), 10)
	defer cancelT()
	if _, hasDeadline := ctxT.Deadline(); !hasDeadline {
		t.Errorf("timeoutSec=10 應設定 deadline")
	}
}

// TestTruncateRunesUTF8 確認多位元組中文截斷不會產生無效 UTF-8
func TestTruncateRunesUTF8(t *testing.T) {
	s := "中文測試截斷邊界檢查"
	got := truncateRunes(s, 4)
	if got != "中文測試..." || !utf8.ValidString(got) {
		t.Errorf("truncateRunes got=%q valid=%v", got, utf8.ValidString(got))
	}
	if unchanged := truncateRunes(s, 20); unchanged != s {
		t.Errorf("未超過長度不應截斷: got=%q", unchanged)
	}
}
