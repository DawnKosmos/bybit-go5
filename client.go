package bybit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DawnKosmos/bybit-go5/models"
	"github.com/google/go-querystring/query"
	"io"
	"net/http"
	"net/url"
)

const (
	URL     = "https://api.bybit.com"
	TESTURL = "https://api-testnet.bybit.com"
)

type Account struct {
	PublicKey string //Only needed for Private Api Calls
	SecretKey string //Only needed for Private Api Calls
}

type Client struct {
	url     *url.URL
	a       *Account
	client  *http.Client
	isDebug bool
}

// APIError surfaces a non-2xx HTTP status and/or a non-zero Bybit
// retCode. WHY a typed error: callers must be able to distinguish
// transport-level HTTP failures from provider application errors and
// inspect the provider code; a plain errors.New(str) loses both.
type APIError struct {
	StatusCode int
	Code       int // Bybit retCode, 0 when the body carried none
	Msg        string
	Body       string // truncated payload, for diagnostics only
	Err        error  // decode failure, when the body was not decodable
}

func (e *APIError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("bybit http status %d: decode error: %v (body: %s)", e.StatusCode, e.Err, e.Body)
	}
	if e.Code != 0 {
		return fmt.Sprintf("bybit error %d (http %d): %s", e.Code, e.StatusCode, e.Msg)
	}
	return fmt.Sprintf("bybit http status %d: %s (body: %s)", e.StatusCode, e.Msg, e.Body)
}

// Unwrap exposes the decode error so errors.As/Is keep working.
func (e *APIError) Unwrap() error { return e.Err }

// maxResponseBytes caps a single response body. WHY a cap: an unbounded
// ReadAll lets a faulty or hostile endpoint exhaust memory; 32 MiB is far
// above every documented Bybit page.
const maxResponseBytes = 32 << 20

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// do executes req and applies the unified response contract:
//   - every non-2xx status is an error (previously POST only matched
//     400-404 and GET matched nothing), preserving HTTP status and, when
//     decodable, the Bybit retCode/retMsg;
//   - a 2xx body that fails to decode returns the decode error wrapped,
//     never swallowed behind a provider-code check;
//   - a 2xx body with retCode != 0 is an APIError carrying the code.
func (c *Client) do(req *http.Request, result any) error {
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return err
	}
	var decodeErr error
	if result != nil {
		decodeErr = json.Unmarshal(body, result)
	}
	// WHY comma-ok: the old code type-asserted unconditionally under
	// isDebug and panicked for any result not implementing ReturnCode.
	if c.isDebug && decodeErr == nil {
		if rc, ok := result.(models.ReturnCode); ok {
			code, msg := rc.Return()
			fmt.Println("retCode", code, msg)
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{StatusCode: resp.StatusCode, Body: truncate(string(body), 512)}
		if decodeErr != nil {
			apiErr.Err = decodeErr
		} else if rc, ok := result.(models.ReturnCode); ok {
			apiErr.Code, apiErr.Msg = rc.Return()
		}
		if apiErr.Msg == "" {
			apiErr.Msg = http.StatusText(resp.StatusCode)
		}
		return apiErr
	}
	if decodeErr != nil {
		return fmt.Errorf("bybit: decode response (http %d): %w", resp.StatusCode, decodeErr)
	}
	if rc, ok := result.(models.ReturnCode); ok {
		if code, msg := rc.Return(); code != 0 {
			return &APIError{StatusCode: resp.StatusCode, Code: code, Msg: msg}
		}
	}
	return nil
}

// New Creates a new Bybit Client, Account is Optional but needed for Private Api Calls
func New(client *http.Client, baseurl string, a *Account, debug bool) (*Client, error) {
	var c *Client = new(Client)
	var err error
	if a != nil {
		c.a = a
	}
	c.isDebug = debug
	if client == nil {
		client = http.DefaultClient
	}
	c.client = client
	if baseurl == "" {
		return nil, errors.New("url can't be empty. Use bybit.URL or bybit.TESTURL")
	}
	c.url, err = url.Parse(baseurl)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) GET(path string, queryParameters any, result any) (err error) {
	// Adds the path to the base Url
	reqLink, err := c.url.Parse(path)
	if err != nil {
		return err
	}
	//Adds QueryParameters

	if queryParameters != nil {
		v, err := query.Values(queryParameters)
		if err != nil {
			return err
		}
		reqLink.RawQuery = v.Encode()
	}

	// Prepare Get Request
	req, err := http.NewRequest("GET", reqLink.String(), nil)
	if err != nil {
		return err
	}
	if c.a != nil { // Sign Request
		SignGET(c.a, req, req.URL.RawQuery)
	}

	if c.isDebug {
		fmt.Println("Get Request", req.URL.String())
	}
	return c.do(req, result)
}

func (c *Client) POST(path string, queryJson any, result any) (err error) {
	// Adds the path to the base Url
	reqLink, err := c.url.Parse(path)
	if err != nil {
		return err
	}

	//Parse Struct into Json Byte
	jsonBody, err := json.Marshal(queryJson)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", reqLink.String(), bytes.NewBuffer(jsonBody))
	if err != nil {
		return err
	}

	if c.a != nil { // Sign Request
		SignPOST(c.a, req, jsonBody)
	}

	if c.isDebug {
		fmt.Println("Post Request", req.URL.String())
	}
	return c.do(req, result)
}
