package http

import (
	"net/http"
	"os"
	"path/filepath"

	"skillflow/internal/domain"
)

func handleGetCapacity(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usage, err := deps.CapacitySvc.GetUsage(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "capacity_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, capacityToResponse(usage))
	}
}

func handleGetStats(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		stats, err := deps.StatsSvc.GetStats(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "stats_error", err.Error())
			return
		}
		cohortCounts := make(map[string]int)
		for k, v := range stats.CohortCounts {
			cohortCounts[string(k)] = v
		}
		operationCounts := make(map[string]int)
		for k, v := range stats.OperationCounts {
			operationCounts[string(k)] = v
		}
		resp := StatsResponse{
			CohortCounts:       cohortCounts,
			OperationCounts:    operationCounts,
			QualificationCount: stats.QualificationCount,
			FailureCount:       stats.FailureCount,
		}
		if stats.CapacityUsage != nil {
			resp.CapacityUsage = &CapacityResponse{
				DateKey: stats.CapacityUsage.DateKey,
				Used:    stats.CapacityUsage.Used,
				Limit:   stats.CapacityUsage.Limit,
				Queued:  stats.CapacityUsage.Queued,
			}
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func handleVerifyShards(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reports, err := deps.ShardRecovery.VerifyAll(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "shard_verify_error", err.Error())
			return
		}
		type reportItem struct {
			ShardID string `json:"shard_id"`
			DateKey string `json:"date_key"`
			Reason  string `json:"reason"`
			Skipped bool   `json:"skipped"`
		}
		items := make([]reportItem, 0, len(reports))
		for _, rp := range reports {
			items = append(items, reportItem{
				ShardID: rp.ShardID,
				DateKey: rp.DateKey,
				Reason:  rp.Reason,
				Skipped: rp.Skipped,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"corrupted_shards": items,
			"total":            len(items),
		})
	}
}

func checkDataDir(dir string) bool {
	testFile := filepath.Join(dir, ".readyz_check")
	if err := os.WriteFile(testFile, []byte("ok"), 0o644); err != nil {
		return false
	}
	_ = os.Remove(testFile)
	return true
}

var _ = domain.DateKey
