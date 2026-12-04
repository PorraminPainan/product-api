package example

import (
	"errors"
	"strings"
	"testing"
)

func TestInputValidate(t *testing.T) {
	tests := []struct {
		name      string
		in        Input
		wantField string // ว่าง = ต้องผ่าน
	}{
		{"valid", Input{"Example A", 129900, 10}, ""},
		{"zero price and stock ok", Input{"Free", 0, 0}, ""},
		{"empty name", Input{"", 100, 1}, "name"},
		{"blank name", Input{"   ", 100, 1}, "name"},
		{"name too long", Input{strings.Repeat("a", 101), 100, 1}, "name"},
		{"negative price", Input{"A", -1, 1}, "price"},
		{"negative stock", Input{"A", 1, -1}, "stock"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.in.Validate()
			if tc.wantField == "" {
				if err != nil {
					t.Fatalf("want nil, got %v", err)
				}
				return
			}
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.Field != tc.wantField {
				t.Fatalf("want ValidationError on %q, got %v", tc.wantField, err)
			}
		})
	}
}

func TestValidateTrimsName(t *testing.T) {
	in := Input{Name: "  Mouse  ", Price: 1, Stock: 1}
	if err := in.Validate(); err != nil || in.Name != "Mouse" {
		t.Fatalf("got %q, %v", in.Name, err)
	}
}
