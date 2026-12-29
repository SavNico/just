package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
)

func (s service) replace(data []byte) error {
	path, err := s.executable()
	if err != nil {
		return err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	original, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !original.Mode().IsRegular() {
		return errors.New("executable is not a regular file")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".just-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = extract(f, data, s.platform == "windows"); err == nil {
		err = f.Chmod(original.Mode().Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if now, err := os.Lstat(path); err != nil || !os.SameFile(original, now) {
		return errors.New("executable changed while updating")
	}
	// One same-directory rename (MoveFileExW with REPLACE_EXISTING on
	// Windows). Never move aside or delete a running image to bypass a lock.
	return s.rename(f.Name(), path)
}

// Official archives contain one root-level binary. Never use member paths or
// permissions on disk. Bound the entire decompressed tar, including padding.
func extract(dst io.Writer, data []byte, windows bool) error {
	const limit = 64 << 20
	src := bytes.NewReader(data)
	if windows {
		z, err := zip.NewReader(src, src.Size())
		if err != nil {
			return err
		}
		if len(z.File) != 1 || z.File[0].Name != "just.exe" || !z.File[0].Mode().IsRegular() {
			return errors.New("expected one regular just.exe in zip")
		}
		file := z.File[0]
		if file.UncompressedSize64 == 0 || file.UncompressedSize64 > limit {
			return errors.New("invalid just.exe size")
		}
		r, err := file.Open()
		if err != nil {
			return err
		}
		defer r.Close()
		// Read through EOF so archive/zip checks the declared size and CRC.
		_, err = io.Copy(dst, r)
		return err
	}
	gz, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer gz.Close()
	gz.Multistream(false)
	bounded := &io.LimitedReader{R: gz, N: limit + 1}
	tr := tar.NewReader(bounded)
	h, err := tr.Next()
	// The v0.1.7 tarballs include a 163-byte AppleDouble sidecar. Next
	// discards its contents; accept it only once, before the executable.
	if err == nil && h.Name == "._just" && h.Typeflag == tar.TypeReg && h.Size > 0 && h.Size <= 4<<10 {
		h, err = tr.Next()
	}
	if err != nil || h.Name != "just" || h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > limit {
		return errors.New("expected one regular just in tarball")
	}
	if _, err := io.Copy(dst, tr); err != nil {
		return err
	}
	if _, err := tr.Next(); err != io.EOF {
		return errors.New("unexpected additional tar member or corrupt tarball")
	}
	// tar EOF can precede the gzip trailer. Force checksum verification.
	if _, err := io.Copy(io.Discard, bounded); err != nil {
		return err
	}
	if bounded.N == 0 || src.Len() != 0 {
		return errors.New("oversized or concatenated tarball")
	}
	return nil
}
