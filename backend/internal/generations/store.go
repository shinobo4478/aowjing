package generations

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// SettingReader returns a reader of the settings table for clipstore.NewDisk.
func SettingReader(q *sqlc.Queries) clipstore.SettingReader {
	return func(ctx context.Context, key string) string {
		v, err := q.GetSetting(ctx, key)
		if err != nil {
			return ""
		}
		return v
	}
}

// storeClip downloads the finished clip from the provider's link and keeps a copy
// (clipstore). It never fails the generation: the clip is already a success with its
// link, so a problem here is only logged and the screen keeps using the link.
func (rn *Runner) storeClip(ctx context.Context, id pgtype.UUID, url string) {
	if rn.store == nil || !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return
	}
	dctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(dctx, http.MethodGet, url, nil)
	if err != nil {
		log.Printf("clip store %s: %v", pgconv.UUIDString(id), err)
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("clip store %s: download: %v", pgconv.UUIDString(id), err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("clip store %s: download: %s", pgconv.UUIDString(id), resp.Status)
		return
	}
	path, err := rn.store.Put(dctx, pgconv.UUIDString(id), resp.Body)
	if err != nil {
		log.Printf("clip store %s: %v", pgconv.UUIDString(id), err)
		return
	}
	rn.recordStored(ctx, id, path)
}

// recordStored saves where the copy of a clip is and when it expires; if that fails the file is removed again.
func (rn *Runner) recordStored(ctx context.Context, id pgtype.UUID, path string) {
	if err := rn.q.SetGenerationStored(ctx, sqlc.SetGenerationStoredParams{
		ID:          id,
		StoredPath:  path,
		StoredUntil: pgtype.Timestamptz{Time: rn.store.Until(ctx), Valid: true},
	}); err != nil {
		_ = rn.store.Delete(path)
		log.Printf("clip store %s: save: %v", pgconv.UUIDString(id), err)
	}
}

// ExpireStoredClips deletes the files whose time is up and clears their path (the row, its
// prompt and cost stay; the screen then says "file expired"). It returns how many it removed.
func ExpireStoredClips(ctx context.Context, q *sqlc.Queries, store clipstore.Store) (int, error) {
	rows, err := q.ListExpiredStoredClips(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rows {
		if err := store.Delete(r.StoredPath); err != nil {
			log.Printf("clip expiry %s: %v", pgconv.UUIDString(r.ID), err)
			continue // try again next round
		}
		if err := q.ClearGenerationStored(ctx, r.ID); err != nil {
			return n, fmt.Errorf("clear %s: %w", pgconv.UUIDString(r.ID), err)
		}
		n++
	}
	return n, nil
}
