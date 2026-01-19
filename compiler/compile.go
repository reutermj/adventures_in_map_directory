package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

func runCompile(args []string) error {
	var inputPath, outputPath string
	var depPaths []string

	// Parse flags: --input <file> --output <file> [--dep <file>...]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--input":
			if i+1 >= len(args) {
				return fmt.Errorf("--input requires a value")
			}
			i++
			inputPath = args[i]
		case "--output":
			if i+1 >= len(args) {
				return fmt.Errorf("--output requires a value")
			}
			i++
			outputPath = args[i]
		case "--dep":
			if i+1 >= len(args) {
				return fmt.Errorf("--dep requires a value")
			}
			i++
			depPaths = append(depPaths, args[i])
		default:
			return fmt.Errorf("unknown flag: %s", args[i])
		}
	}

	if inputPath == "" {
		return fmt.Errorf("--input is required")
	}
	if outputPath == "" {
		return fmt.Errorf("--output is required")
	}

	// Read input file
	inputFile, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("failed to open input file: %w", err)
	}
	defer inputFile.Close()

	// Compute SHA256 hash of source file
	hasher := sha256.New()
	if _, err := io.Copy(hasher, inputFile); err != nil {
		return fmt.Errorf("failed to read input file: %w", err)
	}

	// Sort dep paths for deterministic ordering
	sort.Strings(depPaths)

	// Read and incorporate each dependency's hash
	// The .out files contain the hash of that dependency (and its transitive deps)
	for _, depPath := range depPaths {
		depContent, err := os.ReadFile(depPath)
		if err != nil {
			return fmt.Errorf("failed to read dependency file %s: %w", depPath, err)
		}
		// Write the dependency hash into our hasher
		// This means our hash changes if any dependency's hash changes
		hasher.Write([]byte(strings.TrimSpace(string(depContent))))
	}

	hash := hasher.Sum(nil)

	// Write hash to output file
	outputFile, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	defer outputFile.Close()

	_, err = fmt.Fprintf(outputFile, "%x\n", hash)
	if err != nil {
		return fmt.Errorf("failed to write output file: %w", err)
	}

	return nil
}
