package bybit

// B1 served capability rows (02 F3/F7): one row per implemented and
// probed offering, each with its own implementation and live status.
// WHY separate rows instead of flipping the per-document rows: a .mdx
// page documents many category combinations; only the rows below are
// actually served by an adapter + fixture + (where marked) live probe.
// Unserved combinations stay visible as dokumentiert-offen.

const (
	// LiveStatusPass marks a capability with an approved live probe.
	// WHY a status distinct from implementation: offline-bedient never
	// counts as live evidence (02 evidence classes).
	LiveStatusPass = "PASS"
)

// liveEvidence maps capabilityId -> evidence id of the approved B1
// live probe (2026-12-25, TestB1LiveProbes / stream probe; capture
// sha256 prefix in the evidence id keeps the probe reproducible).
var liveEvidence = map[string]string{
	SpotBarsCapabilityID:             "b1-live-2026-12-25-bars_spot_pt1m#8566813c19ae",
	"bybit.linear.bars.pt1m":         "b1-live-2026-12-25-bars_linear_pt1m#7b96e3941719",
	"bybit.inverse.bars.pt1m":        "b1-live-2026-12-25-bars_inverse_pt1m#210db5abe663",
	"bybit.spot.trades.recent":       "b1-live-2026-12-25-trades_spot_recent#80b303ef7eb7",
	"bybit.linear.trades.recent":     "b1-live-2026-12-25-trades_linear_recent#56bd8d7628b9",
	"bybit.spot.quotes.ticker":       "b1-live-2026-12-25-quotes_spot_ticker#755699af0808",
	"bybit.linear.quotes.ticker":     "b1-live-2026-12-25-quotes_linear_ticker#82874d2c2e8e",
	"bybit.spot.book.snapshot":       "b1-live-2026-12-25-book_spot_snapshot#206c8a91e74f",
	"bybit.linear.book.snapshot":     "b1-live-2026-12-25-book_linear_snapshot#c09a7a161309",
	"bybit.spot.book.stream":         "b1-live-2026-12-25-stream-break-replay#spot-phases2",
	"bybit.spot.trades.stream":       "b1-live-2026-12-25-stream-break-replay#spot-phases2",
	"bybit.linear.mark.bars.pt1m":    "b1-live-2026-12-25-pricekline_mark_linear#ce29b315ba95",
	"bybit.linear.index.bars.pt1m":   "b1-live-2026-12-25-pricekline_index_linear#cd27531e7b25",
	"bybit.linear.premium.bars.pt1m": "b1-live-2026-12-25-pricekline_premium_linear#fa54a0021038",
	"bybit.linear.funding.history":   "b1-live-2026-12-25-funding_linear_history#dc65ea2f8160",
	"bybit.linear.open-interest":     "b1-live-2026-12-25-openinterest_linear#27738234cc89",
}

func liveStatus(capabilityID string) string {
	if _, ok := liveEvidence[capabilityID]; ok {
		return LiveStatusPass
	}
	return "NOT_RUN"
}

type servedSpec struct {
	capabilityID, family, market, transport, docPath, evidence, notes string
}

// servedRows lists every B1-served offering (spot bars row is added by
// BuildInventory itself for historical continuity).
func servedRows(documentStand string) []CapabilityRow {
	specs := []servedSpec{
		{"bybit.linear.bars.pt1m", "market", "linear", "rest", "market/kline.mdx", "b1-offline-linear-kline#families_test", "GET /v5/market/kline category=linear interval=1 via Adapter.Category"},
		{"bybit.inverse.bars.pt1m", "market", "inverse", "rest", "market/kline.mdx", "b1-offline-linear-kline#families_test", "GET /v5/market/kline category=inverse interval=1 via Adapter.Category"},
		{"bybit.spot.trades.recent", "market", "spot", "rest", "market/recent-trade.mdx", "b1-offline-recent-trades#families_test", "GET /v5/market/recent-trade; dedupe by execId, ascending"},
		{"bybit.linear.trades.recent", "market", "linear", "rest", "market/recent-trade.mdx", "b1-offline-recent-trades#families_test", "GET /v5/market/recent-trade category=linear"},
		{"bybit.spot.quotes.ticker", "market", "spot", "rest", "market/tickers.mdx", "b1-offline-tickers#families_test", "GET /v5/market/tickers category=spot; time from Date header"},
		{"bybit.linear.quotes.ticker", "market", "linear", "rest", "market/tickers.mdx", "b1-offline-tickers#families_test", "GET /v5/market/tickers category=linear incl. mark/index/funding"},
		{"bybit.spot.book.snapshot", "market", "spot", "rest", "market/orderbook.mdx", "b1-offline-orderbook#families_test", "GET /v5/market/orderbook raw array parse (generated model cannot decode wire arrays)"},
		{"bybit.linear.book.snapshot", "market", "linear", "rest", "market/orderbook.mdx", "b1-offline-orderbook#families_test", "GET /v5/market/orderbook category=linear"},
		{"bybit.spot.book.stream", "websocket", "spot", "websocket", "websocket/public/orderbook.mdx", "b1-offline-bookfeed#stream_test", "public orderbook stream reducer: u-sequence, gap -> resync-required, snapshot replay"},
		{"bybit.spot.trades.stream", "websocket", "spot", "websocket", "websocket/public/trade.mdx", "b1-offline-tradefeed#stream_test", "public trade stream dedupe by execId across reconnect replay"},
		{"bybit.linear.mark.bars.pt1m", "market", "linear", "rest", "market/mark-kline.mdx", "b1-offline-price-kline#families_test", "GET /v5/market/mark-price-kline; volume/turnover Missing"},
		{"bybit.linear.index.bars.pt1m", "market", "linear", "rest", "market/index-kline.mdx", "b1-offline-price-kline#families_test", "GET /v5/market/index-price-kline; volume/turnover Missing"},
		{"bybit.linear.premium.bars.pt1m", "market", "linear", "rest", "market/premium-index-kline.mdx", "b1-offline-price-kline#families_test", "GET /v5/market/premium-index-kline; volume/turnover Missing"},
		{"bybit.linear.funding.history", "market", "linear", "rest", "market/history-fund-rate.mdx", "b1-offline-funding-oi#families_test", "GET /v5/market/funding/history ascending"},
		{"bybit.linear.open-interest", "market", "linear", "rest", "market/open-interest.mdx", "b1-offline-funding-oi#families_test", "GET /v5/market/open-interest with opaque cursor; unit = base coin (linear)"},
	}
	rows := make([]CapabilityRow, 0, len(specs))
	for _, s := range specs {
		rows = append(rows, CapabilityRow{
			CapabilityID: s.capabilityID, Family: s.family, Market: s.market,
			Transport: s.transport, DocumentPath: s.docPath, DocumentStand: documentStand,
			Implementation: "offline-bedient", LiveStatus: liveStatus(s.capabilityID),
			EvidenceID: s.evidence, Notes: s.notes,
		})
	}
	return rows
}
