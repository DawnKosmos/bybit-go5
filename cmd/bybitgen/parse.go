package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// scanEndpoints walks a docs directory, extracting endpoints and their request params
func scanEndpoints(dir string) ([]Endpoint, error) {
	var eps []Endpoint
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") && !strings.HasSuffix(d.Name(), ".mdx") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		s := bufio.NewScanner(f)
		s.Buffer(make([]byte, 4096), 1024*1024)
		var current *Endpoint
		inReqTable := false
		inRespTable := false
		inTabItem := false
		currentCategory := ""
		// Maintain a stack of parent names for response nesting. Index = depth.
		var respPath []string
		var reqPath []string
		inCode := false

		for s.Scan() {
			line := strings.TrimSpace(s.Text())
			if strings.HasPrefix(line, "```") {
				inCode = !inCode
				continue
			}
			if inCode {
				continue
			}
			if line == "" {
				continue
			}

			// Detect HTTP line
			m := httpLine.FindStringSubmatch(line)
			if len(m) == 0 {
				m = apiEndpointLine.FindStringSubmatch(line)
			}
			if len(m) == 3 {
				method := m[1]
				p := m[2]
				if strings.HasPrefix(p, "/v5/") {
					eps = append(eps, Endpoint{
						Method:            method,
						Path:              p,
						CategoryResponses: make(map[string]CategoryResponse),
						ReqNested:         make(map[string][]Param),
					})
					current = &eps[len(eps)-1]
				} else {
					current = nil
				}
				inReqTable = false
				inRespTable = false
				inTabItem = false
				currentCategory = ""
				respPath = nil
				reqPath = nil
				continue
			}

			// Detect TabItem start
			if m := tabItemLine.FindStringSubmatch(line); len(m) >= 2 {
				inTabItem = true
				currentCategory = m[1] // value attribute (e.g., "linear", "spot", "option")
				continue
			}

			// Detect TabItem end
			if tabItemEndLine.MatchString(line) {
				inTabItem = false
				currentCategory = ""
				inRespTable = false
				respPath = nil
				continue
			}

			// Detect start of Request Parameters section
			if strings.HasPrefix(line, "#") && strings.Contains(strings.ToLower(line), "request parameters") {
				inReqTable = true
				inRespTable = false
				continue
			}

			// Detect start of Response Parameters section
			if strings.HasPrefix(line, "#") && strings.Contains(strings.ToLower(line), "response parameters") {
				inRespTable = true
				inReqTable = false
				respPath = nil
				continue
			}

			if strings.HasPrefix(line, "#") {
				inReqTable = false
				inRespTable = false
				continue
			}

			// Detect HTML table headers within TabItems (for category-specific responses)
			if inTabItem && strings.Contains(strings.ToLower(line), "<th>parameter</th><th>type</th>") {
				inRespTable = true
				inReqTable = false
				respPath = nil
				continue
			}

			if inReqTable {
				if !strings.HasPrefix(line, "|") {
					// end of table
					inReqTable = false
					continue
				}
				// skip header and delimiter rows
				if strings.Contains(line, ":-----") || strings.Contains(strings.ToLower(line), "parameter | required | type") {
					continue
				}
				if current == nil {
					continue
				}
				cells := parseTableRow(line)
				if len(cells) < 4 {
					continue
				}
				rawName := stripFormatting(cells[0])
				name, depth := normalizeRespName(rawName)
				// Conservative: skip names containing spaces (usually formatting artifacts)
				if strings.Contains(name, " ") || name == "" || strings.EqualFold(name, "parameter") || strings.Trim(name, "-:") == "" {
					continue
				}
				p := Param{
					Name:     name,
					Required: strings.Contains(strings.ToLower(cells[1]), "true") || strings.Contains(strings.ToLower(cells[1]), "yes"),
					Type:     strings.ToLower(stripFormatting(cells[2])),
					Comment:  strings.TrimSpace(cells[3]),
				}
				// skip empty parameter rows
				if p.Name == "" || strings.EqualFold(p.Name, "-") {
					continue
				}
				if depth == 0 {
					current.Params = append(current.Params, p)
					reqPath = []string{name}
				} else if len(reqPath) >= depth {
					parent := strings.Join(reqPath[:depth], ".")
					current.ReqNested[parent] = append(current.ReqNested[parent], p)
					reqPath = append(reqPath[:depth], name)
				} else {
					return fmt.Errorf("%s: orphan request field %s", path, name)
				}

				// Check if this endpoint has a category parameter
				if p.Name == "category" {
					current.HasCategoryParam = true
				}
			}

			if inRespTable {
				// Check for end of table (both markdown and HTML tables)
				if !strings.HasPrefix(line, "|") && !strings.Contains(line, "<td>") && !strings.Contains(line, "</table>") {
					// If we see </TabItem> or another section header, end the table
					if strings.Contains(line, "</TabItem>") || strings.HasPrefix(line, "###") {
						inRespTable = false
						respPath = nil
						continue
					}
				}

				// Skip non-data rows
				low := strings.ToLower(line)
				if strings.Contains(line, ":-----") || strings.Contains(low, "parameter | type") || strings.Contains(low, "parameter|type") ||
					strings.Contains(line, "<tr>") || strings.Contains(line, "</tr>") || strings.Contains(line, "<th>") {
					continue
				}

				if current == nil {
					continue
				}

				var cells []string
				var rawName, typ, comment string

				// Parse HTML table rows or markdown table rows
				if strings.Contains(line, "<td>") {
					cells = parseHTMLTableRow(line)
				} else if strings.HasPrefix(line, "|") {
					cells = parseTableRow(line)
				} else {
					// Skip lines that are not table rows
					continue
				}

				// Response table typically has 3 columns: name | type | comments
				if len(cells) < 3 {
					continue
				}
				rawName = cells[0]
				name, depth := normalizeRespName(rawName)
				typ = strings.ToLower(stripFormatting(cells[1]))
				comment = strings.TrimSpace(cells[2])
				if name == "" || strings.EqualFold(name, "-") || strings.EqualFold(name, "parameter") || strings.Trim(name, "-:") == "" {
					continue
				}
				p := Param{
					Name:    name,
					Type:    typ,
					Comment: comment,
				}

				// If we're inside a TabItem (category-specific response), store in CategoryResponses
				if inTabItem && currentCategory != "" {
					if _, exists := current.CategoryResponses[currentCategory]; !exists {
						current.CategoryResponses[currentCategory] = CategoryResponse{
							Category:   currentCategory,
							RespTop:    []Param{},
							RespNested: make(map[string][]Param),
						}
					}
					catResp := current.CategoryResponses[currentCategory]

					if depth == 0 {
						// top-level
						catResp.RespTop = append(catResp.RespTop, p)
						// reset and set current path to this top-level name
						respPath = []string{name}
					} else {
						// nested: ensure we have a valid parent path of at least 'depth' elements
						if len(respPath) >= depth {
							// parent key is join of first 'depth' elements of path
							parentKey := strings.Join(respPath[:depth], ".")
							catResp.RespNested[parentKey] = append(catResp.RespNested[parentKey], p)
							// update current path to include this node at its depth level
							respPath = append(respPath[:depth], name)
						}
					}
					current.CategoryResponses[currentCategory] = catResp
				} else {
					// Standard response parsing (not category-specific)
					if current.RespNested == nil {
						current.RespNested = make(map[string][]Param)
					}

					if depth == 0 {
						// top-level
						current.RespTop = append(current.RespTop, p)
						// reset and set current path to this top-level name
						respPath = []string{name}
					} else {
						// nested: ensure we have a valid parent path of at least 'depth' elements
						if len(respPath) >= depth {
							// parent key is join of first 'depth' elements of path
							parentKey := strings.Join(respPath[:depth], ".")
							current.RespNested[parentKey] = append(current.RespNested[parentKey], p)
							// update current path to include this node at its depth level
							respPath = append(respPath[:depth], name)
						}
					}
				}
			}
		}
		return s.Err()
	})
	if err != nil {
		return nil, err
	}
	// The order pre-check page explicitly shares the create-order request schema.
	var create *Endpoint
	for i := range eps {
		if eps[i].Path == "/v5/order/create" {
			create = &eps[i]
		}
	}
	for i := range eps {
		ep := &eps[i]
		if ep.Path == "/v5/order/pre-check" && create != nil {
			ep.Params = create.Params
			ep.ReqNested = create.ReqNested
			ep.HasCategoryParam = create.HasCategoryParam
		}
		for _, p := range ep.RespTop {
			if p.Name == "retExtInfo" {
				ep.Batch = true
			}
		}
		if ep.Batch {
			ep.RespTop = ep.RespNested["result"]
			nested := map[string][]Param{}
			for key, fields := range ep.RespNested {
				if strings.HasPrefix(key, "result.") {
					nested[strings.TrimPrefix(key, "result.")] = fields
				}
			}
			ep.RespNested = nested
		}
	}
	return eps, nil
}
