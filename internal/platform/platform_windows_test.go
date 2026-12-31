//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindGUIExe(t *testing.T) {
	dir := t.TempDir()
	if got := findGUIExe(dir); got != "" {
		t.Fatalf("空目录应返回空串，得到 %q", got)
	}

	// 发布包名字优先于早期手动构建名
	legacy := filepath.Join(dir, "FileHasher-GUI.exe")
	release := filepath.Join(dir, "file-hasher-gui.exe")
	if err := os.WriteFile(legacy, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findGUIExe(dir); got != legacy {
		t.Fatalf("仅旧名存在时应返回旧名，得到 %q", got)
	}
	if err := os.WriteFile(release, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findGUIExe(dir); got != release {
		t.Fatalf("两个名字都存在时应优先发布名，得到 %q", got)
	}

	// 同名目录不算可执行文件
	dir2 := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir2, "file-hasher-gui.exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := findGUIExe(dir2); got != "" {
		t.Fatalf("目录不应被当作 GUI 可执行文件，得到 %q", got)
	}
}
