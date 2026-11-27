package config

import (
	"strings"
	"testing"
)

// В выгрузке скрыты все виды секретов из настроек, а не только секрет Яндекса.
func TestMarshalBackup(t *testing.T) {
	cfg := &Config{
		Metrics:     Metrics{Token: "metrics-secret"},
		MQTT:        MQTT{Password: "mqtt-secret"},
		HomeConnect: HomeConnect{ClientID: "hc-id", ClientSecret: "hc-secret"},
		ThinQ:       ThinQ{PAT: "thinq-secret", Country: "NL"},
		SmartThings: SmartThings{ClientID: "st-id", ClientSecret: "st-secret"},
		Yandex:      Yandex{ClientID: "ya-id", ClientSecret: "ya-secret", CallbackToken: "callback-secret"},
	}
	data, err := cfg.MarshalBackup()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, secret := range []string{"metrics-secret", "mqtt-secret", "hc-secret", "thinq-secret",
		"st-secret", "ya-secret", "callback-secret"} {
		if strings.Contains(text, secret) {
			t.Errorf("в выгрузке есть %q", secret)
		}
	}
	if got := strings.Count(text, backupSecret); got != 8 {
		t.Fatalf("заглушка вместо семи секретов: встретилась %d раз (один раз также в подсказке)", got)
	}
	for _, kept := range []string{"hc-id", "st-id", "ya-id", "country: NL"} {
		if !strings.Contains(text, kept) {
			t.Errorf("в выгрузке нет несекретного %q", kept)
		}
	}
}
