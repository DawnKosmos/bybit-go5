package domain

import "time"

// WHY: Fehlerkoerper und HTTP-Zuordnung sind der gemeinsame Vertrag beider
// Transports (03-operationen.md "Zugriff und Fehler"). Ein Fehler ohne
// sichtbaren Code wuerde HTTP- und MCP-Verhalten auseinanderlaufen lassen.
type ErrorCode string

const (
	ErrInvalidInput    ErrorCode = "INVALID_INPUT"
	ErrUnauthenticated ErrorCode = "UNAUTHENTICATED"
	ErrForbidden       ErrorCode = "FORBIDDEN"
	ErrNotFound        ErrorCode = "NOT_FOUND"
	ErrStalePlan       ErrorCode = "STALE_PLAN"
	ErrInvalidState    ErrorCode = "INVALID_STATE"
	ErrKeyReuse        ErrorCode = "KEY_REUSE"
	ErrReferenced      ErrorCode = "REFERENCED"
	ErrExpired         ErrorCode = "EXPIRED"
	ErrLimit           ErrorCode = "LIMIT"
	ErrUnavailable     ErrorCode = "UNAVAILABLE"
	ErrQualityGate     ErrorCode = "QUALITY_GATE"
	ErrRateLimited     ErrorCode = "RATE_LIMITED"
	ErrProviderDown    ErrorCode = "PROVIDER_DOWN"
	ErrStorageBlocked  ErrorCode = "STORAGE_BLOCKED"
)

func (c ErrorCode) HTTPStatus() int {
	switch c {
	case ErrInvalidInput:
		return 400
	case ErrUnauthenticated:
		return 401
	case ErrForbidden:
		return 403
	case ErrNotFound:
		return 404
	case ErrStalePlan, ErrInvalidState, ErrKeyReuse, ErrReferenced:
		return 409
	case ErrExpired:
		return 410
	case ErrLimit:
		return 413
	case ErrUnavailable, ErrQualityGate:
		return 422
	case ErrRateLimited:
		return 429
	case ErrProviderDown, ErrStorageBlocked:
		return 503
	default:
		return 500
	}
}

// AppError is the only error shape crossing the transport boundary.
// WHY: MCP bildet Fachfehler als isError mit gleichem Code ab (03); interne
// Stacktraces duerfen nie nach aussen sichtbar werden.
type AppError struct {
	Code           ErrorCode  `json:"code"`
	Message        string     `json:"message"`
	Field          string     `json:"field,omitempty"`
	Retryable      bool       `json:"retryable"`
	RetryAt        *time.Time `json:"retryAt,omitempty"`
	CurrentVersion *int64     `json:"currentVersion,omitempty"`
	RequestID      string     `json:"requestId,omitempty"`
}

func (e *AppError) Error() string { return string(e.Code) + ": " + e.Message }

func NewError(code ErrorCode, msg string) *AppError {
	return &AppError{Code: code, Message: msg}
}

func InvalidInput(field, msg string) *AppError {
	return &AppError{Code: ErrInvalidInput, Message: msg, Field: field}
}

func Forbidden(msg string) *AppError {
	return &AppError{Code: ErrForbidden, Message: msg}
}

func Unavailable(op string) *AppError {
	return &AppError{Code: ErrUnavailable, Message: "operation not yet implemented: " + op}
}
