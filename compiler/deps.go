package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// FileDeps represents the dependencies of a single file.
type FileDeps struct {
	File    string   `json:"file"`
	Imports []string `json:"imports"`
}

// DepsOutput represents the JSON output of the deps command.
type DepsOutput struct {
	Dependencies []FileDeps `json:"dependencies"`
}

func runDeps(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: srcc deps <file1.src> [file2.src ...]")
	}

	output := DepsOutput{
		Dependencies: make([]FileDeps, 0, len(args)),
	}

	for _, filePath := range args {
		imports, err := parseImports(filePath)
		if err != nil {
			return fmt.Errorf("failed to parse %s: %w", filePath, err)
		}

		output.Dependencies = append(output.Dependencies, FileDeps{
			File:    filePath,
			Imports: imports,
		})
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(output)
}

// parseImports reads a .src file and extracts all import statements.
// Import syntax: "import path/to/file.src" (workspace-relative path)
func parseImports(filePath string) ([]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	imports := make([]string, 0)
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}

		// Check for import statement
		if strings.HasPrefix(line, "import ") {
			importPath := strings.TrimSpace(strings.TrimPrefix(line, "import "))
			if importPath != "" {
				imports = append(imports, importPath)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return imports, nil
}
