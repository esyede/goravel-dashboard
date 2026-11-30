package main

import "embed"

// Assets compiled into the single binary: the UI (public/ui: AdminLTE Lite,
// htmx, Alpine, app.js/css), translations and mail/legal templates. The
// templ components are Go code already (app/views).
//
//go:embed all:public lang resources/views
var embeddedAssets embed.FS
