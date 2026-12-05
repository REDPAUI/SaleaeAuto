package config

import "sort"

// EnabledDigitalChannels returns the enabled digital indices in ascending order.
func (c Config) EnabledDigitalChannels() []int { return enabledChannels(c.Capture.Digital.Channels) }

// EnabledAnalogChannels returns the enabled analog indices in ascending order.
func (c Config) EnabledAnalogChannels() []int { return enabledChannels(c.Capture.Analog.Channels) }

func enabledChannels(list []ChannelConfig) []int {
	out := make([]int, 0, len(list))
	for _, ch := range list {
		if ch.Enabled {
			out = append(out, ch.Index)
		}
	}
	sort.Ints(out)
	return out
}
