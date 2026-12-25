# Bybit generation audit

Historical audit of the August 2025 snapshot. Core order and market generation has since been repaired against the October 2, 2026 docs; see [README.md](README.md) for current scope and tests. Findings for other groups and WebSocket remain outstanding.

Checked on 2026-10-03 against the pinned documentation submodule `libs/bybit-docs`, commit `e2e33c3707e95acc13d594b074c1e7d43bca5564` (2025-08-14). This is an audit of that snapshot, not a claim of coverage of the latest live API. The nested documentation submodule was initialized without updating its revision. Existing deleted `old_models` files were preserved. No implementation files were changed.

## Verification

- `go build ./...`: passes after initializing the documentation submodule.
- `go vet ./...`: fails on obsolete test API calls.
- `go test -buildvcs=false ./... -run '^$'`: fails during root-package test compilation; seven diagnostics across account, authentication and market tests.
- `go vet -buildvcs=false ./models ./cmd/bybitgen ./ws`: passes.
- `go test -buildvcs=false ./cmd/bybitgen ./models`: passes, but both packages have no tests.
- Generator run into a temporary directory: succeeds. Generated model files match existing files after gofmt. Client market file differs in category method order, due to iteration over maps.
- Decoded 175 valid REST response example blocks into the existing generated models: 24 decoding errors, plus nine examples with silently discarded fields (33 examples with findings total). Twelve JSON blocks were skipped because they are not valid strict JSON. Multi-endpoint pages, non-English example headings, and missing endpoint types are excluded from this sample check. It checks result payloads, not transport or full response envelopes.
- Live tests were not run: they contact Bybit; `ws/socket_test.go` includes an unbounded busy loop.

## Missing REST endpoints

196 distinct GET/POST endpoints were found outside the abandon and websocket directories; 190 have generated client methods. Six are missing because `readFolders` scans only directories and ignores root-level documentation pages (`cmd/bybitgen/main.go:156`).

| Endpoint | Documentation |
| --- | --- |
| `POST /v5/account/demo-apply-money` | [libs/bybit-docs/docs/v5/demo.mdx](libs/bybit-docs/docs/v5/demo.mdx) |
| `POST /v5/user/create-demo-member` | [libs/bybit-docs/docs/v5/demo.mdx](libs/bybit-docs/docs/v5/demo.mdx) |
| `GET /v5/announcements/index` | [libs/bybit-docs/docs/v5/announcement.mdx](libs/bybit-docs/docs/v5/announcement.mdx) |
| `GET /v5/system/status` | [libs/bybit-docs/docs/v5/system-status.mdx](libs/bybit-docs/docs/v5/system-status.mdx) |
| `POST /v5/apilimit/set` | [libs/bybit-docs/docs/v5/rate-limit.mdx](libs/bybit-docs/docs/v5/rate-limit.mdx) |
| `GET /v5/apilimit/query` | [libs/bybit-docs/docs/v5/rate-limit.mdx](libs/bybit-docs/docs/v5/rate-limit.mdx) |

Their missing struct bases are `PostAccountDemoApplyMoney`, `PostUserCreateDemoMember`, `GetAnnouncementsIndex`, `GetSystemStatus`, `PostApilimitSet`, and `GetApilimitQuery`.

## Generator defects affecting requests and responses

1. Nested request rows are explicitly skipped (`cmd/bybitgen/parse.go:119`). Request arrays and objects map to string (`cmd/bybitgen/helpers.go`, `mapType`). Batch amend/cancel/create, batch collateral switching, and move-position requests cannot express documented arrays of objects with their current fields.
2. Batch response documentation describes the full envelope, but generated client methods wrap that schema in `models.Response[T]` again. Consequently the decoded result has an extra `Result` field, actual `result.list` is discarded, and envelope-level `retExtInfo` is lost. Use the batch envelope separately from its result schema; `ResponseBatch` already exists but is unused by generated methods. Batch error `code` is also generated as string although the sample uses a JSON number.
3. `array<string>`, `array<object>`, HTML-escaped array types, and object fallbacks become strings rather than structured JSON (`cmd/bybitgen/generate_models.go:322`). This explains many spread/asset decoding errors below.
4. Indexed arrays are detected only for names starting with `list[` or containing `]:`. Orderbook `a[0]` / `b[0]` become object fields, although API payloads contain arrays of price/size tuples.
5. All response numbers are mapped to strings without a numeric decoder. Numeric timestamps and other JSON numbers therefore fail decoding. Some documentation tables also contradict their examples; these need explicit overrides or carefully chosen tolerant decoders.
6. `GetMarketHistoricalVolatilityResponse` is a struct although the result is an array.
7. Parser section recognition assumes English headings at level three. `backup/set-pledge-token.mdx` uses level four and `backup/deposit-coin-spec.mdx` uses Chinese headings, so both request and response fields are omitted. The pledge-token page also misspells `true` as `ture`.
8. Generation is not deterministic for category model/method ordering because category maps are iterated unsorted. Scanner errors are not checked with `s.Err()`, so a scanner failure can silently truncate a document.

