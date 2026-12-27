// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"testing"
)

func makeArchive(t *testing.T, entries ...tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	for _, h := range entries {
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := w.Write([]byte("ok")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func archiveIntegrity(data []byte) string {
	sum := sha512.Sum512(data)
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

func TestDecode(t *testing.T) {
	doc := tar.Header{Name: "package/components/A.json", Mode: 0644, Size: 2}
	good := makeArchive(t, tar.Header{Name: "package/", Typeflag: tar.TypeDir}, doc)
	files, err := Decode(good, archiveIntegrity(good))
	if err != nil || len(files) != 1 || files["components/A.json"] != "ok" {
		t.Fatalf("decoded %v, %v", files, err)
	}
	if _, err := Decode(good, archiveIntegrity(nil)); err == nil {
		t.Fatal("accepted substituted archive")
	}
	for _, h := range []tar.Header{
		{Name: "package/../outside"}, {Name: "/package/doc"},
		{Name: "package/a\\b"}, {Name: "package//b"}, {Name: "package/."},
		{Name: "package/run.sh", Mode: 0755},
		{Name: "package/alias", Typeflag: tar.TypeSymlink, Linkname: "../../outside"},
		{Name: "package/alias", Typeflag: tar.TypeLink, Linkname: doc.Name},
		{Name: "package/components/a.json"}, doc,
	} {
		data := makeArchive(t, doc, h)
		if files, err := Decode(data, archiveIntegrity(data)); err == nil || files != nil {
			t.Errorf("accepted unsafe entry %q", h.Name)
		}
	}
	for _, bad := range [][]byte{good[:len(good)-1], bytes.Repeat(good, 2), makeArchive(t)} {
		if _, err := Decode(bad, archiveIntegrity(bad)); err == nil {
			t.Fatal("accepted invalid gzip stream")
		}
	}
}
