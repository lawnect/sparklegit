package config

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cacheKeyPrefix        = ".sgk_"
	cacheDirName          = "cache"
	cacheMagic            = "SGC1"
	cacheKeySize          = 32
	maxCachedCommitChecks = 2000
)

// RepoCache stores cached remote GitHub metadata for a single repository.
// Using json.RawMessage for Issues and PRs avoids circular imports with internal/github.
type RepoCache struct {
	Visibility   string            `json:"visibility,omitempty"` // "public", "private", "remote", "local"
	CommitChecks map[string]string `json:"commit_checks,omitempty"`
	Issues       json.RawMessage   `json:"issues,omitempty"`
	IssuesState  string            `json:"issues_state,omitempty"`
	PRs          json.RawMessage   `json:"prs,omitempty"`
	PRsState     string            `json:"prs_state,omitempty"`
	AIChats      json.RawMessage   `json:"ai_chats,omitempty"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// CacheStore manages AES-256-GCM encrypted per-repository cache files on disk.
type CacheStore struct {
	mu  sync.Mutex
	dir string
}

// NewCacheStore returns a CacheStore storing its key and cache directory under dir.
// If dir is empty, ConfigDir() is used.
func NewCacheStore(dir string) *CacheStore {
	return &CacheStore{dir: strings.TrimSpace(dir)}
}

// LoadRepoCache loads and decrypts the cached data for repoKey.
// Returns (nil, nil) on a cache miss or if the file/key is corrupted or fails authentication.
func (s *CacheStore) LoadRepoCache(repoKey string) (*RepoCache, error) {
	if strings.TrimSpace(repoKey) == "" {
		return nil, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.loadLocked(repoKey)
}

// SaveRepoCache encrypts and atomically writes rc for repoKey, capping CommitChecks
// to keep on-disk cache size bounded.
func (s *CacheStore) SaveRepoCache(repoKey string, rc *RepoCache) error {
	if rc == nil {
		return errors.New("repo cache is nil")
	}
	if strings.TrimSpace(repoKey) == "" {
		return errors.New("repo key is empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.saveLocked(repoKey, rc)
}

// UpdateRepoCache atomically loads (or initializes) the cache for repoKey, runs fn,
// updates UpdatedAt, and writes the result back to disk while holding the store lock.
func (s *CacheStore) UpdateRepoCache(repoKey string, fn func(*RepoCache)) error {
	if fn == nil {
		return errors.New("update callback is nil")
	}
	if strings.TrimSpace(repoKey) == "" {
		return errors.New("repo key is empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rc, err := s.loadLocked(repoKey)
	if err != nil {
		return err
	}
	if rc == nil {
		rc = &RepoCache{}
	}

	fn(rc)
	rc.UpdatedAt = time.Now().UTC()

	return s.saveLocked(repoKey, rc)
}

// ClearAll removes the entire encrypted cache directory under the store's config directory.
func (s *CacheStore) ClearAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	base, err := s.baseDir()
	if err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(base, cacheDirName))
}

func (s *CacheStore) baseDir() (string, error) {
	if s != nil && s.dir != "" {
		return s.dir, nil
	}
	return ConfigDir()
}

func (s *CacheStore) loadLocked(repoKey string) (*RepoCache, error) {
	base, err := s.baseDir()
	if err != nil {
		return nil, err
	}

	rawKey, err := readCacheKey(filepath.Join(base, cacheKeyFilename(base)))
	if err != nil || len(rawKey) != cacheKeySize {
		return nil, nil
	}
	key := deriveAESKey(rawKey, machineSalt(base))

	raw, err := os.ReadFile(repoCachePath(base, repoKey))
	if err != nil {
		return nil, nil
	}

	plaintext, ok := decryptCachePayload(key, raw)
	if !ok {
		return nil, nil
	}

	var rc RepoCache
	if err := json.Unmarshal(plaintext, &rc); err != nil {
		return nil, nil
	}
	return &rc, nil
}

func (s *CacheStore) saveLocked(repoKey string, rc *RepoCache) error {
	base, err := s.baseDir()
	if err != nil {
		return err
	}

	if err := ensureSecureDir(base); err != nil {
		return err
	}
	cacheDir := filepath.Join(base, cacheDirName)
	if err := ensureSecureDir(cacheDir); err != nil {
		return err
	}

	rawKey, err := ensureCacheKey(filepath.Join(base, cacheKeyFilename(base)))
	if err != nil {
		return err
	}
	key := deriveAESKey(rawKey, machineSalt(base))

	payload := RepoCache{
		Visibility:   rc.Visibility,
		CommitChecks: capCommitChecks(rc.CommitChecks, maxCachedCommitChecks),
		Issues:       bytes.Clone(rc.Issues),
		IssuesState:  rc.IssuesState,
		PRs:          bytes.Clone(rc.PRs),
		PRsState:     rc.PRsState,
		AIChats:      bytes.Clone(rc.AIChats),
		UpdatedAt:    rc.UpdatedAt,
	}
	if payload.UpdatedAt.IsZero() {
		payload.UpdatedAt = time.Now().UTC()
	}

	plaintext, err := json.Marshal(&payload)
	if err != nil {
		return fmt.Errorf("marshal repo cache: %w", err)
	}

	encrypted, err := encryptCachePayload(key, plaintext)
	if err != nil {
		return err
	}

	return writeFileAtomic(repoCachePath(base, repoKey), encrypted, 0o600)
}

func repoCachePath(baseDir, repoKey string) string {
	sum := sha256.Sum256([]byte(repoKey))
	return filepath.Join(baseDir, cacheDirName, hex.EncodeToString(sum[:])+".enc")
}

func machineSalt(baseDir string) []byte {
	hostname, _ := os.Hostname()
	uid := strconv.Itoa(os.Getuid())
	cleanDir := filepath.Clean(baseDir)
	return []byte("sparklegit-machine-key:" + hostname + ":" + uid + ":" + cleanDir)
}

func cacheKeyFilename(baseDir string) string {
	sum := sha256.Sum256(machineSalt(baseDir))
	return cacheKeyPrefix + hex.EncodeToString(sum[:])[:12]
}

func deriveAESKey(rawKey, salt []byte) []byte {
	h := sha256.New()
	h.Write(rawKey)
	h.Write(salt)
	return h.Sum(nil)
}

func ensureSecureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("chmod directory %s: %w", dir, err)
	}
	return nil
}

func readCacheKey(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) != cacheKeySize {
		return nil, errors.New("invalid cache key length")
	}
	return data, nil
}

func ensureCacheKey(path string) ([]byte, error) {
	if key, err := readCacheKey(path); err == nil {
		if info, statErr := os.Stat(path); statErr == nil && info.Mode().Perm() != 0o600 {
			if chmodErr := os.Chmod(path, 0o600); chmodErr != nil {
				return nil, fmt.Errorf("chmod cache key: %w", chmodErr)
			}
		}
		return key, nil
	}

	key := make([]byte, cacheKeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("generate cache key: %w", err)
	}
	if err := writeFileAtomic(path, key, 0o600); err != nil {
		return nil, fmt.Errorf("write cache key: %w", err)
	}
	return key, nil
}

func encryptCachePayload(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}

	out := make([]byte, 0, len(cacheMagic)+len(nonce)+len(plaintext)+gcm.Overhead())
	out = append(out, cacheMagic...)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plaintext, nil)
	return out, nil
}

func decryptCachePayload(key, raw []byte) ([]byte, bool) {
	if len(raw) < len(cacheMagic) || string(raw[:len(cacheMagic)]) != cacheMagic {
		return nil, false
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, false
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, false
	}

	rest := raw[len(cacheMagic):]
	nonceSize := gcm.NonceSize()
	if len(rest) < nonceSize+gcm.Overhead() {
		return nil, false
	}

	nonce := rest[:nonceSize]
	ciphertext := rest[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, false
	}
	return plaintext, true
}

func capCommitChecks(checks map[string]string, limit int) map[string]string {
	if len(checks) == 0 {
		return nil
	}
	if len(checks) <= limit {
		cloned := make(map[string]string, len(checks))
		for k, v := range checks {
			cloned[k] = v
		}
		return cloned
	}

	keys := make([]string, 0, len(checks))
	for k := range checks {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	cloned := make(map[string]string, limit)
	for _, k := range keys[:limit] {
		cloned[k] = checks[k]
	}
	return cloned
}

func writeFileAtomic(targetPath string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(targetPath)
	tmpFile, err := os.CreateTemp(dir, ".cache-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmpFile.Chmod(perm); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("replace file %s: %w", targetPath, err)
	}
	cleanup = false
	return nil
}
