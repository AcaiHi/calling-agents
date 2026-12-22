package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
	"unicode/utf8"
)

// version 可透過 -ldflags "-X main.version=v1.2.0" 於發佈時注入。
var version = "dev"

const (
	defaultTimeoutSec    = 600
	defaultHistoryLimit  = 200
	maxStoredPromptRunes = 500
)

type AdapterConfig struct {
	Binary           string `json:"binary"`
	PromptFlag       string `json:"prompt_flag"`
	ModelFlag        string `json:"model_flag"`
	JsonFlag         string `json:"json_flag"`
	SchemaFlag       string `json:"schema_flag"`
	ContinueFlag     string `json:"continue_flag"`
	ConversationFlag string `json:"conversation_flag"`
	ExecSubcommand   string `json:"exec_subcommand"`
	SandboxFlag      string `json:"sandbox_flag"`
	SessionIDFlag    string `json:"session_id_flag,omitempty"`
	ResumeFlag       string `json:"resume_flag"`
	ResumeSubcommand string `json:"resume_subcommand"`
	PermissionSkip   string `json:"permission_skip"`
	// LongPrompt 指定長 prompt 改走的管道："stdin" 由子程序 stdin 讀入，"file" 寫成暫存檔再請子程序讀檔；空字串代表一律放命令列參數
	LongPrompt string `json:"long_prompt"`
	// StdinPromptArg 是告訴子程序「prompt 從 stdin 讀」的位置參數（codex exec 用 "-"）
	StdinPromptArg string `json:"stdin_prompt_arg"`
	// AddDirFlag 用於 file 模式，把暫存檔所在目錄加入子程序可讀取的工作區
	AddDirFlag string `json:"add_dir_flag"`
	// SkipGitCheck 是工作目錄不在 git repo 內時要補上的旗標
	SkipGitCheck string `json:"skip_git_check"`
}

type TaskRun struct {
	ID        string    `json:"id"`
	Tag       string    `json:"tag"`
	PID       int       `json:"pid"`
	Target    string    `json:"target"`
	Model     string    `json:"model,omitempty"`
	SessionID string    `json:"session_id,omitempty"`
	Cwd       string    `json:"cwd"`
	Prompt    string    `json:"prompt"`
	StartTime time.Time `json:"start_time"`
	Heartbeat time.Time `json:"heartbeat"`
	EndTime   time.Time `json:"end_time,omitempty"`
	Status    string    `json:"status"` // "RUNNING", "COMPLETED", "FAILED", "KILLED", "TIMEOUT"
	ExitCode  int       `json:"exit_code"`
}

const defaultAdaptersJSON = `{
  "agy": {
    "binary": "agy",
    "prompt_flag": "-p",
    "model_flag": "--model",
    "json_flag": "--output-format json",
    "schema_flag": "--json-schema",
    "continue_flag": "-c",
    "conversation_flag": "--conversation",
    "permission_skip": "--dangerously-skip-permissions",
    "long_prompt": "file",
    "add_dir_flag": "--add-dir"
  },
  "claude": {
    "binary": "claude",
    "prompt_flag": "-p",
    "model_flag": "--model",
    "json_flag": "--output-format json",
    "continue_flag": "-c",
    "session_id_flag": "--session-id",
    "resume_flag": "--resume",
    "permission_skip": "--dangerously-skip-permissions",
    "long_prompt": "stdin"
  },
  "codex": {
    "binary": "codex",
    "exec_subcommand": "exec",
    "model_flag": "-m",
    "json_flag": "--json",
    "sandbox_flag": "--sandbox",
    "resume_subcommand": "resume",
    "long_prompt": "stdin",
    "stdin_prompt_arg": "-",
    "skip_git_check": "--skip-git-repo-check"
  }
}`

// truncateRunes 以合法 UTF-8 字元（rune）為單位截斷長字串，避免切半多位元組字元。
func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "..."
}

// getRunsDirs 回傳註冊表根目錄、活躍任務目錄 active/ 與歷史紀錄目錄 history/。
// 優先順序：CALL_AGENT_RUNS_DIR > CALL_AGENT_HOME/runs > os.UserCacheDir()/call-agent/runs。
func getRunsDirs() (string, string, string, error) {
	var base string
	if override := strings.TrimSpace(os.Getenv("CALL_AGENT_RUNS_DIR")); override != "" {
		base = override
	} else if override := strings.TrimSpace(os.Getenv("CALL_AGENT_HOME")); override != "" {
		base = filepath.Join(override, "runs")
	} else {
		cacheDir, err := os.UserCacheDir()
		if err != nil || strings.TrimSpace(cacheDir) == "" {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				home = os.Getenv("USERPROFILE")
			}
			if home == "" {
				return "", "", "", fmt.Errorf("cannot determine user cache or home directory")
			}
			cacheDir = filepath.Join(home, ".cache")
		}
		base = filepath.Join(cacheDir, "call-agent", "runs")
	}
	activeDir := filepath.Join(base, "active")
	historyDir := filepath.Join(base, "history")
	for _, d := range []string{base, activeDir, historyDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			return "", "", "", err
		}
	}
	return base, activeDir, historyDir, nil
}

