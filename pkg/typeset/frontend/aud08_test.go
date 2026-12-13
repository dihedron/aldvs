package frontend

import (
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/dihedron/aldvs/pkg/typeset/bag"
)

func TestAUD08ConcurrentSpotColorAndLogger(t *testing.T) {
	t.Run("concurrent spot colors do not race or poison globals", func(t *testing.T) {
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				d, err := NewForWriter(io.Discard)
				if err != nil {
					t.Error(err)
					return
				}
				c1 := d.GetColor("pantone black")
				c2 := d.GetColor("pantone yellow")
				if c1.SpotcolorID == 0 || c2.SpotcolorID == 0 || c1.SpotcolorID == c2.SpotcolorID {
					t.Errorf("bad spot color IDs: %d, %d", c1.SpotcolorID, c2.SpotcolorID)
				}
			}()
		}
		wg.Wait()
	})

	t.Run("concurrent SetLogger does not race", func(t *testing.T) {
		prev := bag.CurrentLogger()
		defer bag.SetLogger(prev)
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 50 {
					bag.SetLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))
					bag.Logger.Warn("concurrent log test")
				}
			}()
		}
		wg.Wait()
	})
}
