package updatecheck

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		left, right string
		expected    int
	}{{"v0.2.0.0", "v0.1.9.9", 1}, {"v1.0.0.0", "v1.0.0.0", 0}, {"v0.9.9.9", "v1.0.0.0", -1}}
	for _, test := range tests {
		actual, err := CompareVersions(test.left, test.right)
		if err != nil || actual != test.expected {
			t.Fatalf("CompareVersions(%q,%q)=%d,%v", test.left, test.right, actual, err)
		}
	}
}

func TestCheckAndStageVerifiedUpdate(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	artifact := []byte("verified Helenatrix image")
	checksum := sha256.Sum256(artifact)
	u := unsignedManifest{Schema: 1, Product: "helenatrix", Channel: "stable", Version: "v0.2.0.0", Artifact: "/artifact.bin", SHA256: hex.EncodeToString(checksum[:]), Size: int64(len(artifact)), PublishedAt: "2026-08-23T10:00:00Z"}
	payload, _ := json.Marshal(u)
	manifest := Manifest{Schema: u.Schema, Product: u.Product, Channel: u.Channel, Version: u.Version, Artifact: u.Artifact, SHA256: u.SHA256, Size: u.Size, PublishedAt: u.PublishedAt, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, payload))}
	manifestJSON, _ := json.Marshal(manifest)
	const token = "12345678901234567890123456789012"
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+token {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch request.URL.Path {
		case "/manifest.json":
			_, _ = writer.Write(manifestJSON)
		case "/artifact.bin":
			_, _ = writer.Write(artifact)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	checker, err := NewSecure(Options{CurrentVersion: "v0.1.0.0", ManifestURL: server.URL + "/manifest.json", Channel: "stable", Token: token, PublicKey: base64.StdEncoding.EncodeToString(publicKey), StagingDir: t.TempDir(), Client: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	result, err := checker.Check(context.Background())
	if err != nil || !result.Verified || !result.UpdateAvailable || result.Manifest == nil || result.CheckedAt.Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("unexpected check result: %+v err=%v", result, err)
	}
	staged, err := checker.Stage(context.Background())
	if summary := checker.Summary(); !summary.UpdateAvailable || summary.Version != manifest.Version || summary.CheckFailed {
		t.Fatalf("verified result missing from dashboard summary: %+v", summary)
	}
	if err != nil || !staged.Verified || staged.SHA256 != u.SHA256 {
		t.Fatalf("unexpected stage result: %+v err=%v", staged, err)
	}
	raw, err := os.ReadFile(filepath.Join(checker.stagingDir, staged.Filename))
	if err != nil || string(raw) != string(artifact) {
		t.Fatalf("staged artifact mismatch: %v", err)
	}
	install, err := checker.RequestInstall(context.Background())
	if err != nil || install.CurrentVersion != "v0.1.0.0" || install.Version != "v0.2.0.0" || install.SHA256 != u.SHA256 || len(install.Steps) != 1 || install.Steps[0].FromVersion != "v0.1.0.0" {
		t.Fatalf("unexpected install request: %+v err=%v", install, err)
	}
	if _, err := os.Stat(filepath.Join(checker.stagingDir, "install-request.json")); err != nil {
		t.Fatalf("install request was not persisted: %v", err)
	}
}

func TestCheckRejectsTamperedSignature(t *testing.T) {
	publicKey, _, _ := ed25519.GenerateKey(rand.Reader)
	manifest := Manifest{Schema: 1, Product: "helenatrix", Channel: "stable", Version: "v9.0.0.0", Artifact: "/artifact", SHA256: string(make([]byte, 64)), Size: 1, PublishedAt: time.Now().UTC().Format(time.RFC3339), Signature: base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))}
	checker := &Checker{channel: "stable", publicKey: publicKey}
	if err := checker.validateManifest(manifest); err == nil {
		t.Fatal("expected invalid signature to be rejected")
	}
}

