package backtest

import (
	"fmt"
	"go-backtesting/internal/model"
)

type EngineConfig struct {
	LookbackPeriod         int
	InitialCapital         float64 // Starting capital (e.g. 10000.0)
	FixedPositionValueUSDT float64 // Fixed trade size in USDT (e.g. 1000.0)
	Leverage               float64 // Leverage multiplier (e.g. 10.0)
}

type Engine struct {
	Candles  []model.Candle
	Config   EngineConfig
	Strategy Strategy

	Trades         []*model.Trade
	ActiveLongs    []*model.Trade
	ActiveShorts   []*model.Trade
	CurrentBalance float64 // Tracks real-time balance

	TradeIDCounter int
}

func NewEngine(candles []model.Candle, cfg EngineConfig, strategy Strategy) *Engine {
	return &Engine{
		Candles:        candles,
		Config:         cfg,
		Strategy:       strategy,
		CurrentBalance: cfg.InitialCapital,
	}
}

func (e *Engine) Run() {
	if len(e.Candles) < e.Config.LookbackPeriod {
		fmt.Println("Not enough data for lookback period")
		return
	}

	// Initialize strategy (pre-calculate indicators)
	e.Strategy.Init(e.Candles)

	for i := e.Config.LookbackPeriod; i < len(e.Candles); i++ {
		// 1. Manage Exits
		e.processExits(i)

		// 2. Check Entries
		signal, pattern := e.Strategy.OnCandle(i, e.Candles)
		if signal != "" && i+1 < len(e.Candles) {
			nextOpen := e.Candles[i+1].Open
			entryTime := e.Candles[i+1].Timestamp
			e.executeEntry(signal, pattern, nextOpen, entryTime)
		}
	}
}

func (e *Engine) processExits(i int) {
	// Long Exits
	var activeLongs []*model.Trade
	for _, t := range e.ActiveLongs {
		shouldExit, price, reason := e.Strategy.OnExit(i, e.Candles, t)
		if shouldExit {
			e.closeTrade(t, price, e.Candles[i].Timestamp, reason)
		} else {
			activeLongs = append(activeLongs, t)
		}
	}
	e.ActiveLongs = activeLongs

	// Short Exits
	var activeShorts []*model.Trade
	for _, t := range e.ActiveShorts {
		shouldExit, price, reason := e.Strategy.OnExit(i, e.Candles, t)
		if shouldExit {
			e.closeTrade(t, price, e.Candles[i].Timestamp, reason)
		} else {
			activeShorts = append(activeShorts, t)
		}
	}
	e.ActiveShorts = activeShorts
}

func (e *Engine) executeEntry(side string, pattern string, entryPrice float64, entryTime int64) {
	// Prevent duplicate active trades for the same side
	if side == "Long" && len(e.ActiveLongs) > 0 {
		return
	}
	if side == "Short" && len(e.ActiveShorts) > 0 {
		return
	}

	// Position Sizing: Fixed USDT Value
	requiredMargin := e.Config.FixedPositionValueUSDT / e.Config.Leverage

	// Check if we have enough balance
	if e.CurrentBalance < requiredMargin {
		return
	}

	tradeSize := e.Config.FixedPositionValueUSDT / entryPrice

	t := &model.Trade{
		ID:           e.nextID(),
		EntryTime:    entryTime,
		EntryPrice:   entryPrice,
		Side:         side,
		Size:         tradeSize,
		Active:       true,
		EntryPattern: pattern,
	}

	// Strategy-specific initialization (e.g., initial StopLoss)
	// We'll let the strategy update it on the first candle if needed, 
	// but for now, we'll let it be managed in processExits.

	if side == "Long" {
		e.ActiveLongs = append(e.ActiveLongs, t)
	} else if side == "Short" {
		e.ActiveShorts = append(e.ActiveShorts, t)
	}

	e.Trades = append(e.Trades, t)
}

func (e *Engine) closeTrade(t *model.Trade, price float64, time int64, reason string) {
	t.ExitPrice = price
	t.ExitTime = time
	t.Reason = reason
	t.Active = false

	if t.Side == "Long" {
		t.PnL = (t.ExitPrice - t.EntryPrice) * t.Size
	} else {
		t.PnL = (t.EntryPrice - t.ExitPrice) * t.Size
	}

	e.CurrentBalance += t.PnL
}

func (e *Engine) nextID() int {
	e.TradeIDCounter++
	return e.TradeIDCounter
}