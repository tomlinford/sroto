package sroto_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomlinford/sroto"
)

func TestNickelCLINotInstalled(t *testing.T) {
	// Test that we get a helpful error when nickel CLI is missing
	if _, err := exec.LookPath("nickel"); err == nil {
		t.Skip("nickel CLI is installed, skipping this test")
	}

	// Create a temp directory with a simple .ncl file
	dir := t.TempDir()
	nickelFile := filepath.Join(dir, "test.ncl")
	content := `let sroto = import "sroto.ncl" in
sroto.File "test.proto" "test" {
  TestMessage = sroto.Message {
    id = sroto.Int64Field 1,
  },
} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	// Try to run srotoc - should fail gracefully
	defer func() {
		if r := recover(); r != nil {
			// Check that the panic message mentions nickel
			msg, ok := r.(string)
			if !ok {
				t.Errorf("panic value is not a string: %T: %v", r, r)
				return
			}
			if !strings.Contains(strings.ToLower(msg), "nickel") {
				t.Errorf("panic message doesn't mention nickel: %v", msg)
			}
		}
	}()

	outDir := t.TempDir()
	sroto.RunSrotoc([]string{nickelFile, "--proto_out=" + outDir})

	// If we get here without panic, the test should fail
	t.Error("expected panic when nickel CLI is not installed")
}

func TestNickelSyntaxError(t *testing.T) {
	// Test that syntax errors in .ncl files are reported properly
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	dir := t.TempDir()
	nickelFile := filepath.Join(dir, "invalid.ncl")

	// Invalid Nickel syntax: missing closing brace
	content := `let sroto = import "sroto.ncl" in
sroto.File "test.proto" "test" {
  TestMessage = sroto.Message {
    id = sroto.Int64Field 1,
  },
  # Missing closing brace here
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	// Try to run srotoc - should fail with syntax error
	defer func() {
		if r := recover(); r != nil {
			// Check that the error message is informative
			msg, ok := r.(string)
			if !ok {
				t.Errorf("panic value is not a string: %T: %v", r, r)
				return
			}
			if !strings.Contains(msg, "nickel") && !strings.Contains(msg, "invalid") {
				t.Logf("error message may not be informative enough: %v", msg)
			}
		} else {
			t.Error("expected panic for invalid Nickel syntax")
		}
	}()

	outDir := t.TempDir()
	sroto.RunSrotoc([]string{nickelFile, "--proto_out=" + outDir})
}

func TestNickelImportError(t *testing.T) {
	// Test that missing imports are reported properly
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	dir := t.TempDir()
	nickelFile := filepath.Join(dir, "missing_import.ncl")

	// Reference a non-existent import
	content := `let sroto = import "sroto.ncl" in
let nonexistent = import "does_not_exist.ncl" in

sroto.File "test.proto" "test" {
  TestMessage = sroto.Message {
    id = sroto.Int64Field 1,
  },
} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	// Try to run srotoc - should fail with import error
	defer func() {
		if r := recover(); r != nil {
			msg, ok := r.(string)
			if !ok {
				t.Errorf("panic value is not a string: %T: %v", r, r)
				return
			}
			if !strings.Contains(strings.ToLower(msg), "import") &&
				!strings.Contains(strings.ToLower(msg), "not found") {
				t.Logf("error message may not mention import error: %v", msg)
			}
		} else {
			t.Error("expected panic for missing import")
		}
	}()

	outDir := t.TempDir()
	sroto.RunSrotoc([]string{nickelFile, "--proto_out=" + outDir})
}

func TestNickelImportPathResolution(t *testing.T) {
	// Test that import paths are resolved correctly
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	// This test verifies that the import path logic in getNickelIRFileData works
	// We create a .ncl file that imports sroto.ncl from the repo root
	dir := t.TempDir()
	nickelFile := filepath.Join(dir, "test.ncl")

	content := `let sroto = import "sroto.ncl" in

sroto.File "test.proto" "test" {
  TestMessage = sroto.Message {
    id = sroto.Int64Field 1 [],
    name = sroto.StringField 2 [],
  } [],
} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	// This works with no sroto.ncl beside the file: srotoc falls back to its
	// embedded copy (see TestNickelEmbeddedLibrary).
	outDir := t.TempDir()
	sroto.RunSrotoc([]string{nickelFile, "--proto_out=" + outDir})

	// Verify the output file was created
	expectedProto := filepath.Join(outDir, "test.proto")
	if _, err := os.Stat(expectedProto); os.IsNotExist(err) {
		t.Errorf("expected proto file not created: %s", expectedProto)
	}
}

func TestNickelReservedFields(t *testing.T) {
	// Test that reserved fields are correctly transformed
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	dir := t.TempDir()
	nickelFile := filepath.Join(dir, "reserved.ncl")

	// Test shorthand reserved syntax
	content := `let sroto = import "sroto.ncl" in

sroto.File "test.proto" "test" {
  TestEnum = sroto.Enum {
    UNKNOWN = 0,
    FIRST = 1,
    THIRD = 3,
    reserved = [
      2,              # Single field number
      [10, 20],       # Range from 10 to 20
      [100, "max"],   # Range from 100 to max
      "DEPRECATED",   # Reserved name
    ],
  } [],
} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	sroto.RunSrotoc([]string{nickelFile, "--proto_out=" + outDir})

	// Read the generated proto and verify reserved fields are present
	protoContent, err := os.ReadFile(filepath.Join(outDir, "test.proto"))
	if err != nil {
		t.Fatal(err)
	}

	protoStr := string(protoContent)
	// Check that reserved statements are present with specific patterns
	expectedPatterns := []string{
		"reserved",   // General reserved keyword
		"DEPRECATED", // Reserved name
		"2",          // Single field number
		"10",         // Start of range
		"20",         // End of range
	}
	for _, pattern := range expectedPatterns {
		if !strings.Contains(protoStr, pattern) {
			t.Errorf("generated proto doesn't contain expected pattern: %q\nFull proto:\n%s", pattern, protoStr)
		}
	}
}

func TestNickelWellKnownTypes(t *testing.T) {
	// Test that well-known types work correctly
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	dir := t.TempDir()
	nickelFile := filepath.Join(dir, "wkt.ncl")

	content := `let sroto = import "sroto.ncl" in

sroto.File "test.proto" "test" {
  TestMessage = sroto.Message {
    created_at = sroto.Field sroto.WKT.Timestamp 1 [],
    metadata = sroto.Field sroto.WKT.Struct 2 [],
    duration = sroto.Field sroto.WKT.Duration 3 [],
    value = sroto.Field sroto.WKT.Value 4 [],
  } [],
} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	sroto.RunSrotoc([]string{nickelFile, "--proto_out=" + outDir})

	// Read the generated proto and verify WKT imports
	protoContent, err := os.ReadFile(filepath.Join(outDir, "test.proto"))
	if err != nil {
		t.Fatal(err)
	}

	protoStr := string(protoContent)
	// Check that WKT imports are present
	expectedImports := []string{
		"google/protobuf/timestamp.proto",
		"google/protobuf/struct.proto",
		"google/protobuf/duration.proto",
	}
	for _, imp := range expectedImports {
		if !strings.Contains(protoStr, imp) {
			t.Errorf("generated proto missing import: %s", imp)
		}
	}
}

func TestNickelComposedFields(t *testing.T) {
	// Test that composed fields with options work correctly
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	dir := t.TempDir()
	nickelFile := filepath.Join(dir, "composed.ncl")

	// Test field composition with options at multiple levels
	content := `let sroto = import "sroto.ncl" in

# Layer 1: Base custom field with validation options
let StringFieldWithValidation = fun number min_length max_length opts =>
  sroto.StringField number ([{
    type = {
      name = "rules",
      filename = "validate/validate.proto",
      package = "validate",
    },
    path = "string",
    value = {
      min_len = min_length,
      max_len = max_length,
    },
  }] @ opts)
in

# Layer 2: UUID field built on validated string field
let UUIDField = fun number opts =>
  StringFieldWithValidation number 36 36 ([{
    type = {
      name = "rules",
      filename = "validate/validate.proto",
      package = "validate",
    },
    path = "string.uuid",
    value = true,
  }] @ opts)
in

# Layer 3: Required UUID field built on UUID field
let RequiredUUIDField = fun number opts =>
  UUIDField number ([{
    type = {
      name = "field_behavior",
      filename = "google/api/field_behavior.proto",
      package = "google.api",
    },
    value = [sroto.EnumValueLiteral "REQUIRED"],
  }] @ opts)
in

sroto.File "test.proto" "test" {
  TestMessage = sroto.Message {
    # Uses base custom field
    nickname = StringFieldWithValidation 1 3 50 [],
    # Uses layer 2 (composed) custom field
    user_id = UUIDField 2 [],
    # Uses layer 3 (double composed) custom field
    tenant_id = RequiredUUIDField 3 [],
  } [],
} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	sroto.RunSrotoc([]string{nickelFile, "--proto_out=" + outDir})

	// Read the generated proto and verify composed field options
	protoContent, err := os.ReadFile(filepath.Join(outDir, "test.proto"))
	if err != nil {
		t.Fatal(err)
	}

	protoStr := string(protoContent)

	// Verify imports for options are present
	expectedImports := []string{
		"validate/validate.proto",
		"google/api/field_behavior.proto",
	}
	for _, imp := range expectedImports {
		if !strings.Contains(protoStr, imp) {
			t.Errorf("generated proto missing import: %s", imp)
		}
	}

	// Verify that composed options are present
	// Layer 1: nickname should have min_len and max_len
	if !strings.Contains(protoStr, "min_len") || !strings.Contains(protoStr, "max_len") {
		t.Error("nickname field missing validation options")
	}

	// Layer 2: user_id should have UUID validation AND min/max len (from composition)
	if !strings.Contains(protoStr, "uuid") {
		t.Error("user_id field missing UUID validation")
	}

	// Layer 3: tenant_id should have REQUIRED, UUID, and min/max len (from double composition)
	if !strings.Contains(protoStr, "REQUIRED") {
		t.Error("tenant_id field missing REQUIRED option")
	}

	// Verify the field numbers are correct
	expectedPatterns := []string{
		"nickname = 1",
		"user_id = 2",
		"tenant_id = 3",
	}
	for _, pattern := range expectedPatterns {
		if !strings.Contains(protoStr, pattern) {
			t.Errorf("generated proto missing expected pattern: %q", pattern)
		}
	}
}

func TestNickelEmbeddedLibrary(t *testing.T) {
	// sroto.ncl is embedded in srotoc, so `import "sroto.ncl"` must work from
	// a directory tree that has no copy of it anywhere on the import path.
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	root := t.TempDir()
	t.Chdir(root)
	// Private TMPDIR so the cleanup check below can't see other processes'
	// temp dirs (go test runs packages in parallel).
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	srcDir := filepath.Join("schemas", "nested")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatal(err)
	}
	nickelFile := filepath.Join(srcDir, "embedded.ncl")
	content := `let sroto = import "sroto.ncl" in

sroto.File "embedded.proto" "embedded" {
  TestMessage = sroto.Message {
    id = sroto.Int64Field 1 [],
  } [],
} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	sroto.RunSrotoc([]string{nickelFile, "--proto_out=out"})

	protoContent, err := os.ReadFile(filepath.Join("out", "embedded.proto"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(protoContent), "int64 id = 1;") {
		t.Errorf("unexpected proto output:\n%s", protoContent)
	}

	// The embedded copy is written to a temp dir; make sure it's cleaned up.
	leftovers, err := filepath.Glob(filepath.Join(tmp, "sroto-ncl-*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range leftovers {
		t.Errorf("embedded sroto.ncl temp dir not removed: %s", dir)
	}
}

func TestNickelLocalLibraryTakesPrecedence(t *testing.T) {
	// Like the Jsonnet importer, a sroto.ncl on the filesystem wins over the
	// embedded copy, so projects can pin or patch their own version.
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	dir := t.TempDir()
	t.Chdir(dir)
	localLib := `{
  File = fun file_name file_package definitions file_options => {
    name = "from_local_lib.proto",
    package = file_package,
  },
}
`
	if err := os.WriteFile("sroto.ncl", []byte(localLib), 0644); err != nil {
		t.Fatal(err)
	}
	content := `let sroto = import "sroto.ncl" in
sroto.File "ignored.proto" "local" {} []
`
	if err := os.WriteFile("local.ncl", []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	sroto.RunSrotoc([]string{"local.ncl", "--proto_out=out"})

	if _, err := os.Stat(filepath.Join("out", "from_local_lib.proto")); err != nil {
		t.Errorf("local sroto.ncl was not used: %v", err)
	}
}

func TestNickelImportPathEnvTakesPrecedence(t *testing.T) {
	// A sroto.ncl found through the user's NICKEL_IMPORT_PATH must also win
	// over the embedded copy.
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	vendorDir := t.TempDir()
	localLib := `{
  File = fun file_name file_package definitions file_options => {
    name = "from_env_lib.proto",
    package = file_package,
  },
}
`
	if err := os.WriteFile(filepath.Join(vendorDir, "sroto.ncl"), []byte(localLib), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NICKEL_IMPORT_PATH", vendorDir)

	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("a", "b"), 0755); err != nil {
		t.Fatal(err)
	}
	nickelFile := filepath.Join("a", "b", "env.ncl")
	content := `let sroto = import "sroto.ncl" in
sroto.File "ignored.proto" "env" {} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	sroto.RunSrotoc([]string{nickelFile, "--proto_out=out"})

	if _, err := os.Stat(filepath.Join("out", "from_env_lib.proto")); err != nil {
		t.Errorf("sroto.ncl from NICKEL_IMPORT_PATH was not used: %v", err)
	}
}

func TestNickelEmbeddedLibraryErrorPath(t *testing.T) {
	// Errors raised inside the embedded sroto.ncl shouldn't cite the temp
	// dir, which is deleted before the user can look at it.
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("a", "b"), 0755); err != nil {
		t.Fatal(err)
	}
	nickelFile := filepath.Join("a", "b", "missing_opts.ncl")
	// Message is missing its trailing options array.
	content := `let sroto = import "sroto.ncl" in
sroto.File "test.proto" "test" {
  TestMessage = sroto.Message {
    id = sroto.Int64Field 1 [],
  },
} []
`
	if err := os.WriteFile(nickelFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for missing options array")
		}
		msg := fmt.Sprint(r)
		if !strings.Contains(msg, "<embedded in srotoc>") {
			t.Errorf("error doesn't name the embedded library:\n%s", msg)
		}
		if strings.Contains(msg, "sroto-ncl-") {
			t.Errorf("error cites the deleted temp dir:\n%s", msg)
		}
	}()
	sroto.RunSrotoc([]string{nickelFile, "--proto_out=out"})
}

func TestNickelUnwritableTempDir(t *testing.T) {
	// If the embedded copy can't be written, a project with its own
	// sroto.ncl must keep working.
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}

	dir := t.TempDir()
	t.Chdir(dir)
	lib, err := sroto.NickelSources.ReadFile("sroto.ncl")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("sroto.ncl", lib, 0644); err != nil {
		t.Fatal(err)
	}
	content := `let sroto = import "sroto.ncl" in
sroto.File "test.proto" "test" {
  TestMessage = sroto.Message {
    id = sroto.Int64Field 1 [],
  } [],
} []
`
	if err := os.WriteFile("test.ncl", []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", filepath.Join(dir, "does", "not", "exist"))

	sroto.RunSrotoc([]string{"test.ncl", "--proto_out=out"})

	if _, err := os.Stat(filepath.Join("out", "test.proto")); err != nil {
		t.Errorf("expected proto file not created: %v", err)
	}
}
