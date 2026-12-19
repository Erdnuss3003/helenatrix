package api

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type storageMigration struct {
	oldRoot string
	newRoot string
	files   []string
}

func replaceManagedFile(temporary, target string) error {
	if _, err := os.Lstat(target); os.IsNotExist(err) {
		return os.Rename(temporary, target)
	} else if err != nil {
		return err
	}
	backup, err := os.CreateTemp(filepath.Dir(target), ".helenatrix-replaced-*")
	if err != nil {
		return err
	}
	backupName := backup.Name()
	_ = backup.Close()
	_ = os.Remove(backupName)
	if err = os.Rename(target, backupName); err != nil {
		return err
	}
	if err = os.Rename(temporary, target); err != nil {
		_ = os.Rename(backupName, target)
		return err
	}
	return os.Remove(backupName)
}

func normalizeStoragePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("storage path is required")
	}
	if strings.ContainsRune(path, '\x00') {
		return "", errors.New("storage path contains an invalid character")
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve storage path: %w", err)
	}
	return filepath.Clean(root), nil
}

func sameStoragePath(left, right string) bool {
	left = filepath.Clean(left)
	right = filepath.Clean(right)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func nestedStoragePaths(left, right string) bool {
	for _, pair := range [][2]string{{left, right}, {right, left}} {
		relative, err := filepath.Rel(pair[0], pair[1])
		if err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func prepareStorageRoot(path string) error {
	if err := os.MkdirAll(path, 0o750); err != nil {
		return fmt.Errorf("create storage path: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("inspect storage path: %w", err)
	}
	if !info.IsDir() {
		return errors.New("storage path is not a directory")
	}
	return nil
}

func migrateStorageContents(oldRoot, newRoot string) (*storageMigration, error) {
	if sameStoragePath(oldRoot, newRoot) {
		return &storageMigration{oldRoot: oldRoot, newRoot: newRoot}, nil
	}
	if nestedStoragePaths(oldRoot, newRoot) {
		return nil, errors.New("old and new storage paths must not contain each other")
	}
	if err := prepareStorageRoot(newRoot); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(newRoot)
	if err != nil {
		return nil, fmt.Errorf("read new storage path: %w", err)
	}
	if len(entries) != 0 {
		return nil, errors.New("new storage path must be empty when moving existing files")
	}

	files := make([]string, 0)
	directories := make([]string, 0)
	err = filepath.WalkDir(oldRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(oldRoot, path)
		if err != nil || relative == "." {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links cannot be migrated: %s", relative)
		}
		if entry.IsDir() {
			directories = append(directories, relative)
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported file type in storage: %s", relative)
		}
		files = append(files, relative)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("inspect current storage: %w", err)
	}
	sort.Strings(directories)
	for _, relative := range directories {
		if err := os.MkdirAll(filepath.Join(newRoot, relative), 0o750); err != nil {
			_ = removeEmptyTree(newRoot)
			return nil, fmt.Errorf("create destination directory: %w", err)
		}
	}

	migration := &storageMigration{oldRoot: oldRoot, newRoot: newRoot}
	for _, relative := range files {
		source := filepath.Join(oldRoot, relative)
		destination := filepath.Join(newRoot, relative)
		if err := moveStorageFile(source, destination); err != nil {
			rollbackErr := migration.rollback()
			return nil, errors.Join(fmt.Errorf("move %s: %w", relative, err), rollbackErr)
		}
		migration.files = append(migration.files, relative)
	}
	return migration, nil
}

func moveStorageFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o750); err != nil {
		return err
	}
	if _, err := os.Lstat(destination); err == nil {
		return errors.New("destination file already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(source, destination); err == nil {
		return nil
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		_ = output.Close()
		if !committed {
			_ = os.Remove(destination)
		}
	}()
	if _, err := io.Copy(output, input); err != nil {
		return err
	}
	if err := output.Sync(); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	if err := os.Chtimes(destination, info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	if err := os.Remove(source); err != nil {
		return err
	}
	committed = true
	return nil
}

func (migration *storageMigration) rollback() error {
	var rollbackErr error
	for index := len(migration.files) - 1; index >= 0; index-- {
		relative := migration.files[index]
		if err := moveStorageFile(filepath.Join(migration.newRoot, relative), filepath.Join(migration.oldRoot, relative)); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("restore %s: %w", relative, err))
		}
	}
	if err := removeEmptyTree(migration.newRoot); err != nil {
		rollbackErr = errors.Join(rollbackErr, err)
	}
	return rollbackErr
}

func (migration *storageMigration) commit() error {
	return removeEmptyTree(migration.oldRoot)
}

func removeEmptyTree(root string) error {
	directories := make([]string, 0)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() {
			directories = append(directories, path)
		}
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	sort.Slice(directories, func(i, j int) bool { return len(directories[i]) > len(directories[j]) })
	for _, directory := range directories {
		if err := os.Remove(directory); err != nil && !errors.Is(err, os.ErrNotExist) && !isDirectoryNotEmpty(err) {
			return err
		}
	}
	return nil
}

func isDirectoryNotEmpty(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "not empty") || strings.Contains(strings.ToLower(err.Error()), "nicht leer")
}
