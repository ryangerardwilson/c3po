package oauth

import (
	"os"
	"strings"
	"testing"
)

func TestRunFlowRefusesASignInWithoutATerminal(t *testing.T) {
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	old := os.Stdin
	os.Stdin = in
	defer func() { os.Stdin = old }()
	_, err = (Options{}).runFlow(clientConfig{}, nil)
	if err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("err %v", err)
	}
}
