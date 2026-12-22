package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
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
		{"codex.cmd 短 prompt 也走 stdin", ad["codex"], short, `C:\bin\codex.cmd`, deliverStdin},
		{"副檔名大寫的批次檔", ad["codex"], short, `C:\bin\CODEX.BAT`, deliverStdin},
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

// TestHelperProcess 供整合測試啟動真實跨平台子行程（標準 Go os/exec 測試模式）。
func TestHelperProcess(t *testing.T) {
	if os.Getenv("CALL_AGENT_TEST_HELPER") != "1" {
		return
	}
	mode := os.Getenv("CALL_AGENT_TEST_MODE")
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}

	switch mode {
	case "echo":
		stdinBytes, _ := io.ReadAll(os.Stdin)
		fileLen := 0
		for i := 0; i < len(args)-1; i++ {
			if args[i] == "--add-dir" {
				if data, err := os.ReadFile(filepath.Join(args[i+1], "prompt.md")); err == nil {
					fileLen = len(data)
				}
			}
		}
		fmt.Printf("ARGS=%s|STDIN_LEN=%d|FILE_LEN=%d\n", strings.Join(args, " "), len(stdinBytes), fileLen)
		os.Exit(0)
	case "fail3":
		fmt.Fprintln(os.Stderr, `AGY_ERROR: {"canonical_status":"RESOURCE_EXHAUSTED","error_code":429}`)
		os.Exit(3)
	case "sleep":
		time.Sleep(5 * time.Second)
		os.Exit(0)
	default:
		os.Exit(0)
	}
}

func withHelperCommandFactory(t *testing.T, mode string) {
	t.Helper()
	origFactory := commandFactory
	origInterval := heartbeatInterval
	heartbeatInterval = 25 * time.Millisecond
	commandFactory = func(ctx context.Context, name string, arg ...string) *exec.Cmd {
		cs := append([]string{"-test.run=TestHelperProcess", "--"}, arg...)
		cmd := exec.CommandContext(ctx, os.Args[0], cs...)
		cmd.Env = append(os.Environ(),
			"CALL_AGENT_TEST_HELPER=1",
			"CALL_AGENT_TEST_MODE="+mode,
		)
		return cmd
	}
	t.Cleanup(func() {
		commandFactory = origFactory
		heartbeatInterval = origInterval
	})
}

