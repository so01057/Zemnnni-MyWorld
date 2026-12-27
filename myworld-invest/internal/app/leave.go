package app

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

// Leave removes a withdrawn user: the rows (RemoveUser), and then what this process still held
// for the user's broker keys, which the rows alone would leave behind: the tokens, account lists
// and last answers of the broker clients, the prices asked with the keys, and the collection the
// user's dashboard streams shared. The keys are read before the rows go, since nothing names the pairs afterwards. A
// second run finds no keys and only deletes again.
func Leave(ctx context.Context, pool *pgxpool.Pool, s *Services, userID string) error {
	forget, err := s.Keys.Leaving(ctx, userID)
	if err != nil {
		return err
	}
	if err := RemoveUser(ctx, pool, userID); err != nil {
		return err
	}
	forget()
	s.KeysChanged(userID)
	return nil
}

// stockNames reads the name of a stock from the stock master for the dashboard's transactions.
type stockNames struct {
	masters *stock.Repository
}

// StockName is the Korean name, else the English one.
func (n stockNames) StockName(ctx context.Context, code string) (string, bool, error) {
	m, err := n.masters.Find(ctx, code)
	if err != nil || m == nil {
		return "", false, err
	}
	for _, name := range []*string{m.NameKr, m.NameEn} {
		if name != nil && *name != "" {
			return *name, true, nil
		}
	}
	return "", false, nil
}
