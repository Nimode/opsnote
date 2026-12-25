package tencentcloudga2

import "testing"

func TestGA2Region(t *testing.T) {
	for _, endpoint := range []string{"", "custom.example.org"} {
		client, err := createSDKClientGA2("fixture", "fixture", endpoint)
		if err != nil {
			t.Fatal(err)
		}
		if client.GetRegion() != "ap-guangzhou" {
			t.Errorf("unexpected region %q", client.GetRegion())
		}
	}
}
