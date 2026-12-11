package main

//go:generate go run genlicenses.go

// embeddedLicenses is filled by the generated licenses_gen.go (see genlicenses.go).
var embeddedLicenses = "License texts are not embedded in this build; build with `make build` to include them.\n"