// TestExecuteAgentLifecycle 涵蓋成功、非零失敗碼 (rc=3)、逾時 (rc=124)、碰撞 (rc=2)、未知目標與長 Prompt 交付。
func TestExecuteAgentLifecycle(t *testing.T) {
	t.Setenv("CALL_AGENT_HOME", t.TempDir())
	workDir := t.TempDir()

	// 1. 未知 target
	var out, errBuf bytes.Buffer
	if rc, err := executeAgent("t1", "unknown", "", workDir, "hi", "", 10, true, false, false, false, &out, &errBuf); rc != 1 || err == nil {
		t.Fatalf("未知 target 應回傳 rc=1: rc=%d err=%v", rc, err)
	}

	// 2. 正常完成 + 長 Prompt 走 claude stdin（超過 8 KB）
	withHelperCommandFactory(t, "echo")
	longPrompt := strings.Repeat("review-line\n", 900) // > 10 KB
	out.Reset()
	errBuf.Reset()
	rc, err := executeAgent("claude-long", "claude", "sonnet", workDir, longPrompt, "", 30, true, false, false, false, &out, &errBuf)
	if rc != 0 || err != nil {
		t.Fatalf("claude long prompt 執行失敗: rc=%d err=%v stdout=%s stderr=%s", rc, err, out.String(), errBuf.String())
	}
	wantStdinTag := fmt.Sprintf("STDIN_LEN=%d", len(longPrompt))
	if !strings.Contains(out.String(), wantStdinTag) {
		t.Errorf("claude 長 prompt 未透過 stdin 完整送達: got=%q want contains %q", out.String(), wantStdinTag)
	}

	// 3. 長 Prompt 走 agy 暫存檔 + --add-dir，且執行結束後自動清理暫存目錄
	out.Reset()
	rc, err = executeAgent("agy-long", "agy", "", workDir, longPrompt, "", 30, true, false, false, true, &out, &errBuf)
	if rc != 0 || err != nil {
		t.Fatalf("agy long prompt 執行失敗: rc=%d err=%v", rc, err)
	}
	wantFileTag := fmt.Sprintf("FILE_LEN=%d", len(longPrompt))
	if !strings.Contains(out.String(), wantFileTag) {
		t.Errorf("agy 長 prompt 未透過暫存檔送達: got=%q want contains %q", out.String(), wantFileTag)
	}

	// 4. 模擬 AGY_ERROR 退出碼 3
	withHelperCommandFactory(t, "fail3")
	out.Reset()
	errBuf.Reset()
	rc, _ = executeAgent("agy-quota", "agy", "", workDir, "ping", "", 30, true, false, false, false, &out, &errBuf)
	if rc != 3 {
		t.Errorf("fail3 應保留退出碼 3，got=%d", rc)
	}
	if !strings.Contains(errBuf.String(), "AGY_ERROR") {
		t.Errorf("fail3 應透傳 stderr AGY_ERROR，got=%q", errBuf.String())
	}

	// 5. 模擬逾時 (timeoutSec=1s, helper sleep 5s) -> rc=124 與 TIMEOUT 狀態
	withHelperCommandFactory(t, "sleep")
	out.Reset()
	errBuf.Reset()
	rc, err = executeAgent("slow-task", "claude", "", workDir, "ping", "", 1, true, false, false, false, &out, &errBuf)
	if rc != 124 || err == nil {
		t.Errorf("逾時應回傳 rc=124 與錯誤，got rc=%d err=%v", rc, err)
	}
	resolved, err := resolveResumeTarget("slow-task")
	if err != nil || resolved.Status != "TIMEOUT" || resolved.ExitCode != 124 {
		t.Fatalf("逾時紀錄應落地 history 並可由 resolveResumeTarget 找到: rec=%+v err=%v", resolved, err)
	}

	// 6. 模擬工作區衝突 -> rc=2
	if err := saveRun(&TaskRun{
		ID:        "run-busy-lock",
		Tag:       "busy-lock",
		PID:       os.Getpid(),
		Target:    "claude",
		Cwd:       workDir,
		Status:    "RUNNING",
		StartTime: time.Now(),
		Heartbeat: time.Now(),
	}); err != nil {
		t.Fatalf("seed active lock: %v", err)
	}
	rc, err = executeAgent("", "claude", "", workDir, "ping", "", 10, true, false, false, false, &out, &errBuf)
	if rc != 2 || err == nil {
		t.Errorf("同目錄活躍鎖定應回傳 rc=2，got rc=%d err=%v", rc, err)
	}
}

