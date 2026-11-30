// Package shell embeds the ww shell function so `ww-helper init` can print it.
package shell

import _ "embed"

//go:embed ww.sh
var Script string
