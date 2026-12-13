package names

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DefaultOverridesPath is ~/.config/uq-tempmon/names, or "" when the user has
// no config directory.
func DefaultOverridesPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "uq-tempmon", "names")
}

// LoadOverrides reads "key = value" lines. A missing file is not an error.
func LoadOverrides(path string) (Overrides, error) {
	overrides := Overrides{}
	if path == "" {
		return overrides, nil
	}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return overrides, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for number := 1; scanner.Scan(); number++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || value == "" {
			return nil, fmt.Errorf("%s: строка %d: нужно «драйвер = название» или «драйвер/датчик = название»", path, number)
		}
		overrides[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return overrides, nil
}
