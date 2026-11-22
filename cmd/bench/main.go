// Command bench measures commands, compares them with confidence intervals, tracks history and gates regressions.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/versatile-sh/bench-engine/app"
)

func main() {
	err := app.Main(os.Args[1:], os.Stdout, os.Stderr)
	if err == nil {
		return
	}
	var exit app.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.Code)
	}
	fmt.Fprintln(os.Stderr, err)
	if errors.Is(err, app.ErrRegression) {
		os.Exit(1)
	}
	os.Exit(2)
}
