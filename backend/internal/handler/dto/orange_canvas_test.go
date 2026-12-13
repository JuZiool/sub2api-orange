package dto

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestOrangeCanvasKeyRedaction(t *testing.T) {
	for _, secret := range []string{"sk-synthetic-value-1234", "tiny"} {
		value := NewOrangeCanvasKey(&service.APIKey{ID: 1, Name: "demo", Key: secret})
		data, err := json.Marshal(value)
		if err != nil || strings.Contains(string(data), secret) || strings.Contains(string(data), `"key":`) {
			t.Fatal("canvas catalog leaked the full key")
		}
	}
}
