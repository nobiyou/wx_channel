//go:build windows && amd64 && liteapp_embedded

package liteapp

import _ "embed"

// Populated by scripts/build-liteapp-test-package.ps1 from the verified native
// build. The binary is a build input, never an additional distribution file.
//
//go:embed runtime/wx_channel_liteapp.dll
var bundledDLL []byte
