package backtest

import (
	"fmt"
	"go-backtesting/internal/analysis"
	"go-backtesting/internal/model"
)

type Config struct {
	LookbackPeriod int
	BinSizePct     float64
	ValueAreaPct   float64
	POCProximity   float64 // % distance to consider "near"
	StopLossBuffer float64 // % buffer for stop loss
	Leverage       float64 // Leverage multiplier (e.g. 10.0)
	ADXThreshold   float64 // ADX threshold to filter out strong trends (e.g. 30.0)
}

type Engine struct {
	Candles []model.Candle
	Config  Config
	
	Trades       []*model.Trade
	ActiveLongs  []*model.Trade
	ActiveShorts []*model.Trade
	
	TradeIDCounter int
}

func NewEngine(candles []model.Candle, cfg Config) *Engine {
	return &Engine{
		Candles: candles,
		Config:  cfg,
	}
}

func (e *Engine) Run() {
	// Need at least LookbackPeriod candles to start
	if len(e.Candles) < e.Config.LookbackPeriod {
		fmt.Println("Not enough data for lookback period")
		return
	}

	// Pre-calculate Indicators
	// Bollinger Bands (20, 1.5) - Standard Deviation reduced for more signals
	upperBB, middleBB, lowerBB := analysis.CalculateBollingerBands(e.Candles, 20, 1.5)
	// ADX (14)
	adxValues := analysis.CalculateADX(e.Candles, 14)
	// EMA (50) for Faster Trend Filter
	ema50 := analysis.CalculateEMA(e.Candles, 50)
	// RSI (14) for Secondary Entry
	rsiValues := analysis.CalculateRSI(e.Candles, 14)

	for i := e.Config.LookbackPeriod; i < len(e.Candles); i++ {
		// 1. Prepare Data
		window := e.Candles[i-e.Config.LookbackPeriod : i]
		currentCandle := e.Candles[i]
		
		// Current BB Values
		uBB := upperBB[i]
		mBB := middleBB[i]
		lBB := lowerBB[i]
		currentADX := adxValues[i]
		currentEMA := ema50[i]
		currentRSI := rsiValues[i]
		
		vp := analysis.CalculateVolumeProfile(window, e.Config.BinSizePct, e.Config.ValueAreaPct)
		
		// Check Patterns (Not used in logic but passed)
		patternWindow := []model.Candle{e.Candles[i-1], e.Candles[i]}
		isBull, isBear, patternName := analysis.CheckPatterns(patternWindow)
		
		// 2. Manage Exits (Dynamic TP based on RSI at Middle Band)
		e.checkExits(currentCandle, vp, uBB, mBB, lBB, currentRSI, isBull, isBear)
		
		// 3. Check Entries
		if i+1 < len(e.Candles) {
			nextOpen := e.Candles[i+1].Open
			e.checkEntries(currentCandle, uBB, lBB, currentADX, currentEMA, currentRSI, nextOpen, e.Candles[i+1].Timestamp, vp, isBull, isBear, patternName)
		}
	}
}

func (e *Engine) checkEntries(curr model.Candle, upper, lower, adx, ema, rsi float64, entryPrice float64, entryTime int64, vp analysis.VolumeProfile, isBull, isBear bool, patternName string) {
	// Proximity Threshold - REMOVED VP Condition
	
	// ADX Filter: Skip entry if trend is too strong (ADX > Threshold)
	if adx > e.Config.ADXThreshold {
		return
	}
	
	// Trend Filter (EMA 50)
	isUptrend := curr.Close > ema
	isDowntrend := curr.Close < ema
	
	// Strategy 1: Bollinger Band Mean Reversion
	isBelowLower := curr.Close < lower
	isAboveUpper := curr.Close > upper
	
	// Strategy 2: RSI Extremes (Oversold/Overbought)
	isOversold := rsi < 30
	isOverbought := rsi > 70
	
	// Long Entry: (BB Lower OR RSI Oversold) AND Uptrend
	if (isBelowLower || isOversold) && isUptrend {
		pattern := "BB Lower"
		if !isBelowLower { pattern = "RSI Oversold" }
		
		t := &model.Trade{
			ID:         e.nextID(),
			EntryTime:  entryTime,
			EntryPrice: entryPrice,
			Side:       "Long",
			Size:       1.0, 
			Active:     true,
			EntryPattern: pattern + " + EMA Up",
		}
		e.ActiveLongs = append(e.ActiveLongs, t)
		e.Trades = append(e.Trades, t)
	}
	
	// Short Entry: (BB Upper OR RSI Overbought) AND Downtrend
	if (isAboveUpper || isOverbought) && isDowntrend {
		pattern := "BB Upper"
		if !isAboveUpper { pattern = "RSI Overbought" }
		
		t := &model.Trade{
			ID:         e.nextID(),
			EntryTime:  entryTime,
			EntryPrice: entryPrice,
			Side:       "Short",
			Size:       1.0,
			Active:     true,
			EntryPattern: pattern + " + EMA Down",
		}
		e.ActiveShorts = append(e.ActiveShorts, t)
		e.Trades = append(e.Trades, t)
	}
}