// TestRunListKillResumeAndPrune 測試 list、kill（真實子行程）、resolveResumeTarget 與 prune 全流程。
func TestRunListKillResumeAndPrune(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CALL_AGENT_HOME", home)
	baseDir, _, historyDir, err := getRunsDirs()
	if err != nil {
		t.Fatalf("getRunsDirs: %v", err)
	}

	// 1. 空註冊表 list
	var buf bytes.Buffer
	if err := runList(&buf); err != nil {
		t.Fatalf("runList empty: %v", err)
	}
	if !strings.Contains(buf.String(), "No active or historical tasks") {
		t.Errorf("空註冊表應顯示無任務訊息: %q", buf.String())
	}

	// 2. 寫入 1 筆死掉的 RUNNING PID（應自動轉 FAILED）、1 筆長路徑 COMPLETED、1 筆舊版扁平檔
	longCwd := filepath.Join(t.TempDir(), "very-long-workspace-directory-name-for-truncation-test")
	_ = saveRun(&TaskRun{
		ID:        "run-dead-pid",
		Tag:       "dead-task",
		PID:       99999999,
		Target:    "agy",
		Cwd:       longCwd,
		Status:    "RUNNING",
		StartTime: time.Now().Add(-2 * time.Minute),
		Heartbeat: time.Now().Add(-2 * time.Minute),
	})
	_ = saveRun(&TaskRun{
		ID:        "run-hist-ok",
		Tag:       "done-task",
		PID:       1234,
		Target:    "claude",
		Cwd:       longCwd,
		Status:    "COMPLETED",
		StartTime: time.Now().Add(-1 * time.Minute),
		EndTime:   time.Now().Add(-30 * time.Second),
	})
	_ = writeRunFileAtomic(baseDir, &TaskRun{
		ID:        "run-legacy-flat",
		Tag:       "legacy-task",
		Status:    "COMPLETED",
		Cwd:       t.TempDir(),
		StartTime: time.Now().Add(-3 * time.Minute),
		EndTime:   time.Now().Add(-2 * time.Minute),
	})

	buf.Reset()
	if err := runList(&buf); err != nil {
		t.Fatalf("runList populated: %v", err)
	}
	listOut := buf.String()
	if !strings.Contains(listOut, "done-task") || !strings.Contains(listOut, "dead-task") || !strings.Contains(listOut, "FAILED") || !strings.Contains(listOut, "...") {
		t.Errorf("runList 輸出缺少預期任務或自動收割狀態:\n%s", listOut)
	}

	// 3. resolveResumeTarget 邊界測試
	if _, err := resolveResumeTarget(""); err == nil {
		t.Errorf("空 tag 應報錯")
	}
	if _, err := resolveResumeTarget("non-existent"); err == nil {
		t.Errorf("不存在 tag 應報錯")
	}
	if got, err := resolveResumeTarget("done-task"); err != nil || got.ID != "run-hist-ok" {
		t.Errorf("resolveResumeTarget(done-task) 應命中 history 紀錄: got=%+v err=%v", got, err)
	}

	// 4. 啟動真實子行程並以 runKill 終止
	sleepCmd := exec.Command(os.Args[0], "-test.run=TestHelperProcess", "--")
	sleepCmd.Env = append(os.Environ(), "CALL_AGENT_TEST_HELPER=1", "CALL_AGENT_TEST_MODE=sleep")
	configureCmdProcessGroup(sleepCmd)
	if err := sleepCmd.Start(); err != nil {
		t.Fatalf("start helper sleep process: %v", err)
	}
	childPID := sleepCmd.Process.Pid
	t.Cleanup(func() {
		_ = sleepCmd.Wait()
	})

	_ = saveRun(&TaskRun{
		ID:        "run-live-kill",
		Tag:       "kill-target",
		PID:       childPID,
		Target:    "claude",
		Cwd:       t.TempDir(),
		Status:    "RUNNING",
		StartTime: time.Now(),
		Heartbeat: time.Now(),
	})

	// 活躍中任務不可直接 resume
	if _, err := resolveResumeTarget("kill-target"); err == nil {
		t.Errorf("執行中任務應拒絕 resume")
	}

	// runKill 無參數報錯
	buf.Reset()
	if err := runKill([]string{}, &buf); err == nil {
		t.Errorf("runKill 未帶參數應報錯")
	}
	// runKill 未命中任何任務
	buf.Reset()
	if err := runKill([]string{"-tag", "nobody"}, &buf); err != nil || !strings.Contains(buf.String(), "No matching") {
		t.Errorf("runKill 未命中應友善提示: out=%q err=%v", buf.String(), err)
	}
	// runKill 實際終止子行程
	buf.Reset()
	if err := runKill([]string{"-tag", "kill-target"}, &buf); err != nil || !strings.Contains(buf.String(), "Successfully terminated 1") {
		t.Fatalf("runKill 終止失敗: out=%q err=%v", buf.String(), err)
	}
	_ = sleepCmd.Wait()

	// 5. runPrune 清理 history 與 legacy 檔
	for i := 0; i < 5; i++ {
		_ = writeRunFileAtomic(historyDir, &TaskRun{
			ID:        fmt.Sprintf("run-extra-%02d", i),
			Tag:       "extra",
			Status:    "COMPLETED",
			StartTime: time.Now(),
		})
	}
	buf.Reset()
	if err := runPrune([]string{"-keep", "2", "-legacy=true"}, &buf); err != nil {
		t.Fatalf("runPrune: %v", err)
	}
	if !strings.Contains(buf.String(), "1 legacy record(s)") {
		t.Errorf("runPrune 應清除舊版扁平檔: %q", buf.String())
	}
	entries, _ := os.ReadDir(historyDir)
	if len(entries) != 2 {
		t.Errorf("runPrune -keep 2 後應剩 2 筆 history，實際 %d 筆", len(entries))
	}
}

