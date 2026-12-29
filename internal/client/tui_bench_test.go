package client

import "testing"

func BenchmarkTUIFrame(b *testing.B) {
	for _, cfg := range []struct {
		name string
		w, h int
		mode tuiMode
	}{{"dashboard", 120, 32, overviewMode}, {"fullscreen", 160, 45, watchMode}} {
		b.Run(cfg.name, func(b *testing.B) {
			m := richTUI()
			m.width, m.height, m.mode = cfg.w, cfg.h, cfg.mode
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = renderTUI(m)
			}
		})
	}
}
