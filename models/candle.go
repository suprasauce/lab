package models

import "time"

type Interval string

const Interval1m Interval = "1m"

type Candle struct {
	Timestamp time.Time
	Interval  Interval
	Open      Price
	High      Price
	Low       Price
	Close     Price
	Volume    int64
}
