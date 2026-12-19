package filestorage

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type Storage struct {
	ID             string `json:"id" yaml:"id"`
	Name           string `json:"name" yaml:"name"`
	Description    string `json:"description,omitempty" yaml:"description,omitempty"`
	Path           string `json:"path" yaml:"path"`
	Enabled        bool   `json:"enabled" yaml:"enabled"`
	ReadOnly       bool   `json:"readOnly" yaml:"readOnly"`
	AllowOverwrite bool   `json:"allowOverwrite" yaml:"allowOverwrite"`
	QuotaBytes     int64  `json:"quotaBytes" yaml:"quotaBytes"`
	UsedBytes      int64  `json:"usedBytes,omitempty" yaml:"-"`
}
type Rule struct {
	ID         string   `json:"id" yaml:"id"`
	Name       string   `json:"name" yaml:"name"`
	Network    string   `json:"network" yaml:"network"`
	StorageID  string   `json:"storageId" yaml:"storageId"`
	Protocol   string   `json:"protocol" yaml:"protocol"`
	Operation  string   `json:"operation,omitempty" yaml:"operation,omitempty"`
	Operations []string `json:"operations,omitempty" yaml:"operations,omitempty"`
	Action     string   `json:"action" yaml:"action"`
	Priority   int      `json:"priority" yaml:"priority"`
	Enabled    bool     `json:"enabled" yaml:"enabled"`
}
type document struct {
	DefaultAction string    `json:"defaultAction"`
	Storages      []Storage `json:"storages"`
	Rules         []Rule    `json:"rules"`
}
type Registry struct {
	mu                  sync.RWMutex
	path, defaultAction string
	storages            []Storage
	rules               []Rule
	allowedRoots        []string
}

func Load(path, downloadPath, uploadPath string) (*Registry, error) {
	return LoadRestricted(path, downloadPath, uploadPath, nil)
}

func LoadRestricted(path, downloadPath, uploadPath string, allowedRoots []string) (*Registry, error) {
	var roots []string
	if len(allowedRoots) > 0 {
		roots = append(roots, allowedRoots...)
		roots = append(roots, downloadPath, uploadPath)
	}
	r := &Registry{path: path, defaultAction: "deny", allowedRoots: normalizeRoots(roots)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		r.storages = []Storage{{ID: "tftp-download", Name: "TFTP Downloads", Path: downloadPath, Enabled: true, AllowOverwrite: true}, {ID: "tftp-upload", Name: "TFTP Uploads", Path: uploadPath, Enabled: true}}
		if err = r.validateLocked(); err != nil {
			return nil, err
		}
		if err = r.persistLocked(); err != nil {
			return nil, err
		}
		return r, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read storage registry: %w", err)
	}
	var doc document
	if err = json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("decode storage registry: %w", err)
	}
	r.defaultAction, r.storages, r.rules = "deny", doc.Storages, doc.Rules
	if err = r.validateLocked(); err != nil {
		return nil, err
	}
	// Persist after validation so legacy operation values and an old default
	// action are migrated to the canonical deny-default, multi-operation format.
	if err = r.persistLocked(); err != nil {
		return nil, err
	}
	return r, nil
}
func (r *Registry) Snapshot() (string, []Storage, []Rule) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	storages := append([]Storage{}, r.storages...)
	for i := range storages {
		storages[i].UsedBytes = directorySize(storages[i].Path)
	}
	return r.defaultAction, storages, append([]Rule{}, r.rules...)
}
func (r *Registry) Replace(d string, s []Storage, rules []Rule) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	od, osv, or := r.defaultAction, r.storages, r.rules
	r.defaultAction, r.storages, r.rules = "deny", append([]Storage(nil), s...), append([]Rule(nil), rules...)
	if e := r.validateLocked(); e != nil {
		r.defaultAction, r.storages, r.rules = od, osv, or
		return e
	}
	if e := r.persistLocked(); e != nil {
		r.defaultAction, r.storages, r.rules = od, osv, or
		return e
	}
	return nil
}
func (r *Registry) Get(id string) (Storage, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, s := range r.storages {
		if s.ID == id {
			return s, true
		}
	}
	return Storage{}, false
}
func (r *Registry) Resolve(id, name string, write bool) (string, error) {
	s, ok := r.Get(id)
	if !ok {
		return "", errors.New("unknown storage")
	}
	if !s.Enabled {
		return "", errors.New("storage is disabled")
	}
	if write && s.ReadOnly {
		return "", errors.New("storage is read-only")
	}
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(name)))
	if clean == "." {
		clean = ""
	}
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("path leaves storage")
	}
	target := filepath.Join(s.Path, clean)
	rel, e := filepath.Rel(s.Path, target)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("path leaves storage")
	}
	current := s.Path
	for _, component := range strings.Split(rel, string(filepath.Separator)) {
		if component == "" || component == "." {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symbolic links are not allowed")
		}
	}
	return target, nil
}

