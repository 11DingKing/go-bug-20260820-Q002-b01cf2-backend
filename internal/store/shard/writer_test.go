package shard

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func newTestClock() *domain.MockClock {
	return domain.NewMockClock(time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC))
}

func TestShardWriterPersistsToDisk(t *testing.T) {
	dir := t.TempDir()
	clock := newTestClock()
	w := NewWriter(dir, clock)
	ctx := context.Background()
	content := StepContent{
		StepID:     "doc_001",
		CohortID:   "bat_001",
		DocType:    "packing_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"key":"value"}`),
		WrittenAt:  clock.Now().Format(time.RFC3339Nano),
	}
	result, err := w.Write(ctx, content)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.NotEmpty(t, result.ShardID)
	assert.NotEmpty(t, result.ContentRef)
	assert.NotEmpty(t, result.Checksum)
	shardPath := filepath.Join(dir, result.ContentRef)
	_, err = os.Stat(shardPath)
	require.NoError(t, err, "shard file must exist on disk")
}

func TestShardWriterReaderRoundTrip(t *testing.T) {
	dir := t.TempDir()
	clock := newTestClock()
	w := NewWriter(dir, clock)
	r := NewReader(dir)
	ctx := context.Background()
	content := StepContent{
		StepID:     "doc_rt",
		CohortID:   "bat_rt",
		DocType:    "serial_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"serial":"SN001"}`),
		WrittenAt:  clock.Now().Format(time.RFC3339Nano),
	}
	result, err := w.Write(ctx, content)
	require.NoError(t, err)
	got, err := r.ReadByStepID(ctx, result.ContentRef, "doc_rt")
	require.NoError(t, err)
	assert.Equal(t, "doc_rt", got.StepID)
	assert.Equal(t, "bat_rt", got.CohortID)
}

func TestShardReaderCorruptedReturnsError(t *testing.T) {
	dir := t.TempDir()
	clock := newTestClock()
	w := NewWriter(dir, clock)
	r := NewReader(dir)
	ctx := context.Background()
	content := StepContent{
		StepID:     "doc_corr",
		CohortID:   "bat_corr",
		DocType:    "packing_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"v":1}`),
		WrittenAt:  clock.Now().Format(time.RFC3339Nano),
	}
	result, err := w.Write(ctx, content)
	require.NoError(t, err)
	shardPath := filepath.Join(dir, result.ContentRef)
	require.NoError(t, os.Truncate(shardPath, 0))
	_, err = r.ReadByStepID(ctx, result.ContentRef, "doc_corr")
	assert.Error(t, err)
}

func TestShardReaderMissingFileReturnsCorruptedError(t *testing.T) {
	dir := t.TempDir()
	r := NewReader(dir)
	_, err := r.Read(context.Background(), "2026-08-19/nonexistent.jsonl")
	assert.Error(t, err)
}

func TestShardWriterMultipleStepsSameShard(t *testing.T) {
	dir := t.TempDir()
	clock := newTestClock()
	w := NewWriter(dir, clock)
	r := NewReader(dir)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		content := StepContent{
			StepID:     "doc_m" + string(rune('0'+i)),
			CohortID:   "bat_multi",
			DocType:    "packing_list",
			Format:     "json",
			RawContent: json.RawMessage(`{"i":` + string(rune('0'+i)) + `}`),
			WrittenAt:  clock.Now().Format(time.RFC3339Nano),
		}
		_, err := w.Write(ctx, content)
		require.NoError(t, err)
	}
	clock.Advance(2 * time.Minute)
	content2 := StepContent{
		StepID:     "doc_other",
		CohortID:   "bat_other",
		DocType:    "packing_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"x":true}`),
		WrittenAt:  clock.Now().Format(time.RFC3339Nano),
	}
	result2, err := w.Write(ctx, content2)
	require.NoError(t, err)
	got, err := r.ReadByStepID(ctx, result2.ContentRef, "doc_other")
	require.NoError(t, err)
	assert.Equal(t, "doc_other", got.StepID)
}

func TestShardWriterSealShard(t *testing.T) {
	dir := t.TempDir()
	clock := newTestClock()
	w := NewWriter(dir, clock)
	ctx := context.Background()
	content := StepContent{
		StepID:     "doc_seal",
		CohortID:   "bat_seal",
		DocType:    "packing_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"v":1}`),
		WrittenAt:  clock.Now().Format(time.RFC3339Nano),
	}
	result, err := w.Write(ctx, content)
	require.NoError(t, err)
	manifest, err := w.SealShard(ctx, result.ShardID, result.DateKey)
	require.NoError(t, err)
	assert.Equal(t, ManifestStatusSealed, manifest.Status)
	assert.Equal(t, 1, manifest.StepCount)
	manifestPath := filepath.Join(dir, result.DateKey, result.ShardID+".manifest.json")
	_, err = os.Stat(manifestPath)
	require.NoError(t, err, "manifest file must exist")
}

func TestShardReaderVerifyShard(t *testing.T) {
	dir := t.TempDir()
	clock := newTestClock()
	w := NewWriter(dir, clock)
	r := NewReader(dir)
	ctx := context.Background()
	content := StepContent{
		StepID:     "doc_verify",
		CohortID:   "bat_verify",
		DocType:    "packing_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"v":1}`),
		WrittenAt:  clock.Now().Format(time.RFC3339Nano),
	}
	result, err := w.Write(ctx, content)
	require.NoError(t, err)
	err = r.VerifyShard(ctx, result.ShardID, result.DateKey, result.Checksum)
	require.NoError(t, err)
	err = r.VerifyShard(ctx, result.ShardID, result.DateKey, "wrong_checksum")
	assert.Error(t, err)
}
