package backtest

import (
	"go-backtesting/internal/analysis"
	"go-backtesting/internal/model"

	"github.com/markcheno/go-talib"
)

// MACDStrategyConfig contains parameters for the MACD strategy.
type MACDStrategyConfig struct {
	FastPeriod       int
	SlowPeriod       int
	SignalPeriod     int
	StopLossBuffer   float64
	TakeProfitBuffer float64

	// Filters
	VolumePeriod int     // e.g. 20 for Volume filter
	MinVolMult   float64 // e.g. 1.1 (10% higher than average)

	// Z-Score Filter
	ZScorePeriod    int
	ZScoreThreshold float64 // e.g. 2.0 (enter when Z < -2 for Long, Z > 2 for Short)

	// Trend Filter
	ADXThreshold float64 // e.g. 25
}

// MACDStrategy implements an improved MACD crossover strategy.
type MACDStrategy struct {
	Config MACDStrategyConfig

	MACDLine   []float64
	SignalLine []float64
	Histogram  []float64
	AvgVolume  []float64
	VWAPZScore []float64
	ADX        []float64
	ATR        []float64
	AvgATR     []float64

	// Higher Timeframe Data
	HTFCandles []model.Candle
	HTFEMA     []float64
}

func NewMACDStrategy(cfg MACDStrategyConfig) *MACDStrategy {
	return &MACDStrategy{
		Config: cfg,
	}
}

func (s *MACDStrategy) SetHigherTimeframeData(candles []model.Candle) {
	s.HTFCandles = candles
	closes := make([]float64, len(candles))
	for i, c := range candles {
		closes[i] = c.Close
	}
	// 1H EMA 50 for trend filter
	s.HTFEMA = talib.Ema(closes, 50)
}

func (s *MACDStrategy) Init(candles []model.Candle) {
	closes := make([]float64, len(candles))
	highs := make([]float64, len(candles))
	lows := make([]float64, len(candles))
	volumes := make([]float64, len(candles))

	for i, c := range candles {
		closes[i] = c.Close
		highs[i] = c.High
		lows[i] = c.Low
		volumes[i] = c.Volume
	}

	// Calculate MACD using go-talib
	s.MACDLine, s.SignalLine, s.Histogram = talib.Macd(
		closes,
		s.Config.FastPeriod,
		s.Config.SlowPeriod,
		s.Config.SignalPeriod,
	)

	// Calculate Volume Filter (SMA of Volume)
	s.AvgVolume = talib.Sma(volumes, s.Config.VolumePeriod)

	// Calculate VWAP Z-Score
	s.VWAPZScore = analysis.CalculateVWAPZScore(candles, s.Config.ZScorePeriod)

	// Calculate ADX
	s.ADX = talib.Adx(highs, lows, closes, 14)

	// Calculate ATR and its SMA for Volatility filter
	s.ATR = talib.Atr(highs, lows, closes, 14)
	s.AvgATR = talib.Sma(s.ATR, 20)
}

