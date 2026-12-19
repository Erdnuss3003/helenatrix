package updatecheck

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxManifestSize = 256 << 10
	maxArtifactSize = 8 << 30
)

var versionPattern = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)\.([0-9]+)$`)

type Manifest struct {
	Schema         int    `json:"schema"`
	Product        string `json:"product"`
	Channel        string `json:"channel"`
	Version        string `json:"version"`
	MinimumVersion string `json:"minimum_version,omitempty"`
	MaximumVersion string `json:"maximum_version,omitempty"`
	Checkpoint     bool   `json:"checkpoint,omitempty"`
	Artifact       string `json:"artifact"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	PublishedAt    string `json:"published_at"`
	Signature      string `json:"signature"`
}

type unsignedManifest struct {
	Schema         int    `json:"schema"`
	Product        string `json:"product"`
	Channel        string `json:"channel"`
	Version        string `json:"version"`
	MinimumVersion string `json:"minimum_version,omitempty"`
	MaximumVersion string `json:"maximum_version,omitempty"`
	Checkpoint     bool   `json:"checkpoint,omitempty"`
	Artifact       string `json:"artifact"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	PublishedAt    string `json:"published_at"`
}

type UpgradePlan struct {
	Schema         int        `json:"schema"`
	Product        string     `json:"product"`
	Channel        string     `json:"channel"`
	CurrentVersion string     `json:"current_version"`
	TargetVersion  string     `json:"target_version"`
	Updates        []Manifest `json:"updates"`
}

type Result struct {
	Configured      bool         `json:"configured"`
	Verified        bool         `json:"verified"`
	CurrentVersion  string       `json:"currentVersion"`
	Channel         string       `json:"channel"`
	CheckedAt       time.Time    `json:"checkedAt"`
	UpdateAvailable bool         `json:"updateAvailable"`
	Manifest        *Manifest    `json:"manifest,omitempty"`
	UpgradePath     []string     `json:"upgradePath"`
	Plan            *UpgradePlan `json:"plan,omitempty"`
}

type StageResult struct {
	Version  string        `json:"version"`
	Filename string        `json:"filename"`
	SHA256   string        `json:"sha256"`
	Size     int64         `json:"size"`
	Verified bool          `json:"verified"`
	Steps    []InstallStep `json:"steps"`
}

type InstallStep struct {
	FromVersion string `json:"fromVersion"`
	Version     string `json:"version"`
	Filename    string `json:"filename"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
}

type InstallRequest struct {
	CurrentVersion string        `json:"currentVersion"`
	Version        string        `json:"version"`
	Filename       string        `json:"filename"`
	SHA256         string        `json:"sha256"`
	RequestedAt    string        `json:"requestedAt"`
	Steps          []InstallStep `json:"steps"`
}

type InstallStatus struct {
	State       string `json:"state"`
	Version     string `json:"version,omitempty"`
	Message     string `json:"message,omitempty"`
	StartedAt   string `json:"startedAt,omitempty"`
	FinishedAt  string `json:"finishedAt,omitempty"`
	CurrentStep int    `json:"currentStep,omitempty"`
	TotalSteps  int    `json:"totalSteps,omitempty"`
}

type Options struct {
	InstallationID string
	CurrentVersion string
	ManifestURL    string
	Channel        string
	Token          string
	PublicKey      string
	StagingDir     string
	AllowHTTP      bool
	Client         *http.Client
}

type Checker struct {
	scheduleMu      sync.Mutex
	schedule        *Schedule
	scheduleChanged chan struct{}
	installationID  string
	checkMu         sync.Mutex
	summaryMu       sync.RWMutex
	summary         Summary
	currentVersion  string
	manifestURL     *url.URL
	channel         string
	token           string
	publicKey       ed25519.PublicKey
	stagingDir      string
	client          *http.Client
}

func New(currentVersion, manifestURL, channel string, client *http.Client) (*Checker, error) {
	return NewSecure(Options{CurrentVersion: currentVersion, ManifestURL: manifestURL, Channel: channel, Client: client})
}

