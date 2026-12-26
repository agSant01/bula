//go:debug tlskex=pq

package main

import (
	"os"

	"github.com/gsantiago/bulla/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
