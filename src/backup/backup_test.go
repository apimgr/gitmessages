package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/apimgr/gitmessages/src/paths"
)

func TestCreateVerifyAndRestore(t *testing.T) {
	root := backupTestDir(t)
	source := filepath.Join(root, "config")
	if err := os.MkdirAll(filepath.Join(source, "server.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "server.yml"), []byte("server:\n  port: 64000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "server.d", "web.yml"), []byte("web:\n  baseurl: /\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inputs, err := InputsFromPath(source, "config")
	if err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "backup.tar.gz")
	wantSnapshot := time.Date(2026, 11, 22, 2, 0, 0, 0, time.UTC)
	created, err := Create(context.Background(), CreateOptions{Destination: archivePath, Inputs: inputs, AppVersion: "1.2.3", SnapshotAt: wantSnapshot})
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if created.Type != "full" || created.SnapshotAt != wantSnapshot || created.Encrypted {
		t.Fatalf("Create() manifest = %#v", created)
	}
	verified, err := Verify(context.Background(), archivePath, "", DefaultRestoreLimits())
	if err != nil {
		t.Fatalf("Verify() error: %v", err)
	}
	if len(verified.Files) != 2 || verified.SHA256 == "" {
		t.Fatalf("Verify() manifest = %#v", verified)
	}
	entries := append([]FileEntry(nil), verified.Files...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		lines = append(lines, entry.SHA256+"  "+entry.Path)
	}
	expectedDigest := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	if verified.SHA256 != hex.EncodeToString(expectedDigest[:]) {
		t.Fatalf("manifest sha256 = %q, want hash of sorted file checksum lines", verified.SHA256)
	}
	manifestJSON, err := json.Marshal(verified)
	if err != nil {
		t.Fatal(err)
	}
	var manifestFields map[string]json.RawMessage
	if err := json.Unmarshal(manifestJSON, &manifestFields); err != nil {
		t.Fatal(err)
	}
	if _, ok := manifestFields["checksum"]; ok {
		t.Fatal("manifest contains the deprecated checksum field")
	}
	if _, ok := manifestFields["sha256"]; !ok {
		t.Fatal("manifest is missing its canonical sha256 field")
	}
	var fileEntries []map[string]json.RawMessage
	if err := json.Unmarshal(manifestFields["files"], &fileEntries); err != nil || len(fileEntries) == 0 {
		t.Fatalf("manifest files = %s, %v", manifestFields["files"], err)
	}
	var modifiedAt int64
	if err := json.Unmarshal(fileEntries[0]["mtime"], &modifiedAt); err != nil || modifiedAt <= 0 {
		t.Fatalf("manifest mtime = %s, %v; want Unix seconds", fileEntries[0]["mtime"], err)
	}
	destination := filepath.Join(root, "restored")
	if _, err := Restore(context.Background(), archivePath, "", destination, DefaultRestoreLimits()); err != nil {
		t.Fatalf("Restore() error: %v", err)
	}
	for path, want := range map[string]string{
		filepath.Join(destination, "config", "server.yml"):        "server:\n  port: 64000\n",
		filepath.Join(destination, "config", "server.d", "web.yml"): "web:\n  baseurl: /\n",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("restored %s = %q, %v; want %q", path, got, err, want)
		}
	}
}

