package dto

import (
	"encoding/json"
	"testing"
)

func TestOrangePurchaseGuideMenuRoundTrip(t *testing.T) {
	items := ParseCustomMenuItems(`[
		{"id":"shop","visibility":"user","orange_purchase_guide":true},
		{"id":"docs","visibility":"user"},
		{"id":"private","visibility":"admin","orange_purchase_guide":true}
	]`)
	encoded, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	visible := ParseUserVisibleMenuItems(string(encoded))
	if len(visible) != 2 || visible[0].ID != "shop" || !visible[0].OrangePurchaseGuide ||
		visible[1].ID != "docs" || visible[1].OrangePurchaseGuide {
		t.Fatalf("unexpected public menu after saving: %+v", visible)
	}
}