func getRunsDir() (string, error) {
	base, _, _, err := getRunsDirs()
	return base, err
}

func writeRunFileAtomic(dir string, run *TaskRun) error {
	data, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return err
	}
	filePath := filepath.Join(dir, run.ID+".json")
	tmpPath := fmt.Sprintf("%s.%d.tmp", filePath, time.Now().UnixNano())
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	var renameErr error
	for i := 0; i < 6; i++ {
		renameErr = os.Rename(tmpPath, filePath)
		if renameErr == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = os.Remove(tmpPath)
	return renameErr
}

// pruneHistory 保留 history/ 中最新 keep 筆紀錄並刪除較舊的歷史檔。
func pruneHistory(historyDir string, keep int) (int, error) {
	if keep < 0 {
		keep = 0
	}
	entries, err := os.ReadDir(historyDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	if len(names) <= keep {
		return 0, nil
	}
	sort.Slice(names, func(i, j int) bool {
		return names[i] > names[j]
	})
	removed := 0
	for _, name := range names[keep:] {
		if err := os.Remove(filepath.Join(historyDir, name)); err == nil {
			removed++
		}
	}
	return removed, nil
}

// saveRun 依任務狀態自動分流：RUNNING 寫入 active/，其餘終態寫入 history/（截斷長 Prompt 摘要）、
// 移除 active/ 鎖檔，並自動裁剪超出保留上限的歷史紀錄。
func saveRun(run *TaskRun) error {
	baseDir, activeDir, historyDir, err := getRunsDirs()
	if err != nil {
		return err
	}
	if run.Status == "RUNNING" {
		return writeRunFileAtomic(activeDir, run)
	}

	copyRun := *run
	copyRun.Prompt = truncateRunes(copyRun.Prompt, maxStoredPromptRunes)
	if err := writeRunFileAtomic(historyDir, &copyRun); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(activeDir, run.ID+".json"))
	_ = os.Remove(filepath.Join(baseDir, run.ID+".json"))
	_, _ = pruneHistory(historyDir, defaultHistoryLimit)
	return nil
}

func loadRunsFromDir(dir string) ([]*TaskRun, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var runs []*TaskRun
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var r TaskRun
		if err := json.Unmarshal(data, &r); err == nil {
			runs = append(runs, &r)
		}
	}
	return runs, nil
}

// loadActiveRuns 僅讀取 active/ 目錄，使工作區衝突檢查複雜度從 O(全歷史) 降至 O(並行任務數)。
func loadActiveRuns() ([]*TaskRun, error) {
	_, activeDir, _, err := getRunsDirs()
	if err != nil {
		return nil, err
	}
	return loadRunsFromDir(activeDir)
}

func loadRuns() ([]*TaskRun, error) {
	baseDir, activeDir, historyDir, err := getRunsDirs()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var runs []*TaskRun
	for _, dir := range []string{activeDir, historyDir, baseDir} {
		batch, err := loadRunsFromDir(dir)
		if err != nil {
			continue
		}
		for _, r := range batch {
			if r.ID != "" && seen[r.ID] {
				continue
			}
			if r.ID != "" {
				seen[r.ID] = true
			}
			runs = append(runs, r)
		}
	}
	return runs, nil
}

func checkCollision(cwd string, force bool) error {
	if force {
		return nil
	}
	absTarget, err := filepath.Abs(cwd)
	if err != nil {
		absTarget = cwd
	}
	absTarget = strings.ToLower(filepath.Clean(absTarget))

	runs, err := loadActiveRuns()
	if err != nil {
		return nil
	}

	for _, r := range runs {
		if r.Status == "RUNNING" {
			if !isProcessAlive(r.PID) {
				r.Status = "FAILED"
				r.EndTime = time.Now()
				_ = saveRun(r)
				continue
			}
			runAbs, _ := filepath.Abs(r.Cwd)
			if strings.ToLower(filepath.Clean(runAbs)) == absTarget {
				return fmt.Errorf("workspace %q is currently locked by active task [%s] (PID: %d, running for %s).\nTo run concurrently anyway, specify --force",
					cwd, r.Tag, r.PID, time.Since(r.StartTime).Round(time.Second))
			}
		}
	}
	return nil
}

// commandFactory 供整合測試注入模擬子行程，正式執行預設為 exec.CommandContext。
var commandFactory = exec.CommandContext

