package notification

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

// SettingInput is NotificationSettingRequest. The flags are primitive booleans.
type SettingInput struct {
	Label        *string
	NotifyTime   *string
	Active       bool
	EmailEnabled bool
	EmailAddress *string
	KakaoEnabled bool
}

// WatchInput is WatchStockRequest.
type WatchInput struct {
	StockCode *string
	StockName *string
	Country   *string
	Include   bool
}

// SettingResponse is NotificationSettingResponse. KakaoConnected is per user, shared by all
// of the user's settings.
type SettingResponse struct {
	ID             string          `json:"id"`
	Label          *string         `json:"label"`
	NotifyTime     string          `json:"notifyTime"`
	Active         bool            `json:"active"`
	EmailEnabled   bool            `json:"emailEnabled"`
	EmailAddress   *string         `json:"emailAddress"`
	KakaoEnabled   bool            `json:"kakaoEnabled"`
	KakaoConnected bool            `json:"kakaoConnected"`
	Stocks         []WatchResponse `json:"stocks"`
}

// WatchResponse is WatchStockResponse.
type WatchResponse struct {
	ID        string  `json:"id"`
	StockCode *string `json:"stockCode"`
	StockName *string `json:"stockName"`
	Country   *string `json:"country"`
	Include   bool    `json:"include"`
}

func toSettingResponse(s Setting, kakaoConnected bool, stocks []WatchResponse) SettingResponse {
	return SettingResponse{ID: s.ID, Label: s.Label, NotifyTime: s.NotifyTime, Active: s.ActiveYn == ids.Yes,
		EmailEnabled: s.EmailYn == ids.Yes, EmailAddress: s.EmailAddress, KakaoEnabled: s.KakaoYn == ids.Yes,
		KakaoConnected: kakaoConnected, Stocks: stocks}
}

func toWatchResponse(w WatchStock) WatchResponse {
	return WatchResponse{ID: w.ID, StockCode: w.StockCode, StockName: w.StockName, Country: w.Country, Include: w.IncludeYn == ids.Yes}
}

// SettingService is NotificationSettingService.
type SettingService struct {
	repo *Repository
}

func NewSettingService(repo *Repository) *SettingService { return &SettingService{repo: repo} }

func (s *SettingService) Settings(ctx context.Context, userID string) ([]SettingResponse, error) {
	connected, err := s.kakaoConnected(ctx, userID)
	if err != nil {
		return nil, err
	}
	list, err := s.repo.SettingsOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]SettingResponse, 0, len(list))
	for _, x := range list {
		stocks, err := s.stocksOf(ctx, x.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, toSettingResponse(x, connected, stocks))
	}
	return out, nil
}

func labelOr(label *string, fallback *string) *string {
	if !jv.BlankOrNil(label) {
		return label
	}
	return fallback
}

func (s *SettingService) Create(ctx context.Context, userID string, in SettingInput) (SettingResponse, error) {
	t, err := NormalizeNotifyTime(in.NotifyTime)
	if err != nil {
		return SettingResponse{}, err
	}
	brief := "브리핑"
	x := Setting{ID: ids.NewULID(), UserID: userID, Label: labelOr(in.Label, &brief), NotifyTime: t, ActiveYn: ids.YN(in.Active),
		EmailYn: ids.YN(in.EmailEnabled), EmailAddress: in.EmailAddress, KakaoYn: ids.YN(in.KakaoEnabled), CreateDt: httpx.Now()}
	if err := s.repo.InsertSetting(ctx, x); err != nil {
		return SettingResponse{}, err
	}
	slog.InfoContext(ctx, "[NotificationSettingService] 알림 설정 추가", "userId", userID, "id", x.ID, "time", x.NotifyTime)
	connected, err := s.kakaoConnected(ctx, userID)
	if err != nil {
		return SettingResponse{}, err
	}
	return toSettingResponse(x, connected, []WatchResponse{}), nil
}

