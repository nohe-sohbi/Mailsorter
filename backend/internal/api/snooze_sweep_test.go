package api

import (
	"reflect"
	"testing"
)

// stillSilent keeps, for the next pass, the accounts set aside in this one
// and those of the last pass this one did not hear answer, each once.
func TestStillSilent(t *testing.T) {
	cases := []struct {
		name                   string
		last, silent, answered []string
		want                   []string
	}{
		{"nothing", nil, nil, nil, nil},
		{"set aside now", nil, []string{"a"}, nil, []string{"a"}},
		{"not tried again stays", []string{"a", "b"}, []string{"c"}, nil, []string{"c", "a", "b"}},
		{"answered leaves", []string{"a", "b"}, nil, []string{"a"}, []string{"b"}},
		{"set aside again, once", []string{"a"}, []string{"a"}, nil, []string{"a"}},
		{"all answered", []string{"a", "b"}, nil, []string{"b", "a"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := stillSilent(tc.last, &dueSweep{silent: tc.silent, answered: tc.answered})
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("stillSilent(%v, silent %v, answered %v) = %v, want %v", tc.last, tc.silent, tc.answered, got, tc.want)
			}
		})
	}
}
