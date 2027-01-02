package pathutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// ReadFile is os.ReadFile that waits out a replacement in progress: Windows
// refuses to open a file while another process renames over it.
func ReadFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the caller chooses the file
	for attempt := 0; err != nil && !errors.Is(err, fs.ErrNotExist) && runtime.GOOS == "windows" && attempt < 100; attempt++ {
		time.Sleep(10 * time.Millisecond)
		data, err = os.ReadFile(path) // #nosec G304 -- as above
	}
	return data, err
}

// ReadRegular reads a file that an untrusted folder offers. It refuses pipes,
// devices and anything over limit bytes, which could stall or exhaust a reader.
func ReadRegular(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("%s is too large", filepath.Base(path))
	}
	data, err := ReadFile(path)
	if err == nil && int64(len(data)) > limit { // it grew meanwhile
		return nil, fmt.Errorf("%s is too large", filepath.Base(path))
	}
	return data, err
}
