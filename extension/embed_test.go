package extension

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"testing"
)

func TestVSIX(t *testing.T) {
	raw, err := VSIX()
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*zip.File{}
	for _, f := range zr.File {
		got[f.Name] = f
	}
	for _, want := range []string{
		"[Content_Types].xml", "extension.vsixmanifest",
		"extension/package.json", "extension/extension.js", "extension/lib.js",
	} {
		if got[want] == nil {
			t.Errorf("missing %s", want)
		}
	}
	if got["extension/embed.go"] != nil || got["extension/lib.test.js"] != nil {
		t.Error("Go sources and tests must not be packaged")
	}
	rc, _ := got["extension.vsixmanifest"].Open()
	body, _ := io.ReadAll(rc)
	var doc struct {
		Metadata struct {
			Identity struct {
				ID        string `xml:"Id,attr"`
				Version   string `xml:"Version,attr"`
				Publisher string `xml:"Publisher,attr"`
			}
		}
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		t.Fatalf("manifest is not valid XML: %v\n%s", err, body)
	}
	m, _ := ReadManifest()
	if doc.Metadata.Identity.ID != m.Name || doc.Metadata.Identity.Version != m.Version || doc.Metadata.Identity.Publisher != m.Publisher {
		t.Errorf("identity = %+v, manifest = %+v", doc.Metadata.Identity, m)
	}
}