## Response sample findings

These are example-versus-model mismatches, not all necessarily generator-only bugs: documentation contradictions are included. Missing fields are silently ignored by Go JSON decoding. A decoder reports its first error, so additional incorrect fields may exist.

| Model | Finding | Documentation |
| --- | --- | --- |
| `PostOrderAmendBatchResponse` | Missing: result.list | [batch-amend.mdx](libs/bybit-docs/docs/v5/order/batch-amend.mdx) |
| `PostOrderCreateBatchResponse` | Missing: result.list | [batch-place.mdx](libs/bybit-docs/docs/v5/order/batch-place.mdx) |
| `PostOrderCancelBatchResponse` | Missing: result.list | [batch-cancel.mdx](libs/bybit-docs/docs/v5/order/batch-cancel.mdx) |
| `GetPreUpgradeAssetDeliveryRecordResponse` | json: cannot unmarshal number into Go struct field GetPreUpgradeAssetDeliveryRecordResponse.list.0.deliveryTime of type string | [delivery.mdx](libs/bybit-docs/docs/v5/pre-upgrade/delivery.mdx) |
| `GetAssetTransferQuerySubMemberListResponse` | json: cannot unmarshal array into Go struct field GetAssetTransferQuerySubMemberListResponse.subMemberIds of type string | [sub-uid-list.mdx](libs/bybit-docs/docs/v5/asset/sub-uid-list.mdx) |
| `GetAssetDeliveryRecordResponse` | json: cannot unmarshal number into Go struct field GetAssetDeliveryRecordResponse.list.0.deliveryTime of type string | [delivery.mdx](libs/bybit-docs/docs/v5/asset/delivery.mdx) |
| `GetSpotMarginTradeInterestRateHistoryResponse` | json: cannot unmarshal array into Go struct field GetSpotMarginTradeInterestRateHistoryResponse.list of type string | [historical-interest.mdx](libs/bybit-docs/docs/v5/spot-margin-uta/historical-interest.mdx) |
| `GetPositionMoveHistoryResponse` | json: cannot unmarshal number into Go struct field GetPositionMoveHistoryResponse.list.0.createdAt of type string | [move-position-history.mdx](libs/bybit-docs/docs/v5/position/move-position-history.mdx) |
| `GetPositionListResponse` | Missing: result.list[].mmrSysUpdateTime | [position.mdx](libs/bybit-docs/docs/v5/position/position.mdx) |
| `PostPositionMovePositionsResponse` | Missing: result.blockTradeId, result.rejectParty, result.status | [move-position.mdx](libs/bybit-docs/docs/v5/position/move-position.mdx) |
| `GetEarnProductResponse` | json: cannot unmarshal number into Go struct field GetEarnProductResponse.list.0.redeemProcessingMinute of type string | [product-info.mdx](libs/bybit-docs/docs/v5/earn/product-info.mdx) |
| `GetUserSubApikeysResponse` | json: cannot unmarshal array into Go struct field GetUserSubApikeysResponse.result.0.ips of type string | [list-sub-apikeys.mdx](libs/bybit-docs/docs/v5/user/list-sub-apikeys.mdx) |
| `GetCryptoLoanAdjustmentHistoryResponse` | Missing: result.list[].amount | [ltv-adjust-history.mdx](libs/bybit-docs/docs/v5/crypto-loan/ltv-adjust-history.mdx) |
| `GetCryptoLoanCollateralDataResponse` | Missing: result.vipCoinList[].list[].currency | [collateral-coin.mdx](libs/bybit-docs/docs/v5/crypto-loan/collateral-coin.mdx) |
| `GetMarketOrderbookResponse` | json: cannot unmarshal array into GetMarketOrderbookResponse.a.0 of type struct { A0 string "json:\"a[0]\""; A1 string "json:\"a[1]\"" } | [orderbook.mdx](libs/bybit-docs/docs/v5/market/orderbook.mdx) |
| `GetMarketHistoricalVolatilityResponse` | json: cannot unmarshal array into Go value of type models.GetMarketHistoricalVolatilityResponse | [iv.mdx](libs/bybit-docs/docs/v5/market/iv.mdx) |
| `GetSpotLeverTokenOrderRecordResponse` | json: cannot unmarshal string into Go struct field GetSpotLeverTokenOrderRecordResponse.list.0.ltOrderType of type int64 | [order-record.mdx](libs/bybit-docs/docs/v5/lt/order-record.mdx) |
| `PostAccountSetCollateralSwitchBatchResponse` | Missing: result.list | [batch-set-collateral.mdx](libs/bybit-docs/docs/v5/account/batch-set-collateral.mdx) |
| `GetAccountWithdrawalResponse` | json: cannot unmarshal object into Go struct field GetAccountWithdrawalResponse.availableWithdrawalMap of type string | [unified-trans-amnt.mdx](libs/bybit-docs/docs/v5/account/unified-trans-amnt.mdx) |
| `GetCryptoLoanCommonLoanableDataResponse` | json: cannot unmarshal string into Go struct field GetCryptoLoanCommonLoanableDataResponse.list.0.flexibleAnnualizedInterestRate of type int64 | [loan-coin.mdx](libs/bybit-docs/docs/v5/new-crypto-loan/loan-coin.mdx) |
| `GetCryptoLoanFixedSupplyContractInfoResponse` | Missing: result.list[].interest | [supply-contract copy.mdx](libs/bybit-docs/docs/v5/new-crypto-loan/fixed/supply-contract copy.mdx) |
| `GetCryptoLoanFixedRepaymentHistoryResponse` | json: cannot unmarshal string into Go struct field GetCryptoLoanFixedRepaymentHistoryResponse.list.0.details.0.repayAmount of type int64 | [repay-history.mdx](libs/bybit-docs/docs/v5/new-crypto-loan/fixed/repay-history.mdx) |
| `GetSpreadOrderHistoryResponse` | json: cannot unmarshal array into Go struct field GetSpreadOrderHistoryResponse.list of type string | [order-history.mdx](libs/bybit-docs/docs/v5/spread/trade/order-history.mdx) |
| `GetSpreadExecutionListResponse` | json: cannot unmarshal array into Go struct field GetSpreadExecutionListResponse.list of type string | [trade-history.mdx](libs/bybit-docs/docs/v5/spread/trade/trade-history.mdx) |
| `PostSpreadOrderCancelAllResponse` | json: cannot unmarshal array into Go struct field PostSpreadOrderCancelAllResponse.list of type string | [cancel-all.mdx](libs/bybit-docs/docs/v5/spread/trade/cancel-all.mdx) |
| `GetSpreadOrderRealtimeResponse` | json: cannot unmarshal array into Go struct field GetSpreadOrderRealtimeResponse.list of type string | [open-order.mdx](libs/bybit-docs/docs/v5/spread/trade/open-order.mdx) |
| `GetSpreadTickersResponse` | json: cannot unmarshal array into Go struct field GetSpreadTickersResponse.list of type string | [tickers.mdx](libs/bybit-docs/docs/v5/spread/market/tickers.mdx) |
| `GetSpreadInstrumentResponse` | json: cannot unmarshal array into Go struct field GetSpreadInstrumentResponse.list of type string | [instrument.mdx](libs/bybit-docs/docs/v5/spread/market/instrument.mdx) |
| `GetSpreadRecentTradeResponse` | json: cannot unmarshal array into Go struct field GetSpreadRecentTradeResponse.list of type string | [recent-trade.mdx](libs/bybit-docs/docs/v5/spread/market/recent-trade.mdx) |
| `GetSpreadOrderbookResponse` | json: cannot unmarshal array into GetSpreadOrderbookResponse.b.0 of type struct { B0 string "json:\"b[0]\""; B1 string "json:\"b[1]\"" } | [orderbook.mdx](libs/bybit-docs/docs/v5/spread/market/orderbook.mdx) |
| `GetAssetDepositQuerySubMemberAddressResponse` | json: cannot unmarshal object into Go struct field GetAssetDepositQuerySubMemberAddressResponse.chains of type []struct { ChainType string "json:\"chainType\""; AddressDeposit string "json:\"addressDeposit\""; TagDeposit string "json:\"tagDeposit\""; Chain string "json:\"chain\""; BatchReleaseLimit string "json:\"batchReleaseLimit\""; ContractAddress string "json:\"contractAddress\"" } | [sub-deposit-addr.mdx](libs/bybit-docs/docs/v5/asset/deposit/sub-deposit-addr.mdx) |
| `GetAssetExchangeConvertResultQueryResponse` | json: cannot unmarshal object into Go struct field GetAssetExchangeConvertResultQueryResponse.result.extInfo of type string | [get-convert-result.mdx](libs/bybit-docs/docs/v5/asset/convert/get-convert-result.mdx) |
| `GetAssetExchangeQueryConvertHistoryResponse` | json: cannot unmarshal array into Go struct field GetAssetExchangeQueryConvertHistoryResponse.list of type string | [get-convert-history.mdx](libs/bybit-docs/docs/v5/asset/convert/get-convert-history.mdx) |