func TestRejectedUpdatesLeaveStagingUntouched(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	artifact := []byte("verified Helenatrix release")
	validChecksum := sha256.Sum256(artifact)

	signedManifest := func(version, minimum, checksum string) Manifest {
		u := unsignedManifest{
			Schema: 2, Product: "helenatrix", Channel: "stable", Version: version,
			MinimumVersion: minimum, Checkpoint: true, Artifact: "/artifact.bin",
			SHA256: checksum, Size: int64(len(artifact)), PublishedAt: "2026-09-07T12:00:00Z",
		}
		payload, marshalErr := json.Marshal(u)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		return Manifest{
			Schema: u.Schema, Product: u.Product, Channel: u.Channel, Version: u.Version,
			MinimumVersion: u.MinimumVersion, Checkpoint: u.Checkpoint, Artifact: u.Artifact,
			SHA256: u.SHA256, Size: u.Size, PublishedAt: u.PublishedAt,
			Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, payload)),
		}
	}

	tests := []struct {
		name     string
		manifest func() Manifest
	}{
		{
			name: "wrong artifact checksum",
			manifest: func() Manifest {
				return signedManifest("v1.1.0.0", "v1.0.0.0", hex.EncodeToString(make([]byte, sha256.Size)))
			},
		},
		{
			name: "invalid signature",
			manifest: func() Manifest {
				manifest := signedManifest("v1.1.0.0", "v1.0.0.0", hex.EncodeToString(validChecksum[:]))
				manifest.Signature = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
				return manifest
			},
		},
		{
			name: "incompatible version",
			manifest: func() Manifest {
				return signedManifest("v2.0.0.0", "v1.5.0.0", hex.EncodeToString(validChecksum[:]))
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manifest := test.manifest()
			plan := UpgradePlan{
				Schema: 1, Product: "helenatrix", Channel: "stable",
				CurrentVersion: "v1.0.0.0", TargetVersion: manifest.Version, Updates: []Manifest{manifest},
			}
			manifestJSON, marshalErr := json.Marshal(plan)
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			const token = "12345678901234567890123456789012"
			server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Header.Get("Authorization") != "Bearer "+token {
					writer.WriteHeader(http.StatusUnauthorized)
					return
				}
				switch request.URL.Path {
				case "/manifest.json":
					_, _ = writer.Write(manifestJSON)
				case "/artifact.bin":
					_, _ = writer.Write(artifact)
				default:
					http.NotFound(writer, request)
				}
			}))
			defer server.Close()

			stagingDir := t.TempDir()
			sentinel := filepath.Join(stagingDir, "existing-release.tar.gz")
			if writeErr := os.WriteFile(sentinel, []byte("unchanged"), 0600); writeErr != nil {
				t.Fatal(writeErr)
			}
			checker, newErr := NewSecure(Options{
				CurrentVersion: "v1.0.0.0", ManifestURL: server.URL + "/manifest.json",
				Channel: "stable", Token: token, PublicKey: base64.StdEncoding.EncodeToString(publicKey),
				StagingDir: stagingDir, Client: server.Client(),
			})
			if newErr != nil {
				t.Fatal(newErr)
			}
			if _, stageErr := checker.Stage(context.Background()); stageErr == nil {
				t.Fatal("rejected update was staged")
			}
			entries, readErr := os.ReadDir(stagingDir)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if len(entries) != 1 || entries[0].Name() != filepath.Base(sentinel) {
				t.Fatalf("rejected update changed staging contents: %+v", entries)
			}
			contents, readErr := os.ReadFile(sentinel)
			if readErr != nil || string(contents) != "unchanged" {
				t.Fatalf("existing staging data changed: %q, %v", contents, readErr)
			}
			if _, statErr := os.Stat(filepath.Join(stagingDir, "install-request.json")); !os.IsNotExist(statErr) {
				t.Fatalf("rejected update created an install request: %v", statErr)
			}
		})
	}
}

