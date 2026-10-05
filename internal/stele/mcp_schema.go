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
		"startImplementation": map[string]any{"type": "boolean"},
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
				"advisory":       map[string]any{"type": "object"},
				"policy":         map[string]any{"type": "object"},
				"planApprovedBy": map[string]any{"type": "array"},
			},
		}},
	}
}

// recordAdvisoryInputSchema is the input of stele_record_advisory: the
// change, phase, and displayed digest, and the AdvisoryV1 document.
func recordAdvisoryInputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"change", "phase", "digest", "advisory"},
		"properties": map[string]any{
			"change":   map[string]any{"type": "string", "minLength": 1},
			"phase":    reviewPhaseSchema(),
			"digest":   digestSchema(),
			"advisory": map[string]any{"type": "object"},
		},
	}
}

// advisoryOutputSchema is the advisory as a snapshot carries it.
func advisoryOutputSchema() map[string]any {
	return map[string]any{
		"type": "object", "required": []string{"state"},
		"properties": map[string]any{
			"state":    map[string]any{"type": "string", "enum": []string{"current", "stale", "invalid"}},
			"problems": map[string]any{"type": "array"},
		},
	}
}

func projectInputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"properties": map[string]any{
			"outline": map[string]any{"type": "boolean"},
			"capabilities": map[string]any{
				"type": "array", "uniqueItems": true, "items": map[string]any{"type": "string", "minLength": 1},
			},
		},
	}
}

// appMapOutputSchema describes the canonical app map. It stays open: version
// 1 grows by additive fields.
func appMapOutputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"required": []string{
			"schemaVersion", "project", "repository", "digest", "counts", "totals", "catalog", "areas", "screens",
			"flows", "components", "gaps",
		},
		"properties": map[string]any{
			"schemaVersion": map[string]any{"type": "integer", "const": appMapSchemaVersion},
			"project":       map[string]any{"type": "object"},
			"revision":      map[string]any{"type": "string"},
			"repository":    map[string]any{"type": "object"},
			"digest":        digestSchema(),
			"counts":        map[string]any{"type": "object"},
			"totals":        map[string]any{"type": "object"},
			"catalog":       map[string]any{"type": "object"},
			"areas":         map[string]any{"type": "array"},
			"screens":       map[string]any{"type": "array"},
			"flows":         map[string]any{"type": "array"},
			"components":    map[string]any{"type": "array"},
			"gaps":          map[string]any{"type": "array"},
		},
	}
}

func projectOutputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"snapshot"},
		// The snapshot stays open: version 1 grows by additive fields.
		"properties": map[string]any{"snapshot": map[string]any{
			"type": "object",
			"required": []string{
				"schemaVersion", "project", "repository", "digest", "selection", "capabilities", "changes",
				"attention", "attentionTotal",
			},
			"properties": map[string]any{
				"schemaVersion":  map[string]any{"type": "integer", "const": projectSnapshotSchemaVersion},
				"project":        map[string]any{"type": "object"},
				"revision":       map[string]any{"type": "string"},
				"repository":     map[string]any{"type": "object"},
				"digest":         digestSchema(),
				"selection":      map[string]any{"type": "object"},
				"capabilities":   map[string]any{"type": "array"},
				"changes":        map[string]any{"type": "array"},
				"attention":      map[string]any{"type": "array"},
				"attentionTotal": map[string]any{"type": "integer", "minimum": 0},
				"ui":             map[string]any{"type": "object"},
			},
		}},
	}
}