// TestLoadAdaptersAndResolveBinaryPath 驗證 adapter 載入與執行檔路徑解析 fallback。
func TestLoadAdaptersAndResolveBinaryPath(t *testing.T) {
	adapters, err := loadAdapters()
	if err != nil {
		t.Fatalf("loadAdapters: %v", err)
	}
	for _, k := range []string{"agy", "claude", "codex"} {
		if _, ok := adapters[k]; !ok {
			t.Errorf("loadAdapters 缺少內建 target %q", k)
		}
	}
	if got := resolveBinaryPath("definitely-nonexistent-agent-cli-xyz"); got != "definitely-nonexistent-agent-cli-xyz" {
		t.Errorf("找不到執行檔時應原樣回傳名稱，got=%q", got)
	}
}

// TestGetRunsDirsPrecedence 驗證註冊表目錄優先序：CALL_AGENT_RUNS_DIR > CALL_AGENT_HOME > os.UserCacheDir。
func TestGetRunsDirsPrecedence(t *testing.T) {
	// 1. CALL_AGENT_RUNS_DIR 具有最高優先序（直接指定 runs 根目錄）
	directDir := filepath.Join(t.TempDir(), "custom-runs")
	homeDir := t.TempDir()
	t.Setenv("CALL_AGENT_RUNS_DIR", directDir)
	t.Setenv("CALL_AGENT_HOME", homeDir)

	base, active, history, err := getRunsDirs()
	if err != nil {
		t.Fatalf("getRunsDirs with CALL_AGENT_RUNS_DIR: %v", err)
	}
	if base != directDir || active != filepath.Join(directDir, "active") || history != filepath.Join(directDir, "history") {
		t.Errorf("CALL_AGENT_RUNS_DIR 應優先於 CALL_AGENT_HOME，got base=%q active=%q history=%q", base, active, history)
	}

	// 2. 未設 CALL_AGENT_RUNS_DIR 時回退至 CALL_AGENT_HOME/runs
	t.Setenv("CALL_AGENT_RUNS_DIR", "")
	base, _, _, err = getRunsDirs()
	if err != nil {
		t.Fatalf("getRunsDirs with CALL_AGENT_HOME: %v", err)
	}
	wantHomeRuns := filepath.Join(homeDir, "runs")
	if base != wantHomeRuns {
		t.Errorf("expected %q, got %q", wantHomeRuns, base)
	}

	// 3. 兩者皆未設時回退至 os.UserCacheDir()/call-agent/runs
	t.Setenv("CALL_AGENT_HOME", "")
	base, _, _, err = getRunsDirs()
	if err != nil {
		t.Fatalf("getRunsDirs default: %v", err)
	}
	if cacheDir, cacheErr := os.UserCacheDir(); cacheErr == nil && cacheDir != "" {
		wantDefault := filepath.Join(cacheDir, "call-agent", "runs")
		if base != wantDefault {
			t.Errorf("expected default %q, got %q", wantDefault, base)
		}
	}
}

func isValidUUIDv4(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		case 14:
			if c != '4' {
				return false
			}
		case 19:
			if c != '8' && c != '9' && c != 'a' && c != 'b' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return false
			}
		}
	}
	return true
}