func TestCheckStagesAndRequestsMultiStepUpgradePlan(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	artifacts := map[string][]byte{"/checkpoint.tar": []byte("checkpoint"), "/target.tar": []byte("target")}
	sign := func(version, minimum, maximum, artifact string, checkpoint bool) Manifest {
		sum := sha256.Sum256(artifacts[artifact])
		u := unsignedManifest{Schema: 2, Product: "helenatrix", Channel: "stable", Version: version, MinimumVersion: minimum, MaximumVersion: maximum, Checkpoint: checkpoint, Artifact: artifact, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(artifacts[artifact])), PublishedAt: "2026-08-25T10:00:00Z"}
		payload, _ := json.Marshal(u)
		return Manifest{Schema: u.Schema, Product: u.Product, Channel: u.Channel, Version: u.Version, MinimumVersion: u.MinimumVersion, MaximumVersion: u.MaximumVersion, Checkpoint: u.Checkpoint, Artifact: u.Artifact, SHA256: u.SHA256, Size: u.Size, PublishedAt: u.PublishedAt, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, payload))}
	}
	first := sign("v1.5.0.0", "v1.0.0.0", "v1.4.99.99", "/checkpoint.tar", true)
	second := sign("v2.0.0.0", "v1.5.0.0", "", "/target.tar", true)
	planJSON, _ := json.Marshal(UpgradePlan{Schema: 1, Product: "helenatrix", Channel: "stable", CurrentVersion: "v1.0.0.0", TargetVersion: "v2.0.0.0", Updates: []Manifest{first, second}})
	const token = "12345678901234567890123456789012"
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+token {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		if request.URL.Path == "/manifest.json" {
			if request.URL.Query().Get("current_version") != "v1.0.0.0" {
				t.Errorf("missing current version query")
			}
			_, _ = writer.Write(planJSON)
			return
		}
		if artifact, ok := artifacts[request.URL.Path]; ok {
			_, _ = writer.Write(artifact)
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()
	checker, err := NewSecure(Options{CurrentVersion: "v1.0.0.0", ManifestURL: server.URL + "/manifest.json", Channel: "stable", Token: token, PublicKey: base64.StdEncoding.EncodeToString(publicKey), StagingDir: t.TempDir(), Client: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	result, err := checker.Check(context.Background())
	if err != nil || len(result.UpgradePath) != 2 || result.UpgradePath[0] != "v1.5.0.0" {
		t.Fatalf("unexpected plan result: %+v err=%v", result, err)
	}
	staged, err := checker.Stage(context.Background())
	if err != nil || len(staged.Steps) != 2 {
		t.Fatalf("unexpected stage result: %+v err=%v", staged, err)
	}
	if err := os.Remove(filepath.Join(checker.stagingDir, staged.Steps[1].Filename)); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.RequestInstall(context.Background()); err == nil {
		t.Fatal("incomplete staged update path was accepted")
	}
	staged, err = checker.Stage(context.Background())
	if err != nil || len(staged.Steps) != 2 {
		t.Fatalf("could not restage complete path: %+v err=%v", staged, err)
	}
	install, err := checker.RequestInstall(context.Background())
	if err != nil || install.CurrentVersion != "v1.0.0.0" || len(install.Steps) != 2 || install.Version != "v2.0.0.0" || install.Steps[0].FromVersion != "v1.0.0.0" || install.Steps[1].FromVersion != "v1.5.0.0" {
		t.Fatalf("unexpected install request: %+v err=%v", install, err)
	}
}

func TestNewRejectsInsecureManifestURL(t *testing.T) {
	if _, err := NewSecure(Options{CurrentVersion: "v0.1.0.0", ManifestURL: "http://updates.example.invalid/manifest.json", Channel: "stable", Token: "12345678901234567890123456789012", PublicKey: base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize))}); err == nil {
		t.Fatal("expected insecure URL to be rejected")
	}
}