## Empty generated responses

21 generated response types contain a TODO placeholder. Nineteen correspond to documentation explicitly saying `None`, so an empty result is legitimate; the TODO is misleading. Two are actual parser coverage gaps:

- `GetAssetDepositQueryAllowedListResponse`: missing `configList`, nested chain/coin configuration, and `nextPageCursor` (Chinese headings).
- `PostSpotMarginTradeSetPledgeTokenResponse`: missing `pledgeStatus` (level-four headings).

All placeholder response names:

- `GetAssetDepositQueryAllowedListResponse`
- `PostAccountMmpModifyResponse`
- `PostAccountMmpResetResponse`
- `PostAccountSetCollateralSwitchResponse`
- `PostAccountSetLimitPxActionResponse`
- `PostBrokerAwardDistributeAwardResponse`
- `PostCryptoLoanFixedBorrowOrderCancelResponse`
- `PostCryptoLoanFixedSupplyOrderCancelResponse`
- `PostOrderDisconnectedCancelAllResponse`
- `PostPositionConfirmPendingMmrResponse`
- `PostPositionSetAutoAddMarginResponse`
- `PostPositionSetLeverageResponse`
- `PostPositionSwitchIsolatedResponse`
- `PostPositionSwitchModeResponse`
- `PostPositionTradingStopResponse`
- `PostSpotMarginTradeSetLeverageResponse`
- `PostSpotMarginTradeSetPledgeTokenResponse`
- `PostUserDelSubmemberResponse`
- `PostUserDeleteApiResponse`
- `PostUserDeleteSubApiResponse`
- `PostUserFrozenSubMemberResponse`

