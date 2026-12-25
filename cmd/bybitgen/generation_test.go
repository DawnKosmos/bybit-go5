package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestParseCoreSchemas(t *testing.T) {
	dir := t.TempDir()
	doc := `### HTTP Request
<APIEndpoint method="POST" url="/v5/order/create" />
#### Request Parameters

|Parameter|Required|Type|Comments|
|---|---|---|---|
|category|true|string|Product|
|request|true|array|Orders|
|> symbol|true|string|Symbol|
|> reduceOnly|false|boolean|Can explicitly send false|
#### Response Parameters

|Parameter|Type|Comments|
|---|---|---|
|result|object|Result|
|> list|array&lt;object&gt;|Orders|
|>> orderId|string|ID|
|retExtInfo|object|Per-order errors|
|> list|array|Errors|
|>> code|number|Error code|
|>> msg|string|Message|
`
	if err := os.WriteFile(filepath.Join(dir, "create.mdx"), []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	eps, err := scanEndpoints(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 1 {
		t.Fatalf("got %d endpoints", len(eps))
	}
	ep := eps[0]
	if !ep.Batch || len(ep.ReqNested["request"]) != 2 || len(ep.RespTop) != 1 || ep.RespTop[0].Name != "list" || ep.RespNested["list"][0].Name != "orderId" {
		t.Fatalf("lost nested schema: %+v", ep)
	}
	ep.Name = makeName(ep.Method, ep.Path)
	if err := writeModelsFile(dir, "order", []Endpoint{ep}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "order.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[]PostOrderCreateRequestItem", "*bool", "json:\"reduceOnly,omitempty\"", "json:\"orderId\""} {
		if !bytes.Contains(b, []byte(want)) {
			t.Fatalf("missing %s in generated schema", want)
		}
	}
}

func TestCoreGenerationMatchesCheckedInFiles(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, group := range []string{"order", "market"} {
		t.Run(group, func(t *testing.T) {
			eps, err := scanEndpoints(filepath.Join(root, "libs", "bybit-docs", "docs", "v5", group))
			if err != nil {
				t.Fatal("initialize docs with make submodule-init: ", err)
			}
			if len(eps) == 0 {
				t.Fatal("no endpoints discovered")
			}
			if group == "order" {
				byPath := map[string]Endpoint{}
				for _, ep := range eps {
					byPath[ep.Path] = ep
				}
				for _, path := range []string{"/v5/order/create", "/v5/order/amend", "/v5/order/cancel", "/v5/order/cancel-all", "/v5/order/create-batch", "/v5/order/amend-batch", "/v5/order/cancel-batch", "/v5/order/realtime", "/v5/order/history", "/v5/execution/list", "/v5/order/pre-check"} {
					if _, ok := byPath[path]; !ok {
						t.Fatalf("missing core endpoint %s", path)
					}
				}
				if len(byPath["/v5/order/pre-check"].Params) == 0 || len(byPath["/v5/order/pre-check"].Params) != len(byPath["/v5/order/create"].Params) {
					t.Fatal("pre-check did not inherit the create-order request")
				}
			}
			// scan order is by file name; generation is sorted by endpoint name.
			for i := range eps {
				eps[i].Name = makeName(eps[i].Method, eps[i].Path)
				eps[i].Folder = group
			}
			sort.Slice(eps, func(i, j int) bool { return eps[i].Name < eps[j].Name })
			dir := t.TempDir()
			for run := 0; run < 2; run++ {
				if err := writeModelsFile(dir, group, eps); err != nil {
					t.Fatal(err)
				}
				if err := writeClientFile(dir, group, eps); err != nil {
					t.Fatal(err)
				}
				for _, file := range []struct{ generated, checked string }{{group + ".go", filepath.Join("models", group+".go")}, {"client_" + group + ".go", "client_" + group + ".go"}} {
					got, err := os.ReadFile(filepath.Join(dir, file.generated))
					if err != nil {
						t.Fatal(err)
					}
					want, err := os.ReadFile(filepath.Join(root, file.checked))
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(got, want) {
						t.Fatalf("%s needs regeneration (run %d)", file.checked, run)
					}
				}
			}
		})
	}
}
