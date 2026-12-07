package core

import (
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Only these identifiers may leave the bridge. Provider definitions can contain secret headers.
type dshCLIRoute struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type dshCLISources struct {
	Routes   []dshCLIRoute `json:"routes"`
	Selected dshCLIRoute   `json:"selected"`
	Relay    bool          `json:"relay,omitempty"`
}

func dshConfigIn(layers []string, id string) *yaml.Node {
	for i := len(layers) - 1; i >= 0; i-- {
		if c := dshPatchEntryConfig(layers[i], id); c != nil {
			return c
		}
	}
	return nil
}

func dshConfigString(cfg *yaml.Node, key string) string {
	if cfg != nil {
		if v := mapGet(cfg, key); v != nil && v.Kind == yaml.ScalarNode {
			return v.Value
		}
	}
	return ""
}

func dshCLISelection(home string) dshCLIRoute {
	layers := dshHomeLayers(home)
	selection := dshCLIRoute{}
	for _, id := range []string{"agent-default-model", "acp"} {
		cfg := dshConfigIn(layers, id)
		if provider := dshConfigString(cfg, "provider"); provider != "" {
			selection.Provider = provider
		}
		if model := dshConfigString(cfg, "model"); model != "" {
			selection.Model = model
		}
	}
	return selection
}

// Only advertise providers the CLI will actually load in --profile acp. The web
// profile can choose its default, but the web process's plugins aren't loaded by ACP.
func dshCLIProviders(home string) *yaml.Node {
	home = DSHHome(home)
	cfg := dshConfigIn([]string{filepath.Join(home, "profiles", "acp", "cordis.patch.yml"), filepath.Join(home, "cordis.patch.yml")}, "llm-pi-ai")
	if cfg != nil {
		return mapGet(cfg, "providers")
	}
	return nil
}

func dshModelSources(home string) dshCLISources {
	result := dshCLISources{Routes: []dshCLIRoute{}, Selected: dshCLISelection(home)}
	if result.Selected.Provider == "" || result.Selected.Provider == "deepseek-official" {
		result.Relay = dshConfigString(dshConfigIn(dshHomeLayers(home), "llm-deepseek"), "baseURL") != ""
	}
	providers := dshCLIProviders(home)
	if providers == nil || providers.Kind != yaml.MappingNode {
		return result
	}
	for i := 0; i+1 < len(providers.Content); i += 2 {
		models := mapGet(providers.Content[i+1], "models")
		if models == nil || models.Kind != yaml.SequenceNode {
			continue
		}
		for _, model := range models.Content {
			if id := dshConfigString(model, "id"); id != "" {
				result.Routes = append(result.Routes, dshCLIRoute{providers.Content[i].Value, id})
			}
		}
	}
	return result
}
