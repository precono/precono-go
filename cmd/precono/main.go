// Command precono is the command-line interface of the Precono Go runtime.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/precono/precono-go"
)

const usageText = `Usage: precono COMMAND [options]

Commands:
  validate      Validate Precono JSON/JSONL documents against the schema
  canonicalize  Print RFC 8785 (JCS) canonical JSON of a JSON document
  collect       Collect Diagnostic messages from JSON/JSONL into one Diagnostics payload
  fix           Apply machine-applicable diagnostic fixes to artifact files
  context       Render diagnostics as deterministic agent-context text
  migrate       Migrate a 0.1/0.2 Precono document to the 0.3.0 shape
  schema        List schema targets or print one embedded schema document
  version       Show the precono version

Options:
  -h, --help     Show this help
  -v, --version  Show the precono version

Run "precono COMMAND --help" for command-specific options.
`

const (
	exitOK      = 0
	exitInvalid = 1
	exitUsage   = 2
)

type cli struct {
	stdout io.Writer
	stderr io.Writer
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	c := &cli{stdout: stdout, stderr: stderr}
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return exitUsage
	}
	command := args[0]
	switch command {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usageText)
		return exitOK
	case "-v", "--version", "version":
		if command == "version" && len(args) > 1 {
			return c.usageError("precono version: unexpected arguments")
		}
		fmt.Fprintln(stdout, precono.Version)
		return exitOK
	case "schema":
		return c.runSchema(args[1:])
	case "validate":
		return c.runValidate(args[1:])
	case "canonicalize":
		return c.runCanonicalize(args[1:])
	case "collect":
		return c.runCollect(args[1:])
	case "fix":
		return c.runFix(args[1:])
	case "migrate":
		return c.runMigrate(args[1:])
	case "context":
		return c.runContext(args[1:])
	default:
		fmt.Fprintf(stderr, "precono: unknown command %q\n", command)
		fmt.Fprint(stderr, usageText)
		return exitUsage
	}
}

func (c *cli) usageError(message string) int {
	fmt.Fprintln(c.stderr, message)
	return exitUsage
}

// ---- schema -----------------------------------------------------------------

func (c *cli) runSchema(args []string) int {
	if len(args) > 1 {
		return c.usageError("precono schema: too many arguments")
	}
	names := precono.SchemaTargetNames()
	if len(args) == 0 {
		for _, name := range names {
			fmt.Fprintln(c.stdout, name)
		}
		return exitOK
	}
	name := args[0]
	if name == "-h" || name == "--help" {
		fmt.Fprintln(c.stdout, "Usage: precono schema [NAME]")
		return exitOK
	}
	text, ok := precono.SchemaTargetText(name)
	if !ok {
		fmt.Fprintf(c.stderr, "precono schema: unknown schema target %q\n", name)
		fmt.Fprintf(c.stderr, "available: %s\n", strings.Join(names, ", "))
		return exitUsage
	}
	fmt.Fprint(c.stdout, text)
	if !strings.HasSuffix(text, "\n") {
		fmt.Fprintln(c.stdout)
	}
	return exitOK
}

// ---- shared readers ---------------------------------------------------------

func readTextFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

type parseError struct {
	path    string
	message string
}

func (e *parseError) Error() string {
	return e.path + ": " + e.message
}

func parseJSONValue(text string) (any, error) {
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return nil, err
	}
	return value, nil
}

// loadDocuments reads a single JSON document, a JSON array of documents, or
// JSONL with one JSON value per non-blank line.
func loadDocuments(text string) ([]any, error) {
	if strings.TrimSpace(text) == "" {
		return []any{}, nil
	}
	var whole any
	if err := json.Unmarshal([]byte(text), &whole); err == nil {
		if arr, ok := whole.([]any); ok {
			return arr, nil
		}
		return []any{whole}, nil
	}
	documents := []any{}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var value any
		if err := json.Unmarshal([]byte(line), &value); err != nil {
			return nil, err
		}
		if arr, ok := value.([]any); ok {
			documents = append(documents, arr...)
		} else {
			documents = append(documents, value)
		}
	}
	return documents, nil
}

