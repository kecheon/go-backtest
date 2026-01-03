package backtest

import (
	"fmt"
	"go-backtesting/internal/analysis"
	"go-backtesting/internal/model"
)

type Config struct {
	LookbackPeriod int
	StopLossBuffer float64 // % buffer for stop loss
	Leverage       float64 // Leverage multiplier (e.g. 10.0)
	ADXThreshold   float64 // ADX threshold (e.g. 30.0)
	
	// Indicator Settings
	BBPeriod   int
	BBStdDev   float64
	EMAPeriod  int
	RSIPeriod  int
	
	// Strategy Thresholds
	RSIOversold   float64 // Entry Long
	RSIOverbought float64 // Entry Short
	RSIWeakLong   float64 // Exit Long at Middle Band if RSI <= this
	RSIWeakShort  float64 // Exit Short at Middle Band if RSI >= this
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

	// Pre-calculate Indicators using Config parameters
	upperBB, middleBB, lowerBB := analysis.CalculateBollingerBands(e.Candles, e.Config.BBPeriod, e.Config.BBStdDev)
	adxValues := analysis.CalculateADX(e.Candles, 14) // ADX period usually fixed at 14, or add to config if needed
	emaTrend := analysis.CalculateEMA(e.Candles, e.Config.EMAPeriod)
	rsiValues := analysis.CalculateRSI(e.Candles, e.Config.RSIPeriod)

	for i := e.Config.LookbackPeriod; i < len(e.Candles); i++ {
		// 1. Prepare Data
		currentCandle := e.Candles[i]
		
		// Current Indicators
		uBB := upperBB[i]
		mBB := middleBB[i]
		lBB := lowerBB[i]
		currentADX := adxValues[i]
		currentEMA := emaTrend[i]
		currentRSI := rsiValues[i]
		
		// 2. Manage Exits
		e.checkExits(currentCandle, uBB, mBB, lBB, currentRSI)
		
		// 3. Check Entries
		if i+1 < len(e.Candles) {
			nextOpen := e.Candles[i+1].Open
			e.checkEntries(currentCandle, uBB, lBB, currentADX, currentEMA, currentRSI, nextOpen, e.Candles[i+1].Timestamp)
		}
	}
}

func (e *Engine) checkEntries(curr model.Candle, upper, lower, adx, ema, rsi float64, entryPrice float64, entryTime int64) {
	// ADX Filter
	if adx > e.Config.ADXThreshold {
		return
	}
	
	// Trend Filter
	isUptrend := curr.Close > ema
	isDowntrend := curr.Close < ema
	
	// Strategy 1: Bollinger Band Mean Reversion
	isBelowLower := curr.Close < lower
	isAboveUpper := curr.Close > upper
	
	// Strategy 2: RSI Extremes
	isOversold := rsi < e.Config.RSIOversold
	isOverbought := rsi > e.Config.RSIOverbought
	
	// Long Entry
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
	
	// Short Entry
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

func (e *Engine) checkExits(curr model.Candle, upperBB, middleBB, lowerBB, rsi float64) {
	buffer := e.Config.StopLossBuffer / 100.0
	
	// Long Exits
	var activeLongs []*model.Trade
	for _, t := range e.ActiveLongs {
		closed := false
		
		if curr.Close < t.EntryPrice * (1.0 - buffer) {
			e.closeTrade(t, curr.Close, curr.Timestamp, "StopLoss")
			closed = true
		} else {
			if curr.High >= upperBB {
				e.closeTrade(t, upperBB, curr.Timestamp, "Target(UpperBB)")
				closed = true
			} else if curr.High >= middleBB {
				// Check Weak Momentum
				if rsi <= e.Config.RSIWeakLong {
					e.closeTrade(t, middleBB, curr.Timestamp, "Target(MiddleBB-Weak)")
					closed = true
				}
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
		
		if curr.Close > t.EntryPrice * (1.0 + buffer) {
			e.closeTrade(t, curr.Close, curr.Timestamp, "StopLoss")
			closed = true
		} else {
			if curr.Low <= lowerBB {
				e.closeTrade(t, lowerBB, curr.Timestamp, "Target(LowerBB)")
				closed = true
			} else if curr.Low <= middleBB {
				// Check Weak Momentum
				if rsi >= e.Config.RSIWeakShort {
					e.closeTrade(t, middleBB, curr.Timestamp, "Target(MiddleBB-Weak)")
					closed = true
				}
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
