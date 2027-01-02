package pathutil

import (
	"errors"
	"io/fs"
	"os"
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
