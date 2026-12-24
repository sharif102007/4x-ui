package sub

import (
	"github.com/sharif102007/4x-ui/v2/database/model"
	"github.com/sharif102007/4x-ui/v2/xray"
	"testing"
)

func TestTrafficPresentation(t *testing.T) {
	rows := []xray.ClientTraffic{{Down: 130, Total: 200}, {Down: 130, Total: 200}}
	if v := subscriptionTraffic(rows, true); v.Down != 130 || v.Total != 200 {
		t.Fatal(v)
	}
	if v := subscriptionTraffic(rows, false); v.Down != 260 || v.Total != 400 {
		t.Fatal(v)
	}
	if available(model.Client{Enable: false}, rows[0]) {
		t.Fatal("disabled link")
	}
	if available(model.Client{Enable: true}, xray.ClientTraffic{Enable: true, Email: "test", Total: 10, Down: 10}) {
		t.Fatal("exhausted quota")
	}
}
