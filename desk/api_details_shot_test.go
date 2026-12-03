package desk

import (
	"testing"
	"writer/internal/testshot"
)

func TestShotAPIDependencyDetails(t *testing.T) {
	testshot.Dir(t)
	a, tt, _ := fixture(t)
	extensionDetails(t, a, tt, "ai")
	shot(t, tt, "ext-ai-api-details.png")
	extensionDetails(t, a, tt, "backup")
	shot(t, tt, "ext-backup-api-details.png")
}
