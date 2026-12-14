package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCacheStoreRoundTripAndNoPlaintextLeak(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sparklegit")
	store := NewCacheStore(dir)

	const repoKey = "owner/secret-private-repo"

	keyName := cacheKeyFilename(dir)
	keyPath := filepath.Join(dir, keyName)
	if !strings.HasPrefix(keyName, ".sgk_") || len(keyName) != len(".sgk_")+12 {
		t.Fatalf("unexpected key filename %q", keyName)
	}

	// Cache miss before any write should return (nil, nil) and not create key files.
	got, err := store.LoadRepoCache(repoKey)
	if err != nil {
		t.Fatalf("LoadRepoCache(miss) unexpected error: %v", err)
	}
	if got != nil {
		t.Fatalf("LoadRepoCache(miss) = %+v, want nil", got)
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s not to exist on read miss, stat err = %v", keyName, err)
	}

	want := &RepoCache{
		Visibility: "private",
		CommitChecks: map[string]string{
			"abc1234": "success",
			"def5678": "failure",
		},
		Issues:      json.RawMessage(`[{"number":42,"title":"secret-private-issue-title"}]`),
		IssuesState: "open",
		PRs:         json.RawMessage(`[{"number":7,"title":"secret-private-pr-title"}]`),
		PRsState:    "open",
		AIChats:     json.RawMessage(`[{"id":"chat-1","title":"secret-chat"}]`),
		UpdatedAt:   time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC),
	}

	if err := store.SaveRepoCache(repoKey, want); err != nil {
		t.Fatalf("SaveRepoCache() error: %v", err)
	}

	// Verify on-disk file has magic header and no plaintext secrets.
	encPath := repoCachePath(dir, repoKey)
	raw, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatalf("ReadFile(%s) error: %v", encPath, err)
	}
	if !bytes.HasPrefix(raw, []byte(cacheMagic)) {
		t.Fatalf("encrypted cache missing %q prefix", cacheMagic)
	}
	for _, secret := range []string{
		"secret-private-issue-title",
		"secret-private-pr-title",
		"abc1234",
		"private",
	} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("encrypted cache leaked plaintext %q", secret)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, ".cache.key")); !os.IsNotExist(err) {
		t.Fatalf("legacy predictable .cache.key must not be created, stat err = %v", err)
	}

	// Verify strict permissions on unix platforms.
	if runtime.GOOS != "windows" {
		for _, p := range []string{keyPath, encPath} {
			info, err := os.Stat(p)
			if err != nil {
				t.Fatalf("Stat(%s) error: %v", p, err)
			}
			if perm := info.Mode().Perm(); perm != 0o600 {
				t.Fatalf("%s perm = %#o, want 0600", p, perm)
			}
		}
		for _, d := range []string{dir, filepath.Join(dir, cacheDirName)} {
			info, err := os.Stat(d)
			if err != nil {
				t.Fatalf("Stat(%s) error: %v", d, err)
			}
			if perm := info.Mode().Perm(); perm != 0o700 {
				t.Fatalf("%s perm = %#o, want 0700", d, perm)
			}
		}
	}

	// Decrypt and verify round-trip fields.
	got, err = store.LoadRepoCache(repoKey)
	if err != nil {
		t.Fatalf("LoadRepoCache() error: %v", err)
	}
	if got == nil {
		t.Fatal("LoadRepoCache() returned nil")
	}
	if got.Visibility != want.Visibility {
		t.Fatalf("Visibility = %q, want %q", got.Visibility, want.Visibility)
	}
	if got.IssuesState != want.IssuesState || got.PRsState != want.PRsState {
		t.Fatalf("states = (%q, %q), want (%q, %q)", got.IssuesState, got.PRsState, want.IssuesState, want.PRsState)
	}
	if len(got.CommitChecks) != len(want.CommitChecks) || got.CommitChecks["abc1234"] != "success" || got.CommitChecks["def5678"] != "failure" {
		t.Fatalf("CommitChecks = %+v, want %+v", got.CommitChecks, want.CommitChecks)
	}
	if !bytes.Equal(got.Issues, want.Issues) {
		t.Fatalf("Issues = %s, want %s", got.Issues, want.Issues)
	}
	if !bytes.Equal(got.PRs, want.PRs) {
		t.Fatalf("PRs = %s, want %s", got.PRs, want.PRs)
	}
	if !got.UpdatedAt.Equal(want.UpdatedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", got.UpdatedAt, want.UpdatedAt)
	}
}

