package broker

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"unicode/utf8"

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

// Answers of the key API the Java service did not have. INV015: only Toss keys are registered
// or changed. INV016: the stored key does not decrypt. INV017 (see brokerFailed): the broker
// did not give the accounts.
var (
	ErrTossOnly = &response.Error{Status: http.StatusBadRequest, Code: "INV015",
		Detail: "지금은 토스증권 키만 등록할 수 있습니다. 다른 증권사 종목은 직접 입력해 주세요."}
	ErrKeyUnreadable = &response.Error{Status: http.StatusBadRequest, Code: "INV016",
		Detail: "저장된 키를 읽을 수 없습니다. 증권사 키를 다시 등록해 주세요."}
	errControlChars = &response.Error{Status: http.StatusBadRequest, Code: "COMMON400",
		Detail: "별칭과 계좌 값에는 제어 문자를 쓸 수 없습니다."}
)

// brokerFailed is INV017 with the screen text of a broker failure; other errors pass as they are.
func brokerFailed(err error) error {
	if msg := UserMessage(err); msg != "" {
		return &response.Error{Status: http.StatusBadGateway, Code: "INV017", Detail: msg}
	}
	return err
}

// clean refuses NUL and other control characters in what is stored as plain text.
func clean(values ...*string) error {
	for _, v := range values {
		if v != nil && jv.HasControl(*v, false) {
			return errControlChars
		}
	}
	return nil
}

// Widths of nickname and account_no in inv_user_broker_key, in characters.
const (
	maxNickname  = 100
	maxAccountNo = 50
)

func longer(v *string, limit int) bool { return v != nil && utf8.RuneCountInString(*v) > limit }

// checkPlain refuses, before anything is stored, an account value or a nickname that holds
// control characters or does not fit its column. fields carries the messages of fields already
// found wrong, by name; no message repeats what was sent.
func checkPlain(fields map[string]string, accountNo, nickname *string) error {
	if err := clean(accountNo, nickname); err != nil {
		return err
	}
	if longer(accountNo, maxAccountNo) {
		fields["accountNo"] = "계좌 값은 50자까지 적을 수 있습니다."
	}
	if longer(nickname, maxNickname) {
		fields["nickname"] = "명칭은 100자까지 적을 수 있습니다."
	}
	if len(fields) == 0 {
		return nil
	}
	return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
}

// KeyResponse is BrokerKeyResponse. AppKeyMasked shows the first four characters of the
// stored (encrypted) app key, as the Java service did. Supported is false for a key of a broker
// that is no longer called (see Registrable); such a key can only be renamed or deleted.
type KeyResponse struct {
	ID           string            `json:"id"`
	BrokerCode   string            `json:"brokerCode"`
	Supported    bool              `json:"supported"`
	Nickname     *string           `json:"nickname"`
	AppKeyMasked string            `json:"appKeyMasked"`
	AccountNo    *string           `json:"accountNo"`
	UseYn        string            `json:"useYn"`
	CreateDt     jv.LocalDateTime  `json:"createDt"`
	ModifyDt     *jv.LocalDateTime `json:"modifyDt"`
}

