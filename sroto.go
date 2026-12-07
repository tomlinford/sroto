package sroto

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/go-jsonnet"
	"github.com/tomlinford/sroto/sroto_ir"
)

//go:embed sroto.libsonnet
var JsonnetSources embed.FS

// NickelSources holds sroto.ncl so that `import "sroto.ncl"` works from any
// .ncl file without a local copy, mirroring how JsonnetSources serves
// sroto.libsonnet.
//
//go:embed sroto.ncl
var NickelSources embed.FS

func RunSrotoc(args []string) {
	if len(args) == 0 {
		printHelp()
	}

	// arguments for jsonnet -> proto translation
	jPaths := []string{}
	protoOuts := []string{}
	jsonnetFiles := []string{}
	nickelFiles := []string{}

	// arguments for protoc subcall
	doProtocSubcall := false
	protocArgs := []string{}
	protocArgSet := map[string]struct{}{}

	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			printHelp()
		}
		prevNumArgs := len(jPaths) + len(protoOuts)
		jPaths = appendArgIfSet(jPaths, arg, "-J")
		jPaths = appendArgIfSet(jPaths, arg, "--jpath=")
		protoOuts = appendArgIfSet(protoOuts, arg, "--proto_out=")
		if prevNumArgs == len(jPaths)+len(protoOuts) {
			// Argument was not parsed above
			if !strings.HasPrefix(arg, "-") && strings.HasSuffix(arg, ".jsonnet") {
				jsonnetFiles = append(jsonnetFiles, arg)
			} else if !strings.HasPrefix(arg, "-") && strings.HasSuffix(arg, ".ncl") {
				nickelFiles = append(nickelFiles, arg)
			} else {
				if strings.Contains(arg, "_out=") {
					doProtocSubcall = true
				}
				protocArgs = append(protocArgs, arg)
				protocArgSet[arg] = struct{}{}
			}
		}
	}
	if len(protoOuts) > 1 {
		log.Fatal("too many values set for argument --proto_out=")
	}
	if len(protoOuts) == 0 && (len(jsonnetFiles) > 0 || len(nickelFiles) > 0) {
		log.Fatal("must set --proto_out if passing in .jsonnet or .ncl files")
	}

	// Process both Jsonnet and Nickel files
	allIRFileData := make(map[string][]json.RawMessage)

	// Get IR data from Jsonnet files
	for filename, fileDataArr := range getIRFileData(jsonnetFiles, jPaths) {
		allIRFileData[filename] = fileDataArr
	}

	// Get IR data from Nickel files
	for filename, fileDataArr := range getNickelIRFileData(nickelFiles) {
		allIRFileData[filename] = fileDataArr
	}

	for filename, fileDataArr := range allIRFileData {
		for _, fileData := range fileDataArr {
			// parse each file separately to enable better error reporting
			var irFile sroto_ir.File
			if err := json.Unmarshal(fileData, &irFile); err != nil {
				log.Fatal("parsing", filename, err)
			}
			outFilename := path.Join(protoOuts[0], irFile.Name)
			if err := os.MkdirAll(filepath.Dir(outFilename), 0777); err != nil {
				log.Fatal(err)
			}
			if err := os.WriteFile(outFilename, []byte(irFile.ToAST().Print()), 0666); err != nil {
				log.Fatal(err)
			}
			if _, ok := protocArgSet[irFile.Name]; !ok {
				protocArgs = append(protocArgs, irFile.Name)
				protocArgSet[irFile.Name] = struct{}{}
			}
		}
	}

	if doProtocSubcall {
		cmd := exec.Command("protoc", protocArgs...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			// will get a (*exec.Error) if `protoc` isn't found in $PATH.
			log.Fatal(err)
		}
	}
}

func appendArgIfSet(runningArgs []string, arg, argPrefix string) []string {
	if !strings.HasPrefix(arg, argPrefix) {
		return runningArgs
	}
	if len(arg) == len(argPrefix) {
		log.Fatalf("value for arg %q is unset", argPrefix)
	}
	return append(runningArgs, arg[len(argPrefix):])
}

type srotoJsonnetImporter struct {
	importer              jsonnet.Importer
	jsonnetSourceContents map[string]jsonnet.Contents
}

func (i *srotoJsonnetImporter) Import(importedFrom, importedPath string) (
	contents jsonnet.Contents, foundAt string, err error) {
	if contents, ok := i.jsonnetSourceContents[importedPath]; ok {
		return contents, importedPath, nil
	}
	contents, foundAt, err = i.importer.Import(importedFrom, importedPath)
	if err == nil {
		return contents, foundAt, err
	}
	if f, err := JsonnetSources.Open(importedPath); err == nil {
		defer func() { _ = f.Close() }()
		b := strings.Builder{}
		if _, err := io.Copy(&b, f); err != nil {
			panic(err) // should be impossible -- everything is in-memory
		}
		contents := jsonnet.MakeContents(b.String())
		i.jsonnetSourceContents[importedPath] = contents
		return contents, importedPath, nil
	}
	return contents, foundAt, err
}

func getIRFileData(jsonnetFiles, jPaths []string) map[string][]json.RawMessage {
	irFileData := map[string][]json.RawMessage{}
	if len(jsonnetFiles) == 0 {
		return irFileData
	}
	vm := jsonnet.MakeVM()
	vm.Importer(&srotoJsonnetImporter{
		importer:              jsonnet.Importer(&jsonnet.FileImporter{JPaths: jPaths}),
		jsonnetSourceContents: make(map[string]jsonnet.Contents),
	})
	jsonnetSnippet := generateJsonnetSnippet(jsonnetFiles)
	if jsonStr, err := vm.EvaluateAnonymousSnippet("-", jsonnetSnippet); err != nil {
		panic(err.Error())
	} else if err := json.NewDecoder(strings.NewReader(jsonStr)).Decode(&irFileData); err != nil {
		panic(fmt.Sprintf("parsing jsonnet output: %s", err))
	}
	return irFileData
}

