package managers

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"
)

type FileWhitelistRepository struct {
	hashesFile string
	namesFile  string

	hashes sync.Map // map[string]struct{}
	names  sync.Map // map[string]struct{}
}

func NewFileWhitelistRepository(hashesFile, namesFile string) (*FileWhitelistRepository, error) {
	hashes, err := loadLines(hashesFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load whitelist hashes: %w", err)
	}

	names, err := loadLines(namesFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load whitelist names: %w", err)
	}

	w := &FileWhitelistRepository{
		hashesFile: hashesFile,
		namesFile:  namesFile,
	}

	for hash := range hashes {
		w.hashes.Store(hash, struct{}{})
	}

	for name := range names {
		w.names.Store(name, struct{}{})
	}

	return w, nil
}

func (w *FileWhitelistRepository) IsWhitelisted(keyHash, name string) bool {
	if keyHash != "" {
		if w.IsHashWhitelisted(keyHash) {
			return true
		}
	}
	if name != "" {
		if w.IsNameWhitelisted(name) {
			return true
		}
	}
	return false
}

func (w *FileWhitelistRepository) IsHashWhitelisted(hash string) bool {
	_, ok := w.hashes.Load(hash)
	return ok
}

func (w *FileWhitelistRepository) IsNameWhitelisted(name string) bool {
	_, ok := w.names.Load(name)
	return ok
}

func (w *FileWhitelistRepository) WhitelistHash(hash string) error {
	hash = strings.ToLower(strings.TrimSpace(hash))
	if hash == "" {
		return nil
	}

	if _, loaded := w.hashes.LoadOrStore(hash, struct{}{}); loaded {
		return nil
	}

	file, err := os.OpenFile(w.hashesFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString(hash + "\n")
	return err
}

func loadLines(filename string) ([]string, error) {
	file, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()

	result := make([]string, 0)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			result = append(result, line)
		}
	}

	return result, scanner.Err()
}
