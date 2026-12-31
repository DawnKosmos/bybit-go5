package app_test

import "testing"

// TestStorageGetContract pins the backend half of Befund B2: storage_get
// answers totals only ({logicalBytes, objects, reserveBytes}); object
// rows are catalog_list's job. If this shape ever grows/changes fields,
// the dashboard stock view (views/storage.ts) must change with it —
// the browser crash on 2026-12-30 came from the two sides drifting.
func TestStorageGetContract(t *testing.T) {
	r := a7Rig(t)
	env, aerr := r.dispatch("storage_get", map[string]any{})
	if aerr != nil {
		t.Fatalf("storage_get: %+v", aerr)
	}
	var res struct {
		LogicalBytes int64 `json:"logicalBytes"`
		Objects      int   `json:"objects"`
		ReserveBytes int64 `json:"reserveBytes"`
	}
	decodeInto(t, env.Result, &res)
	if res.LogicalBytes <= 0 || res.Objects <= 0 {
		t.Fatalf("storage totals must reflect the seeded catalog: %+v", res)
	}
	// catalog_list is the items source the stock view renders.
	envC, aerr := r.dispatch("catalog_list", map[string]any{})
	if aerr != nil {
		t.Fatalf("catalog_list: %+v", aerr)
	}
	var cat struct {
		Items []struct {
			Hash  string `json:"hash"`
			Bytes int64  `json:"bytes"`
			Kind  string `json:"kind"`
		} `json:"items"`
	}
	decodeInto(t, envC.Result, &cat)
	if len(cat.Items) == 0 || cat.Items[0].Hash == "" {
		t.Fatalf("catalog_list must return object rows with hash/bytes/kind: %+v", cat.Items)
	}
}
