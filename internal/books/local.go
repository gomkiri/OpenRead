package books

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func managedName(name string) bool {
	return filepath.IsLocal(name) && filepath.Base(name) == name &&
		(strings.HasPrefix(name, "book-") || strings.HasPrefix(name, "cover-"))
}

func resolvePath(root, name string) (string, error) {
	if root == "" || name == "" {
		return name, nil
	}
	if !managedName(name) {
		return "", fmt.Errorf("invalid library file reference")
	}
	file := filepath.Join(root, name)
	if info, err := os.Lstat(file); err == nil && !info.Mode().IsRegular() {
		return "", fmt.Errorf("invalid library file type")
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return file, nil
}

func moveStagedBook(root, staged string) (string, error) {
	file, err := os.CreateTemp(root, "book-*.epub")
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		cleanupFiles(name)
		return "", err
	}
	if err := os.Rename(staged, name); err != nil {
		cleanupFiles(name)
		return "", err
	}
	return name, nil
}

// RecoverLocal removes abandoned generated files after the database is open and
// before new imports can start. A failed read or invalid reference stops cleanup.
func RecoverLocal(db *sql.DB, root, staging string) error {
	rows, err := db.Query(`SELECT file_path, cover_path FROM books`)
	if err != nil {
		return err
	}
	defer rows.Close()
	referenced := map[string]bool{}
	for rows.Next() {
		var file, cover string
		if err := rows.Scan(&file, &cover); err != nil {
			return err
		}
		if !managedName(file) || (cover != "" && !managedName(cover)) {
			return fmt.Errorf("invalid library file reference")
		}
		referenced[file], referenced[cover] = true, true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, dir := range []string{root, staging} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			remove := dir == root && managedName(name) && !referenced[name] ||
				dir == staging && strings.HasPrefix(name, "upload-")
			if remove && entry.Type().IsRegular() {
				if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
		}
	}
	return nil
}