func profileFragments(document any) ([]map[string]any, error) {
	switch v := document.(type) {
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, errors.New("not a profile document")
			}
			out = append(out, m)
		}
		return out, nil
	case map[string]any:
		if profilesValue, has := v["profiles"]; has {
			switch inner := profilesValue.(type) {
			case map[string]any:
				out := []map[string]any{}
				for _, key := range sortedKeys(inner) {
					m, ok := inner[key].(map[string]any)
					if !ok {
						return nil, errors.New("not a profile document")
					}
					out = append(out, m)
				}
				return out, nil
			case []any:
				out := make([]map[string]any, 0, len(inner))
				for _, item := range inner {
					m, ok := item.(map[string]any)
					if !ok {
						return nil, errors.New("not a profile document")
					}
					out = append(out, m)
				}
				return out, nil
			}
		}
		return []map[string]any{v}, nil
	default:
		return nil, errors.New("not a profile document")
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// loadProfiles reads profile fragments from --profile / --registry files. It
// returns nil profiles and a non-zero exit code on error.
func (c *cli) loadProfiles(paths []string) ([]map[string]any, int) {
	profiles := []map[string]any{}
	failed := false
	for _, path := range paths {
		text, err := readTextFile(path)
		if err != nil {
			fmt.Fprintf(c.stderr, "precono: cannot read %s: %v\n", path, err)
			return nil, exitUsage
		}
		document, err := parseJSONValue(text)
		if err != nil {
			fmt.Fprintf(c.stderr, "%s: invalid JSON: %v\n", path, err)
			failed = true
			continue
		}
		fragments, err := profileFragments(document)
		if err != nil {
			fmt.Fprintf(c.stderr, "%s: %v\n", path, err)
			failed = true
			continue
		}
		for _, fragment := range fragments {
			for _, violation := range precono.ValidateProfile(fragment) {
				reportViolation(c.stdout, path, violation)
				failed = true
			}
			profiles = append(profiles, fragment)
		}
	}
	if failed {
		return nil, exitInvalid
	}
	return profiles, exitOK
}

func reportViolation(w io.Writer, path string, violation precono.ValidationError) {
	pointer := violation.Pointer
	if pointer == "" {
		pointer = "/"
	}
	fmt.Fprintf(w, "%s: %s [%s]\n", path, pointer, violation.Keyword)
}

func dedupeErrors(errs []precono.ValidationError) []precono.ValidationError {
	seen := map[[2]string]bool{}
	unique := make([]precono.ValidationError, 0, len(errs))
	for _, err := range errs {
		marker := [2]string{err.Pointer, err.Keyword}
		if seen[marker] {
			continue
		}
		seen[marker] = true
		unique = append(unique, err)
	}
	return unique
}

func validateDocument(target string, document any, profiles []map[string]any, strict bool) []precono.ValidationError {
	if len(profiles) == 0 {
		return dedupeErrors(precono.Validate(target, document))
	}
	var errs []precono.ValidationError
	switch target {
	case "diagnostics":
		errs = append(errs, precono.Validate("diagnostics", document)...)
		if m, ok := document.(map[string]any); ok {
			if items, ok := m["diagnostics"].([]any); ok {
				for index, item := range items {
					itemMap, ok := item.(map[string]any)
					if !ok {
						continue
					}
					for _, violation := range precono.ValidateWithRegistry("diagnostic", itemMap, profiles, strict) {
						errs = append(errs, precono.ValidationError{
							Pointer: fmt.Sprintf("/diagnostics/%d%s", index, violation.Pointer),
							Keyword: violation.Keyword,
							Message: violation.Message,
						})
					}
				}
			}
		}
	case "stream_envelope":
		errs = append(errs, precono.Validate("stream_envelope", document)...)
		if m, ok := document.(map[string]any); ok {
			if message, ok := m["message"].(map[string]any); ok {
				switch precono.DetectMessageTarget(message) {
				case "diagnostic":
					for _, violation := range precono.ValidateWithRegistry("diagnostic", message, profiles, strict) {
						errs = append(errs, precono.ValidationError{
							Pointer: "/message" + violation.Pointer,
							Keyword: violation.Keyword,
							Message: violation.Message,
						})
					}
				case "diagnostics":
					if items, ok := message["diagnostics"].([]any); ok {
						for index, item := range items {
							itemMap, ok := item.(map[string]any)
							if !ok {
								continue
							}
							for _, violation := range precono.ValidateWithRegistry("diagnostic", itemMap, profiles, strict) {
								errs = append(errs, precono.ValidationError{
									Pointer: fmt.Sprintf("/message/diagnostics/%d%s", index, violation.Pointer),
									Keyword: violation.Keyword,
									Message: violation.Message,
								})
							}
						}
					}
				}
			}
		}
	default:
		errs = append(errs, precono.ValidateWithRegistry(target, document, profiles, strict)...)
	}
	return dedupeErrors(errs)
}

