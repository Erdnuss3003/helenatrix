package ftpserver

import (
	"fmt"
	"os"
	"path/filepath"
)

func writeFileAtomically(filename string, data []byte, mode os.FileMode) error {
	directory := filepath.Dir(filename)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".helenatrix-ftp-*.tmp")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err = temporary.Chmod(mode); err == nil {
		_, err = temporary.Write(data)
	}
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	backup := filename + ".previous"
	_ = os.Remove(backup)
	hadExisting := false
	if _, statErr := os.Stat(filename); statErr == nil {
		hadExisting = true
		if err = os.Rename(filename, backup); err != nil {
			return fmt.Errorf("prepare existing FTP data file: %w", err)
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	if err = os.Rename(temporaryName, filename); err != nil {
		if hadExisting {
			_ = os.Rename(backup, filename)
		}
		return fmt.Errorf("replace FTP data file: %w", err)
	}
	if hadExisting {
		_ = os.Remove(backup)
	}
	return nil
}

func replaceUploadedFile(temporary, destination string) error {
	backup := destination + ".ftp-previous"
	_ = os.Remove(backup)
	hadExisting := false
	if _, err := os.Stat(destination); err == nil {
		hadExisting = true
		if err = os.Rename(destination, backup); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(temporary, destination); err != nil {
		if hadExisting {
			_ = os.Rename(backup, destination)
		}
		return err
	}
	if hadExisting {
		_ = os.Remove(backup)
	}
	return nil
}
