package broker

import (
	"context"
	"log/slog"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// KeyStore is the part of the repository the key service needs.
type KeyStore interface {
	ActiveKeys(ctx context.Context, userID string) ([]Key, error)
	Find(ctx context.Context, id string) (*Key, error)
	Insert(ctx context.Context, k Key) error
	Save(ctx context.Context, k Key) error
}

// KeyInput is BrokerKeyRequest.
type KeyInput struct {
	BrokerCode *string
	AppKey     *string
	AppSecret  *string
	AccountNo  *string
	Nickname   *string
}

// KeyResponse is BrokerKeyResponse. AppKeyMasked shows the first four characters of the
// stored (encrypted) app key, as the Java service did.
type KeyResponse struct {
	ID           string            `json:"id"`
	BrokerCode   string            `json:"brokerCode"`
	Nickname     *string           `json:"nickname"`
	AppKeyMasked string            `json:"appKeyMasked"`
	AccountNo    *string           `json:"accountNo"`
	UseYn        string            `json:"useYn"`
	CreateDt     jv.LocalDateTime  `json:"createDt"`
	ModifyDt     *jv.LocalDateTime `json:"modifyDt"`
}

func toResponse(k Key) KeyResponse {
	return KeyResponse{ID: k.ID, BrokerCode: k.BrokerCode, Nickname: k.Nickname, AppKeyMasked: mask(k.AppKey),
		AccountNo: k.AccountNo, UseYn: k.UseYn, CreateDt: jv.LocalDateTime(k.CreateDt), ModifyDt: jv.LocalTimePtr(k.ModifyDt)}
}

func mask(raw string) string {
	if jv.UTF16Len(raw) <= 4 {
		return "****"
	}
	return sub16(raw, 0, 4) + "****"
}

// KeyService is BrokerKeyService: a user may register several accounts of the same broker,
// told apart by nickname. Keys are encrypted before they are stored.
type KeyService struct {
	store   KeyStore
	cipher  *crypto.Cipher
	clients *Clients
}

func NewKeyService(store KeyStore, cipher *crypto.Cipher, clients *Clients) *KeyService {
	return &KeyService{store: store, cipher: cipher, clients: clients}
}

func (s *KeyService) Mine(ctx context.Context, userID string) ([]KeyResponse, error) {
	keys, err := s.store.ActiveKeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]KeyResponse, 0, len(keys))
	for _, k := range keys {
		out = append(out, toResponse(k))
	}
	return out, nil
}

// encrypt fails on a null value, as EncryptionUtil.encrypt(null) did (a 500).
func (s *KeyService) encrypt(v *string) (string, error) {
	if v == nil {
		return "", errNullValue
	}
	return s.cipher.Encrypt(*v)
}

var errNullValue = &nullValue{}

type nullValue struct{}

func (*nullValue) Error() string { return "[BrokerKeyService] 암호화 실패: null" }

func (s *KeyService) Register(ctx context.Context, userID string, in KeyInput) (KeyResponse, error) {
	if _, err := s.clients.Get(in.BrokerCode); err != nil {
		return KeyResponse{}, err
	}
	appKey, err := s.encrypt(in.AppKey)
	if err != nil {
		return KeyResponse{}, err
	}
	appSecret, err := s.encrypt(in.AppSecret)
	if err != nil {
		return KeyResponse{}, err
	}
	k := Key{ID: ids.NewULID(), UserID: userID, BrokerCode: strings.ToUpper(*in.BrokerCode), AppKey: appKey, AppSecret: appSecret,
		AccountNo: in.AccountNo, Nickname: in.Nickname, UseYn: ids.Yes, CreateDt: httpx.Now()}
	if err := s.store.Insert(ctx, k); err != nil {
		return KeyResponse{}, err
	}
	slog.InfoContext(ctx, "[BrokerKeyService] 브로커 키 등록", "userId", userID, "broker", *in.BrokerCode, "nickname", strOr(in.Nickname))
	return toResponse(k), nil
}

// owned loads a key the user owns: INV001 when missing, COMMON403 when it is someone else's.
func (s *KeyService) owned(ctx context.Context, userID, id string) (*Key, error) {
	k, err := s.store.Find(ctx, id)
	if err != nil {
		return nil, err
	}
	if k == nil {
		return nil, httpx.ErrBrokerKeyNotFound
	}
	if k.UserID != userID {
		return nil, response.ErrForbidden
	}
	return k, nil
}

