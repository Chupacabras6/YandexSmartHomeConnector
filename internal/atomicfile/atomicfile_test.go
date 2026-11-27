package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWrite проверяет новый файл: содержимое, права 0600, каталог 0700,
// без остатков временных файлов.
func TestWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "file.json")
	if err := Write(path, []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"a":1}` {
		t.Fatalf("содержимое: %s", data)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("права файла: %o", fi.Mode().Perm())
	}
	di, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if di.Mode().Perm() != 0o700 {
		t.Fatalf("права каталога: %o", di.Mode().Perm())
	}
	left, err := filepath.Glob(filepath.Join(dir, "sub", ".tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) > 0 {
		t.Fatalf("остались временные файлы: %v", left)
	}
}

// TestOverwrite проверяет запись поверх существующего файла.
func TestOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.json")
	if err := Write(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("содержимое: %s", data)
	}
}

// TestFailureKeepsFile проверяет, что сбой записи не портит прежний файл:
// каталог закрыт на запись, временный файл не создать.
func TestFailureKeepsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.json")
	if err := Write(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if err := Write(path, []byte("new")); err == nil {
		t.Fatal("запись в закрытый каталог не ждали")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old" {
		t.Fatalf("прежний файл испорчен: %s", data)
	}
}

// TestFailureNoDir проверяет ошибку, когда на месте каталога лежит файл.
func TestFailureNoDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notdir")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(filepath.Join(path, "file.json"), []byte("y")); err == nil {
		t.Fatal("запись в файл как в каталог не ждали")
	}
}
