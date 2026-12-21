package args

import "testing"

func TestInvalidBooleanValuesAreRejected(t *testing.T) {
	for _, value := range []string{"flase", "no", "", "yes"} {
		if _, err := Parse([]string{"--yes=" + value}, []Flag{{Name: "yes", Bool: true}}, false); err == nil {
			t.Errorf("accepted --yes=%s as confirmation", value)
		}
	}
	for value, want := range map[string]bool{"true": true, "false": false, "1": true, "0": false} {
		p, err := Parse([]string{"--yes=" + value}, []Flag{{Name: "yes", Bool: true}}, false)
		if err != nil || p.Bools["yes"] != want {
			t.Errorf("--yes=%s: %+v %v", value, p, err)
		}
	}
}
