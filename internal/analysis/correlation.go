package analysis

import (
	"math"
)

// CalculatePearsonCorrelation calculates the Pearson correlation coefficient between two series.
// Returns 0 if lengths mismatch or standard deviation is 0.
func CalculatePearsonCorrelation(x, y []float64) float64 {
	n := len(x)
	if n != len(y) || n == 0 {
		return 0
	}

	var sumX, sumY, sumXY, sumSqX, sumSqY float64

	for i := 0; i < n; i++ {
		sumX += x[i]
		sumY += y[i]
		sumXY += x[i] * y[i]
		sumSqX += x[i] * x[i]
		sumSqY += y[i] * y[i]
	}

	numerator := float64(n)*sumXY - sumX*sumY
	denomX := float64(n)*sumSqX - sumX*sumX
	denomY := float64(n)*sumSqY - sumY*sumY

	if denomX <= 0 || denomY <= 0 {
		return 0
	}

	denominator := math.Sqrt(denomX * denomY)
	return numerator / denominator
}