func NewSecure(options Options) (*Checker, error) {
	if !versionPattern.MatchString(options.CurrentVersion) {
		return nil, fmt.Errorf("invalid current version %q", options.CurrentVersion)
	}
	if options.Channel == "" {
		options.Channel = "stable"
	}
	if options.Channel != "stable" && options.Channel != "lab" {
		return nil, fmt.Errorf("unsupported update channel %q", options.Channel)
	}
	checker := &Checker{installationID: options.InstallationID, currentVersion: options.CurrentVersion, channel: options.Channel, token: strings.TrimSpace(options.Token), stagingDir: options.StagingDir}
	if options.ManifestURL == "" {
		return checker, nil
	}
	parsed, err := url.Parse(options.ManifestURL)
	if err != nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "https" && !(options.AllowHTTP && parsed.Scheme == "http")) {
		return nil, errors.New("update manifest URL must use HTTPS without credentials")
	}
	if len(checker.token) < 32 {
		return nil, errors.New("update token must contain at least 32 characters")
	}
	decodedKey, err := base64.StdEncoding.DecodeString(strings.TrimSpace(options.PublicKey))
	if err != nil || len(decodedKey) != ed25519.PublicKeySize {
		return nil, errors.New("update public key must be a base64 encoded Ed25519 public key")
	}
	checker.manifestURL = parsed
	checker.publicKey = ed25519.PublicKey(decodedKey)
	if checker.stagingDir == "" {
		checker.stagingDir = "./updates"
	}
	if options.Client == nil {
		options.Client = &http.Client{Timeout: 30 * time.Second, CheckRedirect: secureRedirect(options.AllowHTTP, parsed.Host)}
	}
	checker.client = options.Client
	return checker, nil
}

func (c *Checker) Check(ctx context.Context) (result Result, err error) {
	c.checkMu.Lock()
	defer c.checkMu.Unlock()
	defer func() { c.remember(result, err) }()
	return c.check(ctx)
}

