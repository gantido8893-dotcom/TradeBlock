package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gantido8893-dotcom/TradeBlock/api/internal/auth"
	"github.com/gantido8893-dotcom/TradeBlock/api/internal/sim"
	"github.com/gantido8893-dotcom/TradeBlock/api/internal/store"
)

type API struct {
	store    *store.Store
	verifier *auth.Verifier
}

func New(s *store.Store, v *auth.Verifier) *API { return &API{store: s, verifier: v} }

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": apiError{Code: code, Message: message}})
}

func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", a.handleHealth)
	mux.HandleFunc("/api/sessions", a.handleSessions)
	mux.HandleFunc("/api/sessions/", a.handleSessionSubroutes)
	mux.HandleFunc("/api/missions/", a.handleMission)
	mux.HandleFunc("/api/progress", a.handleProgress)
	return mux
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) userID(r *http.Request) (string, error) {
	return a.verifier.Verify(r.Context(), r.Header.Get("Authorization"))
}

func (a *API) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		return
	}
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	sess, err := a.store.CreateSession(r.Context(), userID, "demo-usd")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal_error", "Could not start a session. Please try again.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"session": sess})
}

func (a *API) handleSessionSubroutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/sessions/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeErr(w, http.StatusNotFound, "not_found", "Session not found.")
		return
	}
	id := parts[0]
	rest := parts[1:]

	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		a.getSession(w, r, id)
	case len(rest) == 1 && rest[0] == "step" && r.Method == http.MethodPost:
		a.stepSession(w, r, id)
	case len(rest) == 1 && rest[0] == "orders" && r.Method == http.MethodPost:
		a.placeOrder(w, r, id)
	case len(rest) == 1 && rest[0] == "stop" && r.Method == http.MethodPatch:
		a.moveStop(w, r, id)
	case len(rest) == 1 && rest[0] == "close" && r.Method == http.MethodPost:
		a.closeTrade(w, r, id)
	case len(rest) == 1 && rest[0] == "journal" && r.Method == http.MethodGet:
		a.journal(w, r, id)
	default:
		writeErr(w, http.StatusNotFound, "not_found", "Not found.")
	}
}

func (a *API) getSession(w http.ResponseWriter, r *http.Request, sessionID string) {
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	sess, err := a.store.GetSession(r.Context(), userID, sessionID)
	if err != nil {
		a.writeStoreErr(w, err)
		return
	}
	candles, err := a.store.CandlesUpToCursor(r.Context(), sess.ScenarioID, sess.Cursor)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal_error", "Could not load the session.")
		return
	}
	open, err := a.store.OpenTrade(r.Context(), sessionID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal_error", "Could not load the session.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": sess, "candles": candles, "open_trade": open})
}

type stepBody struct {
	ExpectedCursor *int `json:"expected_cursor"`
}

func (a *API) stepSession(w http.ResponseWriter, r *http.Request, sessionID string) {
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	var body stepBody
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	res, err := a.store.Step(r.Context(), userID, sessionID, body.ExpectedCursor)
	if err != nil {
		a.writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": res.Session, "candle": res.Candle, "closed_trade": res.Closed, "open_trade": res.Open})
}

type placeOrderBody struct {
	QtyMicro    int64  `json:"qty_micro"`
	Reason      string `json:"reason"`
	StopCents   *int64 `json:"stop_cents"`
	TargetCents *int64 `json:"target_cents"`
	MissionID   *int   `json:"mission_id"`
}

func (a *API) placeOrder(w http.ResponseWriter, r *http.Request, sessionID string) {
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	var body placeOrderBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "The order could not be read.")
		return
	}
	requireStop := body.MissionID != nil
	trade, sess, err := a.store.PlaceOrder(r.Context(), userID, sessionID, sim.OrderRequest{
		QtyMicro: body.QtyMicro, Reason: strings.TrimSpace(body.Reason), StopCents: body.StopCents, TargetCents: body.TargetCents,
	}, requireStop)
	if err != nil {
		a.writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"trade": trade, "session": sess})
}

type moveStopBody struct {
	StopCents int64 `json:"stop_cents"`
}

