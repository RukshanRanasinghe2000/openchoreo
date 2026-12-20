// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package codecompletion

import (
	"slices"
	"strings"
	"testing"

	protocol "github.com/tliron/glsp/protocol_3_16"

	"github.com/openriti-platform/openriti/tools/language-server/lint/indexer"
	"github.com/openriti-platform/openriti/tools/language-server/lint/parser"
)

func TestAPIVersionCompletionOffersBothGroups(t *testing.T) {
	result, err := Handle("apiVersion: \nkind: Component\n", 1, 13)
	if err != nil {
		t.Fatal(err)
	}
	list, ok := result.(protocol.CompletionList)
	if !ok {
		t.Fatalf("expected a completion list, got %T", result)
	}
	for _, version := range []string{parser.OpenRitiV1Alpha1, parser.OpenChoreoV1Alpha1} {
		if !slices.ContainsFunc(list.Items, func(item protocol.CompletionItem) bool { return item.Label == version }) {
			t.Errorf("missing completion for %s", version)
		}
	}
}

func TestMetadataSnippetUsesDocumentAPIGroup(t *testing.T) {
	for version, prefix := range map[string]string{
		parser.OpenChoreoV1Alpha1: parser.OpenChoreoAPIPrefix,
		parser.OpenRitiV1Alpha1:   parser.OpenRitiAPIPrefix,
	} {
		result, err := Handle("apiVersion: "+version+"\nkind: Component\n", 3, 1)
		if err != nil {
			t.Fatal(err)
		}
		list, ok := result.(protocol.CompletionList)
		if !ok || !slices.ContainsFunc(list.Items, func(item protocol.CompletionItem) bool {
			return item.Label == "metadata" && item.InsertText != nil && strings.Contains(*item.InsertText, prefix+"display-name:")
		}) {
			t.Errorf("expected metadata keys with prefix %q, got %v", prefix, result)
		}
	}
}

func TestBindingInitialReferences(t *testing.T) {
	for kind, rel := range bindingRelationships {
		text := "apiVersion: openchoreo.dev/v1alpha1\nkind: " + kind
		got := RequiredPreviewWithIndex(text, 1, len("kind: "+kind), "  ", "", nil)
		if !strings.Contains(got, rel.pin+":") {
			t.Fatalf("%s: %q", kind, got)
		}
	}
}
func TestBindingReleaseNames(t *testing.T) {
	docs, err := parser.ParseYAML([]byte("apiVersion: openchoreo.dev/v1alpha1\nkind: ComponentRelease\nmetadata: {name: frozen, namespace: default}\nspec: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	idx := dynamicTestIndex{[]indexer.SnapshotDocument{{Document: docs[0]}}}
	text := "apiVersion: openriti.dev/v1alpha1\nkind: ReleaseBinding\nmetadata: {name: binding}\nspec:\n  releaseName: "
	items, ok := bindingReleaseItems(text, 5, 16, "", idx)
	if !ok || len(items) != 1 || items[0].Label != "frozen" {
		t.Fatal(ok, items)
	}
	idx.docs = append(idx.docs, idx.docs[0])
	items, _ = bindingReleaseItems(text, 5, 16, "", idx)
	if len(items) != 0 {
		t.Fatal("ambiguous release suggested")
	}
}
