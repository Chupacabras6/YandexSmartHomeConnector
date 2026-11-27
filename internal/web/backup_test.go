package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Выгрузка содержит настройки и только метаданные файлов: ни секреты YAML, ни содержимое data_dir.
func TestBackup(t *testing.T) {
	const secret = "yandex-secret-1234567890"
	f := newFixture(t, `metrics:
  token: metrics-secret-123456789012345678901234
mqtt:
  password: mqtt-secret-123456789012345678
yandex:
  client_id: client
  client_secret: `+secret+`
  callback_token: callback-secret-1234567890
`+demoConfig, func(dir string) {
		if err := os.Mkdir(filepath.Join(dir, "private"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "private", "token.txt"), []byte("token-file-content"), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	f.writeUser(testPassword)
	f.login()
	status, body, resp := f.do(http.MethodGet, "/connections/backup", nil)
	if status != http.StatusOK || resp.Header.Get("Content-Type") != "application/zip" ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "hcgateway-backup-") {
		t.Fatalf("выгрузка: %d %s", status, resp.Header.Get("Content-Type"))
	}
	for _, hidden := range []string{secret, "callback-secret-1234567890", "metrics-secret-123456789012345678901234",
		"mqtt-secret-123456789012345678", "token-file-content"} {
		if strings.Contains(body, hidden) {
			t.Fatalf("в архиве есть секрет %q", hidden)
		}
	}
	zr, err := zip.NewReader(bytes.NewReader([]byte(body)), int64(len(body)))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("ZIP: %v, файлов %d", err, len(zr.File))
	}
	files := map[string][]byte{}
	for _, file := range zr.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[file.Name] = data
	}
	if !strings.Contains(string(files["config.yaml"]), "client_secret: REPLACE_WITH_SECRET") ||
		!strings.Contains(string(files["config.yaml"]), "name: Духовка") {
		t.Fatalf("настройки: %s", files["config.yaml"])
	}
	// Проверяем распакованные файлы: сжатие ZIP могло скрыть исходную строку секрета.
	for name, data := range files {
		for _, hidden := range []string{secret, "callback-secret-1234567890", "metrics-secret-123456789012345678901234",
			"mqtt-secret-123456789012345678", "token-file-content"} {
			if bytes.Contains(data, []byte(hidden)) {
				t.Fatalf("в распакованном %s есть секрет %q", name, hidden)
			}
		}
	}
	var list []backupFile
	if err := json.Unmarshal(files["data-files.json"], &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, file := range list {
		if file.Path == "private/token.txt" && file.Size == int64(len("token-file-content")) && file.Modified != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("в списке нет метаданных файла: %+v", list)
	}
	_, page := f.get("/connections")
	if !strings.Contains(page, `href="/connections/backup"`) {
		t.Fatal("на странице нет ссылки на выгрузку")
	}
}
