package transport

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Task 07 regression cover: exactly one JSON object, size-capped; every
// deviation is refused before dispatch.

func validationServer(t *testing.T) *httptest.Server {
	t.Helper()
	svc := testService()
	handler := NewHandler(svc, func(r *http.Request) app.Actor { return readerActor() })
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func TestRequestBodyValidation(t *testing.T) {
	srv := validationServer(t)
	post := func(body string) (int, string) {
		t.Helper()
		resp, err := http.Post(srv.URL+"/api/v1/capabilities_list", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	valid := []string{`{}`, ``, "  {}\n"}
	for _, body := range valid {
		if code, respBody := post(body); code != 200 {
			t.Errorf("body %q: status=%d want 200 (%s)", body, code, respBody)
		}
	}
	invalid := []string{
		`{"x":1} {"y":2}`,  // second JSON value
		`{"x":1} garbage`,  // trailing garbage
		`[1,2]`,            // array, not object
		`null`,             // null, not object
		`"text"`,           // string, not object
		`{"x":`,            // truncated
		`{"x":1} {"y":2} `, // second value with trailing space
	}
	for _, body := range invalid {
		if code, respBody := post(body); code == 200 {
			t.Errorf("body %q: status=200 want refusal (%s)", body, respBody)
		}
	}
	// Oversize: MaxBytesReader must refuse, not truncate-and-guess.
	big := bytes.Repeat([]byte("a"), MaxHTTPBytes+10)
	body := `{"pad":"` + string(big) + `"}`
	if code, respBody := post(body); code == 200 || !strings.Contains(respBody, "1 MiB") {
		t.Errorf("oversize: status=%d body must name the 1 MiB limit (%s)", code, respBody)
	}
}