func (s *SettingService) Update(ctx context.Context, userID, id string, in SettingInput) (SettingResponse, error) {
	x, err := s.Owned(ctx, userID, id)
	if err != nil {
		return SettingResponse{}, err
	}
	x.Label = labelOr(in.Label, x.Label)
	if x.NotifyTime, err = NormalizeNotifyTime(in.NotifyTime); err != nil {
		return SettingResponse{}, err
	}
	x.ActiveYn, x.EmailYn, x.KakaoYn = ids.YN(in.Active), ids.YN(in.EmailEnabled), ids.YN(in.KakaoEnabled)
	x.EmailAddress = in.EmailAddress
	now := httpx.Now()
	x.ModifyDt = &now
	if err := s.repo.SaveSetting(ctx, *x); err != nil {
		return SettingResponse{}, err
	}
	slog.InfoContext(ctx, "[NotificationSettingService] 알림 설정 수정", "userId", userID, "id", id)
	connected, err := s.kakaoConnected(ctx, userID)
	if err != nil {
		return SettingResponse{}, err
	}
	stocks, err := s.stocksOf(ctx, id)
	if err != nil {
		return SettingResponse{}, err
	}
	return toSettingResponse(*x, connected, stocks), nil
}

// Delete removes the setting and its chosen stocks in one transaction.
func (s *SettingService) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Tx(ctx, func(tx *Repository) error {
		if _, err := (&SettingService{repo: tx}).Owned(ctx, userID, id); err != nil {
			return err
		}
		if err := tx.DeleteWatchesOf(ctx, id); err != nil {
			return err
		}
		if err := tx.DeleteSetting(ctx, id); err != nil {
			return err
		}
		slog.InfoContext(ctx, "[NotificationSettingService] 알림 설정 삭제", "userId", userID, "id", id)
		return nil
	})
}

// Owned loads a setting the user owns: INV006 when missing, COMMON403 when not theirs.
func (s *SettingService) Owned(ctx context.Context, userID, id string) (*Setting, error) {
	x, err := s.repo.FindSetting(ctx, id)
	if err != nil {
		return nil, err
	}
	if x == nil {
		return nil, httpx.ErrSettingNotFound
	}
	if x.UserID != userID {
		return nil, response.ErrForbidden
	}
	return x, nil
}

// stocksOf is the stocks part of a SettingResponse. The caller has loaded the setting as the user's.
func (s *SettingService) stocksOf(ctx context.Context, settingID string) ([]WatchResponse, error) {
	list, err := s.repo.WatchList(ctx, settingID)
	if err != nil {
		return nil, err
	}
	out := make([]WatchResponse, 0, len(list))
	for _, w := range list {
		out = append(out, toWatchResponse(w))
	}
	return out, nil
}

// AddOrUpdateWatch adds a stock to a setting, or updates name, country and include when the
// setting already has it.
func (s *SettingService) AddOrUpdateWatch(ctx context.Context, userID, settingID string, in WatchInput) (WatchResponse, error) {
	if _, err := s.Owned(ctx, userID, settingID); err != nil {
		return WatchResponse{}, err
	}
	w, err := s.repo.FindWatchByCode(ctx, settingID, in.StockCode)
	if err != nil {
		return WatchResponse{}, err
	}
	isNew := w == nil
	if isNew {
		w = &WatchStock{ID: ids.NewULID(), SettingID: settingID, StockCode: in.StockCode, CreateDt: httpx.Now()}
	}
	w.StockName, w.Country, w.IncludeYn = in.StockName, in.Country, ids.YN(in.Include)
	if err := s.repo.UpsertWatch(ctx, *w, isNew); err != nil {
		return WatchResponse{}, err
	}
	slog.InfoContext(ctx, "[NotificationSettingService] 알림별 종목 저장", "settingId", settingID, "id", w.ID, "country", logsafe.Country(in.Country))
	return toWatchResponse(*w), nil
}