func (e *Engine) checkExits(curr model.Candle, vp analysis.VolumeProfile, upperBB, middleBB, lowerBB, rsi float64, isBull, isBear bool) {
	buffer := e.Config.StopLossBuffer / 100.0
	
	// Targets
	targetOppositeLong := upperBB
	targetOppositeShort := lowerBB
	targetMiddle := middleBB

	// Long Exits
	var activeLongs []*model.Trade
	for _, t := range e.ActiveLongs {
		closed := false
		
		// Stop Loss
		if curr.Close < t.EntryPrice * (1.0 - buffer) {
			e.closeTrade(t, curr.Close, curr.Timestamp, "StopLoss")
			closed = true
		} else {
			// Dynamic Exit Logic
			// 1. Check if Opposite Band is hit (Ultimate Goal)
			if curr.High >= targetOppositeLong {
				e.closeTrade(t, targetOppositeLong, curr.Timestamp, "Target(UpperBB)")
				closed = true
			} else if curr.High >= targetMiddle {
				// 2. Check Middle Band Reached
				// Decision: Hold if Momentum is Strong (RSI > 55), else Close
				if rsi <= 55 {
					e.closeTrade(t, targetMiddle, curr.Timestamp, "Target(MiddleBB-Weak)")
					closed = true
				}
				// If rsi > 55, we HOLD for Upper Band!
			}
		}
		
		if !closed {
			activeLongs = append(activeLongs, t)
		}
	}
	e.ActiveLongs = activeLongs

	// Short Exits
	var activeShorts []*model.Trade
	for _, t := range e.ActiveShorts {
		closed := false
		
		// Stop Loss
		if curr.Close > t.EntryPrice * (1.0 + buffer) {
			e.closeTrade(t, curr.Close, curr.Timestamp, "StopLoss")
			closed = true
		} else {
			// Dynamic Exit Logic
			if curr.Low <= targetOppositeShort {
				e.closeTrade(t, targetOppositeShort, curr.Timestamp, "Target(LowerBB)")
				closed = true
			} else if curr.Low <= targetMiddle {
				// Decision: Hold if Momentum is Strong (RSI < 45), else Close
				if rsi >= 45 {
					e.closeTrade(t, targetMiddle, curr.Timestamp, "Target(MiddleBB-Weak)")
					closed = true
				}
				// If rsi < 45, we HOLD for Lower Band!
			}
		}
		
		if !closed {
			activeShorts = append(activeShorts, t)
		}
	}
	e.ActiveShorts = activeShorts
}

func (e *Engine) closeTrade(t *model.Trade, price float64, time int64, reason string) {
	t.ExitPrice = price
	t.ExitTime = time
	t.Reason = reason
	t.Active = false
	
	lev := e.Config.Leverage
	if lev <= 0 { lev = 1.0 }

	if t.Side == "Long" {
		t.PnL = (t.ExitPrice - t.EntryPrice) * t.Size * lev
	} else {
		t.PnL = (t.EntryPrice - t.ExitPrice) * t.Size * lev
	}
}

func (e *Engine) nextID() int {
	e.TradeIDCounter++
	return e.TradeIDCounter
}