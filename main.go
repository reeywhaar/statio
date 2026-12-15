// Command statio is analytics for the sites one runs, sent by their servers: events counted by
// type, name and visitor, with where visitors came from, their countries and their browsers.
package main

import (
	"os"
	"time"

	"statio/internal/cli"
)

func main() {
	// Everything stored and logged is UTC.
	time.Local = time.UTC
	os.Exit(cli.Execute(os.Args[1:]))
}
