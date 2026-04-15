package server

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"expvar"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"signed-webhook-challenge/internal/ledger"
	"signed-webhook-challenge/internal/nonce"
	"signed-webhook-challenge/internal/signature"
	"signed-webhook-challenge/internal/telemetry"
)

const (
	headerSignature = "X-Signature"
	headerTimestamp = "X-Timestamp"
	headerNonce     = "X-Nonce"
	headerRequestID = "X-Request-ID"

	defaultMaxBodyBytes       = int64(1 << 20)
	defaultTimestampTolerance = 5 * time.Minute
)

// Config controls the HTTP server dependencies and validation settings.
type Config struct {
	Secret             []byte
	TimestampTolerance time.Duration
	MaxBodyBytes       int64
	Logger             *slog.Logger
	Metrics            *telemetry.Metrics
	Now                func() time.Time
}

// Server owns the webhook handlers and in-memory state.
type Server struct {
	secret             []byte
	timestampTolerance time.Duration
	maxBodyBytes       int64
	logger             *slog.Logger
	metrics            *telemetry.Metrics
	now                func() time.Time
	ledger             *ledger.Ledger
	nonces             *nonce.Store
}

type webhookRequest struct {
	User   string `json:"user"`
	Asset  string `json:"asset"`
	Amount string `json:"amount"`
}

