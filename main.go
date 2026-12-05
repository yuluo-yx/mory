// Mory is a macOS writing app rendered by MyGo's native GPU UI.
package main

import (
	_ "embed"

	"github.com/yuluo-yx/mory/internal/app"
)

// Keep the runtime version tied to the configuration used by the packager.
//
//go:embed mygo.json
var applicationMetadata []byte

func main() {
	app.Run(applicationMetadata)
}
