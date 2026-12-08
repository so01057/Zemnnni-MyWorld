// Package setting holds the blog's runtime settings: values an admin changes on the manage
// screen without a restart. It serves the admin settings contract every service shares.
package setting

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository is the data layer: SQL in, plain rows out.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

type row struct {
	Key         string
	Value       string
	ValueType   string
	MinValue    *int
	MaxValue    *int
	Unit        *string
	Description string
	Modifier    *string
	ModifyDt    *time.Time
}

// List returns every setting in screen order.
func (r *Repository) List(ctx context.Context) ([]row, error) {
	rows, err := r.pool.Query(ctx, `SELECT setting_key, setting_value, value_type, min_value, max_value, unit,
		description, modifier, modify_dt FROM bl_setting ORDER BY sort_order, setting_key`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.Key, &x.Value, &x.ValueType, &x.MinValue, &x.MaxValue, &x.Unit, &x.Description, &x.Modifier, &x.ModifyDt)
		return x, err
	})
}

// Update stores a value checked by the service. Times are UTC like the rest of the schema.
func (r *Repository) Update(ctx context.Context, key, value, modifier string) error {
	_, err := r.pool.Exec(ctx, `UPDATE bl_setting SET setting_value = $2, modifier = $3,
		modify_dt = now() AT TIME ZONE 'UTC' WHERE setting_key = $1`, key, value, modifier)
	return err
}
