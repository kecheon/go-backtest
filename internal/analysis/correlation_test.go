package analysis

import (
	"math"
	"testing"
)

func TestCalculatePearsonCorrelation(t *testing.T) {
	tests := []struct {
		name string
		x    []float64
		y    []float64
		want float64
	}{
		{
			name: "Perfect Positive Correlation",
			x:    []float64{1, 2, 3, 4, 5},
			y:    []float64{2, 4, 6, 8, 10},
			want: 1.0,
		},
		{
			name: "Perfect Negative Correlation",
			x:    []float64{1, 2, 3, 4, 5},
			y:    []float64{10, 8, 6, 4, 2},
			want: -1.0,
		},
		{
			name: "No Correlation",
			x:    []float64{1, 2, 3, 4, 5},
			y:    []float64{5, 5, 5, 5, 5}, // Variance of Y is 0
			want: 0.0,
		},
		{
			name: "Length Mismatch",
			x:    []float64{1, 2, 3},
			y:    []float64{1, 2},
			want: 0.0,
		},
		{
			name: "Empty",
			x:    []float64{},
			y:    []float64{},
			want: 0.0,
		},
		{
			name: "General Case",
			x:    []float64{1, 2, 3},
			y:    []float64{1, 3, 2},
			// Mean X=2, Y=2
			// Cov(X,Y) = ((1-2)(1-2) + (2-2)(3-2) + (3-2)(2-2)) / 3 = (1 + 0 + 0) / 3 = 1/3
			// StdX = sqrt((1+0+1)/3) = sqrt(2/3)
			// StdY = sqrt((1+1+0)/3) = sqrt(2/3)
			// r = (1/3) / (2/3) = 0.5
			want: 0.5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculatePearsonCorrelation(tt.x, tt.y)
			if math.Abs(got-tt.want) > 1e-6 {
				t.Errorf("CalculatePearsonCorrelation() = %v, want %v", got, tt.want)
			}
		})
	}
}
