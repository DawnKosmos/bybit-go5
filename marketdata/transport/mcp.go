package transport

import (
	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// MCPBridge is the minimal local MCP harness (A1). WHY same Dispatch: the
// fachliche Grenze (schema, rights, budget) must be identical across
// transports (06 A7 parity goal, already binding the harness in A1).
// The real stdio bridge over the Unix socket is hardened in A7.
type MCPBridge struct {
	Svc *app.Service
}

// CallResult mirrors the MCP structured-content result.
type CallResult struct {
	Envelope app.Envelope `json:"envelope"`
	Error    *ErrorBody   `json:"error,omitempty"`
}

// Call invokes one operation with the bridge's authenticated actor.
func (b MCPBridge) Call(actor app.Actor, operationID string, params map[string]any) CallResult {
	env, aerr := b.Svc.Dispatch(app.Request{OperationID: operationID, Actor: actor, Params: params})
	if aerr != nil {
		return CallResult{Envelope: env, Error: toErrorBody(aerr)}
	}
	return CallResult{Envelope: env}
}

func toErrorBody(e *domain.AppError) *ErrorBody {
	return &ErrorBody{
		Code:      string(e.Code),
		Message:   e.Message,
		Field:     e.Field,
		Retryable: e.Retryable,
		IsError:   true,
	}
}
