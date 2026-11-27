package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"time"
)

// backupFile - один файл data_dir в списке выгрузки. Содержимое файла не читается.
type backupFile struct {
	Path     string `json:"path"`
	Modified string `json:"modified"`
	Size     int64  `json:"size"`
}

// backupList перечисляет обычные файлы data_dir с относительными путями, датами и размерами.
// Символические ссылки не открываются, а содержимое файлов нигде не запрашивается.
func backupList(root string) ([]byte, error) {
	files := []backupFile{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, backupFile{Path: filepath.ToSlash(rel),
			Modified: info.ModTime().UTC().Format(time.RFC3339), Size: info.Size()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(files, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// backup отдаёт ZIP: настройки с заглушками вместо секретов и список файлов data_dir.
func (s *Server) backup(w http.ResponseWriter, r *http.Request, _ *session) {
	cfg, _ := s.file.Current()
	settings, err := cfg.MarshalBackup()
	if err == nil {
		var list []byte
		list, err = backupList(cfg.DataDir)
		if err == nil {
			var out bytes.Buffer
			zw := zip.NewWriter(&out)
			for name, data := range map[string][]byte{"config.yaml": settings, "data-files.json": list} {
				var file io.Writer
				file, err = zw.Create(name)
				if err == nil {
					_, err = file.Write(data)
				}
				if err != nil {
					break
				}
			}
			if closeErr := zw.Close(); err == nil {
				err = closeErr
			}
			if err == nil {
				w.Header().Set("Content-Type", "application/zip")
				w.Header().Set("Content-Disposition", `attachment; filename="hcgateway-backup-`+time.Now().Format("2006-01-02")+`.zip"`)
				_, _ = w.Write(out.Bytes())
				return
			}
		}
	}
	s.log.Error("выгрузка копии настроек", "err", err)
	plainError(w, "Не удалось подготовить копию настроек.", http.StatusInternalServerError)
}
