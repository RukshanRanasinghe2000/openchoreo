// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package template

import (
	"github.com/openriti-platform/openriti/tools/language-server/lint/parser"
	"github.com/openriti-platform/openriti/tools/language-server/lint/ruleengine"
	"github.com/openriti-platform/openriti/tools/language-server/lint/ruleengine/schema"
)

// SchemaRule validates a document against an embedded JSON schema. It is the
// shared implementation behind every kind returned by RulesForKind.
type SchemaRule struct {
	name   string
	prefix string
	schema *schema.FieldSchema
}

func (r *SchemaRule) Name() string { return r.name }

func (r *SchemaRule) Evaluate(doc *parser.DocumentNode) ruleengine.Diagnostics {
	return schema.Validate(doc.Root, r.schema, r.prefix)
}
