package service

import (
	"context"
	"encoding/json"
	"strings"

	"maccms-go/internal/config"
)

// GetConfigValue reads a key from mac_config (DB).
// Returns (value, true, nil) when the key exists (even if empty).
func GetConfigValue(ctx context.Context, name string) (string, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false, nil
	}
	db, err := GetDB()
	if err != nil || db == nil {
		return "", false, err
	}
	prefix := config.GetInstance().Database.Prefix
	rec, err := db.Model(prefix+"config").Ctx(ctx).Where("config_name", name).One()
	if err != nil || rec.IsEmpty() {
		return "", false, nil
	}
	return strings.TrimSpace(rec["config_value"].String()), true, nil
}

// SetConfigValue upserts a key into mac_config (DB).
func SetConfigValue(ctx context.Context, name, value string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	db, err := GetDB()
	if err != nil || db == nil {
		return err
	}
	prefix := config.GetInstance().Database.Prefix
	m := db.Model(prefix + "config").Ctx(ctx)
	count, err := m.Where("config_name", name).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		_, err = m.Where("config_name", name).Data(map[string]interface{}{"config_value": value}).Update()
		return err
	}
	_, err = m.Data(map[string]interface{}{
		"config_name":  name,
		"config_value": value,
	}).Insert()
	return err
}

// GetConfigJSON reads a JSON object from mac_config.
func GetConfigJSON(ctx context.Context, name string) (map[string]interface{}, bool) {
	raw, ok, err := GetConfigValue(ctx, name)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return nil, false
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, false
	}
	return m, true
}

// SetConfigJSON writes a JSON object to mac_config.
func SetConfigJSON(ctx context.Context, name string, value map[string]interface{}) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return SetConfigValue(ctx, name, string(b))
}
