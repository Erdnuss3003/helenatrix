package ftpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var dummyPasswordHash = func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("helenatrix-invalid-password"), bcrypt.DefaultCost)
	return h
}()

type User struct {
	Username     string `json:"username" yaml:"username"`
	PasswordHash string `json:"passwordHash,omitempty" yaml:"passwordHash,omitempty"`
	Root         string `json:"root" yaml:"root"`
	StorageID    string `json:"storageId,omitempty" yaml:"storageId,omitempty"`
	CanRead      bool   `json:"canRead" yaml:"canRead"`
	CanWrite     bool   `json:"canWrite" yaml:"canWrite"`
	Enabled      bool   `json:"enabled" yaml:"enabled"`
}

type UserView struct {
	Username  string `json:"username"`
	Root      string `json:"root"`
	StorageID string `json:"storageId,omitempty"`
	CanRead   bool   `json:"canRead"`
	CanWrite  bool   `json:"canWrite"`
	Enabled   bool   `json:"enabled"`
}

type UserStore struct {
	mu    sync.RWMutex
	path  string
	users map[string]User
}

func LoadUserStore(path string) (*UserStore, error) {
	s := &UserStore{path: path, users: map[string]User{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read FTP users: %w", err)
	}
	var users []User
	if err := json.Unmarshal(data, &users); err != nil {
		return nil, fmt.Errorf("decode FTP users: %w", err)
	}
	for _, user := range users {
		if err := validateUser(user); err != nil {
			return nil, err
		}
		s.users[strings.ToLower(user.Username)] = user
	}
	return s, nil
}

func validateUser(user User) error {
	if !usernamePattern.MatchString(user.Username) {
		return errors.New("FTP username must contain only letters, digits, dot, underscore, or hyphen")
	}
	if !filepath.IsAbs(user.Root) {
		return errors.New("FTP user root must be absolute")
	}
	if !user.CanRead && !user.CanWrite {
		return errors.New("FTP user must have read or write permission")
	}
	if user.PasswordHash == "" {
		return errors.New("FTP password hash is required")
	}
	if _, err := bcrypt.Cost([]byte(user.PasswordHash)); err != nil {
		return errors.New("FTP password hash is invalid")
	}
	return nil
}

func (s *UserStore) Upsert(username, password, root string, read, write, enabled bool) error {
	return s.UpsertWithStorage(username, password, root, "", read, write, enabled)
}

func (s *UserStore) UpsertWithStorage(username, password, root, storageID string, read, write, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(username))
	existing, exists := s.users[key]
	hash := existing.PasswordHash
	if password != "" {
		if len(password) < 12 || len(password) > 128 {
			return errors.New("FTP password must contain between 12 and 128 characters")
		}
		value, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		hash = string(value)
	}
	if !exists && password == "" {
		return errors.New("FTP password is required for a new user")
	}
	user := User{Username: strings.TrimSpace(username), PasswordHash: hash, Root: filepath.Clean(strings.TrimSpace(root)), StorageID: strings.ToLower(strings.TrimSpace(storageID)), CanRead: read, CanWrite: write, Enabled: enabled}
	if err := validateUser(user); err != nil {
		return err
	}
	if err := os.MkdirAll(user.Root, 0750); err != nil {
		return fmt.Errorf("create FTP user root: %w", err)
	}
	s.users[key] = user
	if err := s.persistLocked(); err != nil {
		if exists {
			s.users[key] = existing
		} else {
			delete(s.users, key)
		}
		return err
	}
	return nil
}

func (s *UserStore) Delete(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(username))
	old, ok := s.users[key]
	if !ok {
		return os.ErrNotExist
	}
	delete(s.users, key)
	if err := s.persistLocked(); err != nil {
		s.users[key] = old
		return err
	}
	return nil
}

func (s *UserStore) Authenticate(username, password string) (User, bool) {
	s.mu.RLock()
	user, ok := s.users[strings.ToLower(strings.TrimSpace(username))]
	s.mu.RUnlock()
	hash := dummyPasswordHash
	if ok {
		hash = []byte(user.PasswordHash)
	}
	valid := bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil
	return user, ok && valid && user.Enabled
}

func (s *UserStore) List() []UserView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]UserView, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, UserView{u.Username, u.Root, u.StorageID, u.CanRead, u.CanWrite, u.Enabled})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Username) < strings.ToLower(out[j].Username) })
	return out
}

func (s *UserStore) persistLocked() error {
	users := make([]User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].Username < users[j].Username })
	data, err := json.MarshalIndent(users, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomically(s.path, data, 0600)
}
