// Command inquire is InQuire: a command-line document and presentation
// suite for assistants (docs/DESIGN.md).
package main

import (
	"os"

	"github.com/LaPingvino/inquire/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], &cli.Env{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}))
}
