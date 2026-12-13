package theme

import (
	"bytes"
	"sync"
	"testing"
)

func TestAUD08ConcurrentShow(t *testing.T) {
	base := packOf(t, "default", map[string][]byte{
		"theme.yaml": []byte("name: default\nversion: 1.0.0\n"),
	})
	p := packOf(t, "t", map[string][]byte{
		"theme.yaml": []byte("name: t\nversion: 1.0.0\nextends: default\npdf:\n  page:\n    margin: [1in, 1in, 1in, 1in]\n"),
	})
	cat := &Catalog{builtin: []*Pack{base}, used: []*Pack{p}}
	res, err := cat.Resolve(Ref{Name: "t"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var b bytes.Buffer
			if err := res.Show(&b, false); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
