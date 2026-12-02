package domain

import (
	"fmt"
	"io/fs"

	"github.com/BurntSushi/toml"
	"github.com/benprew/s30/assets"
)

// CastleConfig holds the name and wizard rogue name for one colored castle.
type CastleConfig struct {
	Name  string `toml:"name"`
	Rogue string `toml:"rogue"`
}

// CastlesConfig maps each color to its castle configuration.
type CastlesConfig struct {
	White CastleConfig `toml:"white"`
	Blue  CastleConfig `toml:"blue"`
	Black CastleConfig `toml:"black"`
	Red   CastleConfig `toml:"red"`
	Green CastleConfig `toml:"green"`
}

// CitiesConfig holds name pools for generated cities.
type CitiesConfig struct {
	Prefixes  []string `toml:"prefixes"`
	Postfixes []string `toml:"postfixes"`
}

// DungeonsConfig holds name pools for generated dungeons.
type DungeonsConfig struct {
	Names []string `toml:"names"`
}

// WorldRulesConfig holds optional gameplay modifiers from world.toml.
type WorldRulesConfig struct {
	PlayerLifeBonus int `toml:"player_life_bonus"`
	AILifeBonus     int `toml:"ai_life_bonus"`
}

// WorldCardsConfig holds default card set filters from world.toml.
type WorldCardsConfig struct {
	IncludeSets []string `toml:"include_sets"`
	ExcludeSets []string `toml:"exclude_sets"`
}

// WorldConfig holds campaign names, bosses, and rule defaults loaded from
// configs/world.toml.
type WorldConfig struct {
	WorldName string           `toml:"world_name"`
	FinalBoss string           `toml:"final_boss"`
	Castles   CastlesConfig    `toml:"castles"`
	Cities    CitiesConfig     `toml:"cities"`
	Dungeons  DungeonsConfig   `toml:"dungeons"`
	Rules     WorldRulesConfig `toml:"rules"`
	Cards     WorldCardsConfig `toml:"cards"`
}

// EffectiveCardFilters merges world.toml card set filters with mod overrides.
// Non-empty set lists in override take precedence over world.toml defaults.
func (w WorldConfig) EffectiveCardFilters(override CardFilterOptions) CardFilterOptions {
	out := override
	if len(out.IncludeSets) == 0 && len(w.Cards.IncludeSets) > 0 {
		out.IncludeSets = append([]string(nil), w.Cards.IncludeSets...)
	}
	if len(out.ExcludeSets) == 0 && len(w.Cards.ExcludeSets) > 0 {
		out.ExcludeSets = append([]string(nil), w.Cards.ExcludeSets...)
	}
	return out
}

// Castle returns the castle configuration for a single color mask.
func (w WorldConfig) Castle(color ColorMask) (CastleConfig, bool) {
	switch color {
	case ColorWhite:
		return w.Castles.White, w.Castles.White.Rogue != ""
	case ColorBlue:
		return w.Castles.Blue, w.Castles.Blue.Rogue != ""
	case ColorBlack:
		return w.Castles.Black, w.Castles.Black.Rogue != ""
	case ColorRed:
		return w.Castles.Red, w.Castles.Red.Rogue != ""
	case ColorGreen:
		return w.Castles.Green, w.Castles.Green.Rogue != ""
	default:
		return CastleConfig{}, false
	}
}

// WorldCfg holds the active world configuration.
var WorldCfg = mustLoadInitialWorldConfig()

func mustLoadInitialWorldConfig() WorldConfig {
	cfg, err := loadWorldConfig(assets.FS())
	if err != nil {
		panic(err)
	}
	return cfg
}

func loadWorldConfig(fsys fs.FS) (WorldConfig, error) {
	data, err := fs.ReadFile(fsys, assets.PathWorldTOML)
	if err != nil {
		return WorldConfig{}, fmt.Errorf("read %s: %w", assets.PathWorldTOML, err)
	}
	var cfg WorldConfig
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return WorldConfig{}, fmt.Errorf("decode %s: %w", assets.PathWorldTOML, err)
	}
	if err := validateWorldConfig(cfg); err != nil {
		return WorldConfig{}, err
	}
	return cfg, nil
}

func validateWorldConfig(cfg WorldConfig) error {
	if cfg.FinalBoss == "" {
		return fmt.Errorf("world config is missing final_boss")
	}
	for _, color := range GetAllAmuletColors() {
		c, ok := cfg.Castle(color)
		if !ok || c.Name == "" || c.Rogue == "" {
			return fmt.Errorf("world config is missing castle entry for %s", ColorMaskToString(color))
		}
	}
	if len(cfg.Cities.Prefixes) == 0 || len(cfg.Cities.Postfixes) == 0 {
		return fmt.Errorf("world config must define city prefixes and postfixes")
	}
	if len(cfg.Dungeons.Names) == 0 {
		return fmt.Errorf("world config must define at least one dungeon name")
	}
	return nil
}

func validateWorldRogues(cfg WorldConfig, rogues map[string]*Character) error {
	if _, ok := rogues[cfg.FinalBoss]; !ok {
		return fmt.Errorf("world config final_boss %q is not in rogues", cfg.FinalBoss)
	}
	for _, color := range GetAllAmuletColors() {
		castle, _ := cfg.Castle(color)
		if _, ok := rogues[castle.Rogue]; !ok {
			return fmt.Errorf("world config %s castle rogue %q is not in rogues", ColorMaskToString(color), castle.Rogue)
		}
	}
	return nil
}
