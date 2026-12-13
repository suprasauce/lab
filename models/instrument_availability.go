package models

type AvailabilityRange struct {
	AvailableFrom string `json:"available_from"`
	AvailableTo   string `json:"available_to"`
}

type OptionAvailability struct {
	Type string `json:"type"`
	AvailabilityRange
}

type InstrumentAvailability struct {
	Symbol string `json:"symbol"`
	AvailabilityRange
	Options []OptionAvailability `json:"options"`
}
