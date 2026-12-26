package obs

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"log"
)

// A service that refuses to start must say why, whatever LOG_LEVEL is.
func TestFatalIsLoggedAtWarnLevel(t *testing.T) {
	if os.Getenv("STDLOG_CHILD") == "1" {
		Setup(context.Background(), "test", "api")
		log.Printf("listening on :1")
		log.Fatal("SOME_SETTING is required")
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestFatalIsLoggedAtWarnLevel")
	cmd.Env = append(os.Environ(), "STDLOG_CHILD=1", "LOG_LEVEL=warn", "OTEL_EXPORTER_OTLP_ENDPOINT=")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("child did not exit with an error")
	}
	if s := string(out); !strings.Contains(s, `"level":"ERROR"`) || !strings.Contains(s, "SOME_SETTING is required") {
		t.Errorf("fatal line missing: %q", s)
	} else if strings.Contains(s, "listening") {
		t.Errorf("info line logged at warn level: %q", s)
	}
}
