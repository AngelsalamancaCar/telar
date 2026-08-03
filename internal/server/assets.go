package server

import "embed"

// app.js and vendor/ are generated from web/src and web/vendor — see
// `make ui` (Makefile) or run the command below directly from web/.
//
//go:generate npm --prefix ../../web install
//go:generate npm --prefix ../../web run build
//go:embed web
var webFS embed.FS
