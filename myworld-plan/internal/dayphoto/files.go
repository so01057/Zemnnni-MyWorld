package dayphoto

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* undoLimit bounds clearing away the files of one failed upload. */
const undoLimit = 10 * time.Second

/* undoContext outlives the request, which may have ended because its client left. */
func undoContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), undoLimit)
}

/* putImage stores both files of an image version; folder ends with "/". */
func putImage(ctx context.Context, store objectstore.Store, folder string, img Image) error {
	if err := store.Put(ctx, folder+KindOriginal, img.ContentType, img.Data); err != nil {
		return err
	}
	return store.Put(ctx, folder+KindThumbnail, ThumbnailType, img.Thumbnail)
}

// StoreNew stores a new image's files in folder (ending with "/"), one that no other request uses,
// and then runs record, which writes its rows, in one transaction. When it fails the files are removed again. Only a failed commit leaves
// them: the rows may be there then.
func StoreNew(ctx context.Context, pool *pgxpool.Pool, store objectstore.Store, folder string, img Image, record func(platform.DB) error) error {
	recorded := false
	err := putImage(ctx, store, folder, img)
	if err == nil {
		err = platform.InTx(ctx, pool, func(tx platform.DB) error {
			err := record(tx)
			recorded = err == nil
			return err
		})
	}
	if err == nil || recorded {
		return err
	}
	removeUnfinished(ctx, store, folder)
	return err
}

/* removeUnfinished deletes the files of an image version that got no row. */
func removeUnfinished(ctx context.Context, store objectstore.Store, folder string) {
	undo, cancel := undoContext(ctx)
	defer cancel()
	if err := store.DeletePrefix(undo, folder); err != nil {
		slog.ErrorContext(ctx, "[dayphoto] 올리다 만 파일 삭제 실패", "prefix", folder, "error", err)
	}
}
