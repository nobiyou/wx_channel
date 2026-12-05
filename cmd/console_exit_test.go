package cmd

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

type forbiddenConsoleRead struct{ t *testing.T }

func (r forbiddenConsoleRead) Read([]byte) (int, error) {
	r.t.Fatal("terminal or redirected command tried to wait for input")
	return 0, io.EOF
}

func TestCommandExitKeepsStandaloneResultsAndPreservesExitCodes(t *testing.T) {
	for _, spec := range []struct {
		name string
		err  error
		code int
	}{
		{"status success", nil, 0},
		{"restore success", nil, 0},
		{"restore failure", errors.New("请完全退出微信后重试"), 1},
	} {
		t.Run(spec.name, func(t *testing.T) {
			for _, standalone := range []bool{false, true} {
				output := new(bytes.Buffer)
				var input io.Reader = forbiddenConsoleRead{t}
				if standalone {
					input = strings.NewReader("\r\n")
				}
				code := finishCommand(spec.err, input, output, standalone)
				if code != spec.code {
					t.Fatalf("exit code=%d, want %d", code, spec.code)
				}
				if strings.Contains(output.String(), "按回车键关闭窗口") != standalone {
					t.Fatal("wrong console completion behavior", output)
				}
				if spec.err != nil && !strings.Contains(output.String(), spec.err.Error()) {
					t.Fatal("failure reason disappeared", output)
				}
			}
		})
	}
}

func TestStandaloneCommandWaitsForAcknowledgement(t *testing.T) {
	input, writer := io.Pipe()
	defer input.Close()
	defer writer.Close()
	prompt := make(chan struct{}, 1)
	done := make(chan int, 1)
	go func() { done <- finishCommand(nil, input, consolePromptWriter{prompt}, true) }()
	<-prompt
	select {
	case <-done:
		t.Fatal("standalone console closed before acknowledgement")
	default:
	}
	if _, err := io.WriteString(writer, "\n"); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != 0 {
		t.Fatalf("acknowledgement changed successful exit: %d", code)
	}
}

type consolePromptWriter struct{ prompt chan struct{} }

func (w consolePromptWriter) Write(data []byte) (int, error) {
	if bytes.Contains(data, []byte("按回车键关闭窗口")) {
		w.prompt <- struct{}{}
	}
	return len(data), nil
}
