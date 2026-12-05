package cmd

import (
	"bufio"
	"fmt"
	"io"
)

// A one-shot command can finish successfully before an Explorer-created
// console is readable. Keep that window until acknowledgement, while preserving
// exit codes and noninteractive behavior for terminals, pipes and scripts.
func finishCommand(err error, input io.Reader, output io.Writer, standalone bool) int {
	code := 0
	if err != nil {
		fmt.Fprintln(output, err)
		code = 1
	}
	if standalone {
		fmt.Fprint(output, "\n操作已结束，按回车键关闭窗口……")
		_, _ = bufio.NewReader(input).ReadString('\n')
	}
	return code
}
