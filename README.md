# bybit-go5

Go client for Bybit API v5. Current generation and tests focus on core REST order operations and supporting market data: place, amend, query, cancel, cancel-all, and batch orders.

The documentation submodule is `libs/bybit-docs`, pinned to `84e886f85fd065fb22b7d0e7140a2dc6ffba8422` (October 2, 2026). Other REST API groups and WebSocket model generation remain outside the current repair scope. The WebSocket connection runtime is hardened separately below.

## Generate and check

Run these commands from `exchange/bybit`:

```sh
make submodule-init
make generate
make check
```

`make generate` regenerates the `order` and `market` groups deterministically. It formats generated Go code and preserves unselected groups. To update the documentation and regenerate the core groups, run `make regen`. To explicitly select other groups, set `GENERATE_GROUPS` or use the generator's `--groups` flag.

The new offline suite verifies signed requests, order lifecycle routing, batch arrays, optional values, per-order errors, HTTP/API failures, and twenty response fixtures from the pinned docs. Two linear instrument examples were split from one code block and had comment lines removed to produce valid JSON. Tests also verify that checked-in core output matches the generator. No API keys are needed for `make check` or `go test -race ./...`.

## Core client usage

Generated method names follow endpoint paths, for example `PostOrderCreate`, `PostOrderAmend`, `PostOrderCancel`, and `GetOrderRealtime`.

```go
client, err := bybit.New(nil, bybit.TESTURL, &bybit.Account{
    PublicKey: os.Getenv("BYBIT_TESTNET_API_KEY"),
    SecretKey: os.Getenv("BYBIT_TESTNET_API_SECRET"),
}, false)
if err != nil {
    return err
}
order, err := client.PostOrderCreate(models.PostOrderCreateRequest{
    Category: "linear",
    Symbol: "BTCUSDT",
    Side: "Buy",
    OrderType: "Limit",
    Qty: qty,       // Decimal string, respecting the instrument's size limits.
    Price: price,   // Decimal string, respecting the instrument's tick size.
    TimeInForce: "PostOnly",
    OrderLinkId: uniqueOrderLinkID,
})
if err != nil {
    return err
}
_, err = client.PostOrderCancel(models.PostOrderCancelRequest{
    Category: "linear",
    Symbol: "BTCUSDT",
    OrderId: order.OrderId,
})
return err
```

Optional POST booleans and numbers are pointers, allowing omitted values to differ from explicit `false` or `0`. Decimal prices and quantities remain strings. Batch requests use named item slices, such as `[]models.PostOrderCreateBatchRequestItem`. Batch methods return `*models.ResponseBatch[T]`: inspect `Result.List` alongside `RetExtInfo.List` for each order's status; top-level success can still contain per-order failures.

Rejected requests return `*bybit.APIError` with `Code` and `Message`. HTTP failures and decoding failures return errors. Mutating requests are not automatically retried. The default HTTP client has a 15-second timeout; callers may provide their own client.

## Testnet lifecycle

`TestTestnetOrderLifecycle` is skipped during normal tests. After configuring your shell with **testnet** credentials and explicit order parameters, run:

```sh
make testnet
```

Required environment variables:

| Variable | Value |
| --- | --- |
| `BYBIT_TESTNET_API_KEY` | Testnet API key with order permissions |
| `BYBIT_TESTNET_API_SECRET` | Corresponding secret |
| `BYBIT_TESTNET_QTY` | Positive decimal quantity matching the instrument's limits |
| `BYBIT_TESTNET_PRICE` | Valid resting buy limit price |
| `BYBIT_TESTNET_AMEND_PRICE` | Different valid resting buy limit price |

Optional variables: `BYBIT_TESTNET_CATEGORY` defaults to `linear` and also supports `spot`; `BYBIT_TESTNET_SYMBOL` defaults to `BTCUSDT`.

The test is fixed to `https://api-testnet.bybit.com`. It places one uniquely identified post-only buy limit order, waits for it to appear, amends it, verifies the price, cancels it, and waits for cancellation. Cleanup is registered before placement to attempt cancellation even after a timeout. Polling is bounded, and the test command has a two-minute timeout. Cancel-all and batch behavior are tested offline so this lifecycle only cancels the order it creates. A post-only resting order may still fill later if the market reaches its price; the test reports that state as a failure.