type balanceResponse struct {
	User     string            `json:"user"`
	Balances map[string]string `json:"balances"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type requestIDKey struct{}

// New creates a webhook server with concurrency-safe in-memory stores.
func New(cfg Config) *Server {
	if cfg.TimestampTolerance <= 0 {
		cfg.TimestampTolerance = defaultTimestampTolerance
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = defaultMaxBodyBytes
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cfg.Metrics == nil {
		cfg.Metrics = telemetry.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Server{
		secret:             append([]byte(nil), cfg.Secret...),
		timestampTolerance: cfg.TimestampTolerance,
		maxBodyBytes:       cfg.MaxBodyBytes,
		logger:             cfg.Logger,
		metrics:            cfg.Metrics,
		now:                cfg.Now,
		ledger:             ledger.New(),
		nonces:             nonce.NewStore(cfg.TimestampTolerance),
	}
}

// Routes returns the service HTTP routes.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/webhook", s.withRequestID(http.HandlerFunc(s.handleWebhook)))
	mux.Handle("/balance/", s.withRequestID(http.HandlerFunc(s.handleBalance)))
	mux.Handle("/debug/vars", s.withRequestID(expvar.Handler()))

	return mux
}

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.writeError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}

	body, ok := s.readBody(w, r)
	if !ok {
		return
	}

	timestamp := r.Header.Get(headerTimestamp)
	if timestamp == "" {
		s.writeError(w, r, http.StatusBadRequest, "missing_timestamp", "missing X-Timestamp header")
		return
	}

	requestNonce := r.Header.Get(headerNonce)
	if requestNonce == "" {
		s.writeError(w, r, http.StatusBadRequest, "missing_nonce", "missing X-Nonce header")
		return
	}

	providedSignature := r.Header.Get(headerSignature)
	if providedSignature == "" {
		s.writeError(w, r, http.StatusUnauthorized, "missing_signature", "missing X-Signature header")
		return
	}

	now := s.now()
	if !s.timestampAllowed(w, r, timestamp, now) {
		return
	}

	if !signature.VerifyHex(s.secret, timestamp, requestNonce, body, providedSignature) {
		s.writeError(w, r, http.StatusUnauthorized, "invalid_signature", "invalid signature")
		return
	}

	payload, ok := s.parseWebhookBody(w, r, body)
	if !ok {
		return
	}

	amount, err := decimal.NewFromString(strings.TrimSpace(payload.Amount))
	if err != nil {
		s.writeError(w, r, http.StatusBadRequest, "invalid_amount", "amount must be a valid decimal string")
		return
	}

	user := strings.TrimSpace(payload.User)
	asset := strings.TrimSpace(payload.Asset)
	if user == "" {
		s.writeError(w, r, http.StatusBadRequest, "missing_user", "user is required")
		return
	}
	if asset == "" {
		s.writeError(w, r, http.StatusBadRequest, "missing_asset", "asset is required")
		return
	}

	if !s.nonces.CheckAndRecord(requestNonce, now) {
		s.writeError(w, r, http.StatusConflict, "nonce_replay", "nonce has already been used")
		return
	}

	s.ledger.Add(user, asset, amount)
	s.metrics.AddAccepted()
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleBalance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}

	const prefix = "/balance/"
	user := strings.TrimPrefix(r.URL.Path, prefix)
	if user == "" || user == r.URL.Path {
		s.writeError(w, r, http.StatusBadRequest, "missing_balance_user", "user is required")
		return
	}

	s.metrics.AddBalanceRequest()
	if err := writeJSON(w, http.StatusOK, balanceResponse{
		User:     user,
		Balances: s.ledger.Balance(user),
	}); err != nil {
		s.metrics.AddUnexpectedError()
		s.logger.Error("write_response_failed", "request_id", requestIDFromContext(r), "error", err)
	}
}

func (s *Server) readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, s.maxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err == nil {
		return body, true
	}

	var maxBytesError *http.MaxBytesError
	if errors.As(err, &maxBytesError) {
		s.writeError(w, r, http.StatusRequestEntityTooLarge, "body_too_large", "request body too large")
		return nil, false
	}

	s.logger.Error("read_body_failed", "request_id", requestIDFromContext(r), "error", err)
	s.writeError(w, r, http.StatusInternalServerError, "read_body_failed", "failed to read request body")
	return nil, false
}

func (s *Server) timestampAllowed(w http.ResponseWriter, r *http.Request, timestamp string, now time.Time) bool {
	parsed, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		s.writeError(w, r, http.StatusBadRequest, "malformed_timestamp", "X-Timestamp must be a UNIX timestamp")
		return false
	}

	requestTime := time.Unix(parsed, 0)
	delta := now.Sub(requestTime)

	if delta > s.timestampTolerance || delta < -s.timestampTolerance {
		s.writeError(w, r, http.StatusUnauthorized, "timestamp_out_of_range", "timestamp is outside the allowed tolerance")
		return false
	}

	return true
}

func (s *Server) parseWebhookBody(w http.ResponseWriter, r *http.Request, body []byte) (webhookRequest, bool) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()

	var payload webhookRequest
	if err := decoder.Decode(&payload); err != nil {
		s.writeError(w, r, http.StatusBadRequest, "malformed_json", "request body must be valid webhook JSON")
		return webhookRequest{}, false
	}

	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		s.writeError(w, r, http.StatusBadRequest, "malformed_json", "request body must contain a single JSON object")
		return webhookRequest{}, false
	}

	return payload, true
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, status int, reason string, message string) {
	if status >= http.StatusInternalServerError {
		s.metrics.AddUnexpectedError()
		s.logger.Error(
			"request_failed",
			"request_id", requestIDFromContext(r),
			"reason", reason,
			"status", status,
		)
	} else {
		s.metrics.AddRejected(reason)
		s.logger.Warn(
			"request_rejected",
			"request_id", requestIDFromContext(r),
			"reason", reason,
			"status", status,
		)
	}

	if err := writeJSON(w, status, errorResponse{Error: message}); err != nil {
		s.metrics.AddUnexpectedError()
		s.logger.Error("write_response_failed", "request_id", requestIDFromContext(r), "error", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	return json.NewEncoder(w).Encode(value)
}

func (s *Server) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := strings.TrimSpace(r.Header.Get(headerRequestID))
		if requestID == "" {
			requestID = newRequestID()
		}

		w.Header().Set(headerRequestID, requestID)
		recorder := &statusRecorder{
			ResponseWriter: w,
			status:         http.StatusOK,
		}

		started := time.Now()
		ctx := r.Context()
		ctx = withRequestID(ctx, requestID)

		next.ServeHTTP(recorder, r.WithContext(ctx))

		s.logger.Info(
			"request_complete",
			"request_id", requestID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"bytes", recorder.bytes,
			"duration_ms", time.Since(started).Milliseconds(),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wrote {
		return
	}

	r.wrote = true
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if !r.wrote {
		r.WriteHeader(http.StatusOK)
	}

	written, err := r.ResponseWriter.Write(body)
	r.bytes += written

	return written, err
}

func newRequestID() string {
	var randomBytes [16]byte
	if _, err := rand.Read(randomBytes[:]); err == nil {
		return hex.EncodeToString(randomBytes[:])
	}

	return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
}
