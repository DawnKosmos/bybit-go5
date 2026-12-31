package app

// WHY eigene Datei (coding-best-practice: modularisieren statt kürzen):
// generische Parameter-Parser für alle Dispatch-Operationen. Das
// Verschieben der gesamten Verantwortung hält fetch_handlers.go unter
// 300 Zeilen, ohne eine Zeile Logik zu entfernen oder zu verkürzen.
import "github.com/DawnKosmos/bybit-go5/marketdata/domain"

func paramString(params map[string]any, name string) string {
	s, _ := params[name].(string)
	return s
}

func paramInt(params map[string]any, name string) int64 {
	switch v := params[name].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

func paramStringList(params map[string]any, name string) []string {
	arr, _ := params[name].([]any)
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func paramRange(params map[string]any) (domain.Range, *domain.AppError) {
	obj, _ := params["range"].(map[string]any)
	if obj == nil {
		return domain.Range{}, domain.InvalidInput("range", "range object required")
	}
	start, err1 := domain.ParseUTC(paramString(obj, "start"))
	end, err2 := domain.ParseUTC(paramString(obj, "end"))
	if err1 != nil || err2 != nil {
		return domain.Range{}, domain.InvalidInput("range", "range start/end must be UTC RFC3339")
	}
	r := domain.Range{Start: start, End: end}
	if err := r.Validate(); err != nil {
		return domain.Range{}, err.(*domain.AppError)
	}
	return r, nil
}

func paramBudget(params map[string]any) Budget {
	obj, _ := params["budget"].(map[string]any)
	if obj == nil {
		return Budget{}
	}
	return Budget{
		MaxRequests:   paramInt(obj, "maxRequests"),
		MaxBytes:      paramInt(obj, "maxBytes"),
		MaxDurationMs: paramInt(obj, "maxDurationMs"),
	}
}
