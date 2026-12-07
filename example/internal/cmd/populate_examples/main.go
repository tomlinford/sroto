package main

import (
	"os"
	"regexp"
)

// sources lists the docs whose code blocks are the source of truth for files
// in example/. Keep in sync with TestPopulateExamplesUpToDate.
var sources = []struct {
	doc     string
	pattern *regexp.Regexp
}{
	{"../README.md", regexp.MustCompile("(?s)```[^\\n]+\\n// filename: ([^\\n]+)\n\n(([^`]|`[^`])+)```")},
	{"../README.md", regexp.MustCompile("(?s)```nickel\\n# filename: ([^\\n]+\\.ncl)\n\n(([^`]|`[^`])+)```")},
	{"../NICKEL.md", regexp.MustCompile("(?s)```nickel\\n# filename: ([^\\n]+\\.ncl)\n\n(([^`]|`[^`])+)```")},
}

func main() {
	for _, src := range sources {
		fileData, err := os.ReadFile(src.doc)
		if err != nil {
			panic(err)
		}
		for _, arr := range src.pattern.FindAllSubmatch(fileData, -1) {
			if err := os.WriteFile(string(arr[1]), arr[2], 0666); err != nil {
				panic(err)
			}
		}
	}
}
