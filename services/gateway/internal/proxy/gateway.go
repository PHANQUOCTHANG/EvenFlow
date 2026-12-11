package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eventflow/eventflow/libs/go/authx"
	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/otelx"
	"github.com/eventflow/eventflow/services/gateway/internal/clientip"
	"github.com/eventflow/eventflow/services/gateway/internal/config"
	"github.com/eventflow/eventflow/services/gateway/internal/ratelimit"
)

// Loai loi RFC 7807 cua gateway: client dua vao "type", khong dua vao "detail".
const (
	ProblemUnauthorized = "/problems/unauthorized"
	ProblemTokenExpired = "/problems/token-expired"
	ProblemForbidden    = "/problems/forbidden"
	ProblemRateLimited  = "/problems/rate-limited"
	ProblemNotFound     = "/problems/not-found"
	ProblemTooLarge     = "/problems/payload-too-large"
	ProblemUpstream     = "/problems/upstream-unavailable"
)

// Gateway ghep bang route voi xac thuc, gioi han toc do, load shedding, circuit breaker va reverse proxy.
type Gateway struct {
	secret   []byte
	proxies  map[string]http.Handler
	limiters map[string]*ratelimit.Limiter
	shedder  *httpx.LoadShedder
	breakers map[string]*httpx.CircuitBreaker
	maxBody  int64
	ips      *clientip.Resolver
	now      func() time.Time
	log      *slog.Logger
}

// Option tuy chinh Gateway (cho test).
type Option func(*Gateway)

// WithClock thay dong ho dung de xac minh token, dem gioi han toc do va circuit breaker.
func WithClock(now func() time.Time) Option {
	return func(g *Gateway) { g.now = now }
}

// New dung handler hoan chinh cua gateway tu cau hinh.
func New(cfg *config.Config, log *slog.Logger, opts ...Option) (http.Handler, error) {
	g := &Gateway{
		secret:   []byte(cfg.JWTSecret),
		proxies:  map[string]http.Handler{},
		limiters: map[string]*ratelimit.Limiter{},
		breakers: map[string]*httpx.CircuitBreaker{},
		maxBody:  cfg.MaxBodyBytes,
		ips:      clientip.New(cfg.TrustedProxies),
		now:      time.Now,
		log:      log,
	}
	for _, o := range opts {
		o(g)
	}
	if cfg.Shed.Enabled {
		g.shedder = newLoadShedder(cfg.Shed, g.now)
	}
	for name, u := range cfg.Upstreams {
		var cb *httpx.CircuitBreaker
		if cfg.CircuitBreaker.Enabled {
			cb = newUpstreamBreaker(name, cfg.CircuitBreaker, g.now, log)
			g.breakers[name] = cb
			otelx.RecordCircuitState("gateway", name, httpx.StateClosed)
		}
		g.proxies[name] = newReverseProxy(name, u, cb, log)
	}
	for class, r := range cfg.Rates {
		g.limiters[class] = ratelimit.New(r.PerSecond, r.Burst, g.now)
	}

	mux := http.NewServeMux()
	httpx.Health(mux)
	for _, rt := range Routes() {
		h, err := g.routeHandler(rt)
		if err != nil {
			return nil, err
		}
		mux.Handle(rt.Pattern, h)
	}
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteProblemType(w, http.StatusNotFound, ProblemNotFound, "khong tim thay duong dan")
	}))

	return httpx.Chain(mux,
		httpx.RequestID(),
		securityHeaders,
		CORS(cfg.AllowedOrigins),
		// Sau moi middleware tao ban sao request (de route khop trong span), truoc AccessLog (log mang trace_id).
		otelx.HTTP("gateway"),
		httpx.AccessLog(log),
		httpx.Recover(log),
	), nil
}