func (a *API) moveStop(w http.ResponseWriter, r *http.Request, sessionID string) {
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	var body moveStopBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "The stop loss value could not be read.")
		return
	}
	trade, err := a.store.MoveStop(r.Context(), userID, sessionID, body.StopCents)
	if err != nil {
		a.writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trade": trade})
}

func (a *API) closeTrade(w http.ResponseWriter, r *http.Request, sessionID string) {
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	trade, sess, err := a.store.CloseTrade(r.Context(), userID, sessionID)
	if err != nil {
		a.writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trade": trade, "session": sess})
}

func (a *API) journal(w http.ResponseWriter, r *http.Request, sessionID string) {
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	// ownership check
	if _, err := a.store.GetSession(r.Context(), userID, sessionID); err != nil {
		a.writeStoreErr(w, err)
		return
	}
	trades, err := a.store.ClosedTrades(r.Context(), sessionID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal_error", "Could not load the journal.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trades": trades})
}

type missionAnswerBody struct {
	CandleIdx int   `json:"candle_idx"`
	Open      int64 `json:"open_cents"`
	High      int64 `json:"high_cents"`
	Low       int64 `json:"low_cents"`
	Close     int64 `json:"close_cents"`
}

func (a *API) handleMission(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/missions/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 2 || parts[1] != "answer" || r.Method != http.MethodPost {
		writeErr(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	missionID, err := strconv.Atoi(parts[0])
	if err != nil || missionID < 1 || missionID > 3 {
		writeErr(w, http.StatusBadRequest, "bad_request", "Unknown mission.")
		return
	}
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	var body missionAnswerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "The answer could not be read.")
		return
	}
	if missionID != 1 {
		// missions 2/3 completion is tracked via actual actions in later phases; accept explicit completion for now.
		if err := a.store.CompleteMission(r.Context(), userID, missionID); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal_error", "Could not save mission progress.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"correct": true, "completed": true})
		return
	}
	candle, err := a.store.CandleAt(r.Context(), "demo-usd", body.CandleIdx)
	if err != nil {
		a.writeStoreErr(w, err)
		return
	}
	correct := body.Open == candle.OpenCents && body.High == candle.HighCents && body.Low == candle.LowCents && body.Close == candle.CloseCents
	if correct {
		if err := a.store.CompleteMission(r.Context(), userID, missionID); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal_error", "Could not save mission progress.")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"correct": correct, "completed": correct})
}

func (a *API) handleProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		return
	}
	userID, err := a.userID(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return
	}
	ids, err := a.store.GetProgress(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal_error", "Could not load progress.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"completed_mission_ids": ids})
}

func (a *API) writeStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not_found", "We could not find what you asked for.")
	case errors.Is(err, sim.ErrNoNextCandle):
		writeErr(w, http.StatusConflict, "no_next_candle", "There are no more candles to reveal.")
	case errors.Is(err, sim.ErrAlreadyOpenTrade):
		writeErr(w, http.StatusConflict, "already_open_trade", "You already have an open trade. Close it before opening a new one.")
	case errors.Is(err, sim.ErrInsufficientCash):
		writeErr(w, http.StatusBadRequest, "insufficient_cash", "You do not have enough virtual cash for this order.")
	case errors.Is(err, sim.ErrBadStop):
		writeErr(w, http.StatusBadRequest, "bad_stop", "A stop loss must be below the entry price.")
	case errors.Is(err, sim.ErrBadTarget):
		writeErr(w, http.StatusBadRequest, "bad_target", "A target must be above the entry price.")
	case errors.Is(err, sim.ErrQty):
		writeErr(w, http.StatusBadRequest, "bad_quantity", "Quantity must be greater than zero.")
	case errors.Is(err, sim.ErrNoOpenTrade):
		writeErr(w, http.StatusConflict, "no_open_trade", "There is no open trade to update.")
	case errors.Is(err, sim.ErrReasonRequired):
		writeErr(w, http.StatusBadRequest, "reason_required", "Please write a short reason for the trade.")
	case errors.Is(err, sim.ErrStopRequired):
		writeErr(w, http.StatusBadRequest, "stop_required", "A stop loss is required for this mission.")
	case errors.Is(err, sim.ErrStopLowered):
		writeErr(w, http.StatusBadRequest, "stop_lowered", "You cannot move a stop loss lower.")
	default:
		writeErr(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.")
	}
}

var _ = context.Background
