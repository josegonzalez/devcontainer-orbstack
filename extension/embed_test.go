package extension

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"testing"
)

type identity struct {
	ID        string `xml:"Id,attr"`
	Version   string `xml:"Version,attr"`
	Publisher string `xml:"Publisher,attr"`
}

// unpack returns the files in a .vsix, the manifest identity, and the
// packaged package.json.
func unpack(t *testing.T, raw []byte) (map[string]*zip.File, identity, Manifest) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	read := func(name string) []byte {
		f := files[name]
		if f == nil {
			t.Fatalf("missing %s", name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		body, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	var doc struct {
		Metadata struct {
			Identity identity
		}
	}
	body := read("extension.vsixmanifest")
	if err := xml.Unmarshal(body, &doc); err != nil {
		t.Fatalf("manifest is not valid XML: %v\n%s", err, body)
	}
	var pkg Manifest
	if err := json.Unmarshal(read("extension/package.json"), &pkg); err != nil {
		t.Fatal(err)
	}
	return files, doc.Metadata.Identity, pkg
}

func TestVSIX(t *testing.T) {
	raw, err := VSIX("")
	if err != nil {
		t.Fatal(err)
	}
	files, id, pkg := unpack(t, raw)
	for _, want := range []string{
		"[Content_Types].xml", "extension.vsixmanifest",
		"extension/package.json", "extension/extension.js", "extension/lib.js",
	} {
		if files[want] == nil {
			t.Errorf("missing %s", want)
		}
	}
	if files["extension/embed.go"] != nil || files["extension/lib.test.js"] != nil {
		t.Error("Go sources and tests must not be packaged")
	}
	m, _ := ReadManifest()
	if id.ID != m.Name || id.Version != m.Version || id.Publisher != m.Publisher {
		t.Errorf("identity = %+v, manifest = %+v", id, m)
	}
	if pkg.Version != m.Version {
		t.Errorf("packaged version = %q, want %q", pkg.Version, m.Version)
	}
}

func TestVSIXVersionOverride(t *testing.T) {
	raw, err := VSIX("1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	_, id, pkg := unpack(t, raw)
	if id.Version != "1.2.3" || pkg.Version != "1.2.3" {
		t.Errorf("manifest version = %q, package.json version = %q, want 1.2.3", id.Version, pkg.Version)
	}
	m, _ := ReadManifest()
	if pkg.Name != m.Name || pkg.Publisher != m.Publisher {
		t.Errorf("override must keep the rest of package.json: %+v", pkg)
	}
}

func TestVersion(t *testing.T) {
	m, _ := ReadManifest()
	if got := Version(""); got != m.Version {
		t.Errorf("Version(\"\") = %q, want %q", got, m.Version)
	}
	if got := Version("2.0.0"); got != "2.0.0" {
		t.Errorf("Version(\"2.0.0\") = %q", got)
	}
}