func (g *Gateway) routeHandler(rt Route) (http.Handler, error) {
	if rt.Access == Blocked {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			httpx.WriteProblemType(w, http.StatusNotFound, ProblemNotFound, "khong tim thay duong dan")
		}), nil
	}
	upstream, ok := g.proxies[rt.Upstream]
	if !ok {
		return nil, fmt.Errorf("route %q tro toi upstream %q chua cau hinh", rt.Pattern, rt.Upstream)
	}
	limiter, ok := g.limiters[rt.Rate]
	if !ok {
		return nil, fmt.Errorf("route %q dung lop gioi han %q chua cau hinh", rt.Pattern, rt.Rate)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 0. Load shedding theo muc uu tien (EV-193): shed endpoint phu (Low) truoc khi qua tai,
		// giu luong Critical (queue/status, payment/webhook) va dung Track(w) de giu Flusher cho SSE.
		if g.shedder != nil {
			isStream := rt.IsStream || strings.HasSuffix(r.URL.Path, "/stream")
			release, allowed, retryAfter := g.shedder.Acquire(rt.Priority, isStream)
			if !allowed {
				otelx.RecordLoadShed("gateway", rt.Priority.String(), rt.Pattern)
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				httpx.WriteProblemType(w, http.StatusServiceUnavailable, httpx.ProblemOverloaded, "he thong dang qua tai, vui long thu lai sau")
				return
			}
			sw := httpx.Track(w)
			w = sw
			defer func() {
				release(sw.StatusCode() < http.StatusBadGateway)
				otelx.SetInFlight("gateway", rt.Priority.String(), g.shedder.InFlight())
			}()
		}

		// 1. Khong tin bat ky danh tinh nao client tu khai, ke ca tren route cong khai.
		authx.StripIdentityHeaders(r.Header)

		// 2. Xac thuc.
		principal, authErr := g.authenticate(r)
		if rt.Access == Authenticated {
			if principal == nil {
				writeUnauthorized(w, authErr)
				return
			}
			if len(rt.Roles) > 0 && !slices.Contains(rt.Roles, principal.Role) {
				httpx.WriteProblemType(w, http.StatusForbidden, ProblemForbidden, "ban khong co quyen goi duong dan nay")
				return
			}
		}

		// 3. Gioi han toc do: theo nguoi neu da dang nhap, nguoc lai theo IP. Lop auth luon theo
		// IP: muc dich la chan do mat khau tu mot may. IP chi lay tu X-Forwarded-For khi peer la
		// proxy tin cay (TRUSTED_PROXY_CIDRS).
		ip, fromXFF := g.ips.Resolve(r.RemoteAddr, r.Header.Values("X-Forwarded-For"))
		if ok, wait := limiter.Allow(rateKey(rt, r, principal, ip)); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
			httpx.WriteProblemType(w, http.StatusTooManyRequests, ProblemRateLimited, "qua nhieu request, vui long thu lai sau")
			return
		}

		// 4. Gan danh tinh da xac minh va chuyen tiep.
		if principal != nil {
			authx.SetIdentityHeaders(r.Header, *principal)
		}
		if id := httpx.RequestIDFrom(r.Context()); id != "" {
			r.Header.Set(httpx.RequestIDHeader, id)
		}
		if r.ContentLength > g.maxBody {
			httpx.WriteProblemType(w, http.StatusRequestEntityTooLarge, ProblemTooLarge, "noi dung request qua lon")
			return
		}
		if fromXFF {
			// Rewrite doc lai IP nay de gui upstream dung client that, bo moi phan tu khac.
			r = r.WithContext(context.WithValue(r.Context(), forwardedClientKey{}, ip))
		}
		if r.Body != nil && r.Body != http.NoBody {
			// Body chunked khong khai Content-Length: cat o day, upstream nhan loi doc body.
			r.Body = http.MaxBytesReader(w, r.Body, g.maxBody)
		}
		upstream.ServeHTTP(w, r)
	}), nil
}

var errNoToken = errors.New("thieu access token")

// authenticate tra Principal neu request mang access token hop le. Khong co header thi
// (nil, errNoToken); token hong thi (nil, loi xac minh).
func (g *Gateway) authenticate(r *http.Request) (*authx.Principal, error) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return nil, errNoToken
	}
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return nil, authx.ErrInvalidAccessToken
	}
	claims, err := authx.VerifyAccessToken(g.secret, strings.TrimSpace(token), g.now())
	if err != nil {
		return nil, err
	}
	p := authx.Principal{ID: claims.Subject, Role: claims.Role, Verified: claims.Verified, DeviceID: claims.DeviceID}
	if !p.Valid() {
		return nil, authx.ErrInvalidAccessToken
	}
	return &p, nil
}

func writeUnauthorized(w http.ResponseWriter, err error) {
	if errors.Is(err, authx.ErrExpiredAccessToken) {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", error_description="token expired"`)
		httpx.WriteProblemType(w, http.StatusUnauthorized, ProblemTokenExpired, "phien dang nhap da het han, hay lam moi token")
		return
	}
	w.Header().Set("WWW-Authenticate", `Bearer`)
	httpx.WriteProblemType(w, http.StatusUnauthorized, ProblemUnauthorized, "can dang nhap")
}

func rateKey(rt Route, r *http.Request, p *authx.Principal, ip string) string {
	key := "ip:" + ip
	if p != nil && rt.Rate != config.RateAuth {
		key = "id:" + p.ID
	}
	// Poll phong cho dem rieng tung su kien: mot nguoi xep hang hai su kien khong bi chan oan.
	if ev := r.PathValue("eventID"); ev != "" && rt.Rate == config.RateQueuePoll {
		key += "|" + ev
	}
	return key
}

// forwardedClientKey giu IP client lay tu X-Forwarded-For cua proxy tin cay.
type forwardedClientKey struct{}

// newReverseProxy chuyen tiep toi target. Rewrite (khac Director) tu xoa X-Forwarded-* do
// client gui truoc khi gan lai, nen client khong gia duoc IP qua header. Khi IP client lay tu
// X-Forwarded-For cua proxy tin cay, upstream nhan dung mot phan tu la IP do.
// clientIPHeaders la cac header mang IP client ma gateway khong dat; client gui thi bi xoa.
var clientIPHeaders = []string{"Forwarded", "X-Real-IP", "True-Client-IP", "X-Original-Forwarded-For", "CF-Connecting-IP"}