// TestNewUUIDv4 驗證純標準庫 UUID v4 格式與唯一性。
func TestNewUUIDv4(t *testing.T) {
	seen := make(map[string]bool, 100)
	for i := 0; i < 100; i++ {
		u, err := newUUIDv4()
		if err != nil {
			t.Fatalf("newUUIDv4: %v", err)
		}
		if !isValidUUIDv4(u) {
			t.Fatalf("invalid UUID v4 format: %q", u)
		}
		if seen[u] {
			t.Fatalf("duplicate UUID generated: %q", u)
		}
		seen[u] = true
	}
}

// TestSessionIDArgsAndExplicitOverrides 驗證 --session-id / --resume 組裝與 raw-args 顯式覆寫保護。
func TestSessionIDArgsAndExplicitOverrides(t *testing.T) {
	ad := testAdapters(t)
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	const sampleID = "11111111-2222-4333-8444-555555555555"

	// 1. 新啟動 claude 帶 sessionID -> --session-id <uuid>
	got := buildCommandArgsWithSession(ad["claude"], "sonnet", repo, "", true, false, false, sampleID)
	want := []string{"--session-id", sampleID, "--dangerously-skip-permissions", "--model", "sonnet"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("claude init with sessionID: got=%q want=%q", got, want)
	}

	// 2. resume claude 帶 sessionID -> --resume <uuid>（取代 -c）
	got = buildCommandArgsWithSession(ad["claude"], "sonnet", repo, "", true, true, false, sampleID)
	want = []string{"--resume", sampleID, "--dangerously-skip-permissions", "--model", "sonnet"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("claude resume with sessionID: got=%q want=%q", got, want)
	}

	// 3. 顯式 -raw-args 帶 --resume / --session-id / -c（含 = 語法）不重複注入
	for _, raw := range []string{
		"--resume " + sampleID,
		"--resume=" + sampleID,
		"-r " + sampleID,
		"--session-id " + sampleID,
		"--session-id=" + sampleID,
	} {
		expID, hasSess, hasRes, _ := extractExplicitSessionFlag(raw, ad["claude"])
		if expID != sampleID || (!hasSess && !hasRes) {
			t.Errorf("extractExplicitSessionFlag(%q): got id=%q hasSess=%v hasRes=%v", raw, expID, hasSess, hasRes)
		}
		initArgs := buildCommandArgsWithSession(ad["claude"], "", repo, raw, false, false, false, "99999999-8888-4777-8666-555555555555")
		for _, a := range initArgs {
			if a == "99999999-8888-4777-8666-555555555555" {
				t.Errorf("raw-args %q should suppress auto session_id injection: %q", raw, initArgs)
			}
		}
	}
	resOverride := buildCommandArgsWithSession(ad["claude"], "", repo, "--resume "+sampleID, false, true, false, "99999999-8888-4777-8666-555555555555")
	if strings.Contains(strings.Join(resOverride, " "), "-c") || strings.Contains(strings.Join(resOverride, " "), "99999999") {
		t.Errorf("resume with explicit --resume raw-args should not inject -c or old id: %q", resOverride)
	}
	initCont := buildCommandArgsWithSession(ad["claude"], "", repo, "-c", false, false, false, sampleID)
	if strings.Contains(strings.Join(initCont, " "), "--session-id") {
		t.Errorf("explicit -c in raw-args should suppress --session-id injection: %q", initCont)
	}

	// 4. agy / codex 未宣告 session_id_flag -> 不受影響
	agyInit := buildCommandArgsWithSession(ad["agy"], "", repo, "", false, false, false, sampleID)
	if strings.Contains(strings.Join(agyInit, " "), sampleID) {
		t.Errorf("agy should not inject session_id without session_id_flag: %q", agyInit)
	}
	codexRes := buildCommandArgsWithSession(ad["codex"], "", repo, "", false, true, false, sampleID)
	if !reflect.DeepEqual(codexRes, []string{"exec", "resume", "--last"}) {
		t.Errorf("codex resume without resume_flag should stay exec resume --last: %q", codexRes)
	}
}

