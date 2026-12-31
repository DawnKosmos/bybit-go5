package bybit

// Regression cover for task 05: GET and POST must treat every non-2xx
// status and every non-zero Bybit retCode as an error, and decode
// failures must stay visible/wrapped instead of being masked.

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DawnKosmos/bybit-go5/models"
)

func errorMockServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGETNon2xxWithBybitCode(t *testing.T) {
	srv := errorMockServer(t, 500, `{"retCode":10001,"retMsg":"invalid parameter","time":1,"result":{}}`)
	c := mockClient(t, srv)
	var respBody models.Response[models.GetAccountInfoResponse]
	err := c.GET("/v5/account/info", nil, &respBody)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err=%v want *APIError", err)
	}
	if apiErr.StatusCode != 500 || apiErr.Code != 10001 || apiErr.Msg != "invalid parameter" {
		t.Fatalf("apiErr=%+v", apiErr)
	}
}

func TestGETNon2xxPlainTextKeepsDecodeError(t *testing.T) {
	srv := errorMockServer(t, 403, `Forbidden`)
	c := mockClient(t, srv)
	var respBody models.Response[models.GetAccountInfoResponse]
	err := c.GET("/v5/account/info", nil, &respBody)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 403 {
		t.Fatalf("err=%v want APIError 403", err)
	}
	var synErr *json.SyntaxError
	if !errors.As(err, &synErr) {
		t.Fatalf("err=%v want wrapped decode (syntax) error", err)
	}
}

func TestGET200BybitErrorCode(t *testing.T) {
	srv := errorMockServer(t, 200, `{"retCode":20001,"retMsg":"order not found","time":1,"result":{}}`)
	c := mockClient(t, srv)
	var respBody models.Response[models.GetAccountInfoResponse]
	err := c.GET("/v5/account/info", nil, &respBody)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 20001 || apiErr.StatusCode != 200 {
		t.Fatalf("err=%v want APIError code 20001", err)
	}
}

func TestGET200InvalidJSONDecodePreserved(t *testing.T) {
	srv := errorMockServer(t, 200, `{"retCode":`)
	c := mockClient(t, srv)
	var respBody models.Response[models.GetAccountInfoResponse]
	err := c.GET("/v5/account/info", nil, &respBody)
	if err == nil {
		t.Fatal("want decode error")
	}
	var synErr *json.SyntaxError
	if !errors.As(err, &synErr) {
		t.Fatalf("err=%v want wrapped *json.SyntaxError", err)
	}
}

func TestPOST500IsErrorNotSuccess(t *testing.T) {
	// WHY 500 specifically: the old POST guard only matched 400-404, so a
	// 500 with a decodable body silently looked successful.
	srv := errorMockServer(t, 500, `{"retCode":10006,"retMsg":"too many calls","time":1,"result":{}}`)
	c := mockClient(t, srv)
	var respBody models.Response[models.PostOrderCreateResponse]
	err := c.POST("/v5/order/create", map[string]any{"symbol": "BTCUSDT"}, &respBody)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 500 || apiErr.Code != 10006 {
		t.Fatalf("err=%v want APIError 500/10006", err)
	}
}

func TestPOST404IsError(t *testing.T) {
	srv := errorMockServer(t, 404, `not found`)
	c := mockClient(t, srv)
	var respBody models.Response[models.PostOrderCreateResponse]
	err := c.POST("/v5/order/create", map[string]any{}, &respBody)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 {
		t.Fatalf("err=%v want APIError 404", err)
	}
}

func TestDebugNonReturnCodeResultDoesNotPanic(t *testing.T) {
	// WHY: the old debug path asserted result.(models.ReturnCode)
	// unconditionally and panicked for plain result structs.
	srv := errorMockServer(t, 200, `{"name":"x"}`)
	c, err := New(nil, srv.URL, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Name string `json:"name"`
	}
	if err := c.GET("/anything", nil, &out); err != nil {
		t.Fatal(err)
	}
	if out.Name != "x" {
		t.Fatalf("out=%+v", out)
	}
}
