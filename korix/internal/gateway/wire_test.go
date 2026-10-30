package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestConflictingWireMutationRequestsNeverDispatch(t *testing.T) {
	bad := []string{
		`{"Tool":"get_env","tool":"set_env","args":{"key":"APP_MODE","value":"ok"}}`,
		`{"tool":"set_env","Args":{},"args":{"key":"APP_MODE","value":"ok"}}`,
		`{"tool":"get_env","tool":"set_env","args":{"key":"APP_MODE","value":"ok"}}`,
		`{"tool":"set_env","args":{"key":"APP_MODE","value":"bad","value":"ok"}}`,
		`{"tool":"set_env","args":{"key":"APP_MODE","key":"OTHER","value":"ok"}}`,
		`{"tool":"set_env","args":{"key":"APP_MODE","value":null}}`,
		`{"tool":"set_env","args":{"key":"APP_MODE","value":"ok"}} {"tool":"submit"}`,
		`{"tool":"set_env","args":{"key":"APP_MODE","value":"ok"},"unknown":1}`,
	}
	for _, body := range bad {
		for _, transport := range []string{"http", "pipe"} {
			s, fe, _ := newSrv(t, "set_env", "get_env", "submit")
			if transport == "http" {
				w, r := post(s.Handler(), tok, body)
				if w.Code != http.StatusBadRequest || r.OK {
					t.Fatalf("accepted HTTP %s %+v", body, r)
				}
			} else {
				var out strings.Builder
				if err := s.ServeStream(context.Background(), strings.NewReader(body+"\n"), &out); err != nil {
					t.Fatal(err)
				}
				var r Response
				if json.Unmarshal([]byte(out.String()), &r) != nil || r.OK {
					t.Fatalf("accepted pipe %s %s", body, out.String())
				}
			}
			if fe.setKey != "" || s.Submitted() || s.calls != 1 {
				t.Fatal("invalid frame caused effect or escaped allowance", fe, s.calls)
			}
		}
	}
}
func TestMalformedAuthenticatedHTTPConsumesCallAllowance(t *testing.T) {
	s, fe, _ := newSrv(t, "set_env", "submit")
	s.Policy.Limits.MaxCalls = 1
	if w, _ := post(s.Handler(), tok, `not JSON`); w.Code != http.StatusBadRequest {
		t.Fatal(w.Code)
	}
	if w, r := post(s.Handler(), tok, `{"tool":"set_env","args":{"key":"APP_MODE","value":"ok"}}`); w.Code != http.StatusTooManyRequests || r.OK || fe.setKey != "" {
		t.Fatal(w.Code, r, fe)
	}
}
