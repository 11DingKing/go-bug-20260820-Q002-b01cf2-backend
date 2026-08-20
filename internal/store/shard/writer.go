package shard

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"skillflow/internal/domain"
)

type Writer struct {
	rootDir string
	mu      sync.Mutex
	clock   domain.Clock
}

func NewWriter(rootDir string, clock domain.Clock) *Writer {
	if clock == nil {
		clock = domain.SystemClock{}
	}
	return &Writer{rootDir: rootDir, clock: clock}
}

type WriteResult struct {
	ShardID    string
	ContentRef string
	Checksum   string
	FilePath   string
	DateKey    string
}

type StepContent struct {
	StepID     string          `json:"step_id"`
	CohortID   string          `json:"cohort_id"`
	DocType    string          `json:"doc_type"`
	Format     string          `json:"format"`
	RawContent json.RawMessage `json:"raw_content"`
	WrittenAt  string          `json:"written_at"`
}

func (w *Writer) Write(ctx context.Context, content StepContent) (*WriteResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.clock.Now()
	dateKey := domain.DateKey(now)
	shardID := fmt.Sprintf("shard_%s_%02d", dateKey, shardSequence(now))
	shardDir := filepath.Join(w.rootDir, dateKey)
	if err := os.MkdirAll(shardDir, 0o755); err != nil {
		return nil, fmt.Errorf("create shard dir: %w", err)
	}
	shardPath := filepath.Join(shardDir, shardID+".jsonl")
	data, err := json.Marshal(content)
	if err != nil {
		return nil, fmt.Errorf("marshal step content: %w", err)
	}
	data = append(data, '\n')
	f, err := os.OpenFile(shardPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open shard file: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return nil, fmt.Errorf("write shard data: %w", err)
	}
	if err := f.Sync(); err != nil {
		return nil, fmt.Errorf("sync shard file: %w", err)
	}
	contentRef := fmt.Sprintf("%s/%s.jsonl", dateKey, shardID)
	checksum := computeChecksum(data)
	result := &WriteResult{
		ShardID:    shardID,
		ContentRef: contentRef,
		Checksum:   checksum,
		FilePath:   shardPath,
		DateKey:    dateKey,
	}
	return result, nil
}

func (w *Writer) SealShard(ctx context.Context, shardID, dateKey string) (*ShardManifest, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	shardPath := filepath.Join(w.rootDir, dateKey, shardID+".jsonl")
	data, err := os.ReadFile(shardPath)
	if err != nil {
		return nil, fmt.Errorf("read shard for sealing: %w", err)
	}
	lineCount := countLines(data)
	manifest := &ShardManifest{
		ShardID:   shardID,
		DateKey:   dateKey,
		StepCount: lineCount,
		Checksum:  computeChecksum(data),
		Status:    ManifestStatusSealed,
		FilePath:  shardPath,
		CreatedAt: w.clock.Now(),
		SealedAt:  ptrTime(w.clock.Now()),
	}
	manifestPath := filepath.Join(w.rootDir, dateKey, shardID+".manifest.json")
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal manifest: %w", err)
	}
	tmpPath := manifestPath + ".tmp"
	if err := os.WriteFile(tmpPath, manifestData, 0o644); err != nil {
		return nil, fmt.Errorf("write manifest tmp: %w", err)
	}
	if err := os.Rename(tmpPath, manifestPath); err != nil {
		return nil, fmt.Errorf("rename manifest: %w", err)
	}
	return manifest, nil
}

func computeChecksum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func countLines(data []byte) int {
	count := 0
	for _, b := range data {
		if b == '\n' {
			count++
		}
	}
	return count
}

func ptrTime(t time.Time) *time.Time { return &t }

func shardSequence(t time.Time) int {
	return t.Hour()*100 + t.Minute()
}
