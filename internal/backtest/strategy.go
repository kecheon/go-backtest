package backtest

import (
	"go-backtesting/internal/analysis"
	"go-backtesting/internal/model"
)

// Strategy defines the interface for entry and exit logic.
type Strategy interface {
	// Init is called once before the simulation starts to pre-calculate indicators.
	Init(candles []model.Candle)

	// SetHigherTimeframeData provides context from a higher timeframe (e.g. 1H for 5m strategy)
	SetHigherTimeframeData(candles []model.Candle)

	// OnCandle evaluates the market at candle i and returns a signal.
	// signal: "Long", "Short", or "" (no signal).
	// pattern: A description of the entry pattern (e.g. "BB Lower + EMA Up").
	OnCandle(i int, candles []model.Candle) (signal string, pattern string)

	// OnExit evaluates an active trade at candle i and determines if it should be closed.
	// shouldExit: true if the trade should be closed.
	// exitPrice: The price at which the trade is closed.
	// reason: A description of the exit reason (e.g. "StopLoss", "Target").
	OnExit(i int, candles []model.Candle, trade *model.Trade) (shouldExit bool, exitPrice float64, reason string)
}

// DefaultStrategyConfig contains parameters specific to the Bollinger Band strategy.
type DefaultStrategyConfig struct {
	StopLossBuffer float64 // % buffer for stop loss
	ADXThreshold   float64 // ADX threshold to filter out strong trends

	// Indicator Settings
	BBPeriod  int
	BBStdDev  float64
	EMAPeriod int
	RSIPeriod int

	// Strategy Thresholds
	RSIOversold   float64
	RSIOverbought float64
	RSIWeakLong   float64
	RSIWeakShort  float64
}

// DefaultStrategy implements the original Bollinger Band + EMA + ADX strategy.
type DefaultStrategy struct {
	Config DefaultStrategyConfig

	// Indicators
	UpperBB  []float64
	MiddleBB []float64
	LowerBB  []float64
	ADX      []float64
	EMA      []float64
	RSI      []float64
}

func NewDefaultStrategy(cfg DefaultStrategyConfig) *DefaultStrategy {
	return &DefaultStrategy{
		Config: cfg,
	}
}

func (s *DefaultStrategy) Init(candles []model.Candle) {
	s.UpperBB, s.MiddleBB, s.LowerBB = analysis.CalculateBollingerBands(candles, s.Config.BBPeriod, s.Config.BBStdDev)
	s.ADX = analysis.CalculateADX(candles, 14) // Hardcoded 14 in original
	s.EMA = analysis.CalculateEMA(candles, s.Config.EMAPeriod)
	s.RSI = analysis.CalculateRSI(candles, s.Config.RSIPeriod)
}

func (s *DefaultStrategy) SetHigherTimeframeData(candles []model.Candle) {
	// Not used in DefaultStrategy
}

func (s *DefaultStrategy) OnCandle(i int, candles []model.Candle) (string, string) {
	// Ensure we have data
	if i < 0 || i >= len(candles) {
		return "", ""
	}

	currentCandle := candles[i]
	uBB := s.UpperBB[i]
	lBB := s.LowerBB[i]
	currentADX := s.ADX[i]
	currentEMA := s.EMA[i]

	// ADX Filter
	if currentADX > s.Config.ADXThreshold {
		return "", ""
	}

	// Trend Filter (EMA)
	isUptrend := currentCandle.Close > currentEMA
	isDowntrend := currentCandle.Close < currentEMA

	isBelowLower := currentCandle.Close < lBB
	isAboveUpper := currentCandle.Close > uBB

	// Long Entry
	if isBelowLower && isUptrend {
		return "Long", "BB Lower + EMA Up"
	}

	// Short Entry
	if isAboveUpper && isDowntrend {
		return "Short", "BB Upper + EMA Down"
	}

	return "", ""
}

func (s *DefaultStrategy) OnExit(i int, candles []model.Candle, t *model.Trade) (bool, float64, string) {
	if i < 0 || i >= len(candles) {
		return false, 0.0, ""
	}

	curr := candles[i]
	buffer := s.Config.StopLossBuffer / 100.0

	// We need indicators at 'i'
	upperBB := s.UpperBB[i]
	middleBB := s.MiddleBB[i]
	lowerBB := s.LowerBB[i]
	rsi := s.RSI[i]

	if t.Side == "Long" {
		// Stop Loss
		if curr.Close < t.EntryPrice*(1.0-buffer) {
			return true, curr.Close, "StopLoss"
		}

		// Targets
		if curr.High >= upperBB {
			return true, upperBB, "Target(UpperBB)"
		} else if curr.High >= middleBB {
			if rsi <= s.Config.RSIWeakLong {
				return true, middleBB, "Target(MiddleBB-Weak)"
			}
		}
	} else if t.Side == "Short" {
		// Stop Loss
		if curr.Close > t.EntryPrice*(1.0+buffer) {
			return true, curr.Close, "StopLoss"
		}

		// Targets
		if curr.Low <= lowerBB {
			return true, lowerBB, "Target(LowerBB)"
		} else if curr.Low <= middleBB {
			if rsi >= s.Config.RSIWeakShort {
				return true, middleBB, "Target(MiddleBB-Weak)"
			}
		}
	}

	return false, 0.0, ""
}
