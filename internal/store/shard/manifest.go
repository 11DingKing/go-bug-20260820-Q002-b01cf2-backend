package shard

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type ManifestStatus string

const (
	ManifestStatusActive    ManifestStatus = "active"
	ManifestStatusSealed    ManifestStatus = "sealed"
	ManifestStatusCorrupted ManifestStatus = "corrupted"
)

type ShardManifest struct {
	ShardID   string         `json:"shard_id"`
	DateKey   string         `json:"date_key"`
	StepCount int            `json:"step_count"`
	Checksum  string         `json:"checksum"`
	Status    ManifestStatus `json:"status"`
	FilePath  string         `json:"file_path"`
	CreatedAt time.Time      `json:"created_at"`
	SealedAt  *time.Time     `json:"sealed_at,omitempty"`
}

type ManifestStore struct {
	rootDir string
}

func NewManifestStore(rootDir string) *ManifestStore {
	return &ManifestStore{rootDir: rootDir}
}

func (ms *ManifestStore) Save(ctx context.Context, manifest *ShardManifest) error {
	manifestDir := filepath.Join(ms.rootDir, manifest.DateKey)
	if err := os.MkdirAll(manifestDir, 0o755); err != nil {
		return fmt.Errorf("create manifest dir: %w", err)
	}
	manifestPath := filepath.Join(manifestDir, manifest.ShardID+".manifest.json")
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	tmpPath := manifestPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write manifest tmp: %w", err)
	}
	if err := os.Rename(tmpPath, manifestPath); err != nil {
		return fmt.Errorf("rename manifest: %w", err)
	}
	return nil
}

func (ms *ManifestStore) Load(ctx context.Context, shardID, dateKey string) (*ShardManifest, error) {
	manifestPath := filepath.Join(ms.rootDir, dateKey, shardID+".manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("load manifest: %w", err)
	}
	var manifest ShardManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("unmarshal manifest: %w", err)
	}
	return &manifest, nil
}

func (ms *ManifestStore) ListByDate(ctx context.Context, dateKey string) ([]ShardManifest, error) {
	dir := filepath.Join(ms.rootDir, dateKey)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list manifests: %w", err)
	}
	var manifests []ShardManifest
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".manifest.json") {
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			var m ShardManifest
			if err := json.Unmarshal(data, &m); err != nil {
				continue
			}
			manifests = append(manifests, m)
		}
	}
	sort.Slice(manifests, func(i, j int) bool {
		return manifests[i].CreatedAt.Before(manifests[j].CreatedAt)
	})
	return manifests, nil
}

func (ms *ManifestStore) ListDates(ctx context.Context) ([]string, error) {
	entries, err := os.ReadDir(ms.rootDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list manifest dates: %w", err)
	}
	var dates []string
	for _, entry := range entries {
		if entry.IsDir() && len(entry.Name()) == 10 && strings.Count(entry.Name(), "-") == 2 {
			dates = append(dates, entry.Name())
		}
	}
	sort.Strings(dates)
	return dates, nil
}
