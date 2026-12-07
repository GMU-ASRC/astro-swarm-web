package workerapi

import (
	"context"
	"time"

	"astroswarm/worker/internal/server/store"
)

func retireOfflineNamesakes(ctx context.Context, db store.Querier, name string, newWorkerID string, now time.Time) (bool, error) {
	rows, err := db.Query(ctx, `SELECT id, enabled FROM workers
		WHERE name = $1 AND id <> $2 AND (last_seen IS NULL OR last_seen < $3)
		ORDER BY last_seen DESC NULLS LAST`,
		name, newWorkerID, now.Add(-workerOnlineSeconds*time.Second))
	if err != nil {
		return true, err
	}
	staleIDs := []string{}
	inheritedEnabled := true
	for rows.Next() {
		var staleID string
		var enabled *bool
		if err := rows.Scan(&staleID, &enabled); err != nil {
			rows.Close()
			return true, err
		}
		if len(staleIDs) == 0 && enabled != nil {
			inheritedEnabled = *enabled
		}
		staleIDs = append(staleIDs, staleID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return true, err
	}

	for _, staleID := range staleIDs {
		if err := requeueWorkerJobs(ctx, db, staleID); err != nil {
			return true, err
		}
		if _, err := db.Exec(ctx, "DELETE FROM workers WHERE id = $1", staleID); err != nil {
			return true, err
		}
	}
	return inheritedEnabled, nil
}
