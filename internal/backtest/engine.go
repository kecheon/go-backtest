package backtest

import (
	"fmt"
	"math"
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
	// Bollinger Bands (20, 2)
	upperBB, middleBB, lowerBB := analysis.CalculateBollingerBands(e.Candles, 20, 2.0)
	// ADX (14)
	adxValues := analysis.CalculateADX(e.Candles, 14)

	for i := e.Config.LookbackPeriod; i < len(e.Candles); i++ {
		// 1. Prepare Data
		window := e.Candles[i-e.Config.LookbackPeriod : i]
		currentCandle := e.Candles[i]
		
		// Current BB Values
		uBB := upperBB[i]
		mBB := middleBB[i]
		lBB := lowerBB[i]
		currentADX := adxValues[i]
		
		vp := analysis.CalculateVolumeProfile(window, e.Config.BinSizePct, e.Config.ValueAreaPct)
		
		// Check Patterns on the current candle `i`
		patternWindow := []model.Candle{e.Candles[i-1], e.Candles[i]}
		isBull, isBear, patternName := analysis.CheckPatterns(patternWindow)
		
		// 2. Manage Exits (Pass Middle Band as Target)
		e.checkExits(currentCandle, vp, mBB, isBull, isBear)
		
		// 3. Check Entries
		if i+1 < len(e.Candles) {
			nextOpen := e.Candles[i+1].Open
			e.checkEntries(currentCandle, uBB, lBB, currentADX, nextOpen, e.Candles[i+1].Timestamp, vp, isBull, isBear, patternName)
		}
	}
}

func (e *Engine) checkEntries(curr model.Candle, upper, lower, adx float64, entryPrice float64, entryTime int64, vp analysis.VolumeProfile, isBull, isBear bool, patternName string) {
	// Proximity Threshold
	prox := e.Config.POCProximity / 100.0 
	
	// ADX Filter: Skip entry if trend is too strong (ADX > Threshold)
	if adx > e.Config.ADXThreshold {
		return
	}
	
	// Bollinger Band Mean Reversion Strategy (NO CANDLE PATTERNS - PROVEN BEST)
	
	// Long Entry: Close < Lower Band AND Near VAL
	distToVal := math.Abs(curr.Close - vp.VAL)
	isNearVal := distToVal <= (vp.VAL * prox)
	isBelowLower := curr.Close < lower
	
	if isBelowLower && isNearVal {
		t := &model.Trade{
			ID:         e.nextID(),
			EntryTime:  entryTime,
			EntryPrice: entryPrice,
			Side:       "Long",
			Size:       1.0, 
			Active:     true,
			EntryPattern: "BB Lower",
		}
		e.ActiveLongs = append(e.ActiveLongs, t)
		e.Trades = append(e.Trades, t)
	}
	
	// Short Entry: Close > Upper Band AND Near VAH
	distToVah := math.Abs(curr.Close - vp.VAH)
	isNearVah := distToVah <= (vp.VAH * prox)
	isAboveUpper := curr.Close > upper
	
	if isAboveUpper && isNearVah {
		t := &model.Trade{
			ID:         e.nextID(),
			EntryTime:  entryTime,
			EntryPrice: entryPrice,
			Side:       "Short",
			Size:       1.0,
			Active:     true,
			EntryPattern: "BB Upper",
		}
		e.ActiveShorts = append(e.ActiveShorts, t)
		e.Trades = append(e.Trades, t)
	}
}

func (e *Engine) checkExits(curr model.Candle, vp analysis.VolumeProfile, middleBB float64, isBull, isBear bool) {
	buffer := e.Config.StopLossBuffer / 100.0
	
	// Target is Middle Band (Mean Reversion)
	targetPrice := middleBB

	// Long Exits
	var activeLongs []*model.Trade
	for _, t := range e.ActiveLongs {
		closed := false
		
		// Stop Loss
		if curr.Close < vp.VAL * (1.0 - buffer) {
			e.closeTrade(t, curr.Close, curr.Timestamp, "StopLoss")
			closed = true
		} else if curr.High >= targetPrice {
			// Take Profit at Middle Band
			e.closeTrade(t, targetPrice, curr.Timestamp, "Target(MB)") 
			closed = true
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
		if curr.Close > vp.VAH * (1.0 + buffer) {
			e.closeTrade(t, curr.Close, curr.Timestamp, "StopLoss")
			closed = true
		} else if curr.Low <= targetPrice {
			// Take Profit at Middle Band
			e.closeTrade(t, targetPrice, curr.Timestamp, "Target(MB)")
			closed = true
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
