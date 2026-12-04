package protocol

import (
	"encoding/json"

	"github.com/nodahub/nodahub/internal/model"
)

type Envelope struct {
	Type      string          `json:"type"`
	RequestID string          `json:"request_id,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

func NewEnvelope(t, id string, v any) (Envelope, error) {
	b, e := json.Marshal(v)
	return Envelope{t, id, b}, e
}

const Hello = "hello"
const Heartbeat = "heartbeat"
const PushKernelConfig = "push_kernel_config"
const ConfigAck = "config_ack"
const InstallKernel = "install_kernel"
const RestartKernel = "restart_kernel"
const FetchLogs = "fetch_logs"
const LogsAck = "logs_ack"
const TrafficReport = "traffic_report"
const KickUser = "kick_user"
const CommandAck = "command_ack"
const Ping = "ping"
const Pong = "pong"
const ProbeLatency = "probe_latency"
const ProbeLatencyAck = "probe_latency_ack"

type KernelRuntimeInfo struct {
	Installed  bool   `json:"installed"`
	Running    bool   `json:"running"`
	Version    string `json:"version"`
	Status     string `json:"status"`
	ConfigHash string `json:"config_hash"`
	LastError  string `json:"last_error"`
}
type HelloPayload struct {
	AgentVersion string                       `json:"agent_version"`
	OS           string                       `json:"os"`
	Arch         string                       `json:"arch"`
	Hostname     string                       `json:"hostname"`
	Kernels      map[string]KernelRuntimeInfo `json:"kernels"`
}
type HeartbeatPayload struct {
	CPUPercent        float64                      `json:"cpu_percent"`
	MemUsed           uint64                       `json:"mem_used"`
	MemTotal          uint64                       `json:"mem_total"`
	DiskUsed          uint64                       `json:"disk_used"`
	DiskTotal         uint64                       `json:"disk_total"`
	UpRate            int64                        `json:"up_rate"`
	DownRate          int64                        `json:"down_rate"`
	ActiveConnections int                          `json:"active_connections"`
	UptimeSec         int64                        `json:"uptime_sec"`
	Kernels           map[string]KernelRuntimeInfo `json:"kernels"`
}
type InstallKernelPayload struct {
	ReleaseRepo string `json:"release_repo"`
	GitHubProxy string `json:"github_proxy"`
	SHA256      string `json:"sha256,omitempty"`
	KernelType  string `json:"kernel_type"`
	Version     string `json:"version"`
}
type RestartKernelPayload struct {
	KernelType string `json:"kernel_type"`
}
type CertificateFiles struct {
	ID      int64  `json:"id"`
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}
type PushKernelConfigPayload struct {
	Certificates []CertificateFiles `json:"certificates,omitempty"`
	KernelType   string             `json:"kernel_type"`
	Config       json.RawMessage    `json:"config"`
	ConfigHash   string             `json:"config_hash"`
}
type CommandAckPayload struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}
type InstallAckPayload struct {
	CommandAckPayload
	Runtime KernelRuntimeInfo `json:"runtime"`
}
type ConfigAckPayload struct {
	CommandAckPayload
	ConfigHash string `json:"config_hash"`
}
type FetchLogsPayload struct {
	KernelType string `json:"kernel_type"`
	Lines      int    `json:"lines"`
}
type LogsAckPayload struct {
	CommandAckPayload
	Lines []string `json:"lines"`
}
type TrafficReportPayload struct {
	InboundTag     string `json:"inbound_tag,omitempty"`
	UserIdentifier string `json:"user_identifier,omitempty"`
	UserID         string `json:"user_id"`
	Upload         int64  `json:"upload"`
	Download       int64  `json:"download"`
}
type KickUserPayload struct {
	Identifiers []string `json:"identifiers,omitempty"`
	All         bool     `json:"all,omitempty"`
	UserID      string   `json:"user_id"`
}
type PingPayload struct{}
type PongPayload struct{}

type ProbeTarget struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
}

type ProbeLatencyPayload struct {
	Targets   []ProbeTarget `json:"targets"`
	Count     int           `json:"count"`
	TimeoutMs int           `json:"timeout_ms"`
}

type ProbeLatencyAckPayload struct {
	CommandAckPayload
	UpdatedAt int64                      `json:"updated_at"`
	Points    []model.LatencyPointResult `json:"points"`
}
