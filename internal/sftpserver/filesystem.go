package sftpserver

import (
	"errors"
	"github.com/pkg/sftp"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type filesystem struct {
	root            string
	read, write     bool
	storage, remote string
	access          func(client, storage, protocol, operation string) bool
	writePolicy     func(storage, target string, size int64) bool
	writeCommit     func(storage, target string, size int64, commit func() error) error
}

func (f *filesystem) allowed(operation string) bool {
	return f.access == nil || f.access(f.remote, f.storage, "sftp", operation)
}

type infoList []os.FileInfo

func (l infoList) ListAt(dst []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(dst, l[offset:])
	if int(offset)+n >= len(l) {
		return n, io.EOF
	}
	return n, nil
}
func (f *filesystem) resolve(name string, creating bool) (string, error) {
	realRoot, err := filepath.EvalSymlinks(f.root)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean("/" + strings.ReplaceAll(name, "\\", "/"))
	target := filepath.Join(realRoot, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	rel, err := filepath.Rel(realRoot, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", os.ErrPermission
	}
	check := target
	if creating {
		check = filepath.Dir(target)
	}
	real, err := filepath.EvalSymlinks(check)
	if err != nil {
		return "", err
	}
	rel, err = filepath.Rel(realRoot, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", os.ErrPermission
	}
	return target, nil
}
func (f *filesystem) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	if !f.read || !f.allowed("download") {
		return nil, os.ErrPermission
	}
	p, e := f.resolve(r.Filepath, false)
	if e != nil {
		return nil, e
	}
	return os.Open(p)
}
func (f *filesystem) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	if !f.write || !f.allowed("upload") {
		return nil, os.ErrPermission
	}
	p, e := f.resolve(r.Filepath, true)
	if e != nil {
		return nil, e
	}
	existing, statErr := os.Stat(p)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return nil, statErr
	}
	flags := r.Pflags()
	if flags.Excl && statErr == nil {
		return nil, os.ErrExist
	}
	temporary, err := os.CreateTemp(filepath.Dir(p), ".sftp-upload-*")
	if err != nil {
		return nil, err
	}
	temporaryPath := temporary.Name()
	ok := false
	defer func() {
		if !ok {
			_ = temporary.Close()
			_ = os.Remove(temporaryPath)
		}
	}()
	if statErr == nil && !flags.Trunc {
		source, openErr := os.Open(p)
		if openErr != nil {
			return nil, openErr
		}
		_, copyErr := io.Copy(temporary, source)
		_ = source.Close()
		if copyErr != nil {
			return nil, copyErr
		}
	}
	if flags.Trunc {
		if err := temporary.Truncate(0); err != nil {
			return nil, err
		}
	}
	if existing != nil {
		_ = temporary.Chmod(existing.Mode().Perm())
	} else {
		_ = temporary.Chmod(0640)
	}
	ok = true
	return &policyWriter{File: temporary, storage: f.storage, path: p, temporary: temporaryPath, policy: f.writePolicy, commit: f.writeCommit}, nil
}

type policyWriter struct {
	*os.File
	storage, path, temporary string
	policy                   func(storage, target string, size int64) bool
	commit                   func(storage, target string, size int64, publish func() error) error
	closeOnce                sync.Once
	closeErr                 error
}

func (w *policyWriter) WriteAt(data []byte, offset int64) (int, error) {
	return w.File.WriteAt(data, offset)
}
func (w *policyWriter) Close() error {
	w.closeOnce.Do(func() {
		if err := w.File.Sync(); err != nil {
			w.closeErr = err
		}
		info, statErr := w.File.Stat()
		if w.closeErr == nil {
			w.closeErr = statErr
		}
		if err := w.File.Close(); w.closeErr == nil {
			w.closeErr = err
		}
		if w.closeErr == nil {
			publish := func() error { return replaceSFTPFile(w.temporary, w.path) }
			if w.commit != nil {
				w.closeErr = w.commit(w.storage, w.path, info.Size(), publish)
			} else if w.policy != nil && !w.policy(w.storage, w.path, info.Size()) {
				w.closeErr = os.ErrPermission
			} else {
				w.closeErr = publish()
			}
		}
		if w.closeErr != nil {
			_ = os.Remove(w.temporary)
		}
	})
	return w.closeErr
}

func replaceSFTPFile(temporary, target string) error {
	if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
		return os.Rename(temporary, target)
	} else if err != nil {
		return err
	}
	backup, err := os.CreateTemp(filepath.Dir(target), ".sftp-replaced-*")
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
func (f *filesystem) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if !f.allowed("list") {
		return nil, os.ErrPermission
	}
	p, e := f.resolve(r.Filepath, false)
	if e != nil {
		return nil, e
	}
	switch r.Method {
	case "Stat", "Lstat":
		i, e := os.Stat(p)
		if e != nil {
			return nil, e
		}
		return infoList{i}, nil
	case "List":
		entries, e := os.ReadDir(p)
		if e != nil {
			return nil, e
		}
		out := make(infoList, 0, len(entries))
		for _, entry := range entries {
			i, e := entry.Info()
			if e != nil {
				return nil, e
			}
			out = append(out, i)
		}
		return out, nil
	}
	return nil, os.ErrInvalid
}
func (f *filesystem) Filecmd(r *sftp.Request) error {
	if !f.write || !f.allowed("modify") {
		return os.ErrPermission
	}
	p, e := f.resolve(r.Filepath, r.Method == "Mkdir")
	if e != nil {
		return e
	}
	switch r.Method {
	case "Mkdir":
		return os.Mkdir(p, 0750)
	case "Rmdir", "Remove":
		return os.Remove(p)
	case "Rename":
		target, e := f.resolve(r.Target, true)
		if e != nil {
			return e
		}
		if _, e = os.Lstat(target); !errors.Is(e, os.ErrNotExist) {
			if e == nil {
				return os.ErrExist
			}
			return e
		}
		return os.Rename(p, target)
	case "Setstat":
		return nil
	default:
		return os.ErrPermission
	}
}
