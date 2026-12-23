package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"

	"mission-control/internal/dashboard"
)

const localConfigFile = "config.json"
const localBinaryFile = "mission-control"
const localSnapshotFile = "snapshot.json"
const localPreviousFile = "snapshot.previous.json"
const maxLocalBinaryBytes = 128 << 20

func defaultLocalState() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "state", "mission-control")
}

type localConfig struct {
	Version              int      `json:"version"`
	Revision             string   `json:"revision"`
	Modified             bool     `json:"modified"`
	BinarySHA256         string   `json:"binary_sha256"`
	Addr                 string   `json:"addr"`
	ProxyAuthorities     []string `json:"proxy_authorities"`
	SystemMetrics        bool     `json:"system_metrics"`
	KnowledgeUsagePath   string   `json:"knowledge_usage_path,omitempty"`
	DeliveryEvidencePath string   `json:"delivery_evidence_path,omitempty"`
	GeltHealthPath       string   `json:"gelt_health_path,omitempty"`
}

func localRevision() (string, bool) {
	revision, modified := "unknown", false
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				revision = setting.Value
			}
			if setting.Key == "vcs.modified" {
				modified = setting.Value == "true"
			}
		}
	}
	return revision, modified
}

func validateLocalConfig(c localConfig) error {
	if !configuredDeliveryEvidencePathValid(c.DeliveryEvidencePath) {
		return fmt.Errorf("invalid delivery evidence input configuration")
	}
	if !configuredGeltHealthPathValid(c.GeltHealthPath) {
		return fmt.Errorf("invalid Gelt health input configuration")
	}
	if c.Version != 1 {
		return fmt.Errorf("unsupported local config version")
	}
	decoded, err := hex.DecodeString(c.BinarySHA256)
	if err != nil || len(decoded) != sha256.Size {
		return fmt.Errorf("invalid binary pin")
	}
	if c.Revision != "unknown" {
		if b, err := hex.DecodeString(c.Revision); err != nil || len(b) != 20 {
			return fmt.Errorf("invalid source revision")
		}
	}
	if err := requireLoopback(c.Addr); err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(c.Addr)
	if err != nil || !validPort(port) {
		return fmt.Errorf("local deployment requires a fixed loopback port")
	}
	if !configuredKnowledgePathValid(c.KnowledgeUsagePath) {
		return fmt.Errorf("invalid configured knowledge usage input path")
	}
	var flags proxyAuthorityFlags
	for _, authority := range c.ProxyAuthorities {
		if err := flags.Set(authority); err != nil {
			return err
		}
	}
	return nil
}

func requirePrivateDir(root string) error {
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 || !privateOwner(info) {
		return fmt.Errorf("state directory must be an owner-held real private directory (0700)")
	}
	return nil
}

func readPrivate(path string, limit int64) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Mode().Perm()&0o077 != 0 || !privateOwner(before) {
		return nil, fmt.Errorf("state file must be an owner-held private regular file")
	}
	f, err := openPrivateFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || !privateOwner(info) {
		return nil, fmt.Errorf("state file must be an owner-held private regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds size limit")
	}
	return data, nil
}

func readRegular(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds size limit")
	}
	return data, nil
}

func syncDirectory(root string) error {
	d, err := os.Open(root)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// atomicWrite syncs a private staged file then renames it into place on the
// same filesystem; readers observe complete old or complete new bytes.
func atomicWrite(root, name string, data []byte, mode os.FileMode) error {
	temp, err := os.CreateTemp(root, ".stage-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err := temp.Chmod(mode); err != nil {
		return err
	}
	if _, err := temp.Write(data); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), filepath.Join(root, name)); err != nil {
		return err
	}
	return syncDirectory(root)
}

