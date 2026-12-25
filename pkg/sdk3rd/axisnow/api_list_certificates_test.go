package axisnow

import (
	"encoding/json"
	"testing"
)

func TestCertificateListIgnoresSubscriptionMetadata(t *testing.T) {
	var result ListCertificatesResponse
	if err := json.Unmarshal([]byte(`{"result_info":{"page":1,"total_count":2,"subscribed_total":"2"}}`), &result); err != nil {
		t.Fatal(err)
	}
	if result.ResultInfo == nil || result.ResultInfo.TotalCount != 2 {
		t.Fatal("lost certificate count")
	}
}
