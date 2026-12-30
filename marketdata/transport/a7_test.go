package transport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func fullActor() app.Actor {
	rights := map[string]bool{}
	for _, r := range []string{"read", "plan", "fetch", "control", "probe", "sample", "export", "curate", "compute", "diagnose", "report", "delete"} {
		rights[r] = true
	}
	return app.Actor{ID: "actor_full", Rights: rights}
}

func TestA7AllOperationsParityHTTPMCP(t *testing.T) {
	svc := testService()
	actor := fullActor()
	all := svc.Registry.All()
	// 03 table + 09 recipe operations = 37 IDs plus snapshots_list and
	// artifact_download from download-infokarte-plan §6 Phase 1 = 39,
	// plus profile_stock_get and profile_load from infokarte-profilbestand
	// §1/§4 = 41. WHY: neue Lese-/Ladeoperationen sind Teil des
	// genehmigten Vertrags, nicht regressiver Zuwachs.
	if len(all) != 41 {
		t.Fatalf("registry=%d want 41 (03+09+download-infokarte+profilbestand)", len(all))
	}
	for _, op := range all {
		if !op.Implemented {
			t.Fatalf("operation %s not implemented in A7", op.ID)
		}
	}
	bridge := MCPBridge{Svc: svc}
	opts := HandlerOptions{
		AllowedHosts:   []string{"127.0.0.1:1"},
		AllowedOrigins: []string{"http://127.0.0.1:1"},
		CSRFToken:      "tok_123",
	}
	resolved := actor
	handler := NewSecureHandler(svc, func(r *http.Request) app.Actor { return resolved }, opts)
	srv := httptest.NewServer(handler)
	defer srv.Close()

	// Invalid params on every operation must produce the SAME fachliche
	// error object over both channels (schema gate first, no side effect).
	for _, op := range all {
		mcp := bridge.Call(actor, op.ID, map[string]any{"__unknown__": 1})
		if mcp.Error == nil || mcp.Error.Code != string(domain.ErrInvalidInput) {
			t.Fatalf("%s MCP unknown param: %+v", op.ID, mcp.Error)
		}
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/"+op.ID, bytes.NewBufferString(`{"__unknown__":1}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "127.0.0.1:1"
		req.Header.Set("Origin", "http://127.0.0.1:1")
		req.Header.Set("X-CSRF-Token", "tok_123")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var e domain.AppError
		derr := json.NewDecoder(resp.Body).Decode(&e)
		resp.Body.Close()
		if derr != nil || resp.StatusCode != 400 || e.Code != domain.ErrInvalidInput {
			t.Fatalf("%s HTTP unknown param: status=%d err=%+v decode=%v", op.ID, resp.StatusCode, e, derr)
		}
	}
	// Missing rights must be denied identically on both channels.
	// WHY schema-first gate: supply schema-valid params so the gate
	// reaches the rights check rather than stopping at required fields.
	noRights := app.Actor{ID: "actor_none", Rights: map[string]bool{}}
	resolved = noRights
	for _, op := range all {
		params := validParams(op)
		mcp := bridge.Call(noRights, op.ID, params)
		if mcp.Error == nil || mcp.Error.Code != string(domain.ErrForbidden) {
			t.Fatalf("%s MCP missing right: %+v", op.ID, mcp.Error)
		}
		body, _ := json.Marshal(params)
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/"+op.ID, bytes.NewBuffer(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "127.0.0.1:1"
		req.Header.Set("Origin", "http://127.0.0.1:1")
		req.Header.Set("X-CSRF-Token", "tok_123")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var e domain.AppError
		derr := json.NewDecoder(resp.Body).Decode(&e)
		resp.Body.Close()
		if derr != nil || resp.StatusCode != 403 || e.Code != domain.ErrForbidden {
			t.Fatalf("%s HTTP missing right: status=%d err=%+v decode=%v", op.ID, resp.StatusCode, e, derr)
		}
	}
}

func validParams(op app.Operation) map[string]any {
	p := map[string]any{}
	for _, f := range op.Request {
		if !f.Required {
			continue
		}
		switch f.Type {
		case "string":
			v := "v1"
			if len(f.Enum) > 0 {
				v = f.Enum[0]
			}
			p[f.Name] = v
		case "integer":
			p[f.Name] = float64(1)
		case "boolean":
			p[f.Name] = true
		case "object":
			if f.Name == "range" {
				p[f.Name] = map[string]any{
					"start": "2026-01-01T00:00:00Z", "end": "2026-01-01T00:05:00Z",
				}
			} else {
				p[f.Name] = map[string]any{}
			}
		case "array":
			n := f.MinItems
			if n < 1 {
				n = 1
			}
			arr := []any{}
			for i := 0; i < n; i++ {
				if f.Enum != nil {
					arr = append(arr, f.Enum[0])
				} else {
					arr = append(arr, "v1")
				}
			}
			p[f.Name] = arr
		}
	}
	return p
}

func TestA7SecurityHeadersAndSizeCeilings(t *testing.T) {
	svc := testService()
	actor := fullActor()
	opts := HandlerOptions{
		AllowedHosts:   []string{"127.0.0.1:1"},
		AllowedOrigins: []string{"http://127.0.0.1:1"},
		CSRFToken:      "tok_123",
	}
	srv := httptest.NewServer(NewSecureHandler(svc, func(r *http.Request) app.Actor { return actor }, opts))
	defer srv.Close()

	post := func(host, origin, token string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/capabilities_list", bytes.NewBufferString(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if token != "" {
			req.Header.Set("X-CSRF-Token", token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	// Valid request: security headers and same payload as MCP.
	ok := post("127.0.0.1:1", "http://127.0.0.1:1", "tok_123")
	if ok.StatusCode != 200 || ok.Header.Get("X-Content-Type-Options") != "nosniff" ||
		ok.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("valid request: status=%d headers=%v", ok.StatusCode, ok.Header)
	}
	ok.Body.Close()
	for name, resp := range map[string]*http.Response{
		"host":   post("evil.example:1", "http://127.0.0.1:1", "tok_123"),
		"origin": post("127.0.0.1:1", "http://evil.example", "tok_123"),
		"csrf":   post("127.0.0.1:1", "http://127.0.0.1:1", "wrong"),
	} {
		if resp.StatusCode != 403 {
			t.Fatalf("%s must be 403, got %d", name, resp.StatusCode)
		}
		resp.Body.Close()
	}
	// MCP 64 KiB ceiling reported as LIMIT, never truncated JSON.
	big := map[string]any{}
	for i := 0; i < 20000; i++ {
		big[fmt.Sprintf("k%05d", i)] = i
	}
	env, _ := svc.Dispatch(app.Request{OperationID: "capabilities_list", Actor: actor, Params: map[string]any{}})
	env.Result = big
	if _, aerr := CheckMCPSize(env); aerr == nil || aerr.Code != domain.ErrLimit {
		t.Fatalf("MCP ceiling: %+v", aerr)
	}
}
