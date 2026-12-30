package scanner

import "testing"

func FuzzIgnoreMatch(f *testing.F) {
	f.Add("node_modules/x")
	f.Add("src/main.go")
	f.Add(".git/HEAD")
	f.Fuzz(func(t *testing.T, path string) {
		m, err := NewIgnoreMatcher(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		_ = m.Match(path)
	})
}

func FuzzBinarySniff(f *testing.F) {
	f.Add([]byte("package main\n"))
	f.Add([]byte{0x00, 0x01})
	f.Add([]byte{0xff, 0xfe})
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = IsBinaryContent(data)
	})
}
