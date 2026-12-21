package soundx

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Contents describes generated XML and validated relative sample paths to copy
// from the source. The archive layer does not interpret instrument settings.
type Contents struct {
	XML     map[string][]byte
	Samples []string
}

// OpenSource opens a ZIP archive or confines directory access with os.OpenRoot.
// The caller must call the returned close function when done.
func OpenSource(name string) (fs.FS, func() error, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, nil, err
	}
	if info.IsDir() {
		root, err := os.OpenRoot(name)
		if err != nil {
			return nil, nil, err
		}
		return root.FS(), root.Close, nil
	}
	reader, err := zip.OpenReader(name)
	if err != nil {
		return nil, nil, err
	}
	seen := make(map[string]bool)
	for _, f := range reader.File {
		entry := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(entry) || strings.Contains(entry, "\\") || seen[entry] {
			reader.Close()
			return nil, nil, fmt.Errorf("unsafe or duplicate ZIP entry %q", f.Name)
		}
		seen[entry] = true
	}
	return reader, reader.Close, nil
}

// Write creates new output only and removes incomplete output on failure.
// A .soundx suffix selects ZIP output; other names select a directory.
// Only referenced samples are copied, without decoding or modifying audio.
func Write(source fs.FS, contents Contents, output string) (err error) {
	var create func(string) (io.WriteCloser, error)
	var finish func() error
	if strings.EqualFold(filepath.Ext(output), ".soundx") {
		file, openErr := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if openErr != nil {
			return openErr
		}
		writer := zip.NewWriter(file)
		create = func(name string) (io.WriteCloser, error) {
			w, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
			return writerOnly{w}, err
		}
		finish = func() error { return errors.Join(writer.Close(), file.Close()) }
	} else {
		if err := os.Mkdir(output, 0o755); err != nil {
			return err
		}
		create = func(name string) (io.WriteCloser, error) {
			full := filepath.Join(output, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				return nil, err
			}
			return os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		}
		finish = func() error { return nil }
	}
	defer func() {
		err = errors.Join(err, finish())
		if err != nil {
			err = errors.Join(err, os.RemoveAll(output))
		}
	}()
	for _, name := range []string{"parameters.xml", "program.xml", "metainfo.xml"} {
		out, err := create(name)
		if err != nil {
			return err
		}
		_, writeErr := out.Write(contents.XML[name])
		if err := errors.Join(writeErr, out.Close()); err != nil {
			return err
		}
	}
	for _, name := range contents.Samples {
		if err := copySample(source, name, create); err != nil {
			return err
		}
	}
	return nil
}

type writerOnly struct{ io.Writer }

func (writerOnly) Close() error { return nil }

func copySample(source fs.FS, name string, create func(string) (io.WriteCloser, error)) error {
	in, err := source.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