// TestParallelClaudeSessionResumeIsolation 透過真實子行程驗證同目錄並行 -force 任務各自綁定獨立 UUID，
// 續跑與二次續跑皆精確使用原 UUID 而非 -c。
func TestParallelClaudeSessionResumeIsolation(t *testing.T) {
	t.Setenv("CALL_AGENT_HOME", t.TempDir())
	workDir := t.TempDir()
	withHelperCommandFactory(t, "echo")

	var outA, outB, errBuf bytes.Buffer
	if rc, err := executeAgent("fig-a", "claude", "", workDir, "draw A", "", 30, true, true, false, false, &outA, &errBuf); rc != 0 || err != nil {
		t.Fatalf("fig-a failed: rc=%d err=%v", rc, err)
	}
	if rc, err := executeAgent("fig-b", "claude", "", workDir, "draw B", "", 30, true, true, false, false, &outB, &errBuf); rc != 0 || err != nil {
		t.Fatalf("fig-b failed: rc=%d err=%v", rc, err)
	}

	runA, err := resolveResumeTarget("fig-a")
	if err != nil {
		t.Fatalf("resolve fig-a: %v", err)
	}
	runB, err := resolveResumeTarget("fig-b")
	if err != nil {
		t.Fatalf("resolve fig-b: %v", err)
	}
	if !isValidUUIDv4(runA.SessionID) || !isValidUUIDv4(runB.SessionID) {
		t.Fatalf("expected valid UUIDv4 session IDs, got A=%q B=%q", runA.SessionID, runB.SessionID)
	}
	if runA.SessionID == runB.SessionID {
		t.Fatalf("parallel tasks collided on same session ID: %q", runA.SessionID)
	}
	if !strings.Contains(outA.String(), "--session-id "+runA.SessionID) {
		t.Errorf("fig-a missing --session-id arg: %q", outA.String())
	}
	if !strings.Contains(outB.String(), "--session-id "+runB.SessionID) {
		t.Errorf("fig-b missing --session-id arg: %q", outB.String())
	}

	// Resume fig-a -> must pass --resume <uuidA>, NOT -c or --session-id, and persist uuidA for chained resume
	time.Sleep(5 * time.Millisecond)
	var resOut bytes.Buffer
	if rc, err := executeAgentWithSession("fig-a", "claude", "", workDir, "continue A", "", 30, true, true, true, false, runA.SessionID, &resOut, &errBuf); rc != 0 || err != nil {
		t.Fatalf("resume fig-a failed: rc=%d err=%v", rc, err)
	}
	if !strings.Contains(resOut.String(), "--resume "+runA.SessionID) {
		t.Errorf("resume fig-a did not use --resume %s: %q", runA.SessionID, resOut.String())
	}
	if strings.Contains(resOut.String(), " -c ") || strings.Contains(resOut.String(), "ARGS=-c ") || strings.Contains(resOut.String(), "--session-id") {
		t.Errorf("resume fig-a should not pass -c or --session-id: %q", resOut.String())
	}
	runA2, err := resolveResumeTarget("fig-a")
	if err != nil || runA2.SessionID != runA.SessionID {
		t.Fatalf("chained resume lost fig-a session_id: got=%q want=%q err=%v", runA2.SessionID, runA.SessionID, err)
	}

	// Explicit -raw-args "--resume <custom>" records custom ID without injecting --session-id
	const customID = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	var rawOut bytes.Buffer
	if rc, err := executeAgent("fig-raw", "claude", "", workDir, "resume raw", "--resume "+customID, 30, true, true, false, false, &rawOut, &errBuf); rc != 0 || err != nil {
		t.Fatalf("fig-raw failed: rc=%d err=%v", rc, err)
	}
	if strings.Contains(rawOut.String(), "--session-id") || !strings.Contains(rawOut.String(), "--resume "+customID) {
		t.Errorf("fig-raw args unexpected: %q", rawOut.String())
	}
	runRaw, err := resolveResumeTarget("fig-raw")
	if err != nil || runRaw.SessionID != customID {
		t.Fatalf("fig-raw did not persist explicit session_id: got=%q want=%q err=%v", runRaw.SessionID, customID, err)
	}
}
