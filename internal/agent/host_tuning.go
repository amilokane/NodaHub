package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"runtime"
	"time"

	"github.com/google/uuid"
	p "github.com/orbishub/orbishub/internal/protocol"
	"github.com/orbishub/orbishub/internal/tuning"
)

const (
	tuningSocket       = "/run/orbishub-tuning/control.sock"
	legacyTuningSocket = "/run/nodahub-tuning/control.sock"
)

// The helper owns its rollback timer independently of the Agent. Only a
// subsequent confirm from the Hub can commit a provisional change.
func handleHostTuning(parent context.Context, raw json.RawMessage, socket string) p.TuningReply {
	var req p.TuningRequest
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		return p.TuningReply{Error: "invalid tuning request"}
	}
	switch req.Action {
	case "status", "sync_port_hopping":
	case "apply", "rollback", "confirm", "cancel":
		if _, err := uuid.Parse(req.OperationID); err != nil {
			return p.TuningReply{Error: "invalid tuning operation ID"}
		}
	default:
		return p.TuningReply{Error: "unknown tuning action"}
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	var conn net.Conn
	if runtime.GOOS == "linux" {
		conn, _ = (&net.Dialer{}).DialContext(ctx, "unix", socket)
		if conn == nil && socket == tuningSocket {
			conn, _ = (&net.Dialer{}).DialContext(ctx, "unix", legacyTuningSocket)
		}
	}
	if conn == nil {
		if req.Action == "status" {
			status := tuning.Inspect(ctx)
			status.Writable = false
			return p.TuningReply{OK: true, Status: status}
		}
		return p.TuningReply{Error: "Linux host tuning helper unavailable"}
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return p.TuningReply{Error: "cannot set tuning deadline"}
	}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return p.TuningReply{Error: "cannot contact tuning helper"}
	}
	var reply p.TuningReply
	if err := json.NewDecoder(io.LimitReader(conn, 64<<10)).Decode(&reply); err != nil {
		return p.TuningReply{Error: "invalid or incomplete tuning helper response"}
	}
	return reply
}
