package main

import (
	"os"

	"github.com/olujuwondare/kube-lens/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
