package models

// Instrument identifies a tradable symbol with either underlying or option metadata.
type Instrument struct {
	TradingSymbol string
	Underlying    *Underlying
	Contract      *Option
}

func (i *Instrument) IsOption() bool {
	return i.Contract != nil
}

// LotSize returns units per lot for an option or one for an underlying.
func (i *Instrument) LotSize() int64 {
	if i.IsOption() {
		return i.Contract.LotSize
	}
	return 1
}
