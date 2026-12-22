package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckRegistryKeys(t *testing.T) {
	const committed, old, foreign = "C148E18C", "658FD666", "DEADBEEF"
	known := []string{committed, old}
	tests := []struct {
		name        string
		registry    []string
		committed   []string
		wantUnknown []string
		wantOK      bool
	}{
		{"committed key only", []string{committed}, []string{committed}, nil, true},
		{"old key next to the committed key", []string{old, committed}, []string{committed}, nil, true},
		{"committed key missing", []string{old}, []string{committed}, nil, false},
		{"unknown key", []string{committed, foreign}, []string{committed}, []string{foreign}, false},
		{"no committed key", []string{old}, nil, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unknown, ok := checkRegistryKeys(tt.registry, tt.committed, known)
			assert.Equal(t, tt.wantUnknown, unknown)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}
