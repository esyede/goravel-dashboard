package support

// AppVersion is this build's version, stamped at build time (prod.sh, the
// Dockerfile): -ldflags "-X goravel/app/support.AppVersion=<version>".
// Plain `go build` / `go run` leave "dev".
var AppVersion = "dev"