func (s *MACDStrategy) OnCandle(i int, candles []model.Candle) (string, string) {
	if i < 20 || i >= len(s.MACDLine) { // Need lookback
		return "", ""
	}

	curr := candles[i]
	avgVol := s.AvgVolume[i]
	volumeOk := curr.Volume > avgVol*s.Config.MinVolMult
	adxOk := s.ADX[i] < s.Config.ADXThreshold
	volatilityOk := s.ATR[i] > s.AvgATR[i] // Trade only when volatility is expanding

	// 1H Trend Filter
	isHTFUptrend := true
	isHTFDowntrend := true
	if len(s.HTFCandles) > 0 {
		htfIdx := -1
		for j := len(s.HTFCandles) - 1; j >= 0; j-- {
			if s.HTFCandles[j].Timestamp <= curr.Timestamp {
				htfIdx = j
				break
			}
		}

		if htfIdx >= 0 {
			isHTFUptrend = curr.Close > s.HTFEMA[htfIdx]
			isHTFDowntrend = curr.Close < s.HTFEMA[htfIdx]
		}
	}

	// 1. Check Z-Score condition in last 5 candles
	zScoreOversold := false
	zScoreOverbought := false
	for j := 0; j < 5; j++ {
		if i-j >= 0 {
			if s.VWAPZScore[i-j] < -s.Config.ZScoreThreshold {
				zScoreOversold = true
			}
			if s.VWAPZScore[i-j] > s.Config.ZScoreThreshold {
				zScoreOverbought = true
			}
		}
	}

	// 2. Check MACD Histogram trend (3 bars in a row)
	histIncreasing := s.Histogram[i] > s.Histogram[i-1] &&
		s.Histogram[i-1] > s.Histogram[i-2] &&
		s.Histogram[i-2] > s.Histogram[i-3]

	histDecreasing := s.Histogram[i] < s.Histogram[i-1] &&
		s.Histogram[i-1] < s.Histogram[i-2] &&
		s.Histogram[i-2] < s.Histogram[i-3]

	// Long Entry:
	// - Recent Z-Score Oversold
	// - MACD Histogram increasing
	// - Volume confirmation
	// - 1H Trend is UP
	// - ADX is low (non-trending)
	// - Volatility expanding
	// - Candle is Green (Close > Open)
	if zScoreOversold && histIncreasing && volumeOk && isHTFUptrend && adxOk && volatilityOk && curr.Close > curr.Open {
		return "Long", "ZScore + Hist + HTF Trend + Volatility + Green Candle"
	}

	// Short Entry:
	// - Recent Z-Score Overbought
	// - MACD Histogram decreasing
	// - Volume confirmation
	// - 1H Trend is DOWN
	// - ADX is low (non-trending)
	// - Volatility expanding
	// - Candle is Red (Close < Open)
	if zScoreOverbought && histDecreasing && volumeOk && isHTFDowntrend && adxOk && volatilityOk && curr.Close < curr.Open {
		return "Short", "ZScore + Hist + HTF Trend + Volatility + Red Candle"
	}

	return "", ""
}

func (s *MACDStrategy) OnExit(i int, candles []model.Candle, t *model.Trade) (bool, float64, string) {
	if i < 1 || i >= len(s.MACDLine) {
		return false, 0.0, ""
	}

	curr := candles[i]
	slBuffer := s.Config.StopLossBuffer / 100.0
	tpBuffer := s.Config.TakeProfitBuffer / 100.0

	if t.Side == "Long" {
		// Stop Loss
		if curr.Low <= t.EntryPrice*(1.0-slBuffer) {
			return true, t.EntryPrice * (1.0 - slBuffer), "StopLoss"
		}

		// Conditional Take Profit
		targetPrice := t.EntryPrice * (1.0 + tpBuffer)
		momentumPreferable := s.Histogram[i] > s.Histogram[i-1]

		if curr.High >= targetPrice && !momentumPreferable {
			exitPrice := curr.Close
			if exitPrice < targetPrice {
				exitPrice = targetPrice
			}
			return true, exitPrice, "TakeProfit (Momentum Slowdown)"
		}
	} else if t.Side == "Short" {
		// Stop Loss
		if curr.High >= t.EntryPrice*(1.0+slBuffer) {
			return true, t.EntryPrice * (1.0 + slBuffer), "StopLoss"
		}

		// Conditional Take Profit
		targetPrice := t.EntryPrice * (1.0 - tpBuffer)
		momentumPreferable := s.Histogram[i] < s.Histogram[i-1]

		if curr.Low <= targetPrice && !momentumPreferable {
			exitPrice := curr.Close
			if exitPrice > targetPrice {
				exitPrice = targetPrice
			}
			return true, exitPrice, "TakeProfit (Momentum Slowdown)"
		}
	}

	return false, 0.0, ""
}
