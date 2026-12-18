// Package contracts validates the shared API contract: the OpenAPI document, the generated island data and the
// example payloads in examples/ (valid) and examples/invalid/ (must be rejected).
package contracts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

const backendIslandCopy = "../backend/internal/game/data/island.json"

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	spec, err := openapi3.NewLoader().LoadFromFile("openapi.yaml")
	if err != nil {
		t.Fatalf("load openapi.yaml: %v", err)
	}
	if err := spec.Validate(context.Background()); err != nil {
		t.Fatalf("openapi.yaml invalid: %v", err)
	}
	return spec
}

func readJSON(t *testing.T, path string) any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return v
}

// schemaFor maps "examples/<Schema>.<label>.json" to components.schemas[<Schema>].
func schemaFor(t *testing.T, spec *openapi3.T, path string) *openapi3.Schema {
	t.Helper()
	name, _, _ := strings.Cut(filepath.Base(path), ".")
	ref, ok := spec.Components.Schemas[name]
	if !ok {
		t.Fatalf("%s: no schema named %q", path, name)
	}
	return ref.Value
}

func TestOpenAPIValid(t *testing.T) {
	loadSpec(t)
}

func TestValidExamples(t *testing.T) {
	spec := loadSpec(t)
	files, _ := filepath.Glob("examples/*.json")
	if len(files) == 0 {
		t.Fatal("no examples found")
	}
	for _, f := range files {
		if err := schemaFor(t, spec, f).VisitJSON(readJSON(t, f)); err != nil {
			t.Errorf("%s should be valid: %v", f, err)
		}
	}
}

// TestKeySchemasHaveExamples: every schema a client parses or sends has at least one valid example, so clients can
// use examples/ as test fixtures (docs/WORKPACKAGES.md).
func TestKeySchemasHaveExamples(t *testing.T) {
	for _, name := range []string{"ActionRequest", "GameView", "GameEvent", "WsMessage", "Error", "Room", "Session",
		"User", "AuthConfig", "AppRelease", "CreateRoomRequest", "StartGameRequest"} {
		labelled, _ := filepath.Glob("examples/" + name + ".*.json")
		if _, err := os.Stat("examples/" + name + ".json"); err != nil && len(labelled) == 0 {
			t.Errorf("no example for %s", name)
		}
	}
}

func TestInvalidExamplesRejected(t *testing.T) {
	spec := loadSpec(t)
	files, _ := filepath.Glob("examples/invalid/*.json")
	if len(files) == 0 {
		t.Fatal("no invalid examples found")
	}
	for _, f := range files {
		if err := schemaFor(t, spec, f).VisitJSON(readJSON(t, f)); err == nil {
			t.Errorf("%s should be rejected", f)
		}
	}
}

func TestIslandMatchesSchema(t *testing.T) {
	spec := loadSpec(t)
	if err := spec.Components.Schemas["Island"].Value.VisitJSON(readJSON(t, islandFile)); err != nil {
		t.Fatalf("island.json: %v", err)
	}
}

func TestBackendIslandCopyInSync(t *testing.T) {
	want, err := os.ReadFile(islandFile)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(backendIslandCopy)
	if err != nil {
		t.Fatalf("read %s: %v", backendIslandCopy, err)
	}
	if !bytes.Equal(want, got) {
		t.Fatalf("%s differs from contracts/island.json; run `make contracts-sync`", backendIslandCopy)
	}
}

// TestReconnectViewIsComplete pins the reconnect rule (docs/ARCHITECTURE.md §6.3): every game view carries the open
// trade offer, the running timer and the recipient's legal actions, so a client that lost its socket can redraw the
// whole table from one push.
func TestReconnectViewIsComplete(t *testing.T) {
	view := loadSpec(t).Components.Schemas["GameView"].Value
	for _, field := range []string{"pending_trade", "timer", "legal_actions"} {
		if !slices.Contains(view.Required, field) {
			t.Errorf("GameView must require %q", field)
		}
	}
}

// TestHiddenInformationNeverDeclared keeps secrets out of every server -> client game schema: no deck order, no dice
// seed, no steal index, and no open object (at any depth, every oneOf variant included) that could carry them.
func TestHiddenInformationNeverDeclared(t *testing.T) {
	spec := loadSpec(t)
	forbidden := []string{"deck", "steal_index", "d1", "d2"}
	for _, name := range []string{"WsGameState", "GameView", "GameEvent", "WsRoomClosed"} {
		walkSchema(t, name, spec.Components.Schemas[name], func(path string, s *openapi3.Schema) {
			for prop := range s.Properties {
				p := strings.ToLower(prop)
				if slices.Contains(forbidden, p) || strings.Contains(p, "seed") || strings.Contains(p, "deck_order") {
					t.Errorf("%s declares %q", path, prop)
				}
			}
		})
	}
}

// TestActionsCarryNoServerValues pins GAME-RULES §13 on the wire: no action variant has a field for the acting seat,
// the dice or the steal index, and every variant is closed, so a client cannot supply them. confirm_trade's `seat`
// names the counterparty, not the actor.
func TestActionsCarryNoServerValues(t *testing.T) {
	spec := loadSpec(t)
	walkSchema(t, "ActionRequest", spec.Components.Schemas["ActionRequest"], func(path string, s *openapi3.Schema) {
		for prop := range s.Properties {
			switch {
			case slices.Contains([]string{"dice", "d1", "d2", "steal_index"}, prop):
				t.Errorf("%s declares server-drawn %q", path, prop)
			case prop == "seat" && path != "ConfirmTradeAction":
				t.Errorf("%s declares the acting seat", path)
			}
		}
	})
}

// walkSchema calls visit on every object schema reachable from ref (properties, items, oneOf/anyOf/allOf) and fails
// any object that is not closed with additionalProperties: false. A $ref'd schema's path is its component name.
func walkSchema(t *testing.T, path string, ref *openapi3.SchemaRef, visit func(string, *openapi3.Schema)) {
	t.Helper()
	if ref == nil || ref.Value == nil {
		return
	}
	if ref.Ref != "" {
		path = ref.Ref[strings.LastIndex(ref.Ref, "/")+1:]
	}
	s := ref.Value
	if s.Type.Is("object") {
		if s.AdditionalProperties.Has == nil || *s.AdditionalProperties.Has {
			t.Errorf("%s must set additionalProperties: false", path)
		}
		visit(path, s)
	}
	for name, p := range s.Properties {
		walkSchema(t, path+"."+name, p, visit)
	}
	if s.Items != nil {
		walkSchema(t, path+"[]", s.Items, visit)
	}
	for _, xs := range [][]*openapi3.SchemaRef{s.OneOf, s.AnyOf, s.AllOf} {
		for i, x := range xs {
			walkSchema(t, fmt.Sprintf("%s|%d", path, i), x, visit)
		}
	}
}
