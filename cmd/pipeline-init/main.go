// Command pipeline-init initializes a new project configured with the pipeline-ai pattern.
//
// It can be run via:
//
//	go run github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-init@latest
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold"
)

func main() {
	var opts scaffold.Options

	flag.StringVar(&opts.Name, "name", "", "Project name (required)")
	flag.StringVar(&opts.Type, "type", "", "Project format: desktop, api, or cli")
	flag.StringVar(&opts.Database, "db", "", "Database: postgres, mongo, or dynamo (default: postgres)")
	flag.StringVar(&opts.Module, "module", "", "Go module path (e.g., github.com/user/repo)")
	flag.StringVar(&opts.TargetDir, "dir", ".", "Target directory (default: current directory)")
	flag.StringVar(&opts.Summary, "summary", "", "One-line project description")

	noGit := flag.Bool("no-git", false, "Do not initialize a Git repository")
	flag.Parse()

	opts.InitGit = !*noGit
	opts.Stdout = os.Stdout
	opts.Stderr = os.Stderr

	// Interactive mode when essential flags were not provided
	reader := bufio.NewReader(os.Stdin)

	if opts.Name == "" {
		fmt.Print("Project name: ")
		text, _ := reader.ReadString('\n')
		opts.Name = strings.TrimSpace(text)
	}

	if opts.Type == "" {
		fmt.Println("\nChoose the project format:")
		fmt.Println("  1) desktop (Go + Wails v3 + React in a single binary)")
		fmt.Println("  2) api     (Go API server + React UI)")
		fmt.Println("  3) cli     (Pure Go command-line application)")
		fmt.Print("Option [1/2/3, default: 1]: ")
		text, _ := reader.ReadString('\n')
		choice := strings.ToLower(strings.TrimSpace(text))
		switch choice {
		case "2", "api":
			opts.Type = "api"
		case "3", "cli", "tui":
			opts.Type = "cli"
		default:
			opts.Type = "desktop"
		}
	}

	if opts.Database == "" {
		fmt.Println("\nChoose the database:")
		fmt.Println("  1) PostgreSQL (Relational)")
		fmt.Println("  2) MongoDB    (Document)")
		fmt.Println("  3) DynamoDB   (NoSQL Key-Value)")
		fmt.Print("Option [1/2/3, default: 1]: ")
		text, _ := reader.ReadString('\n')
		choice := strings.ToLower(strings.TrimSpace(text))
		switch choice {
		case "2", "mongo", "mongodb":
			opts.Database = "MongoDB"
		case "3", "dynamo", "dynamodb":
			opts.Database = "DynamoDB"
		default:
			opts.Database = "PostgreSQL"
		}
	}

	if opts.Module == "" {
		fmt.Printf("\nGo module path [default: %s]: ", opts.Name)
		text, _ := reader.ReadString('\n')
		mod := strings.TrimSpace(text)
		if mod != "" {
			opts.Module = mod
		} else {
			opts.Module = opts.Name
		}
	}

	fmt.Printf("\nInitializing project %q (%s, %s)...\n", opts.Name, opts.Type, opts.Database)
	if err := scaffold.Scaffold(opts); err != nil {
		fmt.Fprintf(os.Stderr, "\nERROR initializing project: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\nSuccess! Project configured with the pipeline-ai pattern.")
	fmt.Printf("Directory: %s\n\n", opts.TargetDir)
	fmt.Println("Next steps:")
	fmt.Println("  1. cd", opts.TargetDir)
	fmt.Println("  2. Open in Antigravity or Antigravity IDE")
	fmt.Println("  3. Start your first request with the pm-triage skill")
}
