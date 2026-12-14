package options

// Filter describes a delta, offset, or price selection target.
type Filter struct {
	Type      string
	Value     float64
	Tolerance *float64
}
