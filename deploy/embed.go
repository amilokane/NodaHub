package deploy

import _ "embed"

//go:embed install-agent.sh
var AgentInstallScript string

//go:embed install-tuning.sh
var TuningInstallScript string
