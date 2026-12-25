// Package order places buy and sell orders through a user's broker key. While trading is off
// (the default) it answers a mock result without calling the broker.
//
// Java counterpart: com.zemnnni.invest.domain.order.
package order

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Request is OrderRequest. Quantity is a primitive long (0 when missing).
type Request struct {
	BrokerKeyID *string
	StockCode   *string
	OrderType   *string
	PriceType   *string
	Quantity    int64
	Price       *jv.Decimal
}

// Response is OrderResponse.
type Response struct {
	OrderID    *string          `json:"orderId"`
	BrokerCode string           `json:"brokerCode"`
	StockCode  *string          `json:"stockCode"`
	OrderType  *string          `json:"orderType"`
	PriceType  string           `json:"priceType"`
	Quantity   int64            `json:"quantity"`
	Price      jv.Decimal       `json:"price"`
	Status     string           `json:"status"`
	Message    string           `json:"message"`
	OrderedAt  jv.LocalDateTime `json:"orderedAt"`
}

// Keys finds a broker key by id.
type Keys interface {
	Find(ctx context.Context, id string) (*broker.Key, error)
}

type Service struct {
	keys    Keys
	clients *broker.Clients
	cipher  *crypto.Cipher
	trading bool
}

func NewService(keys Keys, clients *broker.Clients, cipher *crypto.Cipher, trading bool) *Service {
	slog.Info("[OrderService] 초기화", "tradingEnabled", trading)
	return &Service{keys: keys, clients: clients, cipher: cipher, trading: trading}
}

// errNullKeyID is Spring Data's findById(null) failure (a 500).
var errNullKeyID = errors.New("[OrderService] brokerKeyId is null")

func (s *Service) Place(ctx context.Context, userID string, in Request) (Response, error) {
	if in.BrokerKeyID == nil {
		return Response{}, errNullKeyID
	}
	key, err := s.keys.Find(ctx, *in.BrokerKeyID)
	if err != nil {
		return Response{}, err
	}
	if key == nil {
		return Response{}, httpx.ErrBrokerKeyNotFound
	}
	if key.UserID != userID {
		return Response{}, response.ErrForbidden
	}
	if key.UseYn != ids.Yes {
		return Response{}, httpx.ErrBrokerKeyInactive
	}
	/* a key of a broker that is no longer called takes no order, mock or real */
	if !broker.Registrable(key.BrokerCode) {
		return Response{}, httpx.ErrUnsupportedBroker(key.BrokerCode)
	}
	priceType := "LIMIT"
	if in.PriceType != nil {
		priceType = *in.PriceType
	}
	price := jv.OrZero(in.Price)
	if in.OrderType == nil || (*in.OrderType != "BUY" && *in.OrderType != "SELL") {
		return Response{}, httpx.ErrOrderTypeInvalid
	}
	if in.Quantity <= 0 {
		return Response{}, httpx.ErrOrderQuantity
	}
	slog.InfoContext(ctx, "[OrderService] 주문 요청", "userId", userID, "broker", key.BrokerCode, "stock", strOr(in.StockCode),
		"type", *in.OrderType, "qty", in.Quantity, "price", price.String(), "tradingEnabled", s.trading)
	out := Response{BrokerCode: key.BrokerCode, StockCode: in.StockCode, OrderType: in.OrderType, PriceType: priceType,
		Quantity: in.Quantity, Price: price}
	if !s.trading {
		slog.WarnContext(ctx, "[OrderService] 실제 거래 비활성 — 모의 응답 반환")
		id := "MOCK-" + key.BrokerCode + "-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
		out.OrderID, out.Status = &id, "MOCK"
		out.Message = "모의 주문 처리됨 (실제 거래 비활성 — invest.trading.enabled=false)"
		out.OrderedAt = jv.LocalDateTime(httpx.Now())
		return out, nil
	}
	code := key.BrokerCode
	client, err := s.clients.Get(&code)
	if err != nil {
		return Response{}, err
	}
	appKey, err := s.cipher.Decrypt(key.AppKey)
	if err != nil {
		return Response{}, err
	}
	appSecret, err := s.cipher.Decrypt(key.AppSecret)
	if err != nil {
		return Response{}, err
	}
	res, err := client.PlaceOrder(ctx, appKey, appSecret, key.AccountNo, in.StockCode, in.OrderType, &priceType, in.Quantity, &price)
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[OrderService] 주문 결과", "broker", code, "orderId", strOr(res.OrderID), "status", res.Status)
	out.OrderID, out.Status, out.Message = res.OrderID, res.Status, res.Message
	out.OrderedAt = jv.LocalDateTime(httpx.Now())
	return out, nil
}

func strOr(p *string) string {
	if p == nil {
		return "null"
	}
	return *p
}

// Handler serves POST /api/v1/invest/orders (OrderController).
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/invest/orders", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Post("/", h.place)
	})
}

// ReadRequest reads OrderRequest with Jackson's coercion.
func ReadRequest(b jv.Body) (Request, error) {
	var in Request
	var err error
	for _, f := range []struct {
		name string
		dst  **string
	}{{"brokerKeyId", &in.BrokerKeyID}, {"stockCode", &in.StockCode}, {"orderType", &in.OrderType}, {"priceType", &in.PriceType}} {
		if *f.dst, err = b.Str(f.name); err != nil {
			return Request{}, httpx.ErrUnreadable
		}
	}
	if in.Quantity, err = b.Long("quantity"); err != nil {
		return Request{}, httpx.ErrUnreadable
	}
	if in.Price, err = b.Decimal("price"); err != nil {
		return Request{}, httpx.ErrUnreadable
	}
	return in, nil
}

func (h *Handler) place(w http.ResponseWriter, r *http.Request) {
	b, err := httpx.Body(w, r)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	in, err := ReadRequest(b)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	userID := authheader.From(r.Context()).ID
	slog.InfoContext(r.Context(), "[OrderController] 주문 요청", "userId", userID, "brokerKeyId", strOr(in.BrokerKeyID),
		"stock", strOr(in.StockCode), "type", strOr(in.OrderType))
	out, err := h.svc.Place(r.Context(), userID, in)
	httpx.Reply(w, r, out, err)
}
