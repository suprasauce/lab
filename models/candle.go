package models

import "time"

type Timeframe string

const Timeframe1m Timeframe = "1m"

type Candle struct {
	Timestamp time.Time
	Timeframe Timeframe
	Open      Price
	High      Price
	Low       Price
	Close     Price
	Volume    int64
}
