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

	// Middle Band is SMA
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