// ---- validate ---------------------------------------------------------------

func (c *cli) runValidate(args []string) int {
	profilePaths := []string{}
	registryPaths := []string{}
	strict := false
	files := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--profile":
			if i+1 >= len(args) {
				return c.usageError("precono validate: --profile requires a FILE")
			}
			profilePaths = append(profilePaths, args[i+1])
			i++
		case strings.HasPrefix(arg, "--profile="):
			profilePaths = append(profilePaths, strings.TrimPrefix(arg, "--profile="))
		case arg == "--registry":
			if i+1 >= len(args) {
				return c.usageError("precono validate: --registry requires a FILE")
			}
			registryPaths = append(registryPaths, args[i+1])
			i++
		case strings.HasPrefix(arg, "--registry="):
			registryPaths = append(registryPaths, strings.TrimPrefix(arg, "--registry="))
		case arg == "--strict":
			strict = true
		case arg == "-h" || arg == "--help":
			fmt.Fprintln(c.stdout, "Usage: precono validate [--profile FILE]... [--registry FILE]... [--strict] FILE...")
			return exitOK
		case arg == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(arg, "-") && arg != "-":
			return c.usageError("precono validate: unknown option " + arg)
		default:
			files = append(files, arg)
		}
	}
	if len(files) == 0 {
		return c.usageError("Usage: precono validate [--profile FILE]... [--registry FILE]... [--strict] FILE...")
	}

	profiles, code := c.loadProfiles(append(append([]string{}, profilePaths...), registryPaths...))
	if code != exitOK {
		return code
	}

	failed := false
	for _, path := range files {
		text, err := readTextFile(path)
		if err != nil {
			fmt.Fprintf(c.stderr, "precono: cannot read %s: %v\n", path, err)
			return exitUsage
		}
		documents, err := loadDocuments(text)
		if err != nil {
			fmt.Fprintf(c.stderr, "%s: invalid JSON: %v\n", path, err)
			failed = true
			continue
		}
		for _, document := range documents {
			target := precono.DetectDocumentTarget(document)
			if target == "" {
				fmt.Fprintf(c.stderr, "%s: cannot determine Precono message type\n", path)
				failed = true
				continue
			}
			violations := validateDocument(target, document, profiles, strict)
			if len(violations) > 0 {
				failed = true
				for _, violation := range violations {
					reportViolation(c.stdout, path, violation)
				}
			}
		}
	}
	if failed {
		return exitInvalid
	}
	return exitOK
}

// ---- canonicalize -----------------------------------------------------------