func TestCacheStoreCorruptAndTamperedGracefulFallback(t *testing.T) {
	dir := t.TempDir()
	store := NewCacheStore(dir)
	const repoKey = "owner/repo"

	if err := store.SaveRepoCache(repoKey, &RepoCache{Visibility: "public"}); err != nil {
		t.Fatalf("SaveRepoCache() error: %v", err)
	}
	encPath := repoCachePath(dir, repoKey)

	// 1. Flip a byte in ciphertext -> authentication failure -> (nil, nil)
	raw, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)-1] ^= 0xff
	if err := os.WriteFile(encPath, tampered, 0o600); err != nil {
		t.Fatalf("WriteFile(tampered) error: %v", err)
	}
	got, err := store.LoadRepoCache(repoKey)
	if err != nil || got != nil {
		t.Fatalf("LoadRepoCache(tampered) = (%+v, %v), want (nil, nil)", got, err)
	}

	// 2. Wrong magic header -> (nil, nil)
	badMagic := append([]byte(nil), raw...)
	copy(badMagic[:4], "OLD0")
	if err := os.WriteFile(encPath, badMagic, 0o600); err != nil {
		t.Fatalf("WriteFile(badMagic) error: %v", err)
	}
	got, err = store.LoadRepoCache(repoKey)
	if err != nil || got != nil {
		t.Fatalf("LoadRepoCache(badMagic) = (%+v, %v), want (nil, nil)", got, err)
	}

	// 3. Truncated bytes -> (nil, nil)
	if err := os.WriteFile(encPath, []byte("SGC1short"), 0o600); err != nil {
		t.Fatalf("WriteFile(truncated) error: %v", err)
	}
	got, err = store.LoadRepoCache(repoKey)
	if err != nil || got != nil {
		t.Fatalf("LoadRepoCache(truncated) = (%+v, %v), want (nil, nil)", got, err)
	}

	// 4. Corrupted key file -> (nil, nil), and UpdateRepoCache regenerates key cleanly.
	if err := os.WriteFile(encPath, raw, 0o600); err != nil {
		t.Fatalf("WriteFile(restore) error: %v", err)
	}
	keyPath := filepath.Join(dir, cacheKeyFilename(dir))
	if err := os.WriteFile(keyPath, []byte("short-key"), 0o600); err != nil {
		t.Fatalf("WriteFile(badKey) error: %v", err)
	}
	got, err = store.LoadRepoCache(repoKey)
	if err != nil || got != nil {
		t.Fatalf("LoadRepoCache(badKey) = (%+v, %v), want (nil, nil)", got, err)
	}
	if err := store.UpdateRepoCache(repoKey, func(rc *RepoCache) {
		rc.Visibility = "private"
	}); err != nil {
		t.Fatalf("UpdateRepoCache() recovery error: %v", err)
	}
	got, err = store.LoadRepoCache(repoKey)
	if err != nil || got == nil || got.Visibility != "private" {
		t.Fatalf("LoadRepoCache() after recovery = (%+v, %v), want visibility=private", got, err)
	}
}

func TestCacheStoreCapsCommitChecksAndClearsAll(t *testing.T) {
	dir := t.TempDir()
	store := NewCacheStore(dir)
	const repoKey = "owner/large-repo"

	checks := make(map[string]string, maxCachedCommitChecks+250)
	for i := 0; i < maxCachedCommitChecks+250; i++ {
		checks[fmt.Sprintf("sha-%05d", i)] = "success"
	}

	if err := store.SaveRepoCache(repoKey, &RepoCache{CommitChecks: checks}); err != nil {
		t.Fatalf("SaveRepoCache() error: %v", err)
	}

	got, err := store.LoadRepoCache(repoKey)
	if err != nil {
		t.Fatalf("LoadRepoCache() error: %v", err)
	}
	if got == nil {
		t.Fatal("LoadRepoCache() returned nil")
	}
	if len(got.CommitChecks) != maxCachedCommitChecks {
		t.Fatalf("len(CommitChecks) = %d, want %d", len(got.CommitChecks), maxCachedCommitChecks)
	}

	if err := store.ClearAll(); err != nil {
		t.Fatalf("ClearAll() error: %v", err)
	}
	got, err = store.LoadRepoCache(repoKey)
	if err != nil || got != nil {
		t.Fatalf("LoadRepoCache() after ClearAll = (%+v, %v), want (nil, nil)", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, cacheDirName)); !os.IsNotExist(err) {
		t.Fatalf("expected cache dir removed after ClearAll, stat err = %v", err)
	}
}

