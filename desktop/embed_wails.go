//go:build wails

package desktop

import "embed"

// FrontendAssets is the built SPA (placeholder or ui/desktop/dist copy).
//
//go:embed frontend/dist/*
var FrontendAssets embed.FS