func (c *cli) runCanonicalize(args []string) int {
	if len(args) != 1 {
		return c.usageError("Usage: precono canonicalize FILE")
	}
	if args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(c.stdout, "Usage: precono canonicalize FILE")
		return exitOK
	}
	text, err := readTextFile(args[0])
	if err != nil {
		fmt.Fprintf(c.stderr, "precono: cannot read %s: %v\n", args[0], err)
		return exitUsage
	}
	document, err := parseJSONValue(text)
	if err != nil {
		fmt.Fprintf(c.stderr, "%s: invalid JSON: %v\n", args[0], err)
		return exitInvalid
	}
	canonical, err := precono.CanonicalJSON(document)
	if err != nil {
		fmt.Fprintf(c.stderr, "precono: %v\n", err)
		return exitInvalid
	}
	fmt.Fprintln(c.stdout, canonical)
	return exitOK
}

// ---- collect ----------------------------------------------------------------

func (c *cli) runCollect(args []string) int {
	merge := false
	profilePaths := []string{}
	registryPaths := []string{}
	strict := false
	outputPath := ""
	files := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--merge":
			merge = true
		case arg == "--profile":
			if i+1 >= len(args) {
				return c.usageError("precono collect: --profile requires a FILE")
			}
			profilePaths = append(profilePaths, args[i+1])
			i++
		case strings.HasPrefix(arg, "--profile="):
			profilePaths = append(profilePaths, strings.TrimPrefix(arg, "--profile="))
		case arg == "--registry":
			if i+1 >= len(args) {
				return c.usageError("precono collect: --registry requires a FILE")
			}
			registryPaths = append(registryPaths, args[i+1])
			i++
		case strings.HasPrefix(arg, "--registry="):
			registryPaths = append(registryPaths, strings.TrimPrefix(arg, "--registry="))
		case arg == "--strict":
			strict = true
		case arg == "--output":
			if i+1 >= len(args) {
				return c.usageError("precono collect: --output requires a FILE")
			}
			outputPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--output="):
			outputPath = strings.TrimPrefix(arg, "--output=")
		case arg == "-h" || arg == "--help":
			fmt.Fprintln(c.stdout, "Usage: precono collect --merge [--profile FILE]... [--registry FILE]... [--strict] [--output FILE] FILE...")
			return exitOK
		case arg == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(arg, "-") && arg != "-":
			return c.usageError("precono collect: unknown option " + arg)
		default:
			files = append(files, arg)
		}
	}
	if !merge {
		return c.usageError("precono collect: --merge is required")
	}
	if len(files) == 0 {
		return c.usageError("Usage: precono collect --merge [--profile FILE]... [--registry FILE]... [--strict] [--output FILE] FILE...")
	}

	profiles, code := c.loadProfiles(append(append([]string{}, profilePaths...), registryPaths...))
	if code != exitOK {
		return code
	}

	collected := []*precono.Diagnostic{}
	for _, path := range files {
		text, err := readTextFile(path)
		if err != nil {
			fmt.Fprintf(c.stderr, "precono: cannot read %s: %v\n", path, err)
			return exitUsage
		}
		documents, err := loadDocuments(text)
		if err != nil {
			fmt.Fprintf(c.stderr, "%s: invalid JSON: %v\n", path, err)
			return exitInvalid
		}
		for _, document := range documents {
			target := precono.DetectDocumentTarget(document)
			if target == "" {
				fmt.Fprintf(c.stderr, "%s: cannot determine Precono message type\n", path)
				return exitInvalid
			}
			violations := validateDocument(target, document, profiles, strict)
			if len(violations) > 0 {
				for _, violation := range violations {
					reportViolation(c.stdout, path, violation)
				}
				return exitInvalid
			}
			extracted, err := extractDiagnostics(target, document)
			if err != nil {
				fmt.Fprintf(c.stderr, "precono collect: %v\n", err)
				return exitInvalid
			}
			collected = append(collected, extracted...)
		}
	}

	payload := precono.Diagnostics{SchemaVersion: precono.SchemaVersion, Diagnostics: collected}
	data, err := encodeIndented(payload.ToMap())
	if err != nil {
		fmt.Fprintf(c.stderr, "precono collect: %v\n", err)
		return exitInvalid
	}
	if outputPath != "" {
		if err := os.WriteFile(outputPath, data, 0o644); err != nil {
			fmt.Fprintf(c.stderr, "precono: cannot write %s: %v\n", outputPath, err)
			return exitUsage
		}
		return exitOK
	}
	if _, err := c.stdout.Write(data); err != nil {
		return exitUsage
	}
	return exitOK
}

