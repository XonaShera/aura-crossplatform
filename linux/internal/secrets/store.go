package secrets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// GlobalKey is the store key used for app-wide secrets that are not tied to a
// specific server.
const GlobalKey = "_app"

type Secret struct {
	Password             string            `json:"password,omitempty"`
	APIKey               string            `json:"api_key,omitempty"`
	Headers              map[string]string `json:"headers,omitempty"`
	LastfmAPIKey         string            `json:"lastfm_api_key,omitempty"`
	GeminiAPIKey         string            `json:"gemini_api_key,omitempty"`
	SlskdPassword        string            `json:"slskd_password,omitempty"`
	LyricsServerPassword string            `json:"lyrics_server_password,omitempty"`
}

type Store interface {
	Get(serverID string) Secret
	Set(serverID string, secret Secret) error
	Delete(serverID string) error
}

type FileStore struct {
	path string
	mu   sync.Mutex
	data map[string]Secret
}

func OpenFile(path string) (*FileStore, error) {
	s := &FileStore{path: path, data: map[string]Secret{}}
	raw, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, err
		}
		if s.data == nil {
			s.data = map[string]Secret{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

func (s *FileStore) Get(serverID string) Secret {
	s.mu.Lock()
	defer s.mu.Unlock()
	sec := s.data[serverID]
	if sec.Headers != nil {
		h := make(map[string]string, len(sec.Headers))
		for k, v := range sec.Headers {
			h[k] = v
		}
		sec.Headers = h
	}
	return sec
}

func (s *FileStore) Set(serverID string, secret Secret) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[serverID] = secret
	return s.saveLocked()
}

func (s *FileStore) Delete(serverID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, serverID)
	return s.saveLocked()
}

func (s *FileStore) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".secrets-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}
