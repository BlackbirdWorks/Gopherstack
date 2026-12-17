package app

import (
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	bedrockruntimebackend "github.com/blackbirdworks/gopherstack/services/bedrockruntime"
	sagemakerbackend "github.com/blackbirdworks/gopherstack/services/sagemaker"
	sagemakerruntimebackend "github.com/blackbirdworks/gopherstack/services/sagemakerruntime"
)

const (
	monitorKindEndpoint = "SageMakerEndpoint"
	monitorKindBedrock  = "BedrockModel"
)

// monitoredTraffic feeds model monitor executions from the runtime services' recorded invocations.
type monitoredTraffic struct {
	smRuntime      *sagemakerruntimebackend.InMemoryBackend
	bedrockRuntime *bedrockruntimebackend.InMemoryBackend
}

func (m monitoredTraffic) Invocations(kind, target string) []sagemakerbackend.MonitoredInvocation {
	var out []sagemakerbackend.MonitoredInvocation

	switch {
	case kind == monitorKindEndpoint && m.smRuntime != nil:
		for _, inv := range m.smRuntime.ListInvocations() {
			if inv.EndpointName == target {
				out = append(out, sagemakerbackend.MonitoredInvocation{
					At: inv.CreatedAt, Evaluable: inv.Input != "" && inv.Output != "",
				})
			}
		}
	case kind == monitorKindBedrock && m.bedrockRuntime != nil:
		for _, inv := range m.bedrockRuntime.ListInvocations() {
			if inv.ModelID == target {
				out = append(out, sagemakerbackend.MonitoredInvocation{
					At: inv.CreatedAt, Evaluable: inv.Input != "" && inv.Output != "",
				})
			}
		}
	}

	return out
}

// wireSageMakerMonitoredTraffic lets model monitor executions count real endpoint and Bedrock model invocations.
func wireSageMakerMonitoredTraffic(byName map[string]service.Registerable) {
	smH, ok := byName["SageMaker"].(*sagemakerbackend.Handler)
	if !ok || smH.Backend == nil {
		return
	}

	t := monitoredTraffic{}

	if h, hok := byName["SageMakerRuntime"].(*sagemakerruntimebackend.Handler); hok {
		t.smRuntime = h.Backend
	}

	if h, hok := byName["BedrockRuntime"].(*bedrockruntimebackend.Handler); hok {
		t.bedrockRuntime = h.Backend
	}

	smH.Backend.SetMonitoredTraffic(t)
}
