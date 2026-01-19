package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func runResolver(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: srcc resolve --srcs-file <file> --marker-dir <dir>")
	}

	var srcsFile string
	var markerDir string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--srcs-file":
			if i+1 >= len(args) {
				return fmt.Errorf("--srcs-file requires a value")
			}
			i++
			srcsFile = args[i]
		case "--marker-dir":
			if i+1 >= len(args) {
				return fmt.Errorf("--marker-dir requires a value")
			}
			i++
			markerDir = args[i]
		default:
			return fmt.Errorf("unknown flag: %s", args[i])
		}
	}

	if srcsFile == "" {
		return fmt.Errorf("--srcs-file is required")
	}
	if markerDir == "" {
		return fmt.Errorf("--marker-dir is required")
	}

	// Create marker directory
	if err := os.MkdirAll(markerDir, 0755); err != nil {
		return fmt.Errorf("failed to create marker dir %s: %w", markerDir, err)
	}

	// Read source files list
	srcsContent, err := os.ReadFile(srcsFile)
	if err != nil {
		return fmt.Errorf("failed to read srcs file: %w", err)
	}

	var srcPaths []string
	for _, line := range strings.Split(string(srcsContent), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			srcPaths = append(srcPaths, line)
		}
	}

	numModules := len(srcPaths)
	if numModules == 0 {
		return nil
	}

	// Assign module slots: each source file gets a unique slot 0..N-1
	fileToSlot := make(map[string]int)
	for i, file := range srcPaths {
		fileToSlot[file] = i
	}

	// Parse imports for each file
	deps := make(map[string][]string)
	for _, srcPath := range srcPaths {
		imports, err := parseImports(srcPath)
		if err != nil {
			return fmt.Errorf("failed to parse %s: %w", srcPath, err)
		}
		deps[srcPath] = imports
	}

	// Build set of known files for filtering
	knownFiles := make(map[string]bool)
	for _, srcPath := range srcPaths {
		knownFiles[srcPath] = true
	}

	// Filter deps to only include known files and convert to slots
	filteredDeps := make(map[string][]int)
	for file, imports := range deps {
		var depSlots []int
		for _, imp := range imports {
			if knownFiles[imp] {
				depSlots = append(depSlots, fileToSlot[imp])
			}
		}
		sort.Ints(depSlots)
		filteredDeps[file] = depSlots
	}

	// Check for cycles
	if err := detectCycles(filteredDeps, fileToSlot, srcPaths); err != nil {
		return err
	}

	// Write marker files as flat files with dots encoding the path
	// Format: <path-with-slashes-as-dots>.deps_<slot1>_<slot2>.marker
	// e.g., examples.app.main.deps_2_4.marker (from examples/app/main.src)
	for _, file := range srcPaths {
		depSlots := filteredDeps[file]

		// Build deps suffix
		depsPart := "deps"
		if len(depSlots) > 0 {
			depStrs := make([]string, len(depSlots))
			for i, s := range depSlots {
				depStrs[i] = strconv.Itoa(s)
			}
			depsPart += "_" + strings.Join(depStrs, "_")
		}

		// Encode path: examples/app/main.src -> examples.app.main
		pathWithoutExt := strings.TrimSuffix(file, filepath.Ext(file))
		pathEncoded := strings.ReplaceAll(pathWithoutExt, "/", ".")

		markerName := pathEncoded + "." + depsPart + ".marker"
		markerPath := filepath.Join(markerDir, markerName)

		if err := os.WriteFile(markerPath, []byte{}, 0644); err != nil {
			return fmt.Errorf("failed to write marker %s: %w", markerPath, err)
		}
	}

	// Output debug info
	debugInfo := struct {
		Sources      []string         `json:"sources"`
		Dependencies map[string][]int `json:"dependencies"`
	}{
		Sources:      srcPaths,
		Dependencies: filteredDeps,
	}
	debugJSON, _ := json.MarshalIndent(debugInfo, "", "  ")
	fmt.Fprintln(os.Stderr, string(debugJSON))

	return nil
}

// detectCycles checks for circular dependencies using DFS
func detectCycles(deps map[string][]int, fileToSlot map[string]int, srcPaths []string) error {
	numModules := len(srcPaths)

	// Convert to slot-based deps for easier traversal
	slotDeps := make(map[int][]int)
	for file, depSlots := range deps {
		slotDeps[fileToSlot[file]] = depSlots
	}

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)

	state := make([]int, numModules)
	var cyclePath []int

	var dfs func(node int) bool
	dfs = func(node int) bool {
		state[node] = visiting
		cyclePath = append(cyclePath, node)

		for _, dep := range slotDeps[node] {
			if state[dep] == visiting {
				// Found cycle
				cycleStart := -1
				for i, n := range cyclePath {
					if n == dep {
						cycleStart = i
						break
					}
				}
				cycle := cyclePath[cycleStart:]
				var cycleFiles []string
				for _, slot := range cycle {
					cycleFiles = append(cycleFiles, srcPaths[slot])
				}
				return true
			}
			if state[dep] == unvisited {
				if dfs(dep) {
					return true
				}
			}
		}

		state[node] = visited
		cyclePath = cyclePath[:len(cyclePath)-1]
		return false
	}

	for i := 0; i < numModules; i++ {
		if state[i] == unvisited {
			if dfs(i) {
				var cycleFiles []string
				for _, slot := range cyclePath {
					cycleFiles = append(cycleFiles, srcPaths[slot])
				}
				return fmt.Errorf("circular dependency detected: %s", strings.Join(cycleFiles, " -> "))
			}
		}
	}

	return nil
}
