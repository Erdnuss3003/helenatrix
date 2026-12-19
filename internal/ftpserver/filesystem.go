package ftpserver

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var errPathDenied = errors.New("FTP path is outside the user root")

type jail struct{ root string }

func newJail(root string) (*jail, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("FTP user root is not a directory")
	}
	return &jail{root: filepath.Clean(abs)}, nil
}

func cleanVirtual(cwd, name string) (string, error) {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	var value string
	if strings.HasPrefix(name, "/") {
		value = path.Clean(name)
	} else {
		value = path.Clean(path.Join(cwd, name))
	}
	if value == "." {
		value = "/"
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	if value == "/.." || strings.HasPrefix(value, "/../") {
		return "", errPathDenied
	}
	return value, nil
}

func (j *jail) resolve(virtual string, allowMissing bool) (string, error) {
	clean, err := cleanVirtual("/", virtual)
	if err != nil {
		return "", err
	}
	rel := strings.TrimPrefix(clean, "/")
	target := filepath.Join(j.root, filepath.FromSlash(rel))
	check := target
	if allowMissing {
		check = filepath.Dir(target)
	}
	if err := j.rejectSymlinks(check); err != nil {
		return "", err
	}
	relation, err := filepath.Rel(j.root, target)
	if err != nil || relation == ".." || strings.HasPrefix(relation, ".."+string(filepath.Separator)) {
		return "", errPathDenied
	}
	return target, nil
}

func (j *jail) rejectSymlinks(target string) error {
	rel, err := filepath.Rel(j.root, target)
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	current := j.root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errPathDenied
		}
	}
	return nil
}

func (j *jail) existing(cwd, name string) (string, string, error) {
	v, err := cleanVirtual(cwd, name)
	if err != nil {
		return "", "", err
	}
	p, err := j.resolve(v, false)
	return v, p, err
}
func (j *jail) creatable(cwd, name string) (string, string, error) {
	v, err := cleanVirtual(cwd, name)
	if err != nil {
		return "", "", err
	}
	p, err := j.resolve(v, true)
	return v, p, err
}
func ftpFileMode(info os.FileInfo) string {
	kind := "-"
	if info.IsDir() {
		kind = "d"
	}
	perm := info.Mode().Perm()
	chars := []byte("---------")
	masks := []os.FileMode{0400, 0200, 0100, 0040, 0020, 0010, 0004, 0002, 0001}
	letters := []byte("rwxrwxrwx")
	for i, m := range masks {
		if perm&m != 0 {
			chars[i] = letters[i]
		}
	}
	return fmt.Sprintf("%s%s", kind, chars)
}
