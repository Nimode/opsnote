package security

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

func TestConcurrentRequestsCannotExceedAccountFailureBudget(t *testing.T) {
	pb, key := attemptTestApp(t)
	p := &loginProtection{}
	p.bind(pb)
	now := time.Now()
	for i := 0; i < 4; i++ {
		release, err := p.accounts.begin(pb, key, now)
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	entered := make(chan struct{}, 16)
	release := make(chan struct{})
	var admitted atomic.Int32
	pb.OnRecordAuthWithPasswordRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordAuthWithPasswordRequestEvent) error {
		admitted.Add(1)
		entered <- struct{}{}
		<-release
		return e.Next()
	})
	r, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	if err := pb.OnServe().Trigger(&core.ServeEvent{App: pb, Router: r}); err != nil {
		t.Fatal(err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	statuses := make(chan int, 16)
	for i := 0; i < 16; i++ {
		ip := fmt.Sprintf("192.0.2.%d", i+1)
		c := fixedChallenge(t, &p.captchas, loginScope("admin@opsnote.local", ip), now)
		go func(ip, id string) {
			b, _ := json.Marshal(map[string]any{"identity": "admin@opsnote.local", "password": "wrong-password", "captchaId": id, "captchaCode": "ABC234"})
			req := httptest.NewRequest("POST", "/api/collections/_superusers/auth-with-password", bytes.NewReader(b))
			req.RemoteAddr = ip + ":1234"
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			statuses <- w.Code
		}(ip, c.ID)
	}
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("no request entered password check")
	}
	for i := 0; i < 15; i++ {
		select {
		case code := <-statuses:
			if code != 429 {
				close(release)
				t.Fatalf("concurrent request got %d", code)
			}
		case <-time.After(10 * time.Second):
			close(release)
			t.Fatal("concurrent request was not rejected")
		}
	}
	if admitted.Load() != 1 {
		close(release)
		t.Fatal("multiple requests entered password check")
	}
	close(release)
	if code := <-statuses; code != 400 {
		t.Fatalf("password check result %d", code)
	}
	row, err := readAttempt(pb, key)
	if err != nil || row.Failures != 5 || row.BlockedUntil <= time.Now().Unix() {
		t.Fatal("failure budget was not persisted")
	}
	restarted := &attempts{}
	if unlock, err := restarted.begin(pb, key, time.Now()); err == nil {
		unlock()
		t.Fatal("new guard bypassed persisted cooldown")
	}
}
