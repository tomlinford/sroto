package sroto_test

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/tomlinford/sroto"
)

// TestNickelDocSnippets evaluates every ```nickel block in NICKEL.md so the
// docs can't drift from sroto.ncl's real signatures again. Complete files
// marked "# filename:" are synced into example/ and checked by the example
// tests; the rest are wrapped into a minimal file based on their shape.
//
// The snippets run from a temp dir with no sroto.ncl in reach, so this also
// exercises the copy of sroto.ncl embedded in srotoc.
func TestNickelDocSnippets(t *testing.T) {
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel CLI not installed")
	}
	doc, err := os.ReadFile("NICKEL.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```nickel\n(.*?)```").FindAllStringSubmatch(string(doc), -1)
	if len(blocks) == 0 {
		t.Fatal("no nickel blocks found in NICKEL.md")
	}
	t.Chdir(t.TempDir())

	ran := 0
	for i, m := range blocks {
		if isNonEvaluatedDocBlock(m[1]) {
			continue
		}
		src, ok := wrapNickelSnippet(m[1])
		if !ok {
			t.Errorf("don't know how to evaluate this NICKEL.md block; teach wrapNickelSnippet its shape:\n%s", m[1])
			continue
		}
		ran++
		firstLine := strings.SplitN(strings.TrimSpace(m[1]), "\n", 2)[0]
		t.Run(fmt.Sprintf("block%02d", i), func(t *testing.T) {
			name := fmt.Sprintf("snippet%02d.ncl", i)
			if err := os.WriteFile(name, []byte(src), 0644); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("NICKEL.md block starting %q failed:\n%v\n--- evaluated as ---\n%s", firstLine, r, src)
				}
			}()
			sroto.RunSrotoc([]string{name, "--proto_out=" + t.TempDir()})
		})
	}
	if ran < 10 {
		t.Errorf("only %d NICKEL.md blocks were evaluated; did the classifier break?", ran)
	}
}

const docImport = "let sroto = import \"sroto.ncl\" in\n"

var (
	docFieldLine   = regexp.MustCompile(`(?m)^\w+ = sroto\.(\w*Field|Oneof) `)
	docEllipsisRec = regexp.MustCompile(`\{ \.\.\. \}`)
	docLetField    = regexp.MustCompile(`(?m)^let (\w+) = fun number =>`)
)

// isNonEvaluatedDocBlock reports whether a NICKEL.md block is deliberately
// not evaluated by TestNickelDocSnippets.
func isNonEvaluatedDocBlock(block string) bool {
	s := strings.TrimSpace(block)
	// Complete files are synced to example/ and covered by the example tests.
	if strings.HasPrefix(s, "# filename:") {
		return true
	}
	// Type signatures.
	return strings.Contains(strings.SplitN(s, "\n", 2)[0], " : ")
}

// wrapNickelSnippet turns a NICKEL.md block into a complete .ncl file, or
// reports false if it doesn't recognize the block's shape.
func wrapNickelSnippet(block string) (string, bool) {
	s := strings.TrimSpace(block)
	s = docEllipsisRec.ReplaceAllString(s, "{}")
	switch {
	case strings.Contains(s, `import "sroto.ncl"`):
		return s, true
	case strings.HasPrefix(s, "sroto.File"):
		return docImport + s, true
	case strings.HasSuffix(s, "\nin"):
		// Let-bindings. Lazy evaluation would never look at them in front of
		// an unrelated file, so apply each `let Name = fun number =>` field
		// constructor in a message.
		fields := ""
		for i, m := range docLetField.FindAllStringSubmatch(s, -1) {
			fields += fmt.Sprintf("    f%d = %s %d,\n", i, m[1], i+1)
		}
		return docImport + s + "\nsroto.File \"doc.proto\" \"doc\" {\n  DocMessage = sroto.Message {\n" + fields + "  } [],\n} []", true
	case strings.HasPrefix(s, "{"):
		// A message body.
		return docImport + "sroto.File \"doc.proto\" \"doc\" {\n  DocMessage = sroto.Message " + s + " [],\n} []", true
	case docFieldLine.MatchString(s):
		// A field or oneof: belongs inside a message.
		return docImport + "sroto.File \"doc.proto\" \"doc\" {\n  DocMessage = sroto.Message {\n" + s + ",\n  } [],\n} []", true
	case regexp.MustCompile(`^\w+ = `).MatchString(s):
		// A top-level definition.
		return docImport + "sroto.File \"doc.proto\" \"doc\" {\n" + s + ",\n} []", true
	}
	return "", false
}
