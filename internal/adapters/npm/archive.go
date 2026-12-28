// SPDX-License-Identifier: Apache-2.0

// Package npm handles the native package archive boundary.
package npm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"strings"
)

// Bound both the download and decompressed stream, including tar metadata.
// The latter must leave room for headers and padding in addition to payloads.
const (
	MaxArchiveBytes = 65 << 20
	maxPayloadBytes = 64 << 20
	maxEntries      = 4096
)

// Decode checks the registry's SHA-512 integrity before reading a single
// package/ tree into memory. Nothing is extracted to disk or executed.
func Decode(tgz []byte, integrity string) (map[string]string, error) {
	if len(tgz) > MaxArchiveBytes {
		return nil, errors.New("archive exceeds size limit")
	}
	sum := sha512.Sum512(tgz)
	if integrity != "sha512-"+base64.StdEncoding.EncodeToString(sum[:]) {
		return nil, errors.New("archive integrity mismatch")
	}
	raw := bytes.NewReader(tgz)
	gz, err := gzip.NewReader(raw)
	if err != nil {
		return nil, errors.New("invalid gzip archive")
	}
	defer gz.Close()
	gz.Multistream(false)
	stream := &io.LimitedReader{R: gz, N: maxPayloadBytes + 8<<20}
	reader := tar.NewReader(stream)
	remaining := int64(maxPayloadBytes)
	files := make(map[string]string)
	seen := make(map[string]bool)
	for i := 0; ; i++ {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil || i >= maxEntries {
			return nil, errors.New("invalid archive or entry limit exceeded")
		}
		dir := header.Typeflag == tar.TypeDir
		name := header.Name
		if dir {
			name = strings.TrimSuffix(name, "/")
		}
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") || !(dir && name == "package" || strings.HasPrefix(name, "package/")) {
			return nil, errors.New("unsafe path outside npm package")
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, errors.New("duplicate archive entry")
		}
		seen[key] = true
		if dir {
			continue
		}
		if header.Typeflag != tar.TypeReg || header.Linkname != "" {
			return nil, errors.New("archive links and special entries are unsupported")
		}
		if header.Mode&0111 != 0 {
			return nil, errors.New("executable archive entry")
		}
		if header.Size < 0 || header.Size > remaining {
			return nil, errors.New("archive payload exceeds size limit")
		}
		data, err := io.ReadAll(reader)
		if err != nil || int64(len(data)) != header.Size {
			return nil, errors.New("incomplete archive entry")
		}
		remaining -= header.Size
		files[strings.TrimPrefix(name, "package/")] = string(data)
	}
	// Reading through EOF verifies gzip's checksum. GNU tar may add zero
	// padding after the end marker, but no second archive is permitted.
	var buf [4096]byte
	for {
		n, err := stream.Read(buf[:])
		if len(bytes.Trim(buf[:n], "\x00")) != 0 || stream.N == 0 {
			return nil, errors.New("unexpected trailing data or archive size limit exceeded")
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("invalid gzip stream checksum")
		}
	}
	if raw.Len() != 0 || len(files) == 0 {
		return nil, errors.New("expected a single nonempty npm archive")
	}
	return files, nil
}
