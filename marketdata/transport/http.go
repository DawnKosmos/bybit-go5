package transport

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ActorResolver extracts the actor from the authenticated channel.
// WHY: the actor never comes from request JSON (03 security contract).
// The A1 harness resolver is injected by cmd wiring (A7 hardens it to the
// operator session / socket peer credentials); tests inject fake actors.
type ActorResolver func(r *http.Request) app.Actor

// NewHandler serves POST /api/v1/{operation} (03). Reads use POST for
// structured filters. Loopback/origin/CSRF hardening is A7; the harness
// keeps the fachliche Grenze identical to MCP below.
func NewHandler(svc *app.Service, resolve ActorResolver) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		// WHY sichtbarer Fehler statt abgebrochener Verbindung: net/http
		// schließt bei einem Panic die TCP-Verbindung ohne Antwort, was im
		// Browser nur als „NetworkError when attempting to fetch resource"
		// erscheint. Ein unerwarteter Panic wird geloggt und als Fachfehler
		// mit Code sichtbar zurückgegeben (kein Verschweigen der Ursache).
		defer func() {
			if v := recover(); v != nil {
				log.Printf("api/v1 panic in %s: %v", r.URL.Path, v)
				writeErr(w, &domain.AppError{
					Code: domain.ErrStorageBlocked,
					Message: "unerwarteter interner Fehler; Ursache im Serverlog",
				})
			}
		}()
		op := r.URL.Path[len("/api/v1/"):]
		if r.Method != http.MethodPost {
			writeErr(w, &domain.AppError{Code: domain.ErrInvalidInput, Message: "POST required"})
			return
		}
		params, perr := decodeRequestObject(w, r)
		if perr != nil {
			writeErr(w, perr)
			return
		}
		actor := resolve(r)
		env, aerr := svc.Dispatch(app.Request{OperationID: op, Actor: actor, Params: params})
		if aerr != nil {
			writeErr(w, aerr)
			return
		}
		writeJSON(w, http.StatusOK, env)
	})
	return mux
}

// decodeRequestObject reads exactly one JSON object from the body.
// WHY MaxBytesReader + EOF check (task 07): a plain LimitReader+ReadAll
// silently truncated oversized bodies (then failed confusingly), and a
// single Decode accepts trailing garbage or a second JSON value that
// would be ignored — ambiguous requests must be refused, not guessed.
// An empty body remains valid and yields empty params (existing
// clients POST {}-less bodies for parameter-free operations).
func decodeRequestObject(w http.ResponseWriter, r *http.Request) (map[string]any, *domain.AppError) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxHTTPBytes)
	dec := json.NewDecoder(r.Body)
	params := map[string]any{}
	if err := dec.Decode(&params); err != nil {
		if errors.Is(err, io.EOF) {
			return params, nil // empty body: no params
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, domain.InvalidInput("body", "request body exceeds 1 MiB")
		}
		return nil, domain.InvalidInput("params", "request body must be a JSON object")
	}
	if params == nil {
		// WHY: JSON null decodes into a nil map without error; null is
		// not the documented object shape.
		return nil, domain.InvalidInput("params", "request body must be a JSON object")
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		// WHY not EOF: a second value or trailing garbage means the
		// request does not consist of exactly one JSON object.
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, domain.InvalidInput("body", "request body exceeds 1 MiB")
		}
		return nil, domain.InvalidInput("params", "request body must contain exactly one JSON object")
	}
	return params, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, e *domain.AppError) {
	writeJSON(w, e.Code.HTTPStatus(), e)
}

// ErrorBody is the MCP-side fachliches Fehlerobjekt (same shape as HTTP).
type ErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Field     string `json:"field,omitempty"`
	Retryable bool   `json:"retryable"`
	IsError   bool   `json:"isError"`
}
