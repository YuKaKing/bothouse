package core

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// DSHAPIRequest selects an installed provider/model, or configures an official or relay endpoint.
type DSHAPIRequest struct {
	Mode     string `json:"mode"`
	APIKey   string `json:"api_key"`
	BaseURL  string `json:"base_url,omitempty"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

var dshCLISaveMu sync.Mutex

// DSHAPIResult says what was written, never the key.
type DSHAPIResult struct {
	Mode    string `json:"mode"`
	BaseURL string `json:"base_url,omitempty"`
	Login   string `json:"login"`
}

// ConfigureDSHAPI changes the shared ACP profile. A configured provider keeps its credentials.
func ConfigureDSHAPI(req DSHAPIRequest) (DSHAPIResult, error) {
	dshCLISaveMu.Lock()
	defer dshCLISaveMu.Unlock()
	res := DSHAPIResult{Mode: req.Mode}
	key := strings.TrimSpace(req.APIKey)
	if req.Mode != "existing" && key == "" {
		return res, fmt.Errorf("API Key 不能为空")
	}
	if strings.ContainsAny(key, "\r\n") {
		return res, fmt.Errorf("API Key 不能有换行")
	}
	home := DSHHome("")
	route := dshCLIRoute{Provider: "deepseek-official", Model: strings.TrimSpace(req.Model)}
	// Scope newly entered keys to their endpoint. Older role overlays may still use the old reference.
	keyEnv := "BOTHOUSE_DSH_OFFICIAL_API_KEY"
	var base any
	switch req.Mode {
	case "existing":
		route = dshCLIRoute{req.Provider, req.Model}
		if !slices.Contains(dshModelSources(home).Routes, route) {
			return res, fmt.Errorf("所选供应商或模型不在本机 DSH ACP 配置中")
		}
	case "official":
	case "relay":
		b := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
		u, err := url.Parse(b)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return res, fmt.Errorf("中转站地址要写成 https://… 的 Anthropic 接口根地址（不带账号密码和问号）")
		}
		base, res.BaseURL = b, b
		hash := sha256.Sum256([]byte(b))
		keyEnv = fmt.Sprintf("BOTHOUSE_DSH_RELAY_%X_API_KEY", hash[:8])
	default:
		return res, fmt.Errorf("mode must be existing, official or relay")
	}
	if route.Model == "" {
		v, _ := wizardVendor("deepseek")
		route.Model = v.Model
	}
	for _, id := range []string{"agent-default-model", "acp", "llm-deepseek"} {
		if id == "llm-deepseek" && req.Mode == "existing" {
			continue
		}
		if dshPatchEntryConfig(filepath.Join(home, "cordis.patch.yml"), id) != nil {
			return res, fmt.Errorf("DSH_HOME/cordis.patch.yml 中的 %s 会覆盖 ACP 设置，请先在该文件中调整", id)
		}
	}
	patch := filepath.Join(home, "profiles", "acp", "cordis.patch.yml")
	if err := os.MkdirAll(home, 0700); err != nil {
		return res, err
	}
	err := editDSHPatch(patch, 0600, func(seq *yaml.Node) error {
		for _, id := range []string{"agent-default-model", "acp"} {
			if err := setDSHConfigValue(seq, id, "provider", route.Provider); err != nil {
				return err
			}
			if err := setDSHConfigValue(seq, id, "model", route.Model); err != nil {
				return err
			}
		}
		if req.Mode == "existing" {
			return nil
		}
		if err := setDSHConfigValue(seq, "llm-deepseek", "apiKeyEnv", keyEnv); err != nil {
			return err
		}
		if err := setDSHConfigValue(seq, "llm-deepseek", "baseURL", base); err != nil {
			return err
		}
		return writeDSHCredential(filepath.Join(home, ".credentials.yaml"), keyEnv, key)
	})
	if err != nil {
		return res, fmt.Errorf("save DSH model source: %w", err)
	}
	userHome, _ := os.UserHomeDir()
	res.Login = dshLogin(userHome)
	return res, nil
}
