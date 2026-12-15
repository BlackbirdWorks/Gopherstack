package ssm

func (h *Handler) ssmServiceSettingOps() map[string]ssmActionFn {
	return map[string]ssmActionFn{
		"GetServiceSetting":                            jsonOp(h.Backend.GetServiceSetting),
		"RegisterDefaultHostManagementConfiguration":   jsonOp(h.Backend.RegisterDefaultHostManagementConfiguration),
		"DeregisterDefaultHostManagementConfiguration": jsonOp(h.Backend.DeregisterDefaultHostManagementConfiguration),
		"ResetServiceSetting":                          jsonOp(h.Backend.ResetServiceSetting),
		"UpdateServiceSetting":                         jsonOp(h.Backend.UpdateServiceSetting),
	}
}