// ResolveRequest accepts "storage-id/path" and falls back to defaultID for
// unprefixed names. This keeps existing TFTP paths compatible.
func (r *Registry) ResolveRequest(defaultID, name string, write bool) (string, string, error) {
	id, relative := defaultID, strings.TrimLeft(strings.ReplaceAll(name, "\\", "/"), "/")
	if head, tail, ok := strings.Cut(relative, "/"); ok {
		if _, exists := r.Get(head); exists {
			id, relative = head, tail
		}
	}
	path, err := r.Resolve(id, relative, write)
	return path, id, err
}

// ResolveTFTPRequest selects the storage from the first matching ACL rule.
// An explicit storage-id prefix restricts matching to that storage. If an
// allow rule targets all storages, fallbackID is used for compatibility.
func (r *Registry) ResolveTFTPRequest(client, fallbackID, name string, write bool) (string, string, error) {
	relative := strings.TrimLeft(strings.ReplaceAll(name, "\\", "/"), "/")
	requested := ""
	if head, tail, ok := strings.Cut(relative, "/"); ok {
		if _, exists := r.Get(head); exists {
			requested, relative = head, tail
		}
	}
	operation := "download"
	if write {
		operation = "upload"
	}
	storageID, allowed := r.SelectStorage(client, requested, fallbackID, "tftp", operation)
	if !allowed {
		return "", "", errors.New("access policy denied")
	}
	path, err := r.Resolve(storageID, relative, write)
	return path, storageID, err
}

// SelectStorage evaluates enabled rules by priority and returns the storage
// assigned by the first matching rule. No match is always denied.
func (r *Registry) SelectStorage(client, requested, fallback, protocol, operation string) (string, bool) {
	ip := parseClientIP(client)
	r.mu.RLock()
	defer r.mu.RUnlock()
	rules := append([]Rule{}, r.rules...)
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].Priority < rules[j].Priority })
	for _, rule := range rules {
		if !ruleMatches(rule, ip, requested, protocol, operation) {
			continue
		}
		if rule.Action != "allow" {
			return "", false
		}
		storageID := rule.StorageID
		if storageID == "*" {
			if requested != "" {
				storageID = requested
			} else {
				storageID = fallback
			}
		}
		for _, storage := range r.storages {
			if storage.ID == storageID {
				return storageID, storage.Enabled && (!isWriteOperation(operation) || !storage.ReadOnly)
			}
		}
		return "", false
	}
	return "", false
}

// CanStore checks write protection, overwrite policy and quota against the
// prospective complete size of target.
func (r *Registry) CanStore(id, target string, size int64) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.canStoreLocked(id, target, size)
}

func (r *Registry) canStoreLocked(id, target string, size int64) bool {
	for _, storage := range r.storages {
		if storage.ID != id {
			continue
		}
		if !storage.Enabled || storage.ReadOnly || size < 0 {
			return false
		}
		existing := int64(0)
		if info, err := os.Stat(target); err == nil {
			if !info.Mode().IsRegular() || !storage.AllowOverwrite {
				return false
			}
			existing = info.Size()
		} else if !errors.Is(err, os.ErrNotExist) {
			return false
		}
		return storage.QuotaBytes == 0 || directorySize(storage.Path)-existing+size <= storage.QuotaBytes
	}
	return false
}

