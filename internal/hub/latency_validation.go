package hub

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/orbishub/orbishub/internal/model"
)

func validateLatencyTargets(targets []model.LatencyTarget) error {
	if len(targets) > 30 {
		return errors.New("at most 30 latency targets are allowed")
	}
	names := make(map[string]bool, len(targets))
	for _, pt := range targets {
		if strings.TrimSpace(pt.Name) == "" || utf8.RuneCountInString(pt.Name) > 20 || names[pt.Name] {
			return errors.New("latency target names must be unique and 1 to 20 characters long")
		}
		if !model.ValidLatencyHost(pt.Host) || pt.Port < 1 || pt.Port > 65535 {
			return fmt.Errorf("invalid latency target host or port for %q", pt.Name)
		}
		names[pt.Name] = true
	}
	return nil
}
