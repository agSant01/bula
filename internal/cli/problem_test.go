package cli

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestMistakesSayWhatWhyAndFix(t *testing.T) {
	for line, want := range map[string]string{
		"receive":                                "no sender address was given",
		"receive a b":                            "got 2 values",
		"receive --pni 1 a":                      "unknown flag: --pni",
		"receive --pin":                          "flag needs an argument",
		"share --mode fast":                      `"fast" is not a join mode`,
		"share --mode phone-join --token-file x": "a Words and PIN share has none",
		"completion":                             "no shell was given",
		"completion pwsh":                        `"pwsh" is not a shell`,
		"completion bash fish":                   "got 2",
		"ui now":                                 `got "now"`,
		"doctor now":                             `got "now"`,
		"tunnel status now":                      `got "now"`,
		"tunnel stats":                           "bula tunnel status",
		"recieve":                                "bula receive",
		"zzz":                                    "bula --help",
	} {
		cmd := newRoot()
		cmd.SetArgs(strings.Fields(line))
		cmd.SetOut(io.Discard)
		err := cmd.Execute()
		var p problem
		if !errors.As(err, &p) {
			t.Errorf("%s: %v", line, err)
			continue
		}
		if p.what == "" || p.why == "" || p.fix == "" || !strings.Contains(p.Error(), want) {
			t.Errorf("%s: got\n%v\nwant %s", line, p, want)
		}
	}
}