// CommitStore keeps the final quota/overwrite decision and publication in one
// critical section. Concurrent protocols therefore cannot all pass a stale
// size check and collectively exceed a storage quota.
func (r *Registry) CommitStore(id, target string, size int64, commit func() error) error {
	if commit == nil {
		return errors.New("storage commit is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.canStoreLocked(id, target, size) {
		return errors.New("storage policy rejected write")
	}
	return commit()
}
func (r *Registry) Allowed(client, storage, protocol, operation string) bool {
	ip := parseClientIP(client)
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, candidate := range r.storages {
		if candidate.ID == storage {
			if !candidate.Enabled || ((operation == "upload" || operation == "modify") && (candidate.ReadOnly || (candidate.QuotaBytes > 0 && directorySize(candidate.Path) >= candidate.QuotaBytes))) {
				return false
			}
			break
		}
	}
	rules := append([]Rule(nil), r.rules...)
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].Priority < rules[j].Priority })
	for _, x := range rules {
		if ruleMatches(x, ip, storage, protocol, operation) {
			return x.Action == "allow"
		}
	}
	return false
}
func parseClientIP(client string) net.IP {
	ip := net.ParseIP(strings.Split(client, "%")[0])
	if host, _, err := net.SplitHostPort(client); err == nil {
		ip = net.ParseIP(strings.Split(host, "%")[0])
	}
	return ip
}
func isWriteOperation(operation string) bool { return operation == "upload" || operation == "modify" }
func ruleMatches(rule Rule, ip net.IP, storage, protocol, operation string) bool {
	operationMatches := false
	for _, allowedOperation := range rule.Operations {
		if allowedOperation == operation {
			operationMatches = true
			break
		}
	}
	// Defensive compatibility for rules constructed by older callers before
	// they pass through registry validation.
	if len(rule.Operations) == 0 {
		operationMatches = rule.Operation == "*" || rule.Operation == operation || (rule.Operation == "both" && (operation == "download" || operation == "upload"))
	}
	if !rule.Enabled || (storage != "" && rule.StorageID != "*" && rule.StorageID != storage) || (rule.Protocol != "*" && rule.Protocol != protocol) || !operationMatches {
		return false
	}
	_, network, err := net.ParseCIDR(rule.Network)
	return err == nil && ip != nil && network.Contains(ip)
}
func (r *Registry) validateLocked() error {
	if r.defaultAction != "deny" {
		return errors.New("default action must be deny")
	}
	if len(r.storages) == 0 {
		return errors.New("at least one storage is required")
	}
	if len(r.storages) > 128 {
		return errors.New("storage registry cannot contain more than 128 storages")
	}
	if len(r.rules) > 1024 {
		return errors.New("storage policy cannot contain more than 1024 rules")
	}
	seen := map[string]bool{}
	paths := map[string]string{}
	for i := range r.storages {
		s := &r.storages[i]
		s.ID = strings.ToLower(strings.TrimSpace(s.ID))
		s.Name = strings.TrimSpace(s.Name)
		s.Path = filepath.Clean(strings.TrimSpace(s.Path))
		s.UsedBytes = 0
		if s.ReadOnly {
			s.AllowOverwrite = false
		}
		if !idPattern.MatchString(s.ID) || seen[s.ID] {
			return fmt.Errorf("storage %d has invalid or duplicate ID", i+1)
		}
		if s.Name == "" || !filepath.IsAbs(s.Path) || strings.ContainsRune(s.Path, 0) {
			return fmt.Errorf("storage %s requires a name and absolute path", s.ID)
		}
		if len(s.Name) > 120 || len(s.Description) > 500 || len(s.Path) > 4096 || strings.ContainsAny(s.Name+s.Description, "\x00\r\n") {
			return fmt.Errorf("storage %s contains an invalid or overly long field", s.ID)
		}
		if s.QuotaBytes < 0 {
			return fmt.Errorf("storage %s quota cannot be negative", s.ID)
		}
		absolute, err := filepath.Abs(s.Path)
		if err != nil {
			return fmt.Errorf("resolve storage %s: %w", s.ID, err)
		}
		absolute = filepath.Clean(absolute)
		if len(r.allowedRoots) > 0 && !withinAllowedRoot(absolute, r.allowedRoots) {
			return fmt.Errorf("storage %s path is outside the allowed storage roots", s.ID)
		}
		for existing, id := range paths {
			same := strings.EqualFold(existing, absolute)
			reservedPair := (id == "tftp-download" && s.ID == "tftp-upload") || (id == "tftp-upload" && s.ID == "tftp-download")
			if same && !reservedPair {
				return fmt.Errorf("storage %s uses the same path as %s", s.ID, id)
			}
			if !same && (pathWithin(existing, absolute) || pathWithin(absolute, existing)) {
				return fmt.Errorf("storage paths %s and %s must not be nested", id, s.ID)
			}
		}
		if err := os.MkdirAll(s.Path, 0750); err != nil {
			return fmt.Errorf("create storage %s: %w", s.ID, err)
		}
		paths[absolute] = s.ID
		seen[s.ID] = true
	}
	if !seen["tftp-download"] || !seen["tftp-upload"] {
		return errors.New("reserved storages tftp-download and tftp-upload are required")
	}
	ids := map[string]bool{}
	for i := range r.rules {
		x := &r.rules[i]
		x.ID = strings.ToLower(strings.TrimSpace(x.ID))
		x.Name = strings.TrimSpace(x.Name)
		x.Protocol = strings.ToLower(strings.TrimSpace(x.Protocol))
		x.Action = strings.ToLower(strings.TrimSpace(x.Action))
		if !idPattern.MatchString(x.ID) || ids[x.ID] {
			return fmt.Errorf("rule %d has invalid or duplicate ID", i+1)
		}
		ids[x.ID] = true
		if x.Name == "" || (x.Action != "allow" && x.Action != "deny") {
			return fmt.Errorf("rule %s requires name and valid action", x.ID)
		}
		if len(x.Name) > 120 || strings.ContainsAny(x.Name, "\x00\r\n") {
			return fmt.Errorf("rule %s contains an invalid name", x.ID)
		}
		if x.Protocol == "" {
			x.Protocol = "*"
		}
		operations, err := normalizeOperations(x.Operation, x.Operations)
		if err != nil {
			return fmt.Errorf("rule %s has invalid operations: %w", x.ID, err)
		}
		x.Operation, x.Operations = "", operations
		if x.StorageID == "" {
			x.StorageID = "*"
		}
		if x.Protocol != "*" && x.Protocol != "tftp" && x.Protocol != "ftp" && x.Protocol != "ftps" && x.Protocol != "sftp" {
			return fmt.Errorf("rule %s has invalid protocol", x.ID)
		}
		if x.StorageID != "*" && !seen[x.StorageID] {
			return fmt.Errorf("rule %s references unknown storage", x.ID)
		}
		if ip := net.ParseIP(x.Network); ip != nil {
			if ip.To4() != nil {
				x.Network = ip.String() + "/32"
			} else {
				x.Network = ip.String() + "/128"
			}
		} else if _, n, e := net.ParseCIDR(x.Network); e != nil {
			return fmt.Errorf("rule %s has invalid network", x.ID)
		} else {
			x.Network = n.String()
		}
	}
	return nil
}

