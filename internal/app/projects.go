package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
)

// Directory names may contain internal project or customer information.
// Only publish an explicit alias or an opaque, device-specific label.
func (s *State) Project(dir, client string) string {
	path := filepath.Clean(dir)
	if alias := s.Projects[path]; alias != "" {
		return alias
	}
	mac := hmac.New(sha256.New, s.Key.Seed())
	mac.Write([]byte("lana2a/project/v1\x00" + path))
	return client + "-" + hex.EncodeToString(mac.Sum(nil)[:5])
}
func (s *State) SetProject(dir, alias string) error {
	if !ValidLabel(alias) {
		return errors.New("invalid project alias")
	}
	path := filepath.Clean(dir)
	for d, name := range s.Projects {
		if d != path && strings.EqualFold(alias, name) {
			return errors.New("project alias already assigned")
		}
	}
	if s.Projects == nil {
		s.Projects = map[string]string{}
	}
	s.Projects[path] = alias
	return nil
}
