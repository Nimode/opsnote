package engine

import (
	"testing"
	"time"
)

func TestNotifyTemplateScopeAndFallback(t *testing.T) {
	variables := newVariableManager()
	variables.Set("certificate.commonName", "latest.example.test", stateValTypeString)
	variables.SetScoped("first", "certificate.commonName", "first.example.test", stateValTypeString)
	variables.SetScoped("first", "certificate.daysLeft", int32(12), stateValTypeNumber)
	now := time.Date(2026, 11, 16, 8, 0, 0, 0, time.UTC)
	input := "global={{$certificate.commonName}} scoped={{ $first.certificate.commonName }} days={{$first.certificate.daysLeft}} now={{$now}} missing={{$absent.value}}"
	want := "global=latest.example.test scoped=first.example.test days=12 now=2026-11-16T08:00:00Z missing={{$absent.value}}"
	if got := renderNotifyTemplate(input, variables, now); got != want {
		t.Fatalf("rendered %q, want %q", got, want)
	}
}

func TestAdjacentNotifyVariables(t *testing.T) {
	variables := newVariableManager()
	variables.SetScoped("apply", "certificate.commonName", "example.test", stateValTypeString)
	variables.SetScoped("apply", "certificate.daysLeft", int32(30), stateValTypeNumber)
	for _, tc := range []struct{ input, want string }{
		{"{{$apply.certificate.commonName}}|{{$apply.certificate.daysLeft}}", "example.test|30"},
		{"{{$apply.certificate.commonName}}{{$apply.certificate.daysLeft}}", "example.test30"},
		{"{{$missing}}/{{$apply.certificate.daysLeft}}", "{{$missing}}/30"},
		{"{{ $apply.certificate.commonName }}\n{{ $apply.certificate.daysLeft }}", "example.test\n30"},
	} {
		if got := renderNotifyTemplate(tc.input, variables, time.Now()); got != tc.want {
			t.Fatalf("%q -> %q, want %q", tc.input, got, tc.want)
		}
	}
}
