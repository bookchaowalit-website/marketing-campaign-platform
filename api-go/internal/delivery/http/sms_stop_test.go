package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTheStopLinkOfAnSMS(t *testing.T) {
	api := newIsolationAPI(t)
	x, other := api.newTenant(t, "leave"), api.newTenant(t, "stay")
	api.exec(t, `UPDATE sms_subscribers SET opt_out_code = 'first', status = 'active' WHERE id = $1`, x.ids["sms-subscriber"])
	api.exec(t, `UPDATE sms_subscribers SET opt_out_code = 'second', status = 'active' WHERE id = $1`, other.ids["sms-subscriber"])
	for _, step := range []struct {
		method, code, answer string
		status               int
	}{
		{http.MethodGet, "first", `{"unsubscribed":false}`, 200},
		{http.MethodPost, "first", `{"unsubscribed":true}`, 200},
		{http.MethodGet, "first", `{"unsubscribed":true}`, 200},
		{http.MethodGet, "second", `{"unsubscribed":false}`, 200},
		{http.MethodPost, "third", `{"error":"This unsubscribe link is not valid"}`, 400},
		{http.MethodGet, "", `{"error":"This unsubscribe link is not valid"}`, 400},
	} {
		w := httptest.NewRecorder()
		api.engine.ServeHTTP(w, httptest.NewRequest(step.method, "/api/v1/sms/stop?code="+step.code, nil))
		if w.Code != step.status || w.Body.String() != step.answer {
			t.Errorf("%s %q: %d %s", step.method, step.code, w.Code, w.Body)
		}
	}
}
