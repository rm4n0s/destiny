package main

import (
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
)

// The tags of the errors of a script of waves that cannot be played.
const (
	TagWavesEmpty    = "WavesEmpty"
	TagWaveMalformed = "WaveMalformed"
)

// defaultWaves is the script of the game: three waves of creeps, each "count x health".
const defaultWaves = "4x60, 6x90, 9x120"

// wave is one wave of creeps: how many, and the health of each.
type wave struct{ count, health int }

// parseWaves reads a script of waves: "4x60, 6x90" is a wave of four creeps of 60 health and then one of six of 90.
func parseWaves(text string) ([]wave, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New(TagWavesEmpty, "the script has no waves")
	}
	var waves []wave
	for i, part := range strings.Split(text, ",") {
		part = strings.TrimSpace(part)
		count, health, found := strings.Cut(part, "x")
		if !found {
			return nil, errors.New(TagWaveMalformed, "a wave is not written as count x health", "wave", i+1, "text", part)
		}
		n, err := strconv.Atoi(count)
		if err != nil {
			return nil, errors.NewErr(TagWaveMalformed, err).SetMetadata("wave", i+1, "text", part)
		}
		hp, err := strconv.Atoi(health)
		if err != nil {
			return nil, errors.NewErr(TagWaveMalformed, err).SetMetadata("wave", i+1, "text", part)
		}
		if n <= 0 || hp <= 0 {
			return nil, errors.New(TagWaveMalformed, "a wave needs creeps, and creeps need health", "wave", i+1, "text", part)
		}
		waves = append(waves, wave{count: n, health: hp})
	}
	return waves, nil
}