To invoke it directly, set `BYBIT_TESTNET=1` and run `go test -run '^TestTestnetOrderLifecycle$' -count=1 -timeout=2m .`. Missing required settings fail before any network call. Keep credentials in your environment rather than committing them.

## WebSocket connection lifecycle

Use `ws.NewStream(cfg)` to receive connection and authentication errors directly. The older `ws.New(cfg)` remains compatible and returns nil on failure. For private streams, set `Endpoint: ws.PRIVATE` and provide credentials; construction waits for the server's authentication acknowledgement.

```go
stream, err := ws.NewStream(ws.Config{
    Ctx: ctx,
    Endpoint: ws.LINEAR,
    TestNet: true,
    AutoReconnect: true,
})
if err != nil {
    return err
}
defer stream.Close()
err = stream.Orderbook("BTCUSDT", 1, func(book *models.WsOrderbook) {
    // Process this snapshot or delta promptly; callbacks run in arrival order.
})
return err
```

Subscription helpers and `Unsubscribe` wait for server acknowledgements. Failed subscriptions do not remain registered, and failed unsubscriptions keep the active topic. Reconnecting restores each acknowledged topic after authentication, with no overlapping readers or heartbeat loops. `Send` is a low-level write; use the subscription helpers for acknowledgement tracking.

`Close()` is idempotent and cancels the connection lifecycle, including retry waits. `Done()` closes when that lifecycle stops. `IsConnected()` and `GetSubscriptions()` are safe to call concurrently; `LastError()` reports the latest connection, decoding, queue-overflow, or callback-panic error. Successful reconnects preserve the most recent error for diagnosis. `Read()` is retained as a shutdown waiter; the constructor already starts reading.

Callbacks share one ordered dispatcher and must return promptly. A callback panic is recorded without stopping that dispatcher, and malformed payloads never reach typed callbacks. Typed payload decoding failures are logged when `Debug` is enabled. `CallbackBuffer` defaults to 256 queued messages; overflow closes the connection and reports an error, allowing auto-reconnect to obtain fresh snapshots. A running callback cannot be forcibly interrupted; `Close()` may be called from one.

Per-stream settings cover dial/request timeouts, ping and reconnect intervals, retry attempts, message size, and callback buffer capacity. Dial retries use a cancellable exponential delay capped at 30 seconds. Each connection defaults to three attempts; exhausting them stops the lifecycle. Heartbeats wait for pong and invalidate the session on timeout. Authentication payloads are not logged. The transport keeps the existing [nhooyr WebSocket dependency](https://pkg.go.dev/nhooyr.io/websocket@v1.8.7).

Local WebSocket tests cover message ordering, immediate snapshots, reconnect/restoration, authentication success/failure, omitted request IDs and option acknowledgements, subscription rejection, cancellation, heartbeat timeouts, callback failures, and queue overflow. They run without Bybit credentials under `go test -race ./...`.

## WebSocket decoding performance

The subscription syntax is unchanged: `stream.PublicTrade(symbol, func(*models.WsTrade) { ... })`. Routing uses [GJSON](https://github.com/tidwall/gjson) to extract the top-level `topic` without decoding the entire envelope. `StoreFunc` then validates and decodes the full payload once with `encoding/json`. Control acknowledgements still use normal JSON decoding. The dependency is pinned to v1.18.0 to retain Go 1.19 compatibility.

Every callback receives its own decoded value. No objects are pooled or reused, so a caller can retain a message after the callback returns. The topic lookup is not a full JSON validity check; the typed decoder still rejects malformed routed payloads before calling application code.

Local Apple M4 benchmark medians (routing plus stored typed callback, excluding network and queue overhead; three 200ms runs):

| Payload | Previous | Topic lookup | Time reduction |
| --- | --- | --- | --- |
| One trade | 1.38 µs | 0.90 µs | 35% |
| 100 trades | 69.9 µs | 46.5 µs | 33% |
| 200-level orderbook | 50.1 µs | 33.4 µs | 33% |

Run `go test ./ws -run '^$' -bench '^BenchmarkMessageDecode$' -benchmem` to measure on your machine. These numbers describe decoding throughput, not end-to-end network latency.
