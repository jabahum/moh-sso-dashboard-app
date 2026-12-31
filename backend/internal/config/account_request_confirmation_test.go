package config

import (
	"testing"

	"github.com/spf13/viper"
)

// Email confirmation of account requests is on unless the environment turns it off.
func TestAccountRequestEmailConfirmationSetting(t *testing.T) {
	for _, tc := range []struct {
		env  string
		want bool
	}{{"", true}, {"false", false}, {"true", true}} {
		t.Run("env="+tc.env, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			if tc.env != "" {
				t.Setenv("ACCOUNT_REQUEST_EMAIL_CONFIRMATION", tc.env)
			}
			setDefaults()
			viper.AutomaticEnv()
			for key, env := range envBindings() {
				_ = viper.BindEnv(key, env)
			}
			var c Config
			if err := viper.Unmarshal(&c); err != nil {
				t.Fatal(err)
			}
			if c.AccountRequestEmailConfirmation != tc.want {
				t.Fatalf("got %v, want %v", c.AccountRequestEmailConfirmation, tc.want)
			}
		})
	}
}
