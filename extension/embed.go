// Package extension embeds the companion VS Code / Cursor extension and
// packages it as a .vsix.
package extension

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"strings"
)

//go:embed package.json extension.js lib.js
var files embed.FS

// Manifest is the subset of package.json used to write the .vsix manifest.
type Manifest struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Publisher   string `json:"publisher"`
	Engines     struct {
		VSCode string `json:"vscode"`
	} `json:"engines"`
}

// ID returns publisher.name.
func (m Manifest) ID() string { return m.Publisher + "." + m.Name }

// ReadManifest parses the embedded package.json.
func ReadManifest() (Manifest, error) {
	var m Manifest
	raw, err := files.ReadFile("package.json")
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(raw, &m)
	return m, err
}

const contentTypes = `<?xml version="1.0" encoding="utf-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension=".json" ContentType="application/json"/><Default Extension=".js" ContentType="application/javascript"/><Default Extension=".vsixmanifest" ContentType="text/xml"/></Types>
`

func vsixManifest(m Manifest) string {
	e := html.EscapeString
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011" xmlns:d="http://schemas.microsoft.com/developer/vsx-schema-design/2011">
  <Metadata>
    <Identity Language="en-US" Id="%s" Version="%s" Publisher="%s" />
    <DisplayName>%s</DisplayName>
    <Description xml:space="preserve">%s</Description>
    <Categories>Other</Categories>
    <GalleryFlags>Public</GalleryFlags>
    <Properties>
      <Property Id="Microsoft.VisualStudio.Code.Engine" Value="%s" />
      <Property Id="Microsoft.VisualStudio.Code.ExtensionKind" Value="ui" />
    </Properties>
  </Metadata>
  <Installation>
    <InstallationTarget Id="Microsoft.VisualStudio.Code" />
  </Installation>
  <Dependencies />
  <Assets>
    <Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true" />
  </Assets>
</PackageManifest>
`, e(m.Name), e(m.Version), e(m.Publisher), e(m.DisplayName), e(m.Description), e(m.Engines.VSCode))
}

// Version returns override if set, otherwise package.json's version.
func Version(override string) string {
	if override != "" {
		return override
	}
	m, err := ReadManifest()
	if err != nil {
		return ""
	}
	return m.Version
}

// stampVersion returns package.json with its version replaced.
func stampVersion(raw []byte, version string) ([]byte, error) {
	var pkg map[string]any
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return nil, err
	}
	pkg["version"] = version
	out, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// VSIX returns the packaged extension. A non-empty version replaces
// package.json's version in both the manifest and the packaged package.json.
func VSIX(version string) ([]byte, error) {
	m, err := ReadManifest()
	if err != nil {
		return nil, err
	}
	if version != "" {
		m.Version = version
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, body []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(body)
		return err
	}
	if err := add("[Content_Types].xml", []byte(contentTypes)); err != nil {
		return nil, err
	}
	if err := add("extension.vsixmanifest", []byte(vsixManifest(m))); err != nil {
		return nil, err
	}
	err = fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".go") {
			return err
		}
		body, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		if p == "package.json" && version != "" {
			if body, err = stampVersion(body, version); err != nil {
				return err
			}
		}
		return add("extension/"+p, body)
	})
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
