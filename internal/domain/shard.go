package domain

import "time"

type ShardManifestRecord struct {
	ShardID   string
	DateKey   string
	StepCount int
	Checksum  string
	Status    string
	FilePath  string
	CreatedAt time.Time
	SealedAt  *time.Time
}