func encodeIndented(value any) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func extractDiagnostics(target string, document any) ([]*precono.Diagnostic, error) {
	switch target {
	case "diagnostic":
		if m, ok := document.(map[string]any); ok {
			diagnostic, err := precono.DiagnosticFromMap(m)
			if err != nil {
				return nil, err
			}
			return []*precono.Diagnostic{diagnostic}, nil
		}
	case "diagnostics":
		if m, ok := document.(map[string]any); ok {
			collection, err := precono.DiagnosticsFromMap(m)
			if err != nil {
				return nil, err
			}
			return collection.Diagnostics, nil
		}
	case "stream_envelope":
		if m, ok := document.(map[string]any); ok {
			envelope, err := precono.StreamEnvelopeFromMap(m)
			if err != nil {
				return nil, err
			}
			switch message := envelope.Message.(type) {
			case *precono.Diagnostic:
				return []*precono.Diagnostic{message}, nil
			case *precono.Diagnostics:
				return message.Diagnostics, nil
			}
		}
	}
	return []*precono.Diagnostic{}, nil
}

// ---- context ----------------------------------------------------------------

func (c *cli) runContext(args []string) int {
	budget := 0
	hasBudget := false
	files := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--budget":
			if i+1 >= len(args) {
				return c.usageError("precono context: --budget requires an integer")
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 0 {
				return c.usageError("precono context: --budget requires a non-negative integer")
			}
			budget = n
			hasBudget = true
			i++
		case strings.HasPrefix(arg, "--budget="):
			n, err := strconv.Atoi(strings.TrimPrefix(arg, "--budget="))
			if err != nil || n < 0 {
				return c.usageError("precono context: --budget requires a non-negative integer")
			}
			budget = n
			hasBudget = true
		case arg == "-h" || arg == "--help":
			fmt.Fprintln(c.stdout, "Usage: precono context [--budget N] FILE...")
			return exitOK
		case arg == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(arg, "-") && arg != "-":
			return c.usageError("precono context: unknown option " + arg)
		default:
			files = append(files, arg)
		}
	}
	if len(files) == 0 {
		return c.usageError("Usage: precono context [--budget N] FILE...")
	}

	collected := []*precono.Diagnostic{}
	for _, path := range files {
		text, err := readTextFile(path)
		if err != nil {
			fmt.Fprintf(c.stderr, "precono: cannot read %s: %v\n", path, err)
			return exitUsage
		}
		documents, err := loadDocuments(text)
		if err != nil {
			fmt.Fprintf(c.stderr, "%s: invalid JSON: %v\n", path, err)
			return exitInvalid
		}
		for _, document := range documents {
			target := precono.DetectDocumentTarget(document)
			if target == "" {
				fmt.Fprintf(c.stderr, "%s: cannot determine Precono message type\n", path)
				return exitInvalid
			}
			violations := validateDocument(target, document, nil, false)
			if len(violations) > 0 {
				for _, violation := range violations {
					reportViolation(c.stdout, path, violation)
				}
				return exitInvalid
			}
			extracted, err := extractDiagnostics(target, document)
			if err != nil {
				fmt.Fprintf(c.stderr, "precono context: %v\n", err)
				return exitInvalid
			}
			collected = append(collected, extracted...)
		}
	}

	var rendered string
	var renderErr error
	if hasBudget {
		rendered, renderErr = precono.ToAgentContext(collected, budget)
	} else {
		rendered, renderErr = precono.ToAgentContext(collected)
	}
	if renderErr != nil {
		fmt.Fprintf(c.stderr, "precono context: %v\n", renderErr)
		return exitInvalid
	}
	fmt.Fprint(c.stdout, rendered)
	return exitOK
}

