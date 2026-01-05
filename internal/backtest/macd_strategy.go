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
}

// MACDStrategy implements an improved MACD crossover strategy.
type MACDStrategy struct {
	Config MACDStrategyConfig

	MACDLine   []float64
	SignalLine []float64
	Histogram  []float64
	AvgVolume  []float64
	VWAPZScore []float64
}

func NewMACDStrategy(cfg MACDStrategyConfig) *MACDStrategy {
	return &MACDStrategy{
		Config: cfg,
	}
}

func (s *MACDStrategy) Init(candles []model.Candle) {
	closes := make([]float64, len(candles))
	volumes := make([]float64, len(candles))
	for i, c := range candles {
		closes[i] = c.Close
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
}

func (s *MACDStrategy) OnCandle(i int, candles []model.Candle) (string, string) {
	if i < 4 || i >= len(s.MACDLine) { // Need at least 4 bars for 3-bar histogram trend
		return "", ""
	}

	curr := candles[i]
	avgVol := s.AvgVolume[i]
	volumeOk := curr.Volume > avgVol*s.Config.MinVolMult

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
	// Long: Histogram[i] > Histogram[i-1] > Histogram[i-2] > Histogram[i-3]
	histIncreasing := s.Histogram[i] > s.Histogram[i-1] &&
		s.Histogram[i-1] > s.Histogram[i-2] &&
		s.Histogram[i-2] > s.Histogram[i-3]

	// Short: Histogram[i] < Histogram[i-1] < Histogram[i-2] < Histogram[i-3]
	histDecreasing := s.Histogram[i] < s.Histogram[i-1] &&
		s.Histogram[i-1] < s.Histogram[i-2] &&
		s.Histogram[i-2] < s.Histogram[i-3]

	// Long Entry:
	// - Z-Score was oversold recently (last 5 candles)
	// - MACD Histogram is gaining momentum (increasing for 3 bars)
	// - Volume confirmation
	if zScoreOversold && histIncreasing && volumeOk {
		return "Long", "ZScore Recent Oversold + Hist Increasing"
	}

	// Short Entry:
	// - Z-Score was overbought recently (last 5 candles)
	// - MACD Histogram is losing momentum (decreasing for 3 bars)
	// - Volume confirmation
	if zScoreOverbought && histDecreasing && volumeOk {
		return "Short", "ZScore Recent Overbought + Hist Decreasing"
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
	// zscore := s.VWAPZScore[i]

	if t.Side == "Long" {
		// Stop Loss (Always Active)
		if curr.Low <= t.EntryPrice*(1.0-slBuffer) {
			return true, t.EntryPrice * (1.0 - slBuffer), "StopLoss"
		}

		// Conditional Take Profit:
		// Exit if price has reached target AND MACD momentum is slowing down
		targetPrice := t.EntryPrice * (1.0 + tpBuffer)
		momentumPreferable := s.Histogram[i] > s.Histogram[i-1]

		if curr.High >= targetPrice && !momentumPreferable {
			exitPrice := curr.Close
			if exitPrice < targetPrice {
				exitPrice = targetPrice
			}
			return true, exitPrice, "TakeProfit (Momentum Slowdown)"
		}

		// // Exit on Z-Score reversal (overbought)
		// if zscore > s.Config.ZScoreThreshold {
		// 	return true, curr.Close, "ZScore Exit (Overbought)"
		// }
	} else if t.Side == "Short" {
		// Stop Loss (Always Active)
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

		// // Exit on Z-Score reversal (oversold)
		// if zscore < -s.Config.ZScoreThreshold {
		// 	return true, curr.Close, "ZScore Exit (Oversold)"
		// }
	}

	return false, 0.0, ""
}