func toResponse(k Key) KeyResponse {
	return KeyResponse{ID: k.ID, BrokerCode: k.BrokerCode, Supported: Registrable(k.BrokerCode), Nickname: k.Nickname, AppKeyMasked: mask(k.AppKey),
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

// Register stores a new Toss key. Any other broker code, a missing one included, is ErrTossOnly.
// A missing app key or secret is a 400 on that field.
func (s *KeyService) Register(ctx context.Context, userID string, in KeyInput) (KeyResponse, error) {
	if in.BrokerCode == nil || !Registrable(*in.BrokerCode) {
		return KeyResponse{}, ErrTossOnly
	}
	missing := map[string]string{}
	if in.AppKey == nil {
		missing["appKey"] = "앱키를 적어 주세요."
	}
	if in.AppSecret == nil {
		missing["appSecret"] = "시크릿을 적어 주세요."
	}
	if err := checkPlain(missing, in.AccountNo, in.Nickname); err != nil {
		return KeyResponse{}, err
	}
	appKey, err := s.cipher.Encrypt(*in.AppKey)
	if err != nil {
		return KeyResponse{}, err
	}
	appSecret, err := s.cipher.Encrypt(*in.AppSecret)
	if err != nil {
		return KeyResponse{}, err
	}
	k := Key{ID: ids.NewULID(), UserID: userID, BrokerCode: Toss, AppKey: appKey, AppSecret: appSecret,
		AccountNo: in.AccountNo, Nickname: in.Nickname, UseYn: ids.Yes, CreateDt: httpx.Now()}
	if err := s.store.Insert(ctx, k); err != nil {
		return KeyResponse{}, err
	}
	slog.InfoContext(ctx, "[BrokerKeyService] 브로커 키 등록", "userId", userID, "broker", k.BrokerCode, "nickname", strOr(in.Nickname))
	return toResponse(k), nil
}

// inUse loads a key the user owns and has not deleted. A deleted key (use_yn N) is INV001 like
// one that never was: its row stays, but nothing can be changed on it.
func (s *KeyService) inUse(ctx context.Context, userID, id string) (*Key, error) {
	k, err := s.owned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if k.UseYn != ids.Yes {
		return nil, httpx.ErrBrokerKeyNotFound
	}
	return k, nil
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
// A key of a broker that is not called has nothing cached and is not decrypted.
func (s *KeyService) forget(k Key) {
	if !Registrable(k.BrokerCode) {
		return
	}
	if plain, ok := s.decrypt(k); ok {
		s.clients.Forget(plain.BrokerCode, plain.AppKey, plain.AppSecret)
	}
}

// Update replaces the app key and secret when they are not blank, and the account number and
// nickname when they are sent. What the client cached for a replaced pair (its token, its
// accounts) is dropped. Only a Toss key can be updated, and it cannot become another broker's:
// both are ErrTossOnly. A deleted key is INV001 (404).
func (s *KeyService) Update(ctx context.Context, userID, id string, in KeyInput) (KeyResponse, error) {
	k, err := s.inUse(ctx, userID, id)
	if err != nil {
		return KeyResponse{}, err
	}
	if !Registrable(k.BrokerCode) || (in.BrokerCode != nil && !Registrable(*in.BrokerCode)) {
		return KeyResponse{}, ErrTossOnly
	}
	if err := checkPlain(map[string]string{}, in.AccountNo, in.Nickname); err != nil {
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

// Rename sets the nickname, null included. It works on a key of any broker. A deleted key is
// INV001 (404).
func (s *KeyService) Rename(ctx context.Context, userID, id string, nickname *string) (KeyResponse, error) {
	k, err := s.inUse(ctx, userID, id)
	if err != nil {
		return KeyResponse{}, err
	}
	if err := checkPlain(map[string]string{}, nil, nickname); err != nil {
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

// Delete turns the key off (use_yn = 'N'); the row stays. Its cached token is dropped. It works
// on a key of any broker.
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

// Decrypted returns the user's active Toss keys with plain app keys and secrets, for the
// dashboard and charts only. skipped holds the keys that are not used, without their secrets: a
// key of another broker (see Registrable), which is neither decrypted nor logged, and a Toss key
// that no longer decrypts (written with another INVEST_ENCRYPTION_KEY, or damaged), which is
// logged. Neither fails the others.
func (s *KeyService) Decrypted(ctx context.Context, userID string) (keys []Key, skipped []Key, err error) {
	stored, err := s.store.ActiveKeys(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	keys = make([]Key, 0, len(stored))
	for _, k := range stored {
		bare := Key{ID: k.ID, UserID: k.UserID, BrokerCode: k.BrokerCode, AccountNo: k.AccountNo, Nickname: k.Nickname, UseYn: k.UseYn, CreateDt: k.CreateDt}
		if !Registrable(k.BrokerCode) {
			skipped = append(skipped, bare)
			continue
		}
		plain, ok := s.decrypt(k)
		if !ok {
			slog.WarnContext(ctx, "[BrokerKeyService] 브로커 키 복호화 실패, 건너뜀", "keyId", k.ID, "broker", k.BrokerCode, "nickname", strOr(k.Nickname))
			skipped = append(skipped, bare)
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

// Supported lists the brokers a key can be registered for: Toss only.
func (s *KeyService) Supported() []string { return []string{Toss} }

// Account is one account of a key as the screen shows it: the accountSeq to store as the key's
// account, a name for the kind of account, and the last four characters of its number.
type Account struct {
	AccountSeq string `json:"accountSeq"`
	Name       string `json:"name"`
	Tail       string `json:"tail"`
}

// accountLister is a client that lists the accounts of a key (Toss).
type accountLister interface {
	Accounts(ctx context.Context, appKey, appSecret string) ([]Account, error)
}

// Accounts lists the accounts of the user's own Toss key in use, asked from Toss (kept ten
// minutes per key). A key of another broker is ErrTossOnly, one that does not decrypt
// ErrKeyUnreadable, and a broker failure INV017 with the text the dashboard shows for it.
func (s *KeyService) Accounts(ctx context.Context, userID, id string) ([]Account, error) {
	k, err := s.inUse(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !Registrable(k.BrokerCode) {
		return nil, ErrTossOnly
	}
	code := k.BrokerCode
	client, err := s.clients.Get(&code)
	if err != nil {
		return nil, err
	}
	lister, ok := client.(accountLister)
	if !ok {
		return nil, ErrTossOnly
	}
	plain, ok := s.decrypt(*k)
	if !ok {
		return nil, ErrKeyUnreadable
	}
	list, err := lister.Accounts(ctx, plain.AppKey, plain.AppSecret)
	if err != nil {
		var api *APIError
		if errors.As(err, &api) {
			slog.WarnContext(ctx, "[BrokerKeyService] 계좌 목록 조회 실패", "keyId", id, "kind", string(api.Kind))
		}
		return nil, brokerFailed(err)
	}
	return list, nil
}
