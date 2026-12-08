//go:build !linux

package tuning

import (
	"context"
	"errors"

	p "github.com/orbishub/orbishub/internal/protocol"
)

func (linuxHost) portHopBackend() string {
	return "none"
}

func (linuxHost) syncPortHops(context.Context, []p.PortHopRule) error {
	return errors.New("port hopping host rules require Linux")
}
