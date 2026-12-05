package app

import (
	"fmt"
	"os"
	"testing"
)

// Package tests bypass Run, so load the packager's metadata explicitly.
func TestMain(m *testing.M) {
	var err error
	applicationMetadata, err = os.ReadFile("../../mygo.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
