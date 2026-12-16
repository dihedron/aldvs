package pdf

import "testing"

func TestDEP08MermaidUnhashableYAMLKeyRecovered(t *testing.T) {
	// Untrusted Mermaid frontmatter with a YAML merge key + unhashable sequence
	// key panicked in mermaid-go's legacy gopkg.in/yaml.v3@v3.0.1 (now
	// go.yaml.in/yaml/v3, which returns an error).
	// mermaidRenderSafe must recover and return an error instead of crashing.
	fs, err := mermaidFonts()
	if err != nil {
		t.Fatalf("mermaidFonts: %v", err)
	}
	hostile := "---\n<<: {}\n[a]: b\n---\ngraph TD\nA-->B\n"
	_, _ = mermaidRenderSafe(hostile, fs)
}
