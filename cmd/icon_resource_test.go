package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBrowserIconResource_DifferentSVGsGetUniqueNames(t *testing.T) {
	red := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"><rect fill="red"/></svg>`)
	blue := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"><rect fill="blue"/></svg>`)

	redRes := browserIconResource(red)
	blueRes := browserIconResource(blue)

	assert.True(t, strings.HasSuffix(redRes.Name(), ".svg"))
	assert.True(t, strings.HasSuffix(blueRes.Name(), ".svg"))
	assert.NotEqual(t, redRes.Name(), blueRes.Name())
	assert.Equal(t, red, redRes.Content())
	assert.Equal(t, blue, blueRes.Content())
}

func TestBrowserIconResource_SameBytesGetSameName(t *testing.T) {
	icon := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"></svg>`)

	first := browserIconResource(icon)
	second := browserIconResource(icon)

	assert.Equal(t, first.Name(), second.Name())
}

func TestBrowserIconResource_PNGHasPngExtension(t *testing.T) {
	icon := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

	res := browserIconResource(icon)

	assert.True(t, strings.HasSuffix(res.Name(), ".png"))
	assert.Equal(t, icon, res.Content())
}
