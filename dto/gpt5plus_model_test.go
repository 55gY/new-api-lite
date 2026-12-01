package dto

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsGPT5PlusModel(t *testing.T) {
	tests := []struct {
		model string
		want  bool
	}{
		{"gpt-5", true},
		{"gpt-5-2025-08-07", true},
		{"gpt-5-chat-latest", true},
		{"gpt-5.1", true},
		{"gpt-5.1-codex-max", true},
		{"gpt-5.4-pro", true},
		{"gpt-6-astra", true},
		{"gpt-6-sol", true},
		{"gpt-6-luna", true},
		{"gpt-6.1-terra", true},
		{"gpt-6.2-astra", true},
		{"gpt-6.2-sol", true},
		{"gpt-7", true},
		{"gpt-4", false},
		{"gpt-4o", false},
		{"gpt-4.5-preview", false},
		{"gpt-3.5-turbo", false},
		{"chatgpt-4o-latest", false},
		{"gpt-5x", false},
		{"gpt-", false},
		{"o1", false},
		{"", false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, IsGPT5PlusModel(tt.model), tt.model)
	}
}

func TestGetSystemRoleNameGPT6(t *testing.T) {
	for _, model := range []string{"gpt-6-astra", "gpt-6-sol", "gpt-6.2-sol", "gpt-5.4"} {
		assert.Equal(t, "developer", (&GeneralOpenAIRequest{Model: model}).GetSystemRoleName(), model)
	}
	for _, model := range []string{"gpt-4o", "gpt-4.5-preview", "gpt-3.5-turbo"} {
		assert.Equal(t, "system", (&GeneralOpenAIRequest{Model: model}).GetSystemRoleName(), model)
	}
}