## WebSocket coverage

`cmd/bybitgen/ws_codegen.go` rewrites only aliases. It does not read documentation or generate the versioned public/private structs. The `Code generated` banners on those files do not establish documentation-driven coverage.

Documented topic families with no corresponding model/subscription method found:

- Private fast execution (`execution.fast`) and DCP.
- Public all-liquidation, RPI orderbook, order price limit, and insurance pool.
- System status.
- WebSocket trade request/acknowledgement schemas in `websocket/trade/guideline.mdx`.

Existing models also have gaps:

- `WsOrderbookV5`: missing data update ID `u`, data cross sequence `seq`, and envelope matching-engine timestamp `cts`.
- `WsTickerOptionV5`: missing option fields such as bid/ask IV, mark IV, delta/gamma/vega/theta; it largely repeats the linear ticker fields.
- `WsLiquidationV5.Data` is a slice, but the deprecated liquidation topic documents an object and its example cannot decode into that slice. The docs also disagree on `updateTime` versus `updatedTime`; an override is needed.
- Leveraged-token topics remain exposed although their documentation pages are marked `.dep`.

## Other error handling

`client.go` performs an unchecked `result.(models.ReturnCode)` assertion in debug mode, so calling the exported GET/POST helpers with other output types panics. `ws/stream.go` calls a subscription callback even when JSON decoding fails, potentially delivering a partially populated message.

## Suggested repair order

1. Normalize documentation headings, root-level pages, composite types, nested requests, array tuples, and response envelope boundaries in the parser/IR.
2. Regenerate models and client methods; use documentation overrides for contradictions and add offline sample decoding checks that detect missing fields as well as type errors.
3. Update obsolete tests and isolate live integration tests so normal checks run offline and terminate.
4. Implement documentation-driven WebSocket generation, missing topics, and deterministic output.