var operationOrder = []string{"download", "upload", "list", "modify"}

func normalizeOperations(legacy string, values []string) ([]string, error) {
	if values == nil {
		switch strings.ToLower(strings.TrimSpace(legacy)) {
		case "", "*":
			values = append([]string(nil), operationOrder...)
		case "both":
			values = []string{"download", "upload"}
		default:
			values = []string{legacy}
		}
	}
	if len(values) == 0 {
		return nil, errors.New("at least one permission is required")
	}
	selected := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		switch value {
		case "*":
			for _, operation := range operationOrder {
				selected[operation] = true
			}
		case "both":
			selected["download"], selected["upload"] = true, true
		case "download", "upload", "list", "modify":
			selected[value] = true
		default:
			return nil, fmt.Errorf("unsupported permission %q", value)
		}
	}
	result := make([]string, 0, len(selected))
	for _, operation := range operationOrder {
		if selected[operation] {
			result = append(result, operation)
		}
	}
	return result, nil
}
func (r *Registry) persistLocked() error {
	data, e := json.MarshalIndent(document{r.defaultAction, r.storages, r.rules}, "", "  ")
	if e != nil {
		return e
	}
	data = append(data, '\n')
	if e = os.MkdirAll(filepath.Dir(r.path), 0750); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(r.path), ".storages-*.tmp")
	if e != nil {
		return e
	}
	name := tmp.Name()
	defer os.Remove(name)
	if e = tmp.Chmod(0600); e == nil {
		_, e = tmp.Write(data)
	}
	if ce := tmp.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(name, r.path)
}
func samePath(a, b string) bool {
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}

func pathWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func normalizeRoots(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		absolute, err := filepath.Abs(value)
		if err != nil {
			continue
		}
		absolute = filepath.Clean(absolute)
		duplicate := false
		for _, current := range result {
			if strings.EqualFold(current, absolute) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			result = append(result, absolute)
		}
	}
	return result
}
func withinAllowedRoot(path string, roots []string) bool {
	for _, root := range roots {
		if strings.EqualFold(path, root) || pathWithin(root, path) {
			return true
		}
	}
	return false
}

func directorySize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := e.Name()
		temporary := strings.HasPrefix(name, ".upload-") || strings.HasPrefix(name, ".tftp-upload-") || strings.HasPrefix(name, ".ftp-upload-") || strings.HasPrefix(name, ".helenatrix-replaced-") || strings.HasPrefix(name, ".tftp-replaced-")
		if e.Type().IsRegular() && !temporary {
			if i, x := e.Info(); x == nil {
				total += i.Size()
			}
		}
		return nil
	})
	return total
}
