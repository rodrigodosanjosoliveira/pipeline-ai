// Command pipeline-hook is the PreToolUse hook that prevents the main session from
// editing code directly, enforcing delegation to pipeline agents.
package main

import (
	"io"
	"os"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/hook"
)

const (
	exitAllow = hook.ExitAllow
	exitBlock = hook.ExitBlock
)

func run(stdin io.Reader, stdout, stderr io.Writer) int {
	return hook.Run(stdin, stdout, stderr)
}

func main() {
	os.Exit(run(os.Stdin, os.Stdout, os.Stderr))
}