func newLoadShedder(cfg config.ShedConfig, now func() time.Time) *httpx.LoadShedder {
	var th map[httpx.Priority]float64
	if cfg.LowRatio > 0 || cfg.NormalRatio > 0 || cfg.HighRatio > 0 {
		th = map[httpx.Priority]float64{}
		if cfg.LowRatio > 0 {
			th[httpx.PriorityLow] = cfg.LowRatio
		}
		if cfg.NormalRatio > 0 {
			th[httpx.PriorityNormal] = cfg.NormalRatio
		}
		if cfg.HighRatio > 0 {
			th[httpx.PriorityHigh] = cfg.HighRatio
		}
	}
	return httpx.NewLoadShedder(httpx.ShedConfig{
		MaxInFlight:       cfg.MaxInFlight,
		Thresholds:        th,
		OverloadLatency:   cfg.OverloadLatency,
		RetryAfterSeconds: cfg.RetryAfterSeconds,
		Clock:             now,
		OnDecision: func(p httpx.Priority, allowed bool, inFlight int) {
			if allowed {
				otelx.SetInFlight("gateway", p.String(), inFlight)
			}
		},
	})
}

func newUpstreamBreaker(name string, cfg config.CircuitBreakerConfig, now func() time.Time, log *slog.Logger) *httpx.CircuitBreaker {
	return httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{
		Name:                name,
		FailureThreshold:    cfg.FailureThreshold,
		OpenTimeout:         cfg.OpenTimeout,
		HalfOpenMaxRequests: cfg.HalfOpenMaxRequests,
		Clock:               now,
		OnStateChange: func(up string, from, to httpx.CircuitState) {
			otelx.RecordCircuitState("gateway", up, to)
			if to == httpx.StateOpen {
				otelx.RecordCircuitTrip("gateway", up)
				log.Warn("circuit breaker da mo", "upstream", up, "from", from.String(), "to", to.String())
				return
			}
			log.Info("circuit breaker doi trang thai", "upstream", up, "from", from.String(), "to", to.String())
		},
	})
}

func newReverseProxy(name string, target *url.URL, cb *httpx.CircuitBreaker, log *slog.Logger) *httputil.ReverseProxy {
	baseTransport := http.DefaultTransport.(*http.Transport).Clone()
	baseTransport.MaxIdleConnsPerHost = 256
	baseTransport.ResponseHeaderTimeout = 30 * time.Second
	transport := httpx.NewCircuitBreakerTransport(baseTransport, cb)

	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			// Rewrite da bo Forwarded/X-Forwarded-*; cac header IP client khac cung do client gui,
			// xoa de upstream khong bao gio doc phai IP gia mao (chi tin X-Forwarded-For).
			for _, h := range clientIPHeaders {
				pr.Out.Header.Del(h)
			}
			pr.SetXForwarded()
			if ip, ok := pr.In.Context().Value(forwardedClientKey{}).(string); ok {
				pr.Out.Header.Set("X-Forwarded-For", ip)
			}
			// Noi trace sang service phia sau (traceparent) de mot yeu cau la mot trace.
			otelx.InjectHTTP(pr.In.Context(), pr.Out.Header)
		},
		Transport: transport,
		// SSE (queue/stream, vneid/sse): day tung su kien ngay, khong gom buffer.
		FlushInterval: -1,
		// CORS chi do gateway quyet. Service cu (identity) tu dat "*", de lai se thanh hai gia
		// tri va trinh duyet tu choi.
		ModifyResponse: func(resp *http.Response) error {
			for k := range resp.Header {
				if strings.HasPrefix(k, "Access-Control-") {
					resp.Header.Del(k)
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return // client da ngat
			}
			var openErr *httpx.CircuitOpenError
			if errors.As(err, &openErr) {
				otelx.RecordCircuitRejected("gateway", name)
				secs := max(int(math.Ceil(openErr.RetryAfter.Seconds())), 1)
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				httpx.WriteProblemType(w, http.StatusServiceUnavailable, ProblemUpstream, "dich vu tam thoi khong san sang")
				return
			}
			log.Error("upstream loi", "upstream", target.Host, "route", r.Pattern, "err", err,
				"request_id", httpx.RequestIDFrom(r.Context()))
			httpx.WriteProblemType(w, http.StatusBadGateway, ProblemUpstream, "dich vu tam thoi khong san sang")
		},
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// CORS cho phep trinh duyet tu cac origin da khai bao goi gateway. Preflight tra 204 ngay tai
// gateway, khong cham service phia sau va khong can token.
func CORS(origins []string) httpx.Middleware {
	allowAll := slices.Contains(origins, "*")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && (allowAll || slices.Contains(origins, origin)) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Add("Vary", "Origin")
				h.Set("Access-Control-Expose-Headers", "X-Request-Id, Retry-After, ETag, X-Poll-After-Ms")
				if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
					h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Request-Id, Last-Event-ID, X-Queue-Token, If-None-Match")
					h.Set("Access-Control-Max-Age", "600")
					w.WriteHeader(http.StatusNoContent)
					return
				}
			} else if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				// Origin la: tra 204 khong kem header cho phep, trinh duyet se chan.
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
