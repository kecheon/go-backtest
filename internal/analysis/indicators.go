package analysis

import (
	"math"
	"go-backtesting/internal/model"
)

// CalculateSMA calculates the Simple Moving Average for the given period.
func CalculateSMA(candles []model.Candle, period int) []float64 {
	sma := make([]float64, len(candles))
	if len(candles) < period {
		return sma
	}

	sum := 0.0
	for i := 0; i < period; i++ {
		sum += candles[i].Close
	}
	sma[period-1] = sum / float64(period)

	for i := period; i < len(candles); i++ {
		sum += candles[i].Close - candles[i-period].Close
		sma[i] = sum / float64(period)
	}

	return sma
}

// CalculateEMA calculates the Exponential Moving Average for the given period.
func CalculateEMA(candles []model.Candle, period int) []float64 {
	ema := make([]float64, len(candles))
	if len(candles) < period {
		return ema
	}

	sum := 0.0
	for i := 0; i < period; i++ {
		sum += candles[i].Close
	}
	ema[period-1] = sum / float64(period)

	multiplier := 2.0 / float64(period+1)

	for i := period; i < len(candles); i++ {
		ema[i] = (candles[i].Close-ema[i-1])*multiplier + ema[i-1]
	}

	return ema
}

// CalculateRSI calculates the Relative Strength Index (Wilder's Smoothing).
func CalculateRSI(candles []model.Candle, period int) []float64 {
	rsi := make([]float64, len(candles))
	if len(candles) < period+1 {
		return rsi
	}

	gains := make([]float64, len(candles))
	losses := make([]float64, len(candles))

	for i := 1; i < len(candles); i++ {
		change := candles[i].Close - candles[i-1].Close
		if change > 0 {
			gains[i] = change
		} else {
			losses[i] = -change
		}
	}

	var avgGain, avgLoss float64
	for i := 1; i <= period; i++ {
		avgGain += gains[i]
		avgLoss += losses[i]
	}
	avgGain /= float64(period)
	avgLoss /= float64(period)

	if avgLoss == 0 {
		rsi[period] = 100
	} else {
		rsi[period] = 100 - (100 / (1 + (avgGain / avgLoss)))
	}

	for i := period + 1; i < len(candles); i++ {
		avgGain = (avgGain*float64(period-1) + gains[i]) / float64(period)
		avgLoss = (avgLoss*float64(period-1) + losses[i]) / float64(period)

		if avgLoss == 0 {
			rsi[i] = 100
		} else {
			rsi[i] = 100 - (100 / (1 + (avgGain / avgLoss)))
		}
	}

	return rsi
}

// CalculateBollingerBands returns (upper, middle, lower)
func CalculateBollingerBands(candles []model.Candle, period int, stdDevMultiplier float64) ([]float64, []float64, []float64) {
	length := len(candles)
	upper := make([]float64, length)
	middle := make([]float64, length)
	lower := make([]float64, length)

	if length < period {
		return upper, middle, lower
	}

	sma := CalculateSMA(candles, period)
	copy(middle, sma)

	for i := period - 1; i < length; i++ {
		sumSqDiff := 0.0
		for j := 0; j < period; j++ {
			diff := candles[i-j].Close - middle[i]
			sumSqDiff += diff * diff
		}
		stdDev := math.Sqrt(sumSqDiff / float64(period))
		
		upper[i] = middle[i] + (stdDev * stdDevMultiplier)
		lower[i] = middle[i] - (stdDev * stdDevMultiplier)
	}

	return upper, middle, lower
}

// CalculateADX calculates Average Directional Index using Wilder's Smoothing.
func CalculateADX(candles []model.Candle, period int) []float64 {
	length := len(candles)
	adx := make([]float64, length)
	if length < period*2 {
		return adx
	}

	tr := make([]float64, length)
	plusDM := make([]float64, length)
	minusDM := make([]float64, length)

	// 1. Calculate TR, +DM, -DM
	for i := 1; i < length; i++ {
		highDiff := candles[i].High - candles[i-1].High
		lowDiff := candles[i-1].Low - candles[i].Low

		tr[i] = math.Max(candles[i].High-candles[i].Low, math.Max(math.Abs(candles[i].High-candles[i-1].Close), math.Abs(candles[i].Low-candles[i-1].Close)))

		if highDiff > lowDiff && highDiff > 0 {
			plusDM[i] = highDiff
		} else {
			plusDM[i] = 0
		}

		if lowDiff > highDiff && lowDiff > 0 {
			minusDM[i] = lowDiff
		} else {
			minusDM[i] = 0
		}
	}

	// 2. Smoothed TR and DMs (Wilder's Smoothing)
	smoothTR := make([]float64, length)
	smoothPlusDM := make([]float64, length)
	smoothMinusDM := make([]float64, length)

	// First value is sum
	for i := 1; i <= period; i++ {
		smoothTR[period] += tr[i]
		smoothPlusDM[period] += plusDM[i]
		smoothMinusDM[period] += minusDM[i]
	}

	for i := period + 1; i < length; i++ {
		smoothTR[i] = smoothTR[i-1] - (smoothTR[i-1]/float64(period)) + tr[i]
		smoothPlusDM[i] = smoothPlusDM[i-1] - (smoothPlusDM[i-1]/float64(period)) + plusDM[i]
		smoothMinusDM[i] = smoothMinusDM[i-1] - (smoothMinusDM[i-1]/float64(period)) + minusDM[i]
	}

	// 3. Calculate DX and ADX
	dx := make([]float64, length)
	for i := period; i < length; i++ {
		plusDI := 0.0
		minusDI := 0.0
		if smoothTR[i] != 0 {
			plusDI = 100 * smoothPlusDM[i] / smoothTR[i]
			minusDI = 100 * smoothMinusDM[i] / smoothTR[i]
		}
		
		sumDI := plusDI + minusDI
		if sumDI != 0 {
			dx[i] = 100 * math.Abs(plusDI-minusDI) / sumDI
		}
	}

	// First ADX is average of DX
	sumDX := 0.0
	for i := period; i < period*2; i++ {
		sumDX += dx[i]
	}
	adx[period*2-1] = sumDX / float64(period)

	// Subsequent ADX
	for i := period*2; i < length; i++ {
		adx[i] = (adx[i-1]*float64(period-1) + dx[i]) / float64(period)
	}

	return adx
}

// CalculateVWAPZScore calculates the Z-Score of price relative to Volume Weighted Average Price (VWAP).
func CalculateVWAPZScore(candles []model.Candle, period int) []float64 {
	length := len(candles)
	zscore := make([]float64, length)
	if length < period {
		return zscore
	}

	for i := period - 1; i < length; i++ {
		var sumPV, sumV float64
		// Calculate VWAP for the period
		for j := 0; j < period; j++ {
			c := candles[i-j]
			sumPV += c.Close * c.Volume
			sumV += c.Volume
		}

		if sumV == 0 {
			continue
		}
		vwap := sumPV / sumV

		// Calculate Volume Weighted Standard Deviation
		var sumWeightedSqDiff float64
		for j := 0; j < period; j++ {
			c := candles[i-j]
			diff := c.Close - vwap
			sumWeightedSqDiff += c.Volume * (diff * diff)
		}
		
		vwStdDev := math.Sqrt(sumWeightedSqDiff / sumV)

		if vwStdDev != 0 {
			zscore[i] = (candles[i].Close - vwap) / vwStdDev
		}
	}

	return zscore
}