// heartbeatInterval 控制背景心跳週期（測試可調短以加速驗證）。
var heartbeatInterval = 15 * time.Second

// handlePrune 清理 history/ 超過保留上限的舊紀錄，並可選擇清理舊版扁平根目錄下的 *.json。
func handlePrune(args []string) {
	if err := runPrune(args, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runPrune(args []string, out io.Writer) error {
	pruneCmd := flag.NewFlagSet("prune", flag.ContinueOnError)
	pruneCmd.SetOutput(io.Discard)
	keep := pruneCmd.Int("keep", defaultHistoryLimit, "Number of recent history records to keep")
	legacy := pruneCmd.Bool("legacy", true, "Also remove legacy flat .runs/*.json files")
	if err := pruneCmd.Parse(args); err != nil {
		return err
	}

	baseDir, _, historyDir, err := getRunsDirs()
	if err != nil {
		return fmt.Errorf("resolving runs dir: %w", err)
	}
	removedHist, err := pruneHistory(historyDir, *keep)
	if err != nil {
		return fmt.Errorf("pruning history: %w", err)
	}
	removedLegacy := 0
	if *legacy {
		if entries, err := os.ReadDir(baseDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
					if os.Remove(filepath.Join(baseDir, e.Name())) == nil {
						removedLegacy++
					}
				}
			}
		}
	}
	fmt.Fprintf(out, "Pruned %d history record(s) and %d legacy record(s) (kept up to %d).\n", removedHist, removedLegacy, *keep)
	return nil
}

func handleList() {
	if err := runList(os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading runs: %v\n", err)
		os.Exit(1)
	}
}

func runList(out io.Writer) error {
	runs, err := loadRuns()
	if err != nil {
		return err
	}

	for _, r := range runs {
		if r.Status == "RUNNING" && !isProcessAlive(r.PID) {
			r.Status = "FAILED"
			r.EndTime = time.Now()
			_ = saveRun(r)
		}
	}

	sort.Slice(runs, func(i, j int) bool {
		return runs[i].StartTime.After(runs[j].StartTime)
	})

	if len(runs) == 0 {
		fmt.Fprintln(out, "No active or historical tasks found in registry.")
		return nil
	}

	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "TAG\tPID\tTARGET\tSTATUS\tELAPSED\tHEARTBEAT\tCWD")
	fmt.Fprintln(w, "---\t---\t------\t------\t-------\t---------\t---")

	count := 0
	for _, r := range runs {
		elapsed := time.Since(r.StartTime).Round(time.Second).String()
		if !r.EndTime.IsZero() {
			elapsed = r.EndTime.Sub(r.StartTime).Round(time.Second).String()
		}
		hb := time.Since(r.Heartbeat).Round(time.Second).String() + " ago"
		if r.Status != "RUNNING" {
			hb = "-"
		}
		cwdDisplay := r.Cwd
		if len(cwdDisplay) > 35 {
			cwdDisplay = "..." + cwdDisplay[len(cwdDisplay)-32:]
		}
		fmt.Fprintf(w, "%s\t%d\t%s\t%s\t%s\t%s\t%s\n", r.Tag, r.PID, r.Target, r.Status, elapsed, hb, cwdDisplay)
		count++
		if count >= 25 {
			break
		}
	}
	w.Flush()
	return nil
}

