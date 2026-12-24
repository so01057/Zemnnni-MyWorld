// Package platform reads the service settings from the environment. Spring Boot did this
// through application.yml; here it is one struct read once at startup.
package platform

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting. Secrets have no defaults: a missing DB_PASSWORD stays empty,
// which only works against the local trust-auth Postgres, and a missing INVEST_ENCRYPTION_KEY
// stops the service at startup, as it did in Java.
type Config struct {
	Port       string
	DBURL      string
	DBUser     string
	DBPassword string
	// Redis carries the user-withdrawn events. When it is down the consumer retries.
	RedisHost       string
	RedisPort       string
	RedisPassword   string
	WithdrawalEvery time.Duration

	// EncryptionKey encrypts broker keys and Kakao tokens (myworld.encryption.key).
	EncryptionKey string
	// TradingEnabled sends orders to the brokers (invest.trading.enabled). Off: mock answers.
	TradingEnabled bool

	Kakao Kakao
	Mail  Mail
	// URLs of the outside services. Tests point them at local fakes.
	URLs URLs
	// StockSyncOnStart fills an empty stock master from KIND and Nasdaq at startup.
	StockSyncOnStart bool
	// QuoteRealtime pushes Toss realtime trade prices into the dashboard stream
	// (INVEST_QUOTE_REALTIME, on unless "false"). Off: the stream runs on its periodic round only.
	QuoteRealtime bool
}

// Kakao is the Kakao Developers app (invest.kakao.*).
type Kakao struct {
	AppKey      string
	AppSecret   string
	RedirectURI string
	FrontendURL string
}

// Mail is the SMTP account the morning brief is sent from (spring.mail.*, myworld.mail.from).
type Mail struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

// URLs are the base URLs of every outside API the Java service called.
type URLs struct {
	Toss, KIS, Kiwoom string
	// TossWS is the Toss realtime WebSocket endpoint.
	TossWS              string
	Yahoo, Naver        string
	KIND, Nasdaq        string
	KakaoAuth, KakaoAPI string
}

// DefaultURLs are the production endpoints, the same as application.yml and the Java constants.
func DefaultURLs() URLs {
	return URLs{
		Toss:      "https://openapi.tossinvest.com",
		KIS:       "https://openapi.koreainvestment.com:9443",
		Kiwoom:    "https://api.kiwoom.com",
		TossWS:    "wss://openapi-ws.tossinvest.com/ws/v1",
		Yahoo:     "https://query1.finance.yahoo.com",
		Naver:     "https://polling.finance.naver.com",
		KIND:      "https://kind.krx.co.kr",
		Nasdaq:    "https://www.nasdaqtrader.com",
		KakaoAuth: "https://kauth.kakao.com",
		KakaoAPI:  "https://kapi.kakao.com",
	}
}

// urls are the production endpoints, except the two Toss ones a local check points at a fake
// server: TOSS_API_URL (token and account calls) and TOSS_WS_URL (realtime quotes).
func urls() URLs {
	u := DefaultURLs()
	u.Toss = env("TOSS_API_URL", u.Toss)
	u.TossWS = env("TOSS_WS_URL", u.TossWS)
	return u
}

// Load reads the environment, with local-stack defaults for everything that is not secret.
func Load() Config {
	return Config{
		Port:            env("PORT", "8083"),
		DBURL:           env("DB_URL", "postgres://localhost:55432/myworld_invest?sslmode=disable"),
		DBUser:          env("DB_USERNAME", "myworld_invest"),
		DBPassword:      os.Getenv("DB_PASSWORD"),
		RedisHost:       env("REDIS_HOST", "localhost"),
		RedisPort:       env("REDIS_PORT", "56379"),
		RedisPassword:   os.Getenv("REDIS_PASSWORD"),
		WithdrawalEvery: millis("WITHDRAWAL_CONSUME_INTERVAL_MS", 30*time.Second),
		EncryptionKey:   os.Getenv("INVEST_ENCRYPTION_KEY"),
		TradingEnabled:  strings.EqualFold(os.Getenv("INVEST_TRADING_ENABLED"), "true"),
		Kakao: Kakao{
			AppKey:      os.Getenv("KAKAO_APP_KEY"),
			AppSecret:   os.Getenv("KAKAO_APP_SECRET"),
			RedirectURI: os.Getenv("KAKAO_REDIRECT_URI"),
			FrontendURL: os.Getenv("INVEST_FRONTEND_URL"),
		},
		Mail: Mail{
			Host:     env("MAIL_HOST", "smtp.gmail.com"),
			Port:     env("MAIL_PORT", "587"),
			Username: os.Getenv("MAIL_USERNAME"),
			Password: os.Getenv("MAIL_PASSWORD"),
			From:     env("MAIL_FROM", "noreply@zemnnni.com"),
		},
		URLs:             urls(),
		StockSyncOnStart: !strings.EqualFold(os.Getenv("STOCK_SYNC_ON_START"), "false"),
		QuoteRealtime:    !strings.EqualFold(os.Getenv("INVEST_QUOTE_REALTIME"), "false"),
	}
}

// Check refuses a TOSS_API_URL the broker token must not be sent to: only https, or http to
// this machine (a local fake). An address with user info, another scheme or no host is refused.
// The error names the setting only, never its value.
func (c Config) Check() error {
	if TokenURL(c.URLs.Toss, "https", "http") {
		return nil
	}
	return errTossAPIURL
}

// TokenURL reports an address the broker token may be sent to: the encrypted scheme, or the
// plain one to this machine (a local fake), with a host and without user info. TOSS_API_URL and
// TOSS_WS_URL share it.
func TokenURL(raw, encrypted, plain string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	return u.Scheme == encrypted || (u.Scheme == plain && Loopback(u.Hostname()))
}

var errTossAPIURL = errors.New("TOSS_API_URL must be https, or http to localhost or a loopback address, without user info")

// Loopback reports a host that is this machine: localhost or a loopback IP.
func Loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func millis(key string, fallback time.Duration) time.Duration {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return fallback
}