func generateJsonnetSnippet(jsonnetFiles []string) string {
	sb := &strings.Builder{}
	for i, arg := range jsonnetFiles {
		fmt.Fprintf(sb, "local f%d = import %q;\n", i, arg)
	}
	sb.WriteString(`
local manifest(file) =
    if std.isArray(file)
    then [f.manifestSrotoIR() for f in file]
    else [file.manifestSrotoIR()];`)
	sb.WriteString("\n\n{\n")
	for i, arg := range jsonnetFiles {
		fmt.Fprintf(sb, "    %q: manifest(f%d),\n", arg, i)
	}
	sb.WriteString("}\n")
	return sb.String()
}

// getNickelIRFileData processes Nickel files using the nickel CLI
func getNickelIRFileData(nickelFiles []string) map[string][]json.RawMessage {
	irFileData := map[string][]json.RawMessage{}
	if len(nickelFiles) == 0 {
		return irFileData
	}

	// The nickel CLI only imports from the filesystem, so write the embedded
	// library to a temp dir and give it the lowest import priority: nickel
	// searches --import-path flags first and NICKEL_IMPORT_PATH entries
	// after, so the dir goes at the end of NICKEL_IMPORT_PATH. A sroto.ncl
	// next to the importing file, on an --import-path below, or on the user's
	// own NICKEL_IMPORT_PATH still wins, matching the Jsonnet importer's
	// filesystem-first behavior.
	env := os.Environ()
	embeddedDir, err := writeEmbeddedNickelSources()
	if err != nil {
		// Not fatal: a project with its own sroto.ncl doesn't need the
		// embedded copy. If it does, nickel reports the missing import.
		log.Printf("warning: embedded sroto.ncl unavailable: %s", err)
	} else {
		defer func() { _ = os.RemoveAll(embeddedDir) }()
		importPath := embeddedDir
		if existing := os.Getenv("NICKEL_IMPORT_PATH"); existing != "" {
			importPath = existing + string(os.PathListSeparator) + embeddedDir
		}
		env = append(env, "NICKEL_IMPORT_PATH="+importPath)
	}

	for _, nickelFile := range nickelFiles {
		// Get the directory of the file to add as import path
		fileDir := filepath.Dir(nickelFile)
		parentDir := filepath.Join(fileDir, "..")

		// Import paths: current directory, the file's directory, and its
		// parent directory. The embedded sroto.ncl comes last, via env.
		cmd := exec.Command("nickel", "export",
			"--import-path", ".",
			"--import-path", fileDir,
			"--import-path", parentDir,
			"--format", "json",
			nickelFile)
		cmd.Env = env
		output, err := cmd.Output()
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				stderr := string(exitErr.Stderr)
				if embeddedDir != "" {
					// The temp dir is gone by the time anyone reads this.
					stderr = strings.ReplaceAll(stderr, embeddedDir, "<embedded in srotoc>")
				}
				panic(fmt.Sprintf("nickel export failed for %s: %s\n%s", nickelFile, err, stderr))
			}
			panic(fmt.Sprintf("nickel export failed for %s: %s", nickelFile, err))
		}

		// Check if output is an array or a single object
		var irDataArray []json.RawMessage
		if err := json.Unmarshal(output, &irDataArray); err == nil {
			// Successfully parsed as array, filter out library files (no name field)
			var validFiles []json.RawMessage
			for _, item := range irDataArray {
				var checkObj map[string]interface{}
				if err := json.Unmarshal(item, &checkObj); err == nil {
					if _, hasName := checkObj["name"]; hasName {
						validFiles = append(validFiles, item)
					}
				}
			}
			if len(validFiles) > 0 {
				irFileData[nickelFile] = validFiles
			}
		} else {
			// Not an array, try parsing as single object
			var irData json.RawMessage
			if err := json.Unmarshal(output, &irData); err != nil {
				panic(fmt.Sprintf("parsing %s json: %s", nickelFile, err))
			}
			// Check if it's a library file (no name field) - skip if so
			var checkObj map[string]interface{}
			if err := json.Unmarshal(irData, &checkObj); err == nil {
				if _, hasName := checkObj["name"]; !hasName {
					// Library file, skip it
					continue
				}
			}
			// Wrap single object in array
			irFileData[nickelFile] = []json.RawMessage{irData}
		}
	}

	return irFileData
}

// writeEmbeddedNickelSources copies NickelSources into a new temp directory
// and returns its path. The caller removes it.
func writeEmbeddedNickelSources() (string, error) {
	dir, err := os.MkdirTemp("", "sroto-ncl-")
	if err != nil {
		return "", err
	}
	b, err := NickelSources.ReadFile("sroto.ncl")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "sroto.ncl"), b, 0644)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

//go:embed srotoc_help.txt
var srotocHelp string

func printHelp() {
	out, err := exec.Command("protoc").CombinedOutput()
	if err != nil {
		log.Fatal(err)
	}
	// only show the options
	protocHelp := regexp.MustCompile(`(?s) +-.*`).Find(out)
	fmt.Print(srotocHelp)
	_, _ = os.Stdout.Write(protocHelp)
}