func TestCacheStoreConcurrentUpdateRepoCache(t *testing.T) {
	dir := t.TempDir()
	store := NewCacheStore(dir)
	const repoKey = "owner/concurrent-repo"

	var wg sync.WaitGroup
	errs := make(chan error, 4+20)

	// Concurrent updates touching distinct fields + shared CommitChecks map.
	wg.Add(4)
	go func() {
		defer wg.Done()
		errs <- store.UpdateRepoCache(repoKey, func(rc *RepoCache) {
			rc.Visibility = "private"
		})
	}()
	go func() {
		defer wg.Done()
		errs <- store.UpdateRepoCache(repoKey, func(rc *RepoCache) {
			rc.Issues = json.RawMessage(`[{"number":1}]`)
			rc.IssuesState = "open"
		})
	}()
	go func() {
		defer wg.Done()
		errs <- store.UpdateRepoCache(repoKey, func(rc *RepoCache) {
			rc.PRs = json.RawMessage(`[{"number":2}]`)
			rc.PRsState = "closed"
		})
	}()
	go func() {
		defer wg.Done()
		errs <- store.UpdateRepoCache(repoKey, func(rc *RepoCache) {
			if rc.CommitChecks == nil {
				rc.CommitChecks = make(map[string]string)
			}
			rc.CommitChecks["base"] = "success"
		})
	}()

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs <- store.UpdateRepoCache(repoKey, func(rc *RepoCache) {
				if rc.CommitChecks == nil {
					rc.CommitChecks = make(map[string]string)
				}
				rc.CommitChecks[fmt.Sprintf("commit-%02d", idx)] = "pending"
			})
		}(i)
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent UpdateRepoCache() error: %v", err)
		}
	}

	got, err := store.LoadRepoCache(repoKey)
	if err != nil {
		t.Fatalf("LoadRepoCache() error: %v", err)
	}
	if got == nil {
		t.Fatal("LoadRepoCache() returned nil")
	}
	if got.Visibility != "private" {
		t.Fatalf("Visibility = %q, want private", got.Visibility)
	}
	if string(got.Issues) != `[{"number":1}]` || got.IssuesState != "open" {
		t.Fatalf("Issues = (%s, %q), want ([{\"number\":1}], open)", got.Issues, got.IssuesState)
	}
	if string(got.PRs) != `[{"number":2}]` || got.PRsState != "closed" {
		t.Fatalf("PRs = (%s, %q), want ([{\"number\":2}], closed)", got.PRs, got.PRsState)
	}
	if len(got.CommitChecks) != 21 {
		t.Fatalf("len(CommitChecks) = %d, want 21", len(got.CommitChecks))
	}
	if got.UpdatedAt.IsZero() {
		t.Fatal("expected UpdatedAt to be populated")
	}
}

func TestCacheStoreUsesConfigDirByDefault(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	store := NewCacheStore("")
	if err := store.SaveRepoCache("owner/default-dir", &RepoCache{Visibility: "public"}); err != nil {
		t.Fatalf("SaveRepoCache() error: %v", err)
	}

	expectedDir := filepath.Join(xdg, appDirName)
	expectedKey := filepath.Join(expectedDir, cacheKeyFilename(expectedDir))
	if _, err := os.Stat(expectedKey); err != nil {
		t.Fatalf("expected key at %s: %v", expectedKey, err)
	}
	if _, err := os.Stat(filepath.Join(expectedDir, ".cache.key")); !os.IsNotExist(err) {
		t.Fatalf("expected no .cache.key at %s, stat err = %v", expectedDir, err)
	}
}

func TestCacheStoreKeyBoundToMachineAndDir(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "cfg1")
	dir2 := filepath.Join(t.TempDir(), "cfg2")
	const repoKey = "owner/bound-repo"

	store1 := NewCacheStore(dir1)
	if err := store1.SaveRepoCache(repoKey, &RepoCache{Visibility: "private"}); err != nil {
		t.Fatalf("SaveRepoCache() error: %v", err)
	}

	// Copy the raw key bytes and encrypted file into dir2 under dir2's derived key filename.
	// Decryption must still fail gracefully because the AES key is bound to machineSalt(dir).
	rawKey, err := os.ReadFile(filepath.Join(dir1, cacheKeyFilename(dir1)))
	if err != nil {
		t.Fatalf("ReadFile(key1) error: %v", err)
	}
	rawEnc, err := os.ReadFile(repoCachePath(dir1, repoKey))
	if err != nil {
		t.Fatalf("ReadFile(enc1) error: %v", err)
	}

	if err := os.MkdirAll(filepath.Join(dir2, cacheDirName), 0o700); err != nil {
		t.Fatalf("MkdirAll(dir2) error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir2, cacheKeyFilename(dir2)), rawKey, 0o600); err != nil {
		t.Fatalf("WriteFile(key2) error: %v", err)
	}
	if err := os.WriteFile(repoCachePath(dir2, repoKey), rawEnc, 0o600); err != nil {
		t.Fatalf("WriteFile(enc2) error: %v", err)
	}

	store2 := NewCacheStore(dir2)
	got, err := store2.LoadRepoCache(repoKey)
	if err != nil || got != nil {
		t.Fatalf("LoadRepoCache(cross-dir) = (%+v, %v), want (nil, nil)", got, err)
	}
}
