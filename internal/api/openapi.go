package api

import (
	"strings"

	"gopkg.in/yaml.v3"
)

// routeSpec is the documentation half of a route registration: the routes()
// table records one per endpoint and buildOpenAPI turns them into the spec
// served at /openapi.yaml. Keeping it next to the mux registration means the
// spec cannot drift from the real routes.
type routeSpec struct {
	Method     string
	Path       string
	Summary    string
	Deprecated bool
	Params     []oaParam
	Responses  map[string]string
}

type routeOpt func(*routeSpec)

// withResponses merges extra response codes (e.g. 404, 503) into the route.
func withResponses(codes map[string]string) routeOpt {
	return func(sp *routeSpec) {
		for code, desc := range codes {
			sp.Responses[code] = desc
		}
	}
}

// withQuery documents query parameters of the route.
func withQuery(names ...string) routeOpt {
	return func(sp *routeSpec) {
		for _, n := range names {
			sp.Params = append(sp.Params, oaParam{Name: n, In: "query", Schema: oaSchema{Type: "string"}})
		}
	}
}

func asDeprecated() routeOpt {
	return func(sp *routeSpec) {
		sp.Deprecated = true
		sp.Summary = "[deprecated] " + sp.Summary
	}
}

func instanceNotFound() routeOpt {
	return withResponses(map[string]string{"404": "unknown instance"})
}

func noInstances() routeOpt {
	return withResponses(map[string]string{"503": "no instances configured"})
}

func wsRoute() routeOpt {
	return func(sp *routeSpec) {
		sp.Responses = map[string]string{"101": "switching protocols", "400": "bad request"}
	}
}

func newRouteSpec(pattern, summary string) routeSpec {
	method, path, _ := strings.Cut(pattern, " ")
	sp := routeSpec{
		Method:    method,
		Path:      path,
		Summary:   summary,
		Responses: map[string]string{"200": "OK"},
	}
	for _, seg := range strings.Split(path, "/") {
		if !strings.HasPrefix(seg, "{") || !strings.HasSuffix(seg, "}") {
			continue
		}
		name := strings.Trim(seg, "{}")
		desc := "path parameter"
		switch name {
		case "id":
			desc = "instance id"
		case "name":
			desc = "process or namespace name"
		}
		sp.Params = append(sp.Params, oaParam{
			Name: name, In: "path", Required: true, Description: desc,
			Schema: oaSchema{Type: "string"},
		})
	}
	return sp
}

// Minimal OpenAPI 3 document types (only what this API needs).
type oaDoc struct {
	OpenAPI    string                     `yaml:"openapi"`
	Info       oaInfo                     `yaml:"info"`
	Servers    []oaServer                 `yaml:"servers,omitempty"`
	Paths      map[string]map[string]oaOp `yaml:"paths"`
	Components oaComponents               `yaml:"components"`
}

type oaInfo struct {
	Title       string `yaml:"title"`
	Version     string `yaml:"version"`
	Description string `yaml:"description,omitempty"`
}

type oaServer struct {
	URL string `yaml:"url"`
}

type oaOp struct {
	Summary    string            `yaml:"summary"`
	Deprecated bool              `yaml:"deprecated,omitempty"`
	Parameters []oaParam         `yaml:"parameters,omitempty"`
	Responses  map[string]oaResp `yaml:"responses"`
}

type oaParam struct {
	Name        string   `yaml:"name"`
	In          string   `yaml:"in"`
	Required    bool     `yaml:"required,omitempty"`
	Description string   `yaml:"description,omitempty"`
	Schema      oaSchema `yaml:"schema"`
}

type oaSchema struct {
	Type string `yaml:"type,omitempty"`
}

type oaResp struct {
	Description string `yaml:"description"`
}

type oaComponents struct {
	Schemas map[string]oaSchemaObj `yaml:"schemas"`
}

type oaSchemaObj struct {
	Type       string              `yaml:"type,omitempty"`
	Properties map[string]oaSchema `yaml:"properties,omitempty"`
}

// buildOpenAPI renders the spec from the recorded route table.
func buildOpenAPI(specs []routeSpec) []byte {
	doc := oaDoc{
		OpenAPI: "3.0.3",
		Info: oaInfo{
			Title:   "process-compose-webui API",
			Version: "0.2.0",
			Description: "Go BFF for process-compose. Proxies N independent process-compose instances, " +
				"aggregates them in /api/cluster, and serves the Svelte UI. Tokens are server-side only " +
				"(X-PC-Token-Key from env, never in the browser).",
		},
		Servers: []oaServer{{URL: "http://127.0.0.1:18081"}},
		Paths:   map[string]map[string]oaOp{},
		Components: oaComponents{Schemas: map[string]oaSchemaObj{
			"Problem": {
				Type: "object",
				Properties: map[string]oaSchema{
					"type":   {Type: "string"},
					"title":  {Type: "string"},
					"status": {Type: "integer"},
					"detail": {Type: "string"},
					"code":   {Type: "string"},
				},
			},
		}},
	}
	for _, sp := range specs {
		op := oaOp{
			Summary:    sp.Summary,
			Deprecated: sp.Deprecated,
			Parameters: sp.Params,
			Responses:  map[string]oaResp{},
		}
		for code, desc := range sp.Responses {
			op.Responses[code] = oaResp{Description: desc}
		}
		if doc.Paths[sp.Path] == nil {
			doc.Paths[sp.Path] = map[string]oaOp{}
		}
		doc.Paths[sp.Path][strings.ToLower(sp.Method)] = op
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return []byte("openapi: 3.0.3\ninfo: {title: process-compose-webui API, version: 0.2.0}\npaths: {}\n")
	}
	return out
}
