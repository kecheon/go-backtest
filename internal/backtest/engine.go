package backtest

import (
	"fmt"
	"go-backtesting/internal/analysis"
	"go-backtesting/internal/model"
	"math"
)

type Config struct {
	LookbackPeriod     int
	InitialCapital     float64 // Starting capital
	RiskPerTradePct    float64 // % of balance to use per trade (e.g. 0.5 for 50%)
	MaxPositionSizeBTC float64 // Max trade size in BTC (e.g. 0.1)
	StopLossBuffer     float64 // % buffer for stop loss
	Leverage           float64 // Leverage multiplier
	ADXThreshold       float64 // ADX threshold
	
	// Indicator Settings
	BBPeriod   int
	BBStdDev   float64
	EMAPeriod  int
	RSIPeriod  int
	
	// Strategy Thresholds
	RSIOversold   float64
	RSIOverbought float64
	RSIWeakLong   float64
	RSIWeakShort  float64
}

type Engine struct {
	Candles []model.Candle
	Config  Config
	
	Trades         []*model.Trade
	ActiveLongs    []*model.Trade
	ActiveShorts   []*model.Trade
	CurrentBalance float64 // Tracks real-time balance
	
	TradeIDCounter int
}

func NewEngine(candles []model.Candle, cfg Config) *Engine {
	return &Engine{
		Candles:        candles,
		Config:         cfg,
		CurrentBalance: cfg.InitialCapital,
	}
}

func (e *Engine) Run() {
	if len(e.Candles) < e.Config.LookbackPeriod {
		fmt.Println("Not enough data for lookback period")
		return
	}

	upperBB, middleBB, lowerBB := analysis.CalculateBollingerBands(e.Candles, e.Config.BBPeriod, e.Config.BBStdDev)
	adxValues := analysis.CalculateADX(e.Candles, 14)
	emaTrend := analysis.CalculateEMA(e.Candles, e.Config.EMAPeriod)
	rsiValues := analysis.CalculateRSI(e.Candles, e.Config.RSIPeriod)

	for i := e.Config.LookbackPeriod; i < len(e.Candles); i++ {
		currentCandle := e.Candles[i]
		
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
	
	// Position Sizing Logic
	// 1. Calculate Max Allowed Position Value based on Balance & Risk %
	// Allowed Margin = Balance * RiskPct
	// Allowed Position Value = Allowed Margin * Leverage
	allowedMargin := e.CurrentBalance * e.Config.RiskPerTradePct
	allowedPositionValue := allowedMargin * e.Config.Leverage
	
	// 2. Calculate BTC Size
	calculatedSize := allowedPositionValue / entryPrice
	
	// 3. Apply Max BTC Cap
	tradeSize := math.Min(calculatedSize, e.Config.MaxPositionSizeBTC)
	
	// Check if balance is sufficient (Bankruptcy check)
	if e.CurrentBalance <= 0 || tradeSize <= 0.0001 {
		return // Cannot trade
	}

	// Trend Filter
	isUptrend := curr.Close > ema
	isDowntrend := curr.Close < ema
	
	isBelowLower := curr.Close < lower
	isAboveUpper := curr.Close > upper
	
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
			Size:       tradeSize,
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
			Size:       tradeSize,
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
	
	// PnL Calculation (Leverage is already reflected in Position Size via Margin, 
	// but here we calculate PnL on the Position Value)
	// Actually, Leverage affects Margin required, but PnL is purely (Exit - Entry) * Size.
	// Wait, previous logic multiplied by Leverage:
	// t.PnL = (t.ExitPrice - t.EntryPrice) * t.Size * lev
	// If t.Size is the total Position Size (e.g. 0.1 BTC), then PnL is just Price Diff * Size.
	// Leverage only determines HOW MUCH BALANCE is used.
	// So I should REMOVE leverage from PnL calculation if t.Size is the full position size.
	
	// Example: Balance $1000. Risk 50%. Margin $500. Lev 10x.
	// Position Value = $5000.
	// Price = $50000.
	// Size = 0.1 BTC.
	// Price moves to $51000 (+2%).
	// PnL = (51000 - 50000) * 0.1 = 1000 * 0.1 = $100.
	// ROI on Margin = 100 / 500 = 20%. (Price 2% * Lev 10 = 20%). Correct.
	
	// So, PnL = (Exit - Entry) * Size.
	
	if t.Side == "Long" {
		t.PnL = (t.ExitPrice - t.EntryPrice) * t.Size
	} else {
		t.PnL = (t.EntryPrice - t.ExitPrice) * t.Size
	}
	
	// Update Balance (Compounding)
	e.CurrentBalance += t.PnL
}

func (e *Engine) nextID() int {
	e.TradeIDCounter++
	return e.TradeIDCounter
}
