package main

// WHY this file (coding-best-practice 300-line rule): the nested-response
// writers were closures inside writeModelsFile and pushed it past 300 lines;
// they are package-level functions here, output unchanged (task 09/DoD).

import (
	"fmt"
	"strings"
)

// toExportedResp converts response field names (which may contain indexes like
// "list[0]: startTime") into valid Go identifiers (e.g., "StartTime").
func toExportedResp(name string) string {
	n := strings.TrimSpace(name)
	if idx := strings.Index(n, ":"); idx >= 0 {
		n = strings.TrimSpace(n[idx+1:])
	}
	// strip brackets and colons remnants
	n = strings.ReplaceAll(n, "[", " ")
	n = strings.ReplaceAll(n, "]", " ")
	n = strings.ReplaceAll(n, ":", " ")
	return toExported(n)
}

// isIndexedList returns true if docs describe an array element by indexed columns
// such as "list[0]: ..." or "b[0]"/"b[1]" (orderbook rows), implying the actual
// payload is [][], not []object. WHY the general [n] match (task 09): the old
// list-only check generated []struct{B0,B1 `json:"b[0]"`} for orderbooks, which
// cannot decode the documented [["price","size"],...] payload at all —
// documented data was silently lost at decoding time.
func isIndexedList(params []Param) bool {
	for _, p := range params {
		n := strings.TrimSpace(p.Name)
		ln := strings.ToLower(n)
		if strings.HasPrefix(ln, "list[") || strings.Contains(n, "]:") || hasIndexSuffix(n) {
			return true
		}
	}
	return false
}

// writeCategoryNested writes nested fields for category-specific responses
func writeCategoryNestedField(b *strings.Builder, catResp CategoryResponse, nestedKey string, params []Param, indent string) {
	for _, np := range params {
		nf := toExportedResp(np.Name)
		t := strings.ToLower(strings.TrimSpace(np.Type))
		switch t {
		case "array":
			inner := catResp.RespNested[nestedKey+"."+np.Name]
			if len(inner) == 0 {
				if np.Comment != "" {
					b.WriteString(fmt.Sprintf("%s%s []string `json:\"%s\"` // %s\n", indent, nf, np.Name, cleanComment(np.Comment)))
				} else {
					b.WriteString(fmt.Sprintf("%s%s []string `json:\"%s\"`\n", indent, nf, np.Name))
				}
			} else {
				if isIndexedList(inner) {
					// Array-of-arrays case
					b.WriteString(fmt.Sprintf("%s%s [][]string `json:\"%s\"`\n", indent, nf, np.Name))
				} else {
					b.WriteString(fmt.Sprintf("%s%s []struct {\n", indent, nf))
					writeCategoryNestedField(b, catResp, nestedKey+"."+np.Name, inner, indent+"\t")
					b.WriteString(fmt.Sprintf("%s} `json:\"%s\"`\n", indent, np.Name))
				}
			}
		case "object":
			inner := catResp.RespNested[nestedKey+"."+np.Name]
			if len(inner) == 0 {
				if np.Comment != "" {
					b.WriteString(fmt.Sprintf("%s%s string `json:\"%s\"` // %s\n", indent, nf, np.Name, cleanComment(np.Comment)))
				} else {
					b.WriteString(fmt.Sprintf("%s%s string `json:\"%s\"`\n", indent, nf, np.Name))
				}
			} else {
				b.WriteString(fmt.Sprintf("%s%s struct {\n", indent, nf))
				writeCategoryNestedField(b, catResp, nestedKey+"."+np.Name, inner, indent+"\t")
				b.WriteString(fmt.Sprintf("%s} `json:\"%s\"`\n", indent, np.Name))
			}
		default:
			gt := respMapType(np.Type)
			if np.Comment != "" {
				b.WriteString(fmt.Sprintf("%s%s %s `json:\"%s\"` // %s\n", indent, nf, gt, np.Name, cleanComment(np.Comment)))
			} else {
				b.WriteString(fmt.Sprintf("%s%s %s `json:\"%s\"`\n", indent, nf, gt, np.Name))
			}
		}
	}
}
