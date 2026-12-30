package metrics

import "testing"

func FuzzCountLOC(f *testing.F) {
	f.Add("a.go", []byte("package main\n"))
	f.Add("a.py", []byte("# hi\nx=1\n"))
	f.Fuzz(func(t *testing.T, path string, data []byte) {
		_ = CountLOC(path, data)
	})
}
