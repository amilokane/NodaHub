//go:build !linux

package tuning

import (
	"context"
	"errors"
)

const runtimeDirectorySync = false

func Serve(context.Context, []string) error { return errors.New("host tuning helper requires Linux") }
