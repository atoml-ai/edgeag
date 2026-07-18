package handler

import "strings"

// resolveModelForMode 避免 pipeline.* 虚拟模型名覆盖透明模式策略。
// 当 proxy_mode 为 transparent* 且 model 为直连模板名时，改用中性 "default"。
func resolveModelForMode(model, proxyMode string) string {
	mode := strings.ToLower(strings.TrimSpace(proxyMode))
	m := strings.TrimSpace(model)
	if m == "" {
		return "default"
	}
	transparent := mode == "" || mode == "transparent" || strings.Contains(mode, "transparent")
	if transparent {
		if m == "pipeline.direct-backend" || strings.HasPrefix(m, "pipeline.direct") {
			return "default"
		}
	}
	return m
}
