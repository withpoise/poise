package stele

import "maps"

// The MCP tool schemas are narrow and closed: every tool names its phase,
// scope, and selection, and no tool accepts another project root.

func emptyObjectSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
}

func digestSchema() map[string]any {
	return map[string]any{"type": "string", "pattern": "^sha256:[0-9a-f]{64}$"}
}

func reviewPhaseSchema() map[string]any {
	return map[string]any{
		"type": "string", "enum": []string{reviewPhasePlan, reviewPhaseImplementation},
		"default": reviewPhaseImplementation,
	}
}

func reviewScopeSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"kind", "id"},
		"properties": map[string]any{
			"kind": map[string]any{"type": "string", "enum": []string{"change", "specs"}},
			"id":   map[string]any{"type": "string", "minLength": 1},
		},
	}
}

func reviewSelectionSchema() map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"path": map[string]any{"type": "string"}, "requirementId": map[string]any{"type": "string"},
		"scenarioId": map[string]any{"type": "string"},
	}}
}

func reviewInputSchema() map[string]any {
	return mutationInputSchema(map[string]any{})
}

func mutationInputSchema(extra map[string]any, required ...string) map[string]any {
	properties := map[string]any{
		"phase": reviewPhaseSchema(), "scope": reviewScopeSchema(), "selection": reviewSelectionSchema(),
	}
	maps.Copy(properties, extra)
	return map[string]any{
		"type": "object", "additionalProperties": false, "required": append([]string{"scope"}, required...),
		"properties": properties,
	}
}

func evidenceIDsSchema() map[string]any {
	return map[string]any{
		"type": "array", "minItems": 1, "uniqueItems": true,
		"items": map[string]any{"type": "string", "minLength": 1},
	}
}

func reviewerSchema() map[string]any {
	return map[string]any{"type": "string", "minLength": 1, "maxLength": 200}
}

func runEvidenceInputSchema() map[string]any {
	return mutationInputSchema(map[string]any{
		"evidenceIds": evidenceIDsSchema(),
		"targets": map[string]any{
			"type": "array", "minItems": 1, "uniqueItems": true,
			"items": map[string]any{
				"type": "object", "additionalProperties": false, "required": []string{"path", "selector"},
				"properties": map[string]any{
					"path":     map[string]any{"type": "string", "minLength": 1},
					"selector": map[string]any{"type": []string{"string", "null"}},
				},
			},
		},
		"expectedDigest": digestSchema(),
	}, "evidenceIds", "targets", "expectedDigest")
}

func approvePlanInputSchema() map[string]any {
	return mutationInputSchema(map[string]any{
		"evidenceIds": evidenceIDsSchema(), "reviewer": reviewerSchema(), "expectedDigest": digestSchema(),
	}, "evidenceIds", "reviewer", "expectedDigest")
}

func recordReviewInputSchema() map[string]any {
	return mutationInputSchema(map[string]any{
		"reviewer":       reviewerSchema(),
		"decision":       map[string]any{"type": "string", "enum": []string{"approved", "changes-requested"}},
		"note":           map[string]any{"type": "string", "maxLength": 4000},
		"expectedDigest": digestSchema(),
	}, "reviewer", "decision", "expectedDigest")
}

func openFullReviewInputSchema() map[string]any {
	return mutationInputSchema(map[string]any{"digest": digestSchema()}, "digest")
}

func openFullReviewOutputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"url", "phase", "scope", "selection", "revision", "digest"},
		"properties": map[string]any{
			"url":   map[string]any{"type": "string", "pattern": "^http://127[.]0[.]0[.]1:"},
			"phase": reviewPhaseSchema(), "scope": reviewScopeSchema(), "selection": reviewSelectionSchema(),
			"revision": map[string]any{"type": "string"}, "digest": digestSchema(),
		},
	}
}

func reviewStatusSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"planApproval", "linkage", "execution", "humanReview"},
		"properties": map[string]any{
			"planApproval": map[string]any{"type": "string"}, "linkage": map[string]any{"type": "string"},
			"execution": map[string]any{"type": "string"}, "humanReview": map[string]any{"type": "string"},
		},
	}
}

func listReviewsOutputSchema() map[string]any {
	phase := map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"phase", "digest", "status", "attentionTotal"},
		"properties": map[string]any{
			"phase": reviewPhaseSchema(), "digest": digestSchema(), "status": reviewStatusSchema(),
			"attentionTotal": map[string]any{"type": "integer", "minimum": 0},
		},
	}
	return map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"reviews"},
		"properties": map[string]any{"reviews": map[string]any{"type": "array", "items": map[string]any{
			"type": "object", "additionalProperties": false, "required": []string{"scope", "phases"},
			"properties": map[string]any{
				"scope": reviewScopeSchema(), "phases": map[string]any{"type": "array", "items": phase},
			},
		}}},
	}
}

func reviewOutputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"snapshot"},
		"properties": map[string]any{"snapshot": map[string]any{
			"type": "object", "additionalProperties": false,
			"required": []string{
				"schemaVersion", "phase", "scope", "selection", "digest", "repository", "status",
				"attention", "attentionTotal", "humanReview", "actions",
			},
			"properties": map[string]any{
				"schemaVersion":  map[string]any{"type": "integer", "const": reviewSnapshotSchemaVersion},
				"phase":          reviewPhaseSchema(),
				"scope":          reviewScopeSchema(),
				"selection":      reviewSelectionSchema(),
				"revision":       map[string]any{"type": "string"},
				"digest":         digestSchema(),
				"repository":     map[string]any{"type": "object"},
				"status":         reviewStatusSchema(),
				"plan":           map[string]any{"type": "object"},
				"implementation": map[string]any{"type": "object"},
				"attention":      map[string]any{"type": "array"},
				"attentionTotal": map[string]any{"type": "integer", "minimum": 0},
				"humanReview":    map[string]any{"type": "object"},
				"actions":        map[string]any{"type": "array"},
			},
		}},
	}
}
