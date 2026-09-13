package report

import "os"

// osReadFile is a test-only wrapper around os.ReadFile so we can
// keep the test file focused.
func osReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
