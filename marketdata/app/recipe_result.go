package app

import (
	"encoding/json"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// recipe_result_get: bounded paging over stored analysis results (03).

type recipeResultPage struct {
	Items         []any  `json:"items"`
	TotalEligible int    `json:"totalEligible"`
	NextCursor    string `json:"nextCursor,omitempty"`
	ResultHash    string `json:"resultHash"`
}

// parseResultItems extracts the paginable item list from a stored
// analysis result: quality/profile rows, else the series list, else
// the whole payload as one item (chart results stay whole).
func parseResultItems(data []byte) ([]any, error) {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if rows, ok := m["rows"].([]any); ok {
		return rows, nil
	}
	if series, ok := m["series"].([]any); ok {
		return series, nil
	}
	return []any{m}, nil
}

func (s *Service) handleRecipeResultGet(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.Artifacts == nil {
		return nil, domain.Unavailable("recipe_result_get (no artifact store)")
	}
	artifactID := paramString(params, "artifactId")
	data, err := s.Artifacts.GetBytes(artifactID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "result artifact not found: " + artifactID}
	}
	items, err := parseResultItems(data)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: "result artifact undecodable: " + err.Error(), Retryable: true}
	}
	limit := paramInt(params, "limit")
	if limit == 0 {
		limit = 25
	}
	if limit > 100 {
		return nil, domain.InvalidInput("limit", "limit max 100")
	}
	binding := cursorBinding(actor.ID, artifactID, "result")
	offset := 0
	if cur := paramString(params, "cursor"); cur != "" {
		c, derr := decodeCursor(cur)
		if derr != nil || c.Hash != binding {
			return nil, domain.Forbidden("cursor not bound to this actor/artifact")
		}
		offset = c.Offset
	}
	res := recipeResultPage{Items: []any{}, TotalEligible: len(items), ResultHash: PayloadHash("recipe_result", string(data))}
	if offset < len(items) {
		end := offset + int(limit)
		if end > len(items) {
			end = len(items)
		}
		res.Items = items[offset:end]
		if end < len(items) {
			res.NextCursor = encodeCursor(end, binding)
		}
	}
	return res, nil
}