// ---- migrate ----------------------------------------------------------------

func (c *cli) runMigrate(args []string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(c.stdout, "Usage: precono migrate FILE")
		return exitOK
	}
	if len(args) != 1 {
		return c.usageError("Usage: precono migrate FILE")
	}
	text, err := readTextFile(args[0])
	if err != nil {
		fmt.Fprintf(c.stderr, "precono: cannot read %s: %v\n", args[0], err)
		return exitUsage
	}
	document, err := parseJSONValue(text)
	if err != nil {
		fmt.Fprintf(c.stderr, "%s: invalid JSON: %v\n", args[0], err)
		return exitInvalid
	}
	canonical, err := precono.CanonicalJSON(precono.Migrate(document))
	if err != nil {
		fmt.Fprintf(c.stderr, "precono: %v\n", err)
		return exitInvalid
	}
	fmt.Fprintln(c.stdout, canonical)
	return exitOK
}

// ---- fix --------------------------------------------------------------------

func (c *cli) runFix(args []string) int {
	unsafe := false
	inPlace := false
	positional := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--unsafe":
			unsafe = true
		case arg == "--in-place":
			inPlace = true
		case arg == "-h" || arg == "--help":
			fmt.Fprintln(c.stdout, "Usage: precono fix [--unsafe] [--in-place] DIAGNOSTICS_FILE ARTIFACT_FILE...")
			return exitOK
		case arg == "--":
			positional = append(positional, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(arg, "-") && arg != "-":
			return c.usageError("precono fix: unknown option " + arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) < 2 {
		return c.usageError("Usage: precono fix [--unsafe] [--in-place] DIAGNOSTICS_FILE ARTIFACT_FILE...")
	}
	diagnosticsPath := positional[0]
	artifactPaths := positional[1:]

	diagnosticsText, err := readTextFile(diagnosticsPath)
	if err != nil {
		fmt.Fprintf(c.stderr, "precono: cannot read %s: %v\n", diagnosticsPath, err)
		return exitUsage
	}
	diagnosticsDocument, err := parseJSONValue(diagnosticsText)
	if err != nil {
		fmt.Fprintf(c.stderr, "%s: invalid JSON: %v\n", diagnosticsPath, err)
		return exitInvalid
	}
	var diagnostics any
	switch value := diagnosticsDocument.(type) {
	case []any:
		diagnostics = value
	case map[string]any:
		items, ok := value["diagnostics"].([]any)
		if !ok {
			fmt.Fprintln(c.stderr, "precono fix: expected a Diagnostics payload or a JSON array of diagnostics")
			return exitInvalid
		}
		diagnostics = items
	default:
		fmt.Fprintln(c.stderr, "precono fix: expected a Diagnostics payload or a JSON array of diagnostics")
		return exitInvalid
	}

	sources := map[string]string{}
	for _, path := range artifactPaths {
		text, err := readTextFile(path)
		if err != nil {
			fmt.Fprintf(c.stderr, "precono: cannot read %s: %v\n", path, err)
			return exitUsage
		}
		sources[path] = text
	}

	result, err := precono.ApplyFixes(sources, diagnostics, unsafe)
	if err != nil {
		fmt.Fprintf(c.stderr, "precono fix: %v\n", err)
		return exitInvalid
	}
	if inPlace {
		for path, text := range result.Sources {
			if text == sources[path] {
				continue
			}
			mode := os.FileMode(0o644)
			if info, statErr := os.Stat(path); statErr == nil {
				mode = info.Mode().Perm()
			}
			if err := os.WriteFile(path, []byte(text), mode); err != nil {
				fmt.Fprintf(c.stderr, "precono: cannot write %s: %v\n", path, err)
				return exitUsage
			}
		}
	}
	canonical, err := precono.CanonicalJSON(result.ToMap())
	if err != nil {
		fmt.Fprintf(c.stderr, "precono: %v\n", err)
		return exitInvalid
	}
	fmt.Fprintln(c.stdout, canonical)
	return exitOK
}
