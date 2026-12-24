package config

import (
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestFeedbackConfig(t *testing.T) {
	env := validEnv()
	read, write, owners := "FEEDBACK_READ_TOKEN_SHA256", "FEEDBACK_WRITE_TOKEN_SHA256", "FEEDBACK_OWNER_USER_IDS"
	for _, values := range []map[string]string{
		{owners: "not-an-id"}, {read: "bad"}, {write: strings.Repeat("A", 64)}, {read: strings.Repeat("a", 64), write: strings.Repeat("a", 64)},
	} {
		if c, err := Load(func(key string) string {
			if v, ok := values[key]; ok {
				return v
			}
			return env[key]
		}); err == nil || c != (Config{}) {
			t.Fatal("invalid feedback config accepted")
		}
	}
	id := core.NewID()
	env[owners] = id + "," + core.NewID()
	env[read], env[write] = core.LinkDigest(core.RandomToken()), core.LinkDigest(core.RandomToken())
	c, err := load(env)
	if err != nil || !c.Feedback.Owners[id] || len(c.Feedback.Owners) != 2 {
		t.Fatal("valid configuration failed")
	}
}
