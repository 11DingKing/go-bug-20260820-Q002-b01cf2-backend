package shard

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type CorruptionReport struct {
	ShardID  string
	DateKey  string
	Reason   string
	Manifest *ShardManifest
	Skipped  bool
}

type Recovery struct {
	rootDir       string
	manifestStore *ManifestStore
	reader        *Reader
}

func NewRecovery(rootDir string) *Recovery {
	return &Recovery{
		rootDir:       rootDir,
		manifestStore: NewManifestStore(rootDir),
		reader:        NewReader(rootDir),
	}
}

func (rc *Recovery) VerifyAll(ctx context.Context) ([]CorruptionReport, error) {
	dates, err := rc.manifestStore.ListDates(ctx)
	if err != nil {
		return nil, fmt.Errorf("list dates: %w", err)
	}
	var reports []CorruptionReport
	for _, dateKey := range dates {
		manifests, err := rc.manifestStore.ListByDate(ctx, dateKey)
		if err != nil {
			reports = append(reports, CorruptionReport{
				DateKey: dateKey,
				Reason:  fmt.Sprintf("failed to list manifests: %v", err),
				Skipped: true,
			})
			continue
		}
		for _, m := range manifests {
			report := rc.verifyShard(ctx, &m)
			if report != nil {
				reports = append(reports, *report)
			}
		}
	}
	return reports, nil
}

func (rc *Recovery) verifyShard(ctx context.Context, m *ShardManifest) *CorruptionReport {
	shardPath := filepath.Join(rc.rootDir, m.DateKey, m.ShardID+".jsonl")
	if _, err := os.Stat(shardPath); err != nil {
		if os.IsNotExist(err) {
			return &CorruptionReport{
				ShardID:  m.ShardID,
				DateKey:  m.DateKey,
				Reason:   "shard file missing",
				Manifest: m,
				Skipped:  true,
			}
		}
		return &CorruptionReport{
			ShardID:  m.ShardID,
			DateKey:  m.DateKey,
			Reason:   fmt.Sprintf("stat error: %v", err),
			Manifest: m,
			Skipped:  true,
		}
	}
	if err := rc.reader.VerifyShard(ctx, m.ShardID, m.DateKey, m.Checksum); err != nil {
		return &CorruptionReport{
			ShardID:  m.ShardID,
			DateKey:  m.DateKey,
			Reason:   err.Error(),
			Manifest: m,
			Skipped:  true,
		}
	}
	return nil
}

func (rc *Recovery) SkipCorrupted(ctx context.Context, report *CorruptionReport) error {
	if report.Manifest == nil {
		return fmt.Errorf("no manifest in report")
	}
	report.Manifest.Status = ManifestStatusCorrupted
	return rc.manifestStore.Save(ctx, report.Manifest)
}

func (rc *Recovery) ListShardFiles(dateKey string) ([]string, error) {
	dir := filepath.Join(rc.rootDir, dateKey)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("list shard dir: %w", err)
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".jsonl") {
			name := strings.TrimSuffix(entry.Name(), ".jsonl")
			files = append(files, name)
		}
	}
	return files, nil
}
