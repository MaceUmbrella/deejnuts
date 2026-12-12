package deej

import (
	"math"
	"sync"
	"time"
)

// levelCacheWindow is how long a level reading stays valid. the settings window and the quick
// popup poll about every 120 ms, so two open windows share one reading
const levelCacheWindow = 50 * time.Millisecond

// peaker is implemented by sessions that can report the sound level they play now (0-1).
// sessions without a meter (other platforms) simply don't implement it
type peaker interface {
	Peak() float32
}

// maxPeak gives the highest level of the sessions. one app can have many sessions (Discord,
// browsers), so the level of an app is the loudest one
func maxPeak(sessions []Session) float32 {
	var best float32
	for _, s := range sessions {
		if p, ok := s.(peaker); ok {
			if v := p.Peak(); v > best {
				best = v
			}
		}
	}
	return best
}

// roundLevel limits a level to 0-1 with 2 decimals, to keep the JSON short
func roundLevel(v float32) float64 {
	if !(v > 0) { // also catches NaN
		return 0
	}
	if v > 1 {
		return 1
	}
	return math.Round(float64(v)*100) / 100
}

// levelsFor gives each slider the highest level of the app keys it controls
func levelsFor(keys [][]string, peak func(key string) float32) []float64 {
	levels := make([]float64, len(keys))
	for i, list := range keys {
		var best float32
		for _, key := range list {
			if v := peak(key); v > best {
				best = v
			}
		}
		levels[i] = roundLevel(best)
	}
	return levels
}

// levelCache keeps the last level reading for a short time
type levelCache struct {
	mu     sync.Mutex
	at     time.Time
	levels []float64
}

// get returns the cached levels when they are younger than the window and have the same length,
// and calls read for new ones otherwise
func (c *levelCache) get(now time.Time, n int, read func() []float64) []float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.levels != nil && len(c.levels) == n && now.Sub(c.at) < levelCacheWindow {
		return c.levels
	}
	c.levels = read()
	c.at = now
	return c.levels
}

// sliderLevels gives the sound level (0-1) of each of the first n sliders, from the sessions
// each slider controls now (with mode overrides). it reads the meters only when asked
func (m *sessionMap) sliderLevels(n int) []float64 {
	return m.levels.get(time.Now(), n, func() []float64 {
		keys := make([][]string, n)
		for idx := range keys {
			targets, ok := m.targetsFor(idx)
			if !ok || hasModeTarget(targets) {
				continue
			}
			for _, target := range targets {
				keys[idx] = append(keys[idx], m.resolveTarget(target)...)
			}
			keys[idx] = mergeKeys(keys[idx])
		}

		// clear() releases sessions under this lock, so the meters are read under it too
		m.lock.Lock()
		defer m.lock.Unlock()
		return levelsFor(keys, func(key string) float32 { return maxPeak(m.m[key]) })
	})
}
