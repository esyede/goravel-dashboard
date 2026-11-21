package main

import "embed"

// Assets compiled into the single binary. Vite's manifest is read from
// public/build/manifest.json (or public/build/.vite/manifest.json), so run
// `npm run build` before `go build`.
//
//go:embed all:public lang resources/views
var embeddedAssets embed.FS
