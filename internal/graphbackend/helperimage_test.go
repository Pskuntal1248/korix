package graphbackend

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestFixedHelperPinsFirstActualImageAndLatchesUncertainty(t *testing.T) {
	for _, mode := range []string{"stable", "changed", "unavailable", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			id := "sha256:" + strings.Repeat("a", 64)
			calls := 0
			b := &Backend{Exec: func(_ context.Context, a ...string) (string, error) {
				calls++
				if strings.Join(a, " ") != "container inspect --format {{.Image}} helper" {
					t.Fatal(a)
				}
				if calls > 1 {
					switch mode {
					case "changed":
						return "sha256:" + strings.Repeat("b", 64), nil
					case "unavailable":
						return "", errors.New("daemon down")
					case "malformed":
						return "tag:latest", nil
					}
				}
				return id, nil
			}}
			image, e := b.fixedHelperImage()
			if e != nil || image != fixedHelperReference {
				t.Fatal(image, e)
			}
			if e = b.observeFixedHelper(context.Background(), "helper", "data-seed", "db"); e != nil {
				t.Fatal(e)
			}
			image, e = b.fixedHelperImage()
			if e != nil || image != id {
				t.Fatal(image, e)
			}
			e = b.observeFixedHelper(context.Background(), "helper", "data-oracle", "db")
			if mode == "stable" {
				if e != nil || b.EvidenceError() != nil || len(b.Images) != 2 {
					t.Fatal(b, e)
				}
			} else {
				if e == nil || b.EvidenceError() == nil {
					t.Fatal("unlatched", b, e)
				}
				if image, e = b.fixedHelperImage(); e == nil || image != "" {
					t.Fatal("uncertain helper retried", image, e)
				}
			}
		})
	}
}