func (c *Checker) check(ctx context.Context) (Result, error) {
	result := Result{Configured: c.manifestURL != nil, CurrentVersion: c.currentVersion, Channel: c.channel, CheckedAt: time.Now().UTC(), UpgradePath: []string{}}
	if c.manifestURL == nil {
		return result, nil
	}
	planURL := *c.manifestURL
	query := planURL.Query()
	query.Set("current_version", c.currentVersion)
	planURL.RawQuery = query.Encode()
	request, err := c.request(ctx, planURL.String())
	if err != nil {
		return result, err
	}
	if c.installationID != "" {
		request.Header.Set("X-Helenatrix-Installation-ID", c.installationID)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return result, fmt.Errorf("retrieve update manifest: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return result, fmt.Errorf("update service returned HTTP %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxManifestSize+1))
	if err != nil || len(raw) > maxManifestSize {
		return result, errors.New("update manifest contains excessive data")
	}
	var marker struct {
		Updates json.RawMessage `json:"updates"`
	}
	if json.Unmarshal(raw, &marker) == nil && marker.Updates != nil {
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		decoder.DisallowUnknownFields()
		var plan UpgradePlan
		if err := decoder.Decode(&plan); err != nil {
			return result, fmt.Errorf("decode update plan: %w", err)
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			return result, errors.New("update plan contains trailing data")
		}
		if err := c.validatePlan(plan); err != nil {
			return result, err
		}
		result.Verified, result.Plan = true, &plan
		for _, manifest := range plan.Updates {
			result.UpgradePath = append(result.UpgradePath, manifest.Version)
		}
		if len(plan.Updates) > 0 {
			result.Manifest = &plan.Updates[len(plan.Updates)-1]
			result.UpdateAvailable = true
		}
		return result, nil
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	var manifest Manifest
	if err := decoder.Decode(&manifest); err != nil {
		return result, fmt.Errorf("decode update manifest: %w", err)
	}
	if err := c.validateManifest(manifest); err != nil {
		return result, err
	}
	result.Verified, result.Manifest = true, &manifest
	comparison, _ := CompareVersions(manifest.Version, c.currentVersion)
	result.UpdateAvailable = comparison > 0
	if result.UpdateAvailable {
		result.UpgradePath = []string{manifest.Version}
		result.Plan = &UpgradePlan{Schema: 1, Product: "helenatrix", Channel: c.channel, CurrentVersion: c.currentVersion, TargetVersion: manifest.Version, Updates: []Manifest{manifest}}
	}
	return result, nil
}

func (c *Checker) Stage(ctx context.Context) (StageResult, error) {
	check, err := c.Check(ctx)
	if err != nil {
		return StageResult{}, err
	}
	if !check.Configured || check.Manifest == nil || !check.Verified {
		return StageResult{}, errors.New("no verified update manifest is available")
	}
	if !check.UpdateAvailable {
		return StageResult{}, errors.New("no newer update is available")
	}
	steps := make([]InstallStep, 0, len(check.Plan.Updates))
	position := c.currentVersion
	for _, manifest := range check.Plan.Updates {
		step, err := c.stageManifest(ctx, manifest, position)
		if err != nil {
			return StageResult{}, err
		}
		steps = append(steps, step)
		position = manifest.Version
	}
	last := steps[len(steps)-1]
	return StageResult{Version: last.Version, Filename: last.Filename, SHA256: last.SHA256, Size: last.Size, Verified: true, Steps: steps}, nil
}

func (c *Checker) stageManifest(ctx context.Context, manifest Manifest, fromVersion string) (InstallStep, error) {
	artifactURL, err := c.manifestURL.Parse(manifest.Artifact)
	if err != nil || artifactURL.Scheme != c.manifestURL.Scheme || artifactURL.Host != c.manifestURL.Host || artifactURL.User != nil {
		return InstallStep{}, errors.New("artifact URL must use the configured update service origin")
	}
	request, err := c.request(ctx, artifactURL.String())
	if err != nil {
		return InstallStep{}, err
	}
	response, err := c.client.Do(request)
	if err != nil {
		return InstallStep{}, fmt.Errorf("download update artifact: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return InstallStep{}, fmt.Errorf("update artifact returned HTTP %d", response.StatusCode)
	}
	if err := os.MkdirAll(c.stagingDir, 0750); err != nil {
		return InstallStep{}, fmt.Errorf("prepare update staging: %w", err)
	}
	filename := filepath.Base(artifactURL.Path)
	if filename == "." || filename == "/" || filename == "" {
		return InstallStep{}, errors.New("artifact filename is invalid")
	}
	tmp, err := os.CreateTemp(c.stagingDir, ".download-*")
	if err != nil {
		return InstallStep{}, fmt.Errorf("create staged update: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(response.Body, maxArtifactSize+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil || size > maxArtifactSize || size != manifest.Size {
		return InstallStep{}, errors.New("downloaded artifact size does not match signed manifest")
	}
	checksum := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(checksum, manifest.SHA256) {
		return InstallStep{}, errors.New("downloaded artifact checksum does not match signed manifest")
	}
	finalName := filepath.Join(c.stagingDir, manifest.Version+"-"+filename)
	if err := os.Rename(tmpName, finalName); err != nil {
		return InstallStep{}, fmt.Errorf("finalize staged update: %w", err)
	}
	return InstallStep{FromVersion: fromVersion, Version: manifest.Version, Filename: filepath.Base(finalName), SHA256: checksum, Size: size}, nil
}

func (c *Checker) RequestInstall(ctx context.Context) (InstallRequest, error) {
	check, err := c.Check(ctx)
	if err != nil {
		return InstallRequest{}, err
	}
	if !check.UpdateAvailable || !check.Verified || check.Manifest == nil {
		return InstallRequest{}, errors.New("no verified newer update is available")
	}
	steps := make([]InstallStep, 0, len(check.Plan.Updates))
	position := c.currentVersion
	for _, manifest := range check.Plan.Updates {
		artifactURL, err := c.manifestURL.Parse(manifest.Artifact)
		if err != nil {
			return InstallRequest{}, errors.New("signed artifact URL is invalid")
		}
		step := InstallStep{FromVersion: position, Version: manifest.Version, Filename: manifest.Version + "-" + filepath.Base(artifactURL.Path), SHA256: manifest.SHA256, Size: manifest.Size}
		file, err := os.Open(filepath.Join(c.stagingDir, step.Filename))
		if err != nil {
			return InstallRequest{}, errors.New("every update step must be downloaded before installation")
		}
		hash := sha256.New()
		size, copyErr := io.Copy(hash, io.LimitReader(file, maxArtifactSize+1))
		closeErr := file.Close()
		checksum := hex.EncodeToString(hash.Sum(nil))
		if copyErr != nil || closeErr != nil || size != step.Size || !strings.EqualFold(checksum, step.SHA256) {
			return InstallRequest{}, errors.New("staged update step no longer matches signed manifest")
		}
		steps = append(steps, step)
		position = manifest.Version
	}
	last := steps[len(steps)-1]
	request := InstallRequest{CurrentVersion: c.currentVersion, Version: last.Version, Filename: last.Filename, SHA256: last.SHA256, RequestedAt: time.Now().UTC().Format(time.RFC3339), Steps: steps}
	raw, err := json.MarshalIndent(request, "", "  ")
	if err != nil {
		return InstallRequest{}, err
	}
	tmp := filepath.Join(c.stagingDir, ".install-request.json.tmp")
	if err := os.WriteFile(tmp, append(raw, '\n'), 0640); err != nil {
		return InstallRequest{}, fmt.Errorf("write installation request: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(c.stagingDir, "install-request.json")); err != nil {
		return InstallRequest{}, fmt.Errorf("finalize installation request: %w", err)
	}
	return request, nil
}

func (c *Checker) InstallStatus() InstallStatus {
	raw, err := os.ReadFile(filepath.Join(c.stagingDir, "install-status.json"))
	if err != nil {
		return InstallStatus{State: "idle"}
	}
	var status InstallStatus
	if json.Unmarshal(raw, &status) != nil || status.State == "" {
		return InstallStatus{State: "unknown", Message: "installation status is invalid"}
	}
	return status
}

func (c *Checker) request(ctx context.Context, target string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json, application/octet-stream")
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("User-Agent", "Helenatrix/"+c.currentVersion)
	return request, nil
}

func (c *Checker) validateManifest(manifest Manifest) error {
	if (manifest.Schema != 1 && manifest.Schema != 2) || manifest.Product != "helenatrix" || manifest.Channel != c.channel {
		return errors.New("update manifest identity or channel is invalid")
	}
	if !versionPattern.MatchString(manifest.Version) || manifest.Size < 1 || manifest.Size > maxArtifactSize {
		return errors.New("update manifest contains invalid release metadata")
	}
	if manifest.Schema == 2 {
		if !versionPattern.MatchString(manifest.MinimumVersion) {
			return errors.New("update manifest has an invalid minimum version")
		}
		minimumComparison, _ := CompareVersions(manifest.MinimumVersion, manifest.Version)
		if minimumComparison >= 0 {
			return errors.New("update manifest minimum version must be lower than its release")
		}
		if manifest.MaximumVersion != "" {
			if !versionPattern.MatchString(manifest.MaximumVersion) {
				return errors.New("update manifest has an invalid maximum version")
			}
			maximumMinimum, _ := CompareVersions(manifest.MaximumVersion, manifest.MinimumVersion)
			maximumTarget, _ := CompareVersions(manifest.MaximumVersion, manifest.Version)
			if maximumMinimum < 0 || maximumTarget >= 0 {
				return errors.New("update manifest has an invalid compatibility range")
			}
		}
	}
	if _, err := time.Parse(time.RFC3339, manifest.PublishedAt); err != nil {
		return errors.New("update manifest has an invalid publication date")
	}
	checksum, err := hex.DecodeString(manifest.SHA256)
	if err != nil || len(checksum) != sha256.Size {
		return errors.New("update manifest has an invalid SHA-256 checksum")
	}
	signature, err := base64.StdEncoding.DecodeString(manifest.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return errors.New("update manifest has an invalid Ed25519 signature")
	}
	u := unsignedManifest{Schema: manifest.Schema, Product: manifest.Product, Channel: manifest.Channel, Version: manifest.Version, MinimumVersion: manifest.MinimumVersion, MaximumVersion: manifest.MaximumVersion, Checkpoint: manifest.Checkpoint, Artifact: manifest.Artifact, SHA256: manifest.SHA256, Size: manifest.Size, PublishedAt: manifest.PublishedAt}
	payload, err := json.Marshal(u)
	if err != nil || !ed25519.Verify(c.publicKey, payload, signature) {
		return errors.New("update manifest signature verification failed")
	}
	return nil
}

func (c *Checker) validatePlan(plan UpgradePlan) error {
	if plan.Schema != 1 || plan.Product != "helenatrix" || plan.Channel != c.channel || plan.CurrentVersion != c.currentVersion || !versionPattern.MatchString(plan.TargetVersion) {
		return errors.New("update plan identity or version is invalid")
	}
	position := c.currentVersion
	if len(plan.Updates) > 32 {
		return errors.New("update plan contains too many steps")
	}
	for _, manifest := range plan.Updates {
		if err := c.validateManifest(manifest); err != nil {
			return err
		}
		if manifest.Schema != 2 {
			return errors.New("upgrade plans require compatibility-aware manifests")
		}
		minimum, _ := CompareVersions(position, manifest.MinimumVersion)
		maximum := 0
		if manifest.MaximumVersion != "" {
			maximum, _ = CompareVersions(position, manifest.MaximumVersion)
		}
		forward, _ := CompareVersions(manifest.Version, position)
		if minimum < 0 || (manifest.MaximumVersion != "" && maximum > 0) || forward <= 0 {
			return fmt.Errorf("update step %s is incompatible with %s", manifest.Version, position)
		}
		position = manifest.Version
	}
	if len(plan.Updates) == 0 {
		comparison, _ := CompareVersions(plan.TargetVersion, c.currentVersion)
		if comparison > 0 {
			return errors.New("update plan omits required steps")
		}
		return nil
	}
	if position != plan.TargetVersion {
		return errors.New("update plan does not reach its declared target")
	}
	return nil
}

func secureRedirect(allowHTTP bool, expectedHost string) func(*http.Request, []*http.Request) error {
	return func(request *http.Request, via []*http.Request) error {
		if request.URL.Host != expectedHost || (request.URL.Scheme != "https" && !(allowHTTP && request.URL.Scheme == "http")) {
			return errors.New("update service redirect changed origin or transport security")
		}
		if len(via) >= 3 {
			return errors.New("too many update service redirects")
		}
		return nil
	}
}

func CompareVersions(left, right string) (int, error) {
	parse := func(value string) ([4]uint64, error) {
		match := versionPattern.FindStringSubmatch(value)
		if match == nil {
			return [4]uint64{}, fmt.Errorf("invalid version %q", value)
		}
		var parts [4]uint64
		for index := range parts {
			part, err := strconv.ParseUint(match[index+1], 10, 64)
			if err != nil {
				return parts, err
			}
			parts[index] = part
		}
		return parts, nil
	}
	a, err := parse(strings.TrimSpace(left))
	if err != nil {
		return 0, err
	}
	b, err := parse(strings.TrimSpace(right))
	if err != nil {
		return 0, err
	}
	for index := range a {
		if a[index] > b[index] {
			return 1, nil
		}
		if a[index] < b[index] {
			return -1, nil
		}
	}
	return 0, nil
}