func (s *SettingService) DeleteWatch(ctx context.Context, userID, settingID, id string) error {
	if _, err := s.Owned(ctx, userID, settingID); err != nil {
		return err
	}
	w, err := s.repo.FindWatch(ctx, id)
	if err != nil {
		return err
	}
	if w == nil {
		return httpx.ErrWatchStockNotFound
	}
	if w.SettingID != settingID {
		return response.ErrForbidden
	}
	if err := s.repo.DeleteWatch(ctx, id); err != nil {
		return err
	}
	slog.InfoContext(ctx, "[NotificationSettingService] 알림별 종목 삭제", "settingId", settingID, "id", id)
	return nil
}

// SaveKakaoTokens stores the (already encrypted) tokens on the user's Kakao row.
func (s *SettingService) SaveKakaoTokens(ctx context.Context, userID string, access, refresh *string, expiresAt time.Time) error {
	a, err := s.repo.KakaoAuthOf(ctx, userID)
	if err != nil {
		return err
	}
	if a == nil {
		a = &KakaoAuth{ID: ids.NewULID(), UserID: userID, CreateDt: httpx.Now()}
	}
	a.AccessToken, a.RefreshToken, a.TokenExpiresAt = access, refresh, &expiresAt
	now := httpx.Now()
	a.ModifyDt = &now
	if err := s.repo.SaveKakaoAuth(ctx, *a); err != nil {
		return err
	}
	slog.InfoContext(ctx, "[NotificationSettingService] 카카오 토큰 저장 완료", "userId", userID)
	return nil
}

// DisconnectKakao clears the tokens; the row stays.
func (s *SettingService) DisconnectKakao(ctx context.Context, userID string) error {
	a, err := s.repo.KakaoAuthOf(ctx, userID)
	if err != nil {
		return err
	}
	if a != nil {
		now := httpx.Now()
		a.AccessToken, a.RefreshToken, a.TokenExpiresAt, a.ModifyDt = nil, nil, nil, &now
		if err := s.repo.SaveKakaoAuth(ctx, *a); err != nil {
			return err
		}
	}
	slog.InfoContext(ctx, "[NotificationSettingService] 카카오 연결 해제", "userId", userID)
	return nil
}

func (s *SettingService) kakaoConnected(ctx context.Context, userID string) (bool, error) {
	a, err := s.repo.KakaoAuthOf(ctx, userID)
	if err != nil || a == nil {
		return false, err
	}
	return !jv.BlankOrNil(a.AccessToken), nil
}

func (s *SettingService) KakaoAuth(ctx context.Context, userID string) (*KakaoAuth, error) {
	return s.repo.KakaoAuthOf(ctx, userID)
}

// IncludedWatches are the stocks of a setting marked for the brief, in list order.
func (s *SettingService) IncludedWatches(ctx context.Context, settingID string) ([]WatchStock, error) {
	list, err := s.repo.WatchList(ctx, settingID)
	if err != nil {
		return nil, err
	}
	var out []WatchStock
	for _, w := range list {
		if w.IncludeYn == ids.Yes {
			out = append(out, w)
		}
	}
	return out, nil
}

var notifyTimePat = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)

// NormalizeNotifyTime turns "9:00" or " 7:05 " into "09:00"/"07:05", the exact text the
// scheduler matches every minute. Anything else (or out of range) is INV010 with the raw value.
func NormalizeNotifyTime(raw *string) (string, error) {
	if raw == nil {
		return "", httpx.ErrNotifyTimeInvalid(raw)
	}
	m := notifyTimePat.FindStringSubmatch(jv.Trim(*raw))
	if m == nil {
		return "", httpx.ErrNotifyTimeInvalid(raw)
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if h > 23 || mi > 59 {
		return "", httpx.ErrNotifyTimeInvalid(raw)
	}
	return fmt.Sprintf("%02d:%02d", h, mi), nil
}