func snapshotBytes(path string) ([]byte, error) {
	// ReadSnapshot checks the file type and the existing strict snapshot schema.
	snapshot, err := dashboard.ReadSnapshot(path, maxSnapshotBytes)
	if err != nil {
		return nil, fmt.Errorf("candidate snapshot failed validation: %w", err)
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if len(data) > maxSnapshotBytes {
		return nil, fmt.Errorf("normalized snapshot exceeds size limit")
	}
	return data, nil
}

func readManagedSnapshot(root, name string) ([]byte, error) {
	if err := requirePrivateDir(root); err != nil {
		return nil, err
	}
	data, err := readPrivate(filepath.Join(root, name), maxSnapshotBytes)
	if err != nil {
		return nil, err
	}
	if _, err := dashboard.DecodeSnapshot(data); err != nil {
		return nil, fmt.Errorf("managed snapshot is invalid")
	}
	return data, nil
}

func managedSnapshotLoader(root string) func() (dashboard.Snapshot, error) {
	return func() (dashboard.Snapshot, error) {
		data, err := readManagedSnapshot(root, localSnapshotFile)
		if err != nil {
			return dashboard.Snapshot{}, err
		}
		return dashboard.DecodeSnapshot(data)
	}
}

func loadLocalConfig(root string) (localConfig, error) {
	if err := requirePrivateDir(root); err != nil {
		return localConfig{}, err
	}
	data, err := readPrivate(filepath.Join(root, localConfigFile), 16<<10)
	if err != nil {
		return localConfig{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var cfg localConfig
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("invalid local config")
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return cfg, fmt.Errorf("invalid trailing local config data")
	}
	return cfg, validateLocalConfig(cfg)
}

func verifyLocalBinary(root string, cfg localConfig) error {
	data, err := readPrivate(filepath.Join(root, localBinaryFile), maxLocalBinaryBytes)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(data)
	if hex.EncodeToString(hash[:]) != cfg.BinarySHA256 {
		return fmt.Errorf("pinned binary checksum mismatch")
	}
	return nil
}

func initializeLocal(root, input, executable string, cfg localConfig) error {
	// Validate the input and binary before creating the lasting state directory.
	data, err := snapshotBytes(input)
	if err != nil {
		return err
	}
	binary, err := readRegular(executable, maxLocalBinaryBytes)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(binary)
	cfg.BinarySHA256 = hex.EncodeToString(hash[:])
	if err := validateLocalConfig(cfg); err != nil {
		return err
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		return fmt.Errorf("state directory already exists or cannot be inspected")
	}
	parent := filepath.Dir(root)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".mission-control-init-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	config, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicWrite(stage, localBinaryFile, binary, 0o700); err != nil {
		return err
	}
	if err := atomicWrite(stage, localSnapshotFile, data, 0o600); err != nil {
		return err
	}
	if err := atomicWrite(stage, localConfigFile, append(config, '\n'), 0o600); err != nil {
		return err
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		return fmt.Errorf("state directory already exists or cannot be inspected")
	}
	if err := os.Rename(stage, root); err != nil {
		return err
	}
	return syncDirectory(parent)
}

// replaceSnapshot preserves a complete validated prior version before
// atomically installing a new version. Validation failures change neither.
func replaceSnapshot(root string, replacement []byte) error {
	if len(replacement) > maxSnapshotBytes {
		return fmt.Errorf("replacement exceeds size limit")
	}
	if _, err := dashboard.DecodeSnapshot(replacement); err != nil {
		return err
	}
	current, err := readManagedSnapshot(root, localSnapshotFile)
	if err != nil {
		return fmt.Errorf("active snapshot invalid; run local rollback before replacing")
	}
	if bytes.Equal(current, replacement) {
		return nil
	}
	if err := atomicWrite(root, localPreviousFile, current, 0o600); err != nil {
		return err
	}
	return atomicWrite(root, localSnapshotFile, replacement, 0o600)
}

func rollbackSnapshot(root string) error {
	previous, err := readManagedSnapshot(root, localPreviousFile)
	if err != nil {
		return fmt.Errorf("no valid previous snapshot available")
	}
	current, err := readManagedSnapshot(root, localSnapshotFile)
	if err != nil {
		return atomicWrite(root, localSnapshotFile, previous, 0o600)
	}
	if bytes.Equal(current, previous) {
		return nil
	}
	// Restore the previous snapshot first; a crash may discard the newer
	// candidate, but cannot leave either path containing unvalidated bytes.
	if err := atomicWrite(root, localSnapshotFile, previous, 0o600); err != nil {
		return err
	}
	return atomicWrite(root, localPreviousFile, current, 0o600)
}