func TestRestoreAllowsHighCompressionRatioWithinSizeLimits(t *testing.T) {
	root := backupTestDir(t)
	source := filepath.Join(root, "compressed.txt")
	if err := os.WriteFile(source, bytes.Repeat([]byte("a"), 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "backup.tar.gz")
	if _, err := Create(context.Background(), CreateOptions{Destination: archivePath, Inputs: []Input{{Path: source, ArchivePath: "compressed.txt"}}}); err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if _, err := Verify(context.Background(), archivePath, "", DefaultRestoreLimits()); err != nil {
		t.Fatalf("Verify() rejected an archive within size limits: %v", err)
	}
}

func TestEncryptedBackupRequiresPasswordAndRejectsWrongPassword(t *testing.T) {
	root := backupTestDir(t)
	source := filepath.Join(root, "server.yml")
	if err := os.WriteFile(source, []byte("private: value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "backup.tar.gz.enc")
	_, err := Create(context.Background(), CreateOptions{
		Destination: archivePath,
		Inputs:      []Input{{Path: source, ArchivePath: "server.yml"}},
		Password:    "correct horse battery staple",
		Compliance:  true,
	})
	if err != nil {
		t.Fatalf("Create() encrypted error: %v", err)
	}
	if _, err := Verify(context.Background(), archivePath, "", DefaultRestoreLimits()); err == nil || !strings.Contains(err.Error(), "requires a password") {
		t.Fatalf("Verify() without password error = %v", err)
	}
	if _, err := Verify(context.Background(), archivePath, "incorrect password value", DefaultRestoreLimits()); err == nil || !strings.Contains(err.Error(), "invalid backup password") {
		t.Fatalf("Verify() with wrong password error = %v", err)
	}
	verified, err := Verify(context.Background(), archivePath, "correct horse battery staple", DefaultRestoreLimits())
	if err != nil || !verified.Encrypted || verified.EncryptionMethod != "AES-256-GCM" {
		t.Fatalf("Verify() encrypted manifest = %#v, %v", verified, err)
	}
	header, err := ReadEncryptionHeader(archivePath)
	if err != nil {
		t.Fatalf("ReadEncryptionHeader() error: %v", err)
	}
	if header.KeyID == "" || header.BaseBackup != "" || !header.MatchesPassword("correct horse battery staple") || header.MatchesPassword("incorrect password value") {
		t.Fatalf("encrypted backup header = %#v; key id or password check failed", header)
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte(nil), archive...)
	tampered[33] ^= 0x01
	if err := os.WriteFile(archivePath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(context.Background(), archivePath, "correct horse battery staple", DefaultRestoreLimits()); err == nil || !strings.Contains(err.Error(), "invalid backup password") {
		t.Fatalf("Verify() accepted a modified authenticated header: %v", err)
	}
	tampered[21] = 0
	tampered[22] = 0
	tampered[23] = 0
	tampered[24] = 1
	if _, err := ParseEncryptionHeader(tampered); err == nil || !strings.Contains(err.Error(), "Argon2 parameters") {
		t.Fatalf("ParseEncryptionHeader() accepted invalid parameters: %v", err)
	}
}

func TestEncryptedIncrementalHeaderExposesBaseWithoutPassword(t *testing.T) {
	root := backupTestDir(t)
	baseSource := filepath.Join(root, "base.txt")
	if err := os.WriteFile(baseSource, []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	basePath := filepath.Join(root, "full-2026.tar.gz.enc")
	if _, err := Create(context.Background(), CreateOptions{Destination: basePath, Inputs: []Input{{Path: baseSource, ArchivePath: "base.txt"}}, Password: "correct horse battery staple"}); err != nil {
		t.Fatalf("create encrypted base: %v", err)
	}
	baseDigest, err := fileSHA256(basePath, DefaultRestoreLimits().MaxArchiveSize)
	if err != nil {
		t.Fatalf("hash encrypted base: %v", err)
	}
	source := filepath.Join(root, "increment.txt")
	if err := os.WriteFile(source, []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "daily.tar.gz.enc")
	if _, err := Create(context.Background(), CreateOptions{
		Destination: archivePath,
		Inputs:      []Input{{Path: source, ArchivePath: "increment.txt"}},
		Type:        "incremental",
		BaseBackup:  "full-2026.tar.gz.enc",
		BaseSHA256:  baseDigest,
		Password:    "correct horse battery staple",
	}); err != nil {
		t.Fatalf("Create() encrypted incremental error: %v", err)
	}
	header, err := ReadEncryptionHeader(archivePath)
	if err != nil {
		t.Fatalf("ReadEncryptionHeader() error: %v", err)
	}
	if header.BaseBackup != "full-2026.tar.gz.enc" || !header.MatchesPassword("correct horse battery staple") {
		t.Fatalf("encrypted incremental header = %#v", header)
	}
}

func TestParseEncryptionHeaderEnforcesResourceAndFilenameBounds(t *testing.T) {
	header := make([]byte, 55+255)
	copy(header, envelopeID)
	binary.BigEndian.PutUint32(header[21:25], 1024*1024)
	binary.BigEndian.PutUint32(header[25:29], 10)
	binary.BigEndian.PutUint32(header[29:33], 16)
	copy(header[45:53], "00112233")
	binary.BigEndian.PutUint16(header[53:55], 255)
	for index := 55; index < len(header); index++ {
		header[index] = 'a'
	}
	if _, err := ParseEncryptionHeader(header); err != nil {
		t.Fatalf("maximum permitted Argon2 settings and base filename were rejected: %v", err)
	}

	for name, mutate := range map[string]func([]byte){
		"memory ceiling":   func(data []byte) { binary.BigEndian.PutUint32(data[21:25], 1024*1024+1) },
		"parallel ceiling": func(data []byte) { binary.BigEndian.PutUint32(data[29:33], 17) },
		"filename length":  func(data []byte) { binary.BigEndian.PutUint16(data[53:55], 256) },
		"forward slash":    func(data []byte) { data[55] = '/' },
		"backslash":        func(data []byte) { data[55] = '\\' },
	} {
		data := append([]byte(nil), header...)
		mutate(data)
		if _, err := ParseEncryptionHeader(data); err == nil {
			t.Errorf("ParseEncryptionHeader accepted invalid %s", name)
		}
	}
	for _, name := range []string{strings.Repeat("a", 256), "../backup.tar.gz", `folder\backup.tar.gz`} {
		if _, err := encrypt([]byte("archive"), "correct horse battery staple", name); err == nil {
			t.Errorf("encrypt accepted invalid base filename %q", name)
		}
	}
}

func TestIncrementalBackupVerifiesBaseAndRestoresCumulativeState(t *testing.T) {
	root := backupTestDir(t)
	baseSource := filepath.Join(root, "base")
	if err := os.MkdirAll(baseSource, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{"keep.txt": "old\n", "delete.txt": "remove\n"} {
		if err := os.WriteFile(filepath.Join(baseSource, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	basePath := filepath.Join(root, "full.tar.gz")
	baseInputs, err := InputsFromPath(baseSource, "data")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(context.Background(), CreateOptions{Destination: basePath, Inputs: baseInputs}); err != nil {
		t.Fatal(err)
	}
	baseData, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatal(err)
	}
	baseSum := sha256.Sum256(baseData)
	changed := filepath.Join(root, "changed.txt")
	if err := os.WriteFile(changed, []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	incrementalPath := filepath.Join(root, "daily.tar.gz")
	_, err = Create(context.Background(), CreateOptions{
		Destination: incrementalPath,
		Inputs:      []Input{{Path: changed, ArchivePath: "data/keep.txt"}},
		Type:        "incremental",
		BaseBackup:  filepath.Base(basePath),
		BaseSHA256:  hex.EncodeToString(baseSum[:]),
		Deleted:     []string{"data/delete.txt"},
	})
	if err != nil {
		t.Fatalf("Create() incremental error: %v", err)
	}
	if _, err := Verify(context.Background(), incrementalPath, "", DefaultRestoreLimits()); err != nil {
		t.Fatalf("Verify() incremental error: %v", err)
	}
	destination := filepath.Join(root, "restored")
	if _, err := Restore(context.Background(), incrementalPath, "", destination, DefaultRestoreLimits()); err != nil {
		t.Fatalf("Restore() incremental error: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(destination, "data", "keep.txt")); err != nil || string(got) != "new\n" {
		t.Fatalf("restored changed file = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(destination, "data", "delete.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file remains after restore: %v", err)
	}
}

func TestRestoreRejectsExistingDestinationAndConfiguredLimits(t *testing.T) {
	root := backupTestDir(t)
	source := filepath.Join(root, "payload.txt")
	if err := os.WriteFile(source, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "backup.tar.gz")
	if _, err := Create(context.Background(), CreateOptions{Destination: archivePath, Inputs: []Input{{Path: source, ArchivePath: "payload.txt"}}}); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "exists")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(context.Background(), archivePath, "", destination, DefaultRestoreLimits()); err == nil {
		t.Fatal("Restore() accepted an existing destination")
	}
	limits := DefaultRestoreLimits()
	limits.MaxExpandedSize = 1
	if _, err := Verify(context.Background(), archivePath, "", limits); !errors.Is(err, ErrRestoreLimit) {
		t.Fatal("Verify() accepted an archive over the expanded-size limit")
	}
	limits = DefaultRestoreLimits()
	limits.MaxPathLength = 2
	if _, err := Verify(context.Background(), archivePath, "", limits); !errors.Is(err, ErrRestoreLimit) {
		t.Fatalf("Verify() path limit error = %v, want ERR_RESTORE_LIMIT", err)
	}
}

func TestDefaultRestoreLimitsMatchSpecification(t *testing.T) {
	limits := DefaultRestoreLimits()
	if limits.MaxArchiveSize != 20<<30 || limits.MaxExpandedSize != 50<<30 || limits.MaxFiles != 1000000 || limits.MaxPathLength != 4096 {
		t.Fatalf("DefaultRestoreLimits() = %+v, does not match AI.md", limits)
	}
}

func backupTestDir(t *testing.T) string {
	t.Helper()
	parent := filepath.Join(os.TempDir(), paths.OrgName)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	path, err := os.MkdirTemp(parent, paths.ProjectName+"-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(path) })
	return path
}
