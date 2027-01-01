package llm

import "testing"

func TestDefaultAPIKeyEnvUsesForkPrefix(t *testing.T) {
	if got := Defaults().APIKeyEnv; got != "KOCNGAR_LLM_API_KEY" {
		t.Fatalf("APIKeyEnv = %q", got)
	}
}
