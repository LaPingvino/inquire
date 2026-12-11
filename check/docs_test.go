package check

import "os"

func readDoc() (string, error) {
	data, err := os.ReadFile("../docs/CHECKS.md")
	return string(data), err
}
