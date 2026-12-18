// Package web contains the local UI. Login page scripts are kept out of the file server.
package web

import "embed"

//go:embed index.html styles.css app.js format.js views.js icons.js skyline.svg logo.png fonts/*.woff2 fonts/OFL.txt
var Files embed.FS
