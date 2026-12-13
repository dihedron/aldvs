package pdf

import "testing"

func TestDEP08MermaidUnhashableYAMLKeyRecovered(t *testing.T) {
	// Untrusted Mermaid frontmatter with a YAML merge key + unhashable sequence
	// key triggers a panic in mermaid-go's legacy gopkg.in/yaml.v3@v3.0.1.
	// renderMermaidSafe must recover and return an error instead of crashing.
	fs, err := mermaidFonts()
	if err != nil {
		t.Fatalf("mermaidFonts: %v", err)
	}
	hostile := "---\n<<: {}\n[a]: b\n---\ngraph TD\nA-->B\n"
	_, _ = renderMermaidSafe(hostile, fs)
}
