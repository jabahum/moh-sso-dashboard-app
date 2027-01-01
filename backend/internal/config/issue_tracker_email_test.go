package config

import (
	"testing"

	"github.com/spf13/viper"
)

func TestIssueTrackerDirectEmailDefaultsOnAndCanBeTurnedOff(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	setDefaults()
	var c Config
	if err := viper.Unmarshal(&c); err != nil {
		t.Fatal(err)
	}
	if !c.Email.IssueTrackerDirect {
		t.Fatal("issue-tracker emails must be sent directly by default")
	}
	t.Setenv("ISSUE_TRACKER_DIRECT_EMAIL", "false")
	for key, env := range envBindings() {
		if err := viper.BindEnv(key, env); err != nil {
			t.Fatal(err)
		}
	}
	c = Config{}
	if err := viper.Unmarshal(&c); err != nil {
		t.Fatal(err)
	}
	if c.Email.IssueTrackerDirect {
		t.Fatal("ISSUE_TRACKER_DIRECT_EMAIL=false must reach runtime config")
	}
}
