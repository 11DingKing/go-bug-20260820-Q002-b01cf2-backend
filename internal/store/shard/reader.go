package shard

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"skillflow/internal/domain"
)

type Reader struct {
	rootDir string
}

func NewReader(rootDir string) *Reader {
	return &Reader{rootDir: rootDir}
}

func (r *Reader) Read(ctx context.Context, contentRef string) (*StepContent, error) {
	shardPath := filepath.Join(r.rootDir, contentRef)
	data, err := os.ReadFile(shardPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", domain.ErrShardCorrupted, contentRef)
		}
		return nil, fmt.Errorf("read shard file: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var content StepContent
		if err := json.Unmarshal([]byte(line), &content); err != nil {
			continue
		}
		return &content, nil
	}
	return nil, fmt.Errorf("step content not found in shard %s", contentRef)
}

func (r *Reader) ReadByStepID(ctx context.Context, contentRef, docID string) (*StepContent, error) {
	shardPath := filepath.Join(r.rootDir, contentRef)
	data, err := os.ReadFile(shardPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", domain.ErrShardCorrupted, contentRef)
		}
		return nil, fmt.Errorf("read shard file: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	for idx, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var content StepContent
		if err := json.Unmarshal([]byte(line), &content); err != nil {
			return nil, fmt.Errorf("%w: line %d parse error: %v", domain.ErrShardCorrupted, idx+1, err)
		}
		if content.StepID == docID {
			return &content, nil
		}
	}
	return nil, fmt.Errorf("step %s not found in shard %s", docID, contentRef)
}

func (r *Reader) VerifyShard(ctx context.Context, shardID, dateKey, expectedChecksum string) error {
	shardPath := filepath.Join(r.rootDir, dateKey, shardID+".jsonl")
	data, err := os.ReadFile(shardPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: shard file missing %s", domain.ErrShardCorrupted, shardID)
		}
		return fmt.Errorf("read shard for verify: %w", err)
	}
	actual := computeChecksum(data)
	if actual != expectedChecksum {
		return fmt.Errorf("%w: checksum mismatch for %s, expected %s got %s",
			domain.ErrShardCorrupted, shardID, expectedChecksum, actual)
	}
	return nil
}

func (r *Reader) ListShardFiles(dateKey string) ([]string, error) {
	dir := filepath.Join(r.rootDir, dateKey)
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
