package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every Chinese literal passed to T / M / Errorf anywhere in the module, and
// every tray label, must have an English translation.
func TestEveryMessageTranslated(t *testing.T) {
	call := regexp.MustCompile(`(?:i18n\.)?(?:T\(\w+(?:\(\))?, |M\(|Errorf\()("(?:[^"\\]|\\.)*")`)
	tray := regexp.MustCompile(`add\(("(?:[^"\\]|\\.)*")`)
	cjk := regexp.MustCompile(`\p{Han}`)
	root := filepath.Join("..", "..")
	var missing []string
	found := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, _ := os.ReadFile(path)
		for _, re := range []*regexp.Regexp{call, tray} {
			for _, m := range re.FindAllSubmatch(src, -1) {
				key, err := strconv.Unquote(string(m[1]))
				if err != nil || !cjk.MatchString(key) {
					continue
				}
				found++
				if _, ok := en[key]; !ok {
					missing = append(missing, fmt.Sprintf("%s: %q", path, key))
				}
			}
		}
		return nil
	})
	for _, m := range missing {
		t.Errorf("no English for %s", m)
	}
	if found < 30 {
		t.Fatalf("scanned only %d messages; the patterns no longer match the code", found)
	}
	t.Logf("%d messages checked", found)
	// The tray status texts are looked up from a table.
	for _, k := range []string{"启动中", "运行中", "连接失败，稍后重试", "配置有误，请打开设置", "已停止"} {
		if _, ok := en[k]; !ok {
			t.Errorf("no English for tray state %q", k)
		}
	}
}

func TestMsgRendersPerLanguage(t *testing.T) {
	err := Errorf("Windows 服务尚未安装")
	m := M("设置页启动失败：%s", err)
	if got := m.In(ZH); got != "设置页启动失败：Windows 服务尚未安装" {
		t.Errorf("zh: %q", got)
	}
	if got := m.In(EN); got != "Settings page failed to start: The Windows service is not installed" {
		t.Errorf("en: %q", got)
	}
	wrapped := fmt.Errorf("context: %w", err)
	if ErrorIn(wrapped, EN) != wrapped.Error() {
		t.Error("an error that adds context keeps its own text")
	}
	if ErrorIn(errors.New("plain"), EN) != "plain" {
		t.Error("plain errors pass through")
	}
	if T(EN, "没有翻译的句子") != "没有翻译的句子" {
		t.Error("missing translations fall back to Chinese")
	}
	if Normalize("en-US") != EN || Normalize("zh-Hans") != ZH {
		t.Error("normalize locales")
	}
}