// forget drops what the broker client cached for the pair of app key and secret stored in k.
func (s *KeyService) forget(k Key) {
	if plain, ok := s.decrypt(k); ok {
		s.clients.Forget(plain.BrokerCode, plain.AppKey, plain.AppSecret)
	}
}

// Update replaces the app key and secret when they are not blank, and the account number and
// nickname when they are sent. A replaced pair's cached token is dropped.
func (s *KeyService) Update(ctx context.Context, userID, id string, in KeyInput) (KeyResponse, error) {
	k, err := s.owned(ctx, userID, id)
	if err != nil {
		return KeyResponse{}, err
	}
	before := *k
	if !jv.BlankOrNil(in.AppKey) {
		if k.AppKey, err = s.cipher.Encrypt(*in.AppKey); err != nil {
			return KeyResponse{}, err
		}
	}
	if !jv.BlankOrNil(in.AppSecret) {
		if k.AppSecret, err = s.cipher.Encrypt(*in.AppSecret); err != nil {
			return KeyResponse{}, err
		}
	}
	if in.AccountNo != nil {
		k.AccountNo = in.AccountNo
	}
	if in.Nickname != nil {
		k.Nickname = in.Nickname
	}
	now := httpx.Now()
	k.ModifyDt = &now
	if err := s.store.Save(ctx, *k); err != nil {
		return KeyResponse{}, err
	}
	if !jv.BlankOrNil(in.AppKey) || !jv.BlankOrNil(in.AppSecret) {
		s.forget(before)
	}
	slog.InfoContext(ctx, "[BrokerKeyService] 브로커 키 수정", "userId", userID, "id", id, "nickname", strOr(in.Nickname))
	return toResponse(*k), nil
}

// Rename sets the nickname, null included.
func (s *KeyService) Rename(ctx context.Context, userID, id string, nickname *string) (KeyResponse, error) {
	k, err := s.owned(ctx, userID, id)
	if err != nil {
		return KeyResponse{}, err
	}
	k.Nickname = nickname
	now := httpx.Now()
	k.ModifyDt = &now
	if err := s.store.Save(ctx, *k); err != nil {
		return KeyResponse{}, err
	}
	slog.InfoContext(ctx, "[BrokerKeyService] 브로커 키 명칭 변경", "userId", userID, "id", id, "nickname", strOr(nickname))
	return toResponse(*k), nil
}

// Delete turns the key off (use_yn = 'N'); the row stays. Its cached token is dropped.
func (s *KeyService) Delete(ctx context.Context, userID, id string) error {
	k, err := s.owned(ctx, userID, id)
	if err != nil {
		return err
	}
	k.UseYn = ids.No
	now := httpx.Now()
	k.ModifyDt = &now
	if err := s.store.Save(ctx, *k); err != nil {
		return err
	}
	s.forget(*k)
	slog.InfoContext(ctx, "[BrokerKeyService] 브로커 키 삭제", "userId", userID, "id", id)
	return nil
}

// Decrypted returns the user's active keys with plain app keys and secrets, for the dashboard
// and charts only. A key that no longer decrypts (written with another INVEST_ENCRYPTION_KEY,
// or damaged) is logged and returned in skipped instead of failing the others.
func (s *KeyService) Decrypted(ctx context.Context, userID string) (keys []Key, skipped []Key, err error) {
	stored, err := s.store.ActiveKeys(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	keys = make([]Key, 0, len(stored))
	for _, k := range stored {
		plain, ok := s.decrypt(k)
		if !ok {
			slog.WarnContext(ctx, "[BrokerKeyService] 브로커 키 복호화 실패, 건너뜀", "keyId", k.ID, "broker", k.BrokerCode, "nickname", strOr(k.Nickname))
			skipped = append(skipped, Key{ID: k.ID, UserID: k.UserID, BrokerCode: k.BrokerCode, AccountNo: k.AccountNo, Nickname: k.Nickname, UseYn: k.UseYn, CreateDt: k.CreateDt})
			continue
		}
		keys = append(keys, plain)
	}
	return keys, skipped, nil
}

// decrypt gives the key with a plain app key and secret, or false when either does not decrypt.
func (s *KeyService) decrypt(k Key) (Key, bool) {
	var err error
	if k.AppKey, err = s.cipher.Decrypt(k.AppKey); err != nil {
		return Key{}, false
	}
	if k.AppSecret, err = s.cipher.Decrypt(k.AppSecret); err != nil {
		return Key{}, false
	}
	k.ModifyDt = nil
	return k, true
}

func (s *KeyService) Supported() []string { return s.clients.Supported() }
