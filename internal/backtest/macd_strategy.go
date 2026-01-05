package backtest

import (
	"github.com/markcheno/go-talib"
	"go-backtesting/internal/model"
)

// MACDStrategyConfig contains parameters for the MACD strategy.
type MACDStrategyConfig struct {
	FastPeriod   int
	SlowPeriod   int
	SignalPeriod int
	StopLossBuffer float64
}

// MACDStrategy implements a simple MACD crossover strategy.
type MACDStrategy struct {
	Config MACDStrategyConfig

	MACDLine   []float64
	SignalLine []float64
	Histogram  []float64
}

func NewMACDStrategy(cfg MACDStrategyConfig) *MACDStrategy {
	return &MACDStrategy{
		Config: cfg,
	}
}

func (s *MACDStrategy) Init(candles []model.Candle) {
	closes := make([]float64, len(candles))
	for i, c := range candles {
		closes[i] = c.Close
	}

	// Calculate MACD using go-talib
	s.MACDLine, s.SignalLine, s.Histogram = talib.Macd(
		closes,
		s.Config.FastPeriod,
		s.Config.SlowPeriod,
		s.Config.SignalPeriod,
	)
}

func (s *MACDStrategy) OnCandle(i int, candles []model.Candle) (string, string) {
	if i < 1 || i >= len(s.MACDLine) {
		return "", ""
	}

	// Long Entry: MACD Line crosses ABOVE Signal Line (Histogram flips from negative to positive)
	if s.Histogram[i-1] < 0 && s.Histogram[i] > 0 {
		return "Long", "MACD Golden Cross"
	}

	// Short Entry: MACD Line crosses BELOW Signal Line (Histogram flips from positive to negative)
	if s.Histogram[i-1] > 0 && s.Histogram[i] < 0 {
		return "Short", "MACD Death Cross"
	}

	return "", ""
}

func (s *MACDStrategy) OnExit(i int, candles []model.Candle, t *model.Trade) (bool, float64, string) {
	if i < 1 || i >= len(s.MACDLine) {
		return false, 0.0, ""
	}

	curr := candles[i]
	buffer := s.Config.StopLossBuffer / 100.0

	if t.Side == "Long" {
		// Stop Loss
		if curr.Close < t.EntryPrice*(1.0-buffer) {
			return true, curr.Close, "StopLoss"
		}
		// Exit on opposite crossover (Death Cross)
		if s.Histogram[i-1] > 0 && s.Histogram[i] < 0 {
			return true, curr.Close, "MACD Exit (Death Cross)"
		}
	} else if t.Side == "Short" {
		// Stop Loss
		if curr.Close > t.EntryPrice*(1.0+buffer) {
			return true, curr.Close, "StopLoss"
		}
		// Exit on opposite crossover (Golden Cross)
		if s.Histogram[i-1] < 0 && s.Histogram[i] > 0 {
			return true, curr.Close, "MACD Exit (Golden Cross)"
		}
	}

	return false, 0.0, ""
}
