package screenui

import "testing"

func TestLayoutWidth(t *testing.T) {
	tests := []struct {
		name      string
		outW, H   int
		wantWidth int
	}{
		{name: "4:3 desktop", outW: 1024, H: 768, wantWidth: 1024},
		{name: "narrow clamps to 1024", outW: 800, H: 800, wantWidth: 1024},
		{name: "16:9 desktop", outW: 1920, H: 1080, wantWidth: 1365},
		{name: "20:9 mobile landscape", outW: 2400, H: 1080, wantWidth: 1707},
		{name: "ultrawide clamps to max", outW: 3440, H: 1440, wantWidth: MaxScreenW},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LayoutWidth(tt.outW, tt.H); got != tt.wantWidth {
				t.Fatalf("LayoutWidth(%d, %d) = %d, want %d", tt.outW, tt.H, got, tt.wantWidth)
			}
		})
	}
}
