package neo4j

import (
	"errors"
	"fmt"
	"testing"

	neo4jdriver "github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

func TestBoolProp(t *testing.T) {
	t.Parallel()
	if got, err := boolProp(map[string]any{}, "x"); err != nil || got {
		t.Errorf("absent = (%v, %v), want (false, nil)", got, err)
	}
	if got, err := boolProp(map[string]any{"x": nil}, "x"); err != nil || got {
		t.Errorf("nil (projected absent) = (%v, %v), want (false, nil)", got, err)
	}
	if got, err := boolProp(map[string]any{"x": true}, "x"); err != nil || !got {
		t.Errorf("true = (%v, %v), want (true, nil)", got, err)
	}
	if _, err := boolProp(map[string]any{"x": "nope"}, "x"); err == nil {
		t.Error("a present non-bool value should surface an error")
	}
}

func TestEntityNotFound(t *testing.T) {
	t.Parallel()
	const code = "Neo.ClientError.Statement.EntityNotFound"
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"entity not found, wrapped twice", fmt.Errorf("link %q: %w", "a",
			fmt.Errorf("run: %w", &neo4jdriver.Neo4jError{Code: code})), true},
		{"another client error", &neo4jdriver.Neo4jError{Code: "Neo.ClientError.Statement.SyntaxError"}, false},
		{"a transient error", &neo4jdriver.Neo4jError{Code: "Neo.TransientError.Transaction.DeadlockDetected"}, false},
		{"plain error with the code as text", errors.New(code), false},
		{"nil", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := entityNotFound(tt.err); got != tt.want {
				t.Errorf("entityNotFound(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
