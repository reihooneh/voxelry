package api

import (
	"encoding/json"

	"github.com/reihooneh/voxelry/engine/core"
)

// OpenAPI builds an OpenAPI 3.1 document from the tool registry, so every
// bound in the spec is the same one the engine enforces.
func OpenAPI() []byte {
	errResp := map[string]any{"description": "Error", "content": map[string]any{"application/json": map[string]any{
		"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}}
	paths := map[string]any{
		"/healthz": map[string]any{"get": map[string]any{"summary": "Liveness check", "operationId": "health",
			"responses": map[string]any{"200": map[string]any{"description": "Service is up"}}}},
		"/v1/tools": map[string]any{"get": map[string]any{"summary": "List all tools with their input schemas", "operationId": "listTools",
			"responses": map[string]any{"200": map[string]any{"description": "Tools and categories"}}}},
		"/v1/tools/{id}": map[string]any{"get": map[string]any{"summary": "Describe one tool", "operationId": "getTool",
			"parameters": []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}},
			"responses":  map[string]any{"200": map[string]any{"description": "Tool"}, "404": errResp}}},
	}
	for _, t := range core.All() {
		props := map[string]any{}
		for _, p := range t.Params {
			var sch map[string]any
			switch p.Kind {
			case core.Number:
				sch = map[string]any{"type": []string{"number", "string"}, "minimum": p.Min, "maximum": p.Max}
			case core.Int:
				sch = map[string]any{"type": []string{"integer", "string"}, "minimum": p.Min, "maximum": p.Max}
			case core.Select:
				enum := []string{}
				for _, o := range p.Options {
					enum = append(enum, o.Value)
				}
				sch = map[string]any{"type": "string", "enum": enum}
			case core.Text:
				sch = map[string]any{"type": "string", "maxLength": p.MaxLen}
			}
			sch["description"] = p.Label
			sch["default"] = p.Default
			props[p.Key] = sch
		}
		paths["/v1/tools/"+t.ID+"/run"] = map[string]any{"post": map[string]any{
			"summary": t.Title, "description": t.Problem + " Technique: " + t.Technique + ".", "operationId": "run_" + t.ID,
			"tags": []string{t.Category},
			"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{
				"schema": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
					"inputs": map[string]any{"type": "object", "additionalProperties": false, "properties": props}}}}}},
			"responses": map[string]any{
				"200": map[string]any{"description": "Result (headline, stats, charts, images, steps)"},
				"400": errResp, "413": errResp, "429": errResp, "503": errResp,
			}}}
	}
	doc := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{"title": "Voxelry API", "version": Version,
			"description": "Medical imaging physics tools. Inputs are validated against the same bounds as the browser; heavy tools run with higher limits and a time budget.",
			"license":     map[string]any{"name": "MIT"}},
		"servers": []any{map[string]any{"url": "https://voxelry-api.onrender.com"}},
		"paths":   paths,
		"components": map[string]any{"schemas": map[string]any{"Error": map[string]any{"type": "object",
			"properties": map[string]any{"ok": map[string]any{"type": "boolean"}, "error": map[string]any{"type": "string"}}}}},
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return b
}
