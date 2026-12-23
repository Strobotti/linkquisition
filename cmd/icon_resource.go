package main

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
)

const (
	iconResourceHashBytes  = 8
	iconResourceProbeBytes = 64
	iconResourcePrefix     = "browser-icon"
)

// browserIconResource wraps icon bytes in a static resource with a unique name.
// Fyne caches images and SVG renders by resource name, so sharing a fixed name
// like "icon.png" between browsers would make them display each other's icon.
func browserIconResource(iconBytes []byte) fyne.Resource {
	sum := sha256.Sum256(iconBytes)
	ext := ".png"
	if isSVGIconData(iconBytes) {
		ext = ".svg"
	}
	return fyne.NewStaticResource(
		fmt.Sprintf("%s-%x%s", iconResourcePrefix, sum[:iconResourceHashBytes], ext),
		iconBytes,
	)
}

func isSVGIconData(data []byte) bool {
	head := strings.ToLower(string(data))
	if len(head) > iconResourceProbeBytes {
		head = head[:iconResourceProbeBytes]
	}
	head = strings.TrimSpace(head)
	return strings.HasPrefix(head, "<svg") || strings.HasPrefix(head, "<?xml") || strings.HasPrefix(head, "<!doctype svg")
}
