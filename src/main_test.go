package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
