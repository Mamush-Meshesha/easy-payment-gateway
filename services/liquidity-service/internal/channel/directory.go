// Package channel exchanges files with banks.
package channel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"payment-gateway/liquidity-service/internal/engine"
)

const (
	outbox    = "outbox"    // for the bank
	inbox     = "inbox"     // from the bank
	processed = "processed" // read, kept for the records
	// settle is how long a file must not have changed before it is read: the bank
	// may still be writing it.
	settle  = 10 * time.Second
	maxFile = 20 << 20
)

// Directory is a folder shared with the bank, the way banks exchange payment
// files: their SFTP server is mounted or synchronised here. It holds outbox,
// inbox and processed.
type Directory struct {
	root string
	now  func() time.Time
}

// NewDirectory checks that the folder can be used, so that a wrong path is seen
// at the start and not with the first payment.
func NewDirectory(root string) (*Directory, error) {
	for _, d := range []string{outbox, inbox, processed} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o750); err != nil {
			return nil, err
		}
	}
	return &Directory{root: root, now: time.Now}, nil
}

// plainName refuses a name that would leave the folder.
func plainName(name string) error {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return fmt.Errorf("file name %q is not allowed", name)
	}
	return nil
}

// Send writes the file under another name first, so the bank never sees half of
// it. A file that is there already is the same one.
func (d *Directory) Send(_ context.Context, f engine.File) error {
	if err := plainName(f.Name); err != nil {
		return err
	}
	target := filepath.Join(d.root, outbox, f.Name)
	if old, err := os.ReadFile(target); err == nil {
		if !bytes.Equal(old, f.Data) {
			return fmt.Errorf("%s is there with other content", f.Name)
		}
		return nil
	}
	part := filepath.Join(d.root, outbox, "."+f.Name+".part")
	if err := os.WriteFile(part, f.Data, 0o640); err != nil {
		return err
	}
	return os.Rename(part, target)
}

// Receive returns the finished files in the inbox, oldest name first.
func (d *Directory) Receive(_ context.Context) ([]engine.File, error) {
	entries, err := os.ReadDir(filepath.Join(d.root, inbox))
	if err != nil {
		return nil, err
	}
	var out []engine.File
	for _, e := range entries {
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || strings.HasPrefix(e.Name(), ".") || d.now().Sub(info.ModTime()) < settle {
			continue
		}
		if info.Size() > maxFile {
			return nil, fmt.Errorf("%s is larger than %d bytes", e.Name(), maxFile)
		}
		data, err := os.ReadFile(filepath.Join(d.root, inbox, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, engine.File{Name: e.Name(), Data: data})
	}
	slices.SortFunc(out, func(a, b engine.File) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Done moves a file out of the inbox.
func (d *Directory) Done(_ context.Context, name string) error {
	if err := plainName(name); err != nil {
		return err
	}
	err := os.Rename(filepath.Join(d.root, inbox, name), filepath.Join(d.root, processed, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
