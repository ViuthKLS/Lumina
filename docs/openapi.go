package docs

import (
	"encoding/json"
	"net/http"

	"github.com/ViuthKLS/Lumina"
)

// ---------------------------------------------------------------------------
// OpenAPI 3.0 data types
// ---------------------------------------------------------------------------

// OpenAPI represents the root of an OpenAPI 3.0 specification document.
type OpenAPI struct {
	OpenAPI string               `json:"openapi"`
	Info    *OpenAPIInfo         `json:"info"`
	Paths   map[string]PathItem `json:"paths"`
}

// OpenAPIInfo holds metadata about the API.
type OpenAPIInfo struct {
	Title       string `json:"title"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
}

// PathItem describes the operations available on a single path.
type PathItem struct {
	Get     *Operation `json:"get,omitempty"`
	Post    *Operation `json:"post,omitempty"`
	Put     *Operation `json:"put,omitempty"`
	Delete  *Operation `json:"delete,omitempty"`
	Patch   *Operation `json:"patch,omitempty"`
	Head    *Operation `json:"head,omitempty"`
	Options *Operation `json:"options,omitempty"`
}

// Operation describes a single API operation on a path.
type Operation struct {
	Summary     string              `json:"summary,omitempty"`
	Description string              `json:"description,omitempty"`
	OperationID string              `json:"operationId,omitempty"`
	Parameters  []Parameter         `json:"parameters,omitempty"`
	Responses   map[string]Response `json:"responses,omitempty"`
}

// Parameter describes a single operation parameter.
type Parameter struct {
	Name        string  `json:"name"`
	In          string  `json:"in"`
	Required    bool    `json:"required"`
	Description string  `json:"description,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

// Schema is a minimal type representation for OpenAPI parameters.
type Schema struct {
	Type   string `json:"type,omitempty"`
	Format string `json:"format,omitempty"`
}

// Response describes a single response from an API operation.
type Response struct {
	Description string `json:"description"`
}

// ---------------------------------------------------------------------------
// Generator
// ---------------------------------------------------------------------------

// OpenAPIGenerator builds an OpenAPI 3.0 specification from the routes
// registered on a lumina.Router.
type OpenAPIGenerator struct {
	router *lumina.Router
	info   *OpenAPIInfo
}

// NewOpenAPIGenerator creates a new generator that reads routes from the
// given Router and uses the provided metadata for the spec info block.
func NewOpenAPIGenerator(r *lumina.Router, title, version, description string) *OpenAPIGenerator {
	return &OpenAPIGenerator{
		router: r,
		info: &OpenAPIInfo{
			Title:       title,
			Version:     version,
			Description: description,
		},
	}
}

// Generate produces an OpenAPI 3.0 spec by introspecting the router's
// registered routes. Path parameters (e.g. ":id") are converted to the
// OpenAPI {param} syntax and added as path parameters.
func (g *OpenAPIGenerator) Generate() *OpenAPI {
	spec := &OpenAPI{
		OpenAPI: "3.0.3",
		Info:    g.info,
		Paths:   make(map[string]PathItem),
	}

	for _, route := range g.router.Routes() {
		oapiPath := convertPath(route.Path)
		pathParams := extractParams(route.Path)

		if _, exists := spec.Paths[oapiPath]; !exists {
			spec.Paths[oapiPath] = PathItem{}
		}

		op := &Operation{
			Summary:     route.Method + " " + oapiPath,
			OperationID: route.Method + oapiPath,
			Responses: map[string]Response{
				"200": {Description: "Successful response"},
				"400": {Description: "Bad request"},
				"500": {Description: "Internal server error"},
			},
		}

		for _, p := range pathParams {
			op.Parameters = append(op.Parameters, Parameter{
				Name:        p,
				In:          "path",
				Required:    true,
				Description: p,
				Schema:      &Schema{Type: "string"},
			})
		}

		pi := spec.Paths[oapiPath]
		switch route.Method {
		case "GET":
			pi.Get = op
		case "POST":
			pi.Post = op
		case "PUT":
			pi.Put = op
		case "DELETE":
			pi.Delete = op
		case "PATCH":
			pi.Patch = op
		case "HEAD":
			pi.Head = op
		case "OPTIONS":
			pi.Options = op
		}
		spec.Paths[oapiPath] = pi
	}

	return spec
}

// ServeJSON is an http.HandlerFunc that writes the generated OpenAPI spec
// as JSON to the response.
func (g *OpenAPIGenerator) ServeJSON(w http.ResponseWriter, r *http.Request) {
	spec := g.Generate()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(spec)
}

// Handler returns an http.HandlerFunc that serves the OpenAPI spec.
func (g *OpenAPIGenerator) Handler() http.HandlerFunc {
	return g.ServeJSON
}

// ---- Internal helpers ----

// convertPath replaces Lumina :param segments with OpenAPI {param} syntax.
func convertPath(path string) string {
	if path == "" {
		return "/"
	}
	parts := splitPath(path)
	for i, p := range parts {
		if len(p) > 0 && p[0] == ':' {
			parts[i] = "{" + p[1:] + "}"
		}
	}
	result := "/" + joinPath(parts)
	if len(result) > 1 && result[len(result)-1] == '/' {
		result = result[:len(result)-1]
	}
	return result
}

// extractParams returns the names of path parameters in a Lumina path.
func extractParams(path string) []string {
	var params []string
	parts := splitPath(path)
	for _, p := range parts {
		if len(p) > 0 && p[0] == ':' {
			params = append(params, p[1:])
		}
	}
	return params
}

// splitPath splits a path into its segments.
func splitPath(path string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(path); i++ {
		if path[i] == '/' {
			if i > start {
				parts = append(parts, path[start:i])
			}
			start = i + 1
		}
	}
	if start < len(path) {
		parts = append(parts, path[start:])
	}
	return parts
}

// joinPath joins path segments with '/'.
func joinPath(parts []string) string {
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += "/"
		}
		result += p
	}
	return result
}
