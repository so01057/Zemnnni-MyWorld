package broker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier is what a pool and a transaction share.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Key is a row of inv_user_broker_key. AppKey and AppSecret hold the stored (encrypted) values,
// or the plain values once the service decrypted them.
type Key struct {
	ID         string
	UserID     string
	BrokerCode string
	AppKey     string
	AppSecret  string
	AccountNo  *string
	Nickname   *string
	UseYn      string
	CreateDt   time.Time
	ModifyDt   *time.Time
}

// Repository reads and writes inv_user_broker_key and inv_broker_api_config.
type Repository struct {
	q Querier
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{q: pool} }

// With runs the same queries inside a transaction.
func With(q Querier) *Repository { return &Repository{q: q} }

const keyColumns = `id, user_id, broker_code, app_key, app_secret, account_no, nickname, use_yn, create_dt, modify_dt`

func scanKey(row pgx.CollectableRow) (Key, error) {
	var k Key
	err := row.Scan(&k.ID, &k.UserID, &k.BrokerCode, &k.AppKey, &k.AppSecret, &k.AccountNo, &k.Nickname, &k.UseYn,
		&k.CreateDt, &k.ModifyDt)
	return k, err
}

// ActiveKeys is findByUserIdAndUseYn(userId, "Y"). Java gave no order, so neither does this.
func (r *Repository) ActiveKeys(ctx context.Context, userID string) ([]Key, error) {
	rows, err := r.q.Query(ctx, `SELECT `+keyColumns+` FROM inv_user_broker_key WHERE user_id = $1 AND use_yn = 'Y'`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanKey)
}

// Find returns the key with that id, or nil.
func (r *Repository) Find(ctx context.Context, id string) (*Key, error) {
	rows, err := r.q.Query(ctx, `SELECT `+keyColumns+` FROM inv_user_broker_key WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	k, err := pgx.CollectOneRow(rows, scanKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &k, err
}

func (r *Repository) Insert(ctx context.Context, k Key) error {
	_, err := r.q.Exec(ctx, `INSERT INTO inv_user_broker_key (`+keyColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		k.ID, k.UserID, k.BrokerCode, k.AppKey, k.AppSecret, k.AccountNo, k.Nickname, k.UseYn, k.CreateDt, k.ModifyDt)
	return err
}

// Save writes every column back, as JPA's merge of the loaded entity did.
func (r *Repository) Save(ctx context.Context, k Key) error {
	_, err := r.q.Exec(ctx, `UPDATE inv_user_broker_key SET user_id = $2, broker_code = $3, app_key = $4, app_secret = $5,
		account_no = $6, nickname = $7, use_yn = $8, create_dt = $9, modify_dt = $10 WHERE id = $1`,
		k.ID, k.UserID, k.BrokerCode, k.AppKey, k.AppSecret, k.AccountNo, k.Nickname, k.UseYn, k.CreateDt, k.ModifyDt)
	return err
}

// DeleteAllOfUser removes every key of a withdrawn user, active or not.
func (r *Repository) DeleteAllOfUser(ctx context.Context, userID string) (int64, error) {
	tag, err := r.q.Exec(ctx, `DELETE FROM inv_user_broker_key WHERE user_id = $1`, userID)
	return tag.RowsAffected(), err
}

// APIConfig is a row of inv_broker_api_config: the path of one broker API.
type APIConfig struct {
	ID, Broker, APIType, Method, Path, Description string
}

// DefaultConfigs are the paths BrokerApiConfigLoader seeded (Toss and KIS).
var DefaultConfigs = []APIConfig{
	{"01TOSSAPICONFIG0000000001", Toss, "TOKEN", "POST", "/oauth2/token", "OAuth2 액세스 토큰 발급"},
	{"01TOSSAPICONFIG0000000002", Toss, "ACCOUNTS", "GET", "/api/v1/accounts", "계좌 목록 조회"},
	{"01TOSSAPICONFIG0000000003", Toss, "HOLDINGS", "GET", "/api/v1/holdings", "보유 주식 조회"},
	{"01TOSSAPICONFIG0000000004", Toss, "ORDERS", "GET", "/api/v1/orders", "주문(거래) 목록 조회"},
	{"01TOSSAPICONFIG0000000005", Toss, "EXCHANGE_RATE", "GET", "/api/v1/exchange-rate", "USD/KRW 결제 기준 환율 조회"},
	{"01TOSSAPICONFIG0000000006", Toss, "TRANSACTIONS", "GET", "/api/v1/transactions", "거래내역 조회 (매매·배당·입출금·환전)"},
	{"01KISAPICONFIG00000000001", KIS, "TOKEN", "POST", "/oauth2/tokenP", "KIS OAuth2 토큰 발급"},
	{"01KISAPICONFIG00000000002", KIS, "BALANCE", "GET", "/uapi/domestic-stock/v1/trading/inquire-balance", "KIS 잔고 조회"},
	{"01KISAPICONFIG00000000003", KIS, "TRANSACTIONS", "GET", "/uapi/domestic-stock/v1/trading/inquire-daily-ccld", "KIS 거래내역 조회"},
}

// SeedConfigs inserts the default paths whose config_id is not there yet. A row with another
// id for the same broker and API type still fails on the unique key, as it did in Java.
func (r *Repository) SeedConfigs(ctx context.Context, now time.Time) error {
	seeded := 0
	for _, c := range DefaultConfigs {
		tag, err := r.q.Exec(ctx, `INSERT INTO inv_broker_api_config
			(config_id, broker_code, api_type, http_method, path, description, use_yn, create_dt)
			VALUES ($1, $2, $3, $4, $5, $6, 'Y', $7) ON CONFLICT (config_id) DO NOTHING`,
			c.ID, c.Broker, c.APIType, c.Method, c.Path, c.Description, now)
		if err != nil {
			return fmt.Errorf("[BrokerApiConfigLoader] seed %s: %w", c.ID, err)
		}
		seeded += int(tag.RowsAffected())
	}
	if seeded > 0 {
		slog.Info("[BrokerApiConfigLoader] 기본 API 경로 씨딩 완료", "count", seeded)
	}
	return nil
}

// ActiveConfigs is findByUseYn("Y").
func (r *Repository) ActiveConfigs(ctx context.Context) ([]APIConfig, error) {
	rows, err := r.q.Query(ctx, `SELECT config_id, broker_code, api_type, http_method, path, COALESCE(description, '')
		FROM inv_broker_api_config WHERE use_yn = 'Y'`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (APIConfig, error) {
		var c APIConfig
		err := row.Scan(&c.ID, &c.Broker, &c.APIType, &c.Method, &c.Path, &c.Description)
		return c, err
	})
}

// Paths is BrokerApiConfigCache: "BROKER:API_TYPE" → path, loaded once at startup.
type Paths struct {
	mu sync.RWMutex
	m  map[string]string
}

func (p *Paths) Load(configs []APIConfig) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.m = map[string]string{}
	for _, c := range configs {
		p.m[c.Broker+":"+c.APIType] = c.Path
	}
	slog.Info("[BrokerApiConfigCache] API 경로 캐시 로드 완료", "count", len(p.m))
}

// Path is getPath: an unknown pair is an error (IllegalStateException in Java).
func (p *Paths) Path(broker, apiType string) (string, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	v, ok := p.m[broker+":"+apiType]
	if !ok {
		return "", fmt.Errorf("[BrokerApiConfigCache] 미등록 API 경로: %s:%s", broker, apiType)
	}
	return v, nil
}
