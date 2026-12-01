package model_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// GA image models (C12): gemini-3-pro-image and gemini-3.1-flash-image must
// be recognised as imagine-capable, like their preview variants.
func TestIsGeminiModelSupportImagineGAModels(t *testing.T) {
	for _, model := range []string{
		"gemini-3-pro-image",
		"gemini-3.1-flash-image",
		"gemini-3-pro-image-preview",
		"gemini-3.1-flash-image-preview",
		"gemini-2.5-flash-image",
	} {
		assert.True(t, IsGeminiModelSupportImagine(model), model)
	}
	assert.False(t, IsGeminiModelSupportImagine("gemini-3-pro-preview"))
	assert.False(t, IsGeminiModelSupportImagine("gemini-2.5-flash"))
}