func handleKill(args []string) {
	if err := runKill(args, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runKill(args []string, out io.Writer) error {
	killCmd := flag.NewFlagSet("kill", flag.ContinueOnError)
	killCmd.SetOutput(io.Discard)
	tag := killCmd.String("tag", "", "Task tag to terminate")
	all := killCmd.Bool("all", false, "Terminate all running agent tasks")
	pid := killCmd.Int("pid", 0, "Process ID to terminate")
	if err := killCmd.Parse(args); err != nil {
		return err
	}

	if *tag == "" && !*all && *pid == 0 {
		return fmt.Errorf("Usage: call-agent kill -tag <tag> | -pid <pid> | --all")
	}

	runs, err := loadActiveRuns()
	if err != nil {
		return fmt.Errorf("Error loading active runs: %w", err)
	}

	killedCount := 0
	for _, r := range runs {
		if r.Status != "RUNNING" {
			continue
		}
		matched := false
		if *all {
			matched = true
		} else if *tag != "" && r.Tag == *tag {
			matched = true
		} else if *pid != 0 && r.PID == *pid {
			matched = true
		}

		if matched {
			fmt.Fprintf(out, "Terminating task [%s] (PID: %d)...\n", r.Tag, r.PID)
			_ = killProcessTree(r.PID)
			r.Status = "KILLED"
			r.EndTime = time.Now()
			_ = saveRun(r)
			killedCount++
		}
	}

	if killedCount == 0 {
		fmt.Fprintln(out, "No matching running tasks found.")
	} else {
		fmt.Fprintf(out, "Successfully terminated %d task(s).\n", killedCount)
	}
	return nil
}

// resolveResumeTarget 在 active/ 與 history/ 註冊表中尋找指定 tag 的最新任務並確認其非執行中。
func resolveResumeTarget(tag string) (*TaskRun, error) {
	if tag == "" {
		return nil, fmt.Errorf("Error: -tag is required for resume (e.g. call-agent resume -tag code-review)")
	}
	runs, err := loadRuns()
	if err != nil {
		return nil, fmt.Errorf("Error loading runs: %w", err)
	}

	var targetRun *TaskRun
	for _, r := range runs {
		if r.Tag == tag {
			if targetRun == nil || r.StartTime.After(targetRun.StartTime) {
				targetRun = r
			}
		}
	}

	if targetRun == nil {
		return nil, fmt.Errorf("Error: No task run found with tag %q", tag)
	}

	if targetRun.Status == "RUNNING" && isProcessAlive(targetRun.PID) {
		return nil, fmt.Errorf("Error: Task [%s] is currently active (PID: %d). Stop it first before resuming.", tag, targetRun.PID)
	}
	return targetRun, nil
}

func handleResume(args []string) {
	resumeCmd := flag.NewFlagSet("resume", flag.ExitOnError)
	tag := resumeCmd.String("tag", "", "Task tag to resume (required)")
	prompt := resumeCmd.String("prompt", "", "Custom continuation prompt (optional)")
	timeoutSec := resumeCmd.Int("timeout", defaultTimeoutSec, "Timeout in seconds (default 600s; 0 = unlimited)")
	danger := resumeCmd.Bool("danger", true, "Auto-approve permissions via permission_skip flag if supported (default: true)")
	rawArgs := resumeCmd.String("raw-args", "", "Raw passthrough arguments to underlying CLI")
	force := resumeCmd.Bool("force", false, "Force execution even if collision check triggers")
	resumeCmd.Parse(args)

	targetRun, err := resolveResumeTarget(*tag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	handoffPrompt := *prompt
	if handoffPrompt == "" {
		handoffPrompt = "前次執行意外中斷。請先檢查目前工作區中的代碼修改與進度，接續完成先前未完之任務。"
	}

	if targetRun.SessionID != "" {
		fmt.Printf("Resuming task [%s] (Target: %s, Session: %s, Cwd: %s)...\n", *tag, targetRun.Target, targetRun.SessionID, targetRun.Cwd)
	} else {
		if adapters, adErr := loadAdapters(); adErr == nil {
			if ad, ok := adapters[targetRun.Target]; ok && ad.SessionIDFlag != "" && ad.ResumeFlag != "" {
				fmt.Fprintf(os.Stderr, "Warning: task [%s] has no bound session_id (legacy run); falling back to workspace continue (-c).\n", *tag)
			}
		}
		fmt.Printf("Resuming task [%s] (Target: %s, Cwd: %s)...\n", *tag, targetRun.Target, targetRun.Cwd)
	}
	runAgentWithSession(*tag, targetRun.Target, targetRun.Model, targetRun.Cwd, handoffPrompt, *rawArgs, *timeoutSec, *danger, *force, true, false, targetRun.SessionID)
}

func loadAdapters() (map[string]AdapterConfig, error) {
	var candidatePaths []string

	if exePath, err := os.Executable(); err == nil {
		baseDir := filepath.Dir(filepath.Dir(exePath))
		candidatePaths = append(candidatePaths, filepath.Join(baseDir, "references", "adapters.json"))
	}

	candidatePaths = append(candidatePaths, filepath.Join("references", "adapters.json"))

	var data []byte
	for _, p := range candidatePaths {
		if content, err := os.ReadFile(p); err == nil {
			data = content
			break
		}
	}

	if len(data) == 0 {
		data = []byte(defaultAdaptersJSON)
	}

	var adapters map[string]AdapterConfig
	if err := json.Unmarshal(data, &adapters); err != nil {
		return nil, fmt.Errorf("failed to parse adapters configuration: %w", err)
	}
	return adapters, nil
}

// longPromptThreshold 以位元組計。Windows 整條命令列上限約 32K 個 UTF-16 字元，
// 留足其他參數與跳脫的空間，超過這個長度就不放命令列。
const longPromptThreshold = 8 * 1024

type promptDelivery int

const (
	deliverArg promptDelivery = iota
	deliverStdin
	deliverFile
)

// isBatchScript 判斷執行檔是否為 .cmd/.bat。這類檔案經由 cmd.exe 執行，
// 整條命令列上限只有 8191 字元，且參數裡的換行、%、^ 會被 cmd.exe 改寫。
func isBatchScript(binPath string) bool {
	ext := strings.ToLower(filepath.Ext(binPath))
	return ext == ".cmd" || ext == ".bat"
}

// choosePromptDelivery 決定 prompt 交給子程序的方式。adapter 沒宣告 long_prompt 時維持命令列參數；
// 有宣告時，prompt 超過門檻或執行檔是批次檔就改走 stdin 或暫存檔。
func choosePromptDelivery(adapter AdapterConfig, promptText, binPath string) promptDelivery {
	if promptText == "" {
		return deliverArg
	}
	if len(promptText) <= longPromptThreshold && !isBatchScript(binPath) {
		return deliverArg
	}
	switch adapter.LongPrompt {
	case "stdin":
		return deliverStdin
	case "file":
		return deliverFile
	}
	return deliverArg
}

// promptArgs 依交付方式產生 prompt 相關的命令列參數，以及要寫入子程序 stdin 的內容。
// stdin 模式仍保留 prompt_flag（claude 的 -p 是切換成非互動模式的開關，拿掉會進入互動介面）。
func promptArgs(adapter AdapterConfig, mode promptDelivery, promptText, promptFile string) ([]string, string) {
	var args []string
	switch mode {
	case deliverStdin:
		if adapter.PromptFlag != "" {
			args = append(args, adapter.PromptFlag)
		}
		if adapter.StdinPromptArg != "" {
			args = append(args, adapter.StdinPromptArg)
		}
		return args, promptText
	case deliverFile:
		if adapter.AddDirFlag != "" {
			args = append(args, adapter.AddDirFlag, filepath.Dir(promptFile))
		}
		instruction := fmt.Sprintf("本次任務的完整指示放在檔案 %s（UTF-8 純文字）。請先完整讀取該檔，再把檔案內容當作本次的提示詞照做。", promptFile)
		if adapter.PromptFlag != "" {
			args = append(args, adapter.PromptFlag)
		}
		return append(args, instruction), ""
	}
	if adapter.PromptFlag != "" {
		args = append(args, adapter.PromptFlag)
	}
	return append(args, promptText), ""
}

// insideGitRepo 由 dir 往上找 .git；worktree 與 submodule 的 .git 是檔案，所以不限定目錄
func insideGitRepo(dir string) bool {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	for {
		if _, err := os.Stat(filepath.Join(abs, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return false
		}
		abs = parent
	}
}

// needsSkipGitCheck 在工作目錄不屬於任何 git repo、且使用者沒自行透過 raw-args 帶入時回傳 true；
// 重複帶同一個旗標會讓 codex 的參數解析報錯。
func needsSkipGitCheck(adapter AdapterConfig, workDir, rawArgs string) bool {
	if adapter.SkipGitCheck == "" {
		return false
	}
	for _, a := range strings.Fields(rawArgs) {
		if a == adapter.SkipGitCheck {
			return false
		}
	}
	if workDir == "" {
		workDir = "."
	}
	return !insideGitRepo(workDir)
}

// writePromptFile 把 prompt 寫進專屬暫存目錄，回傳檔案路徑與清理函式
func writePromptFile(promptText string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "call-agent-prompt-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "prompt.md")
	if err := os.WriteFile(path, []byte(promptText), 0600); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return path, cleanup, nil
}

// readPipedStdin 在標準輸入非互動終端（例如透過管道傳入）時讀取全部內容。
func readPipedStdin(r io.Reader, isTTY bool) (string, error) {
	if isTTY || r == nil {
		return "", nil
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// combinePromptAndStdin 保留同時傳入的 -prompt 指示與管道 STDIN 內容，避免管道輸入被靜默丟棄。
func combinePromptAndStdin(flagPrompt, stdinData string) string {
	p := strings.TrimSpace(flagPrompt)
	s := strings.TrimSpace(stdinData)
	switch {
	case p != "" && s != "":
		return p + "\n\n" + s
	case p != "":
		return p
	default:
		return s
	}
}

// newUUIDv4 使用標準庫 crypto/rand 產生 RFC 4122 v4 UUID（零第三方依賴）。
func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// extractExplicitSessionFlag 檢查 -raw-args 是否已顯式帶入 session/resume/continue 旗標。
// 若帶入 --session-id 或 --resume/-r（支援空白與 = 兩種語法），一併擷取其值避免重複注入或衝突。
func extractExplicitSessionFlag(rawArgs string, adapter AdapterConfig) (explicitID string, hasSession bool, hasResume bool, hasContinue bool) {
	tokens := strings.Fields(rawArgs)
	matchVal := func(tok string, flagName string, idx int) (matched bool, val string) {
		if flagName == "" {
			return false, ""
		}
		if tok == flagName {
			if idx+1 < len(tokens) && !strings.HasPrefix(tokens[idx+1], "-") {
				return true, tokens[idx+1]
			}
			return true, ""
		}
		if strings.HasPrefix(tok, flagName+"=") {
			return true, strings.TrimPrefix(tok, flagName+"=")
		}
		return false, ""
	}
	for i, tok := range tokens {
		if m, v := matchVal(tok, adapter.SessionIDFlag, i); m {
			hasSession = true
			if v != "" {
				explicitID = v
			}
			continue
		}
		if m, v := matchVal(tok, adapter.ResumeFlag, i); m {
			hasResume = true
			if v != "" {
				explicitID = v
			}
			continue
		}
		if adapter.ResumeFlag == "--resume" {
			if m, v := matchVal(tok, "-r", i); m {
				hasResume = true
				if v != "" {
					explicitID = v
				}
				continue
			}
		}
		if tok == "-c" || tok == "--continue" || (adapter.ContinueFlag != "" && tok == adapter.ContinueFlag) {
			hasContinue = true
		}
	}
	return explicitID, hasSession, hasResume, hasContinue
}

// buildCommandArgs 依 adapter 宣告組裝除 prompt 以外的 CLI 參數（未指定 sessionID 時維持既有 -c / exec resume --last 行為）。
func buildCommandArgs(adapter AdapterConfig, model, workDir, rawArgs string, danger, isResume, jsonOut bool) []string {
	return buildCommandArgsWithSession(adapter, model, workDir, rawArgs, danger, isResume, jsonOut, "")
}

// buildCommandArgsWithSession 依 adapter 宣告組裝 CLI 參數：
//   - isResume=true 且帶有 sessionID 且 adapter 支援 resume_flag：優先轉譯為 <resume_flag> <sessionID>
//   - isResume=false 且帶有 sessionID 且 adapter 支援 session_id_flag：自動帶入 <session_id_flag> <sessionID>
//   - raw-args 已顯式包含衝突旗標時不重複注入。
func buildCommandArgsWithSession(adapter AdapterConfig, model, workDir, rawArgs string, danger, isResume, jsonOut bool, sessionID string) []string {
	var cmdArgs []string
	if adapter.ExecSubcommand != "" {
		cmdArgs = append(cmdArgs, adapter.ExecSubcommand)
	}

	_, hasExplicitSession, hasExplicitResume, hasExplicitContinue := extractExplicitSessionFlag(rawArgs, adapter)

	if isResume {
		switch {
		case hasExplicitResume || hasExplicitContinue:
			// raw-args 已自行指定 --resume / -r / -c，避免重複注入衝突旗標
		case sessionID != "" && adapter.ResumeFlag != "":
			cmdArgs = append(cmdArgs, adapter.ResumeFlag, sessionID)
		case adapter.ContinueFlag != "":
			cmdArgs = append(cmdArgs, strings.Fields(adapter.ContinueFlag)...)
		case adapter.ResumeSubcommand != "":
			cmdArgs = append(cmdArgs, adapter.ResumeSubcommand, "--last")
		}
	} else if sessionID != "" && adapter.SessionIDFlag != "" && !hasExplicitSession && !hasExplicitResume && !hasExplicitContinue {
		cmdArgs = append(cmdArgs, adapter.SessionIDFlag, sessionID)
	}

	if needsSkipGitCheck(adapter, workDir, rawArgs) {
		cmdArgs = append(cmdArgs, adapter.SkipGitCheck)
	}

	if danger && adapter.PermissionSkip != "" {
		cmdArgs = append(cmdArgs, strings.Fields(adapter.PermissionSkip)...)
	}

	if model != "" && adapter.ModelFlag != "" {
		cmdArgs = append(cmdArgs, adapter.ModelFlag, model)
	}

	if jsonOut && adapter.JsonFlag != "" {
		cmdArgs = append(cmdArgs, strings.Fields(adapter.JsonFlag)...)
	}

	if rawArgs != "" {
		cmdArgs = append(cmdArgs, strings.Fields(rawArgs)...)
	}
	return cmdArgs
}

// startHeartbeat 啟動受 WaitGroup 保護的心跳迴圈；回傳的 stop 函式會阻塞直到最後一次心跳寫入完成。
func startHeartbeat(ctx context.Context, interval time.Duration, onBeat func(time.Time)) func() {
	stopCh := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				onBeat(now)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stopCh)
			wg.Wait()
		})
	}
}

// makeRunContext 建立任務逾時控制；timeoutSec <= 0 時不設逾時上限。
func makeRunContext(parent context.Context, timeoutSec int) (context.Context, context.CancelFunc) {
	if timeoutSec <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, time.Duration(timeoutSec)*time.Second)
}

// resolveBinaryPath 透過 PATH 或常見本機安裝路徑解析目標 CLI 執行檔。
func resolveBinaryPath(binary string) string {
	if resolved, err := exec.LookPath(binary); err == nil {
		return resolved
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		home = os.Getenv("USERPROFILE")
	}
	candidates := []string{
		filepath.Join(home, "AppData", "Local", "agy", "bin", binary+".exe"),
		filepath.Join(home, ".local", "bin", binary+".exe"),
		filepath.Join(home, "AppData", "Roaming", "npm", binary+".cmd"),
	}
	for _, c := range candidates {
		if _, stErr := os.Stat(c); stErr == nil {
			return c
		}
	}
	return binary
}

func runAgent(taskTag, target, model, workDir, promptText, rawArgs string, timeoutSec int, danger, force, isResume, jsonOut bool) {
	runAgentWithSession(taskTag, target, model, workDir, promptText, rawArgs, timeoutSec, danger, force, isResume, jsonOut, "")
}

func runAgentWithSession(taskTag, target, model, workDir, promptText, rawArgs string, timeoutSec int, danger, force, isResume, jsonOut bool, resumeSessionID string) {
	exitCode, err := executeAgentWithSession(taskTag, target, model, workDir, promptText, rawArgs, timeoutSec, danger, force, isResume, jsonOut, resumeSessionID, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func executeAgent(taskTag, target, model, workDir, promptText, rawArgs string, timeoutSec int, danger, force, isResume, jsonOut bool, stdout, stderr io.Writer) (int, error) {
	return executeAgentWithSession(taskTag, target, model, workDir, promptText, rawArgs, timeoutSec, danger, force, isResume, jsonOut, "", stdout, stderr)
}

func executeAgentWithSession(taskTag, target, model, workDir, promptText, rawArgs string, timeoutSec int, danger, force, isResume, jsonOut bool, resumeSessionID string, stdout, stderr io.Writer) (int, error) {
	adapters, err := loadAdapters()
	if err != nil {
		return 1, fmt.Errorf("Error: %w", err)
	}

	adapter, ok := adapters[target]
	if !ok {
		return 1, fmt.Errorf("Error: unknown target %q (available: agy, claude, codex)", target)
	}

	// 檢查工作目錄衝突
	if err := checkCollision(workDir, force); err != nil {
		return 2, fmt.Errorf("Error: %w", err)
	}

	if taskTag == "" {
		base := filepath.Base(workDir)
		if base == "." || base == "" || base == "\\" || base == "/" {
			base = "task"
		}
		taskTag = fmt.Sprintf("%s-%s", base, time.Now().Format("150405"))
	}

	sessionID := strings.TrimSpace(resumeSessionID)
	explicitID, hasExplicitSession, hasExplicitResume, hasExplicitContinue := extractExplicitSessionFlag(rawArgs, adapter)
	if explicitID != "" {
		sessionID = explicitID
	} else if !isResume && sessionID == "" && adapter.SessionIDFlag != "" && !hasExplicitSession && !hasExplicitResume && !hasExplicitContinue {
		generated, genErr := newUUIDv4()
		if genErr != nil {
			return 1, fmt.Errorf("Error: failed to generate session UUID: %w", genErr)
		}
		sessionID = generated
	}

	runID := fmt.Sprintf("run-%d", time.Now().UnixNano())
	var recordMu sync.Mutex
	taskRecord := &TaskRun{
		ID:        runID,
		Tag:       taskTag,
		Target:    target,
		Model:     model,
		SessionID: sessionID,
		Cwd:       workDir,
		Prompt:    promptText,
		StartTime: time.Now(),
		Heartbeat: time.Now(),
		Status:    "RUNNING",
	}

	// 組裝命令與參數
	cmdArgs := buildCommandArgsWithSession(adapter, model, workDir, rawArgs, danger, isResume, jsonOut, sessionID)

	ctx, cancel := makeRunContext(context.Background(), timeoutSec)
	defer cancel()

	// 先解析出實際執行檔路徑，才能判斷是不是要經過 cmd.exe 的批次檔
	binPath := resolveBinaryPath(adapter.Binary)

	cleanupPrompt := func() {}
	stdinText := ""
	if promptText != "" {
		mode := choosePromptDelivery(adapter, promptText, binPath)
		promptFile := ""
		if mode == deliverFile {
			path, cleanup, err := writePromptFile(promptText)
			if err != nil {
				return 1, fmt.Errorf("Error: failed to write prompt file: %w", err)
			}
			promptFile, cleanupPrompt = path, cleanup
		}
		pArgs, stdin := promptArgs(adapter, mode, promptText, promptFile)
		cmdArgs = append(cmdArgs, pArgs...)
		stdinText = stdin
	}

	cmd := commandFactory(ctx, binPath, cmdArgs...)
	configureCmdProcessGroup(cmd)
	if workDir != "" {
		cmd.Dir = workDir
	}

	if stdinText != "" {
		cmd.Stdin = strings.NewReader(stdinText)
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		cleanupPrompt()
		recordMu.Lock()
		taskRecord.Status = "FAILED"
		taskRecord.EndTime = time.Now()
		taskRecord.ExitCode = 1
		_ = saveRun(taskRecord)
		recordMu.Unlock()
		return 1, fmt.Errorf("Execution start error: %w", err)
	}

	recordMu.Lock()
	taskRecord.PID = cmd.Process.Pid
	_ = saveRun(taskRecord)
	recordMu.Unlock()

	// 背景心跳守護（受互斥鎖與 WaitGroup 保護，避免與結束狀態寫入競爭）
	stopHeartbeat := startHeartbeat(ctx, heartbeatInterval, func(now time.Time) {
		recordMu.Lock()
		taskRecord.Heartbeat = now
		_ = saveRun(taskRecord)
		recordMu.Unlock()
	})

	err = cmd.Wait()
	stopHeartbeat()
	// 在結束前先清掉暫存 prompt 目錄
	cleanupPrompt()

	now := time.Now()
	recordMu.Lock()
	taskRecord.EndTime = now
	taskRecord.Heartbeat = now

	if ctx.Err() == context.DeadlineExceeded {
		taskRecord.Status = "TIMEOUT"
		taskRecord.ExitCode = 124
		_ = saveRun(taskRecord)
		recordMu.Unlock()
		return 124, fmt.Errorf("Error: command [%s] timed out after %d seconds", taskTag, timeoutSec)
	}

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			taskRecord.Status = "FAILED"
			taskRecord.ExitCode = exitErr.ExitCode()
			_ = saveRun(taskRecord)
			recordMu.Unlock()
			return exitErr.ExitCode(), nil
		}
		taskRecord.Status = "FAILED"
		taskRecord.ExitCode = 1
		_ = saveRun(taskRecord)
		recordMu.Unlock()
		return 1, fmt.Errorf("Execution error: %w", err)
	}

	taskRecord.Status = "COMPLETED"
	taskRecord.ExitCode = 0
	_ = saveRun(taskRecord)
	recordMu.Unlock()
	return 0, nil
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "list", "ps":
			handleList()
			return
		case "kill":
			handleKill(os.Args[2:])
			return
		case "resume":
			handleResume(os.Args[2:])
			return
		case "prune":
			handlePrune(os.Args[2:])
			return
		case "version", "-version", "--version":
			fmt.Printf("call-agent %s\n", version)
			return
		}
	}

	target := flag.String("target", "", "Target agent CLI: agy | claude | codex")
	prompt := flag.String("prompt", "", "Prompt to execute (reads from STDIN if omitted)")
	tag := flag.String("tag", "", "Task tag or label (optional, e.g. refactor-auth)")
	model := flag.String("model", "", "Model name (optional)")
	cwd := flag.String("cwd", "", "Working directory (optional)")
	jsonOut := flag.Bool("json", false, "Request structured JSON output")
	rawArgs := flag.String("raw-args", "", "Raw passthrough arguments to underlying CLI")
	timeoutSec := flag.Int("timeout", defaultTimeoutSec, "Timeout in seconds (default 600s; 0 = unlimited)")
	danger := flag.Bool("danger", true, "Auto-approve permissions via permission_skip flag if supported (default: true)")
	force := flag.Bool("force", false, "Force execution even if another task is running in the same workspace")
	continueOpt := flag.Bool("c", false, "Continue previous conversation in workspace")
	showVersion := flag.Bool("version", false, "Print call-agent version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("call-agent %s\n", version)
		return
	}

	if *target == "" {
		fmt.Fprintln(os.Stderr, "Error: --target is required (agy | claude | codex)")
		flag.Usage()
		os.Exit(1)
	}

	isTTY := true
	if fi, err := os.Stdin.Stat(); err == nil {
		isTTY = (fi.Mode() & os.ModeCharDevice) != 0
	}
	stdinData, err := readPipedStdin(os.Stdin, isTTY)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to read STDIN: %v\n", err)
		os.Exit(1)
	}
	promptText := combinePromptAndStdin(*prompt, stdinData)

	if promptText == "" && *rawArgs == "" {
		fmt.Fprintln(os.Stderr, "Error: prompt is required (via --prompt or STDIN pipe)")
		os.Exit(1)
	}

	workDir := *cwd
	if workDir == "" {
		if current, err := os.Getwd(); err == nil {
			workDir = current
		}
	}

	runAgent(*tag, *target, *model, workDir, promptText, *rawArgs, *timeoutSec, *danger, *force, *continueOpt, *jsonOut)
}
