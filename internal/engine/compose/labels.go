package compose

import (
	"encoding/json"

	"github.com/arabcoders/dcompose/internal/engine"
)

// ApplyLabels decodes only labels used by DCompose.
func ApplyLabels(service *engine.Service, data []byte) error {
	var labels struct {
		CheckInterval string  `json:"io.dcompose.check-interval"`
		AutoUpdate    *string `json:"io.dcompose.auto-update"`
		OneShot       string  `json:"io.dcompose.oneshot"`
	}
	if err := json.Unmarshal(data, &labels); nil != err {
		return err
	}
	if "off" == labels.CheckInterval {
		service.CheckInterval = "off"
	} else if _, err := engine.ParseCheckInterval(labels.CheckInterval); nil == err {
		service.CheckInterval = labels.CheckInterval
	}
	if nil != labels.AutoUpdate {
		service.AutoUpdate = "true" == *labels.AutoUpdate
	}
	if "off" == service.CheckInterval {
		service.AutoUpdate = false
	}
	service.OneShot = "true" == labels.OneShot
	return nil
}
