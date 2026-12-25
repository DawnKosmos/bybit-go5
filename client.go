package bybit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/DawnKosmos/bybit-go5/models"
	"github.com/google/go-querystring/query"
)

const (
	URL     = "https://api.bybit.com"
	TESTURL = "https://api-testnet.bybit.com"
)

type Account struct {
	PublicKey string
	SecretKey string
}

type Client struct {
	url     *url.URL
	a       *Account
	client  *http.Client
	isDebug bool
}

// APIError retains Bybit's error code for callers to distinguish rejected orders.
type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("bybit error %d: %s", e.Code, e.Message) }

func New(client *http.Client, baseurl string, a *Account, debug bool) (*Client, error) {
	u, err := url.Parse(baseurl)
	if err != nil {
		return nil, err
	}
	if u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("base URL must be an absolute HTTP(S) URL")
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{url: u, a: a, client: client, isDebug: debug}, nil
}

func (c *Client) GET(path string, parameters any, result any) error {
	u, err := c.url.Parse(path)
	if err != nil {
		return err
	}
	if parameters != nil {
		values, err := query.Values(parameters)
		if err != nil {
			return err
		}
		u.RawQuery = values.Encode()
	}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	if c.a != nil {
		SignGET(c.a, req, req.URL.RawQuery)
	}
	return c.do(req, result)
}

func (c *Client) POST(path string, parameters any, result any) error {
	u, err := c.url.Parse(path)
	if err != nil {
		return err
	}
	body, err := json.Marshal(parameters)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.a != nil {
		SignPOST(c.a, req, body)
	}
	return c.do(req, result)
}

// do never retries mutations: a timed-out order may already have been accepted.
func (c *Client) do(req *http.Request, result any) error {
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("bybit HTTP status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	// Rejected requests can carry a result of a different shape from success.
	if _, ok := result.(models.ReturnCode); ok {
		var envelope struct {
			Code    int    `json:"retCode"`
			Message string `json:"retMsg"`
		}
		if err := json.Unmarshal(body, &envelope); err != nil {
			return fmt.Errorf("decode bybit response: %w", err)
		}
		if envelope.Code != 0 {
			return &APIError{Code: envelope.Code, Message: envelope.Message}
		}
	}
	if err := json.Unmarshal(body, result); err != nil {
		return fmt.Errorf("decode bybit response: %w", err)
	}
	if response, ok := result.(models.ReturnCode); ok {
		code, message := response.Return()
		if c.isDebug {
			fmt.Printf("Bybit %s %s: %d %s\n", req.Method, req.URL.Path, code, message)
		}
		if code != 0 {
			return &APIError{Code: code, Message: message}
		}
	}
	return nil
}
