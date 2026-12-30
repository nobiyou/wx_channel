package certificate

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestParseWindowsCertLines_IgnoresNonCertOutput(t *testing.T) {
	// 模拟 PowerShell profile 报错或警告文本（不含有效 Thumbprint|Subject 格式）
	noise := "File C:\\Users\\test\\Documents\\WindowsPowerShell\\Microsoft.PowerShell_profile.ps1 cannot be loaded because running scripts is disabled on this system.\n"
	if got := parseWindowsCertLines(noise); len(got) != 0 {
		t.Fatalf("expected 0 certs for non-cert noise, got %+v", got)
	}

	if got := parseWindowsCertLines("not-a-thumbprint|CN=SunnyNet\r\n\r\n   \n"); len(got) != 0 {
		t.Fatalf("expected 0 certs for empty output, got %+v", got)
	}
}

func TestParseWindowsCertLines_ParsesValidRecords(t *testing.T) {
	stdout := "D70CD039051F77C30673B8209FC15EFA650ED52C|CN=SunnyNet, O=SunnyNet\r\n"
	certs := parseWindowsCertLines(stdout)
	if len(certs) != 1 {
		t.Fatalf("expected 1 cert, got %d (%+v)", len(certs), certs)
	}
	if certs[0].Thumbprint != "D70CD039051F77C30673B8209FC15EFA650ED52C" {
		t.Fatalf("unexpected thumbprint: %q", certs[0].Thumbprint)
	}
	if certs[0].Subject.CN != "SunnyNet" {
		t.Fatalf("unexpected CN: %q", certs[0].Subject.CN)
	}
}

func TestRunWindowsPowerShellStdout_NoProfileIgnoresMissingCert(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	stdout, err := runWindowsPowerShellStdout(`Get-ChildItem Cert:\LocalMachine\Root, Cert:\CurrentUser\Root -ErrorAction Stop | Where-Object { $_.Subject -like '*NonExistentSunnyTestCert12345*' } | ForEach-Object { "$($_.Thumbprint)|$($_.Subject)" }`)
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			t.Logf("stderr: %s", e.Stderr)
		}
		t.Fatalf("runWindowsPowerShellStdout failed: %v", err)
	}
	if certs := parseWindowsCertLines(stdout); len(certs) != 0 {
		t.Fatalf("expected 0 certs for nonexistent subject, got %+v", certs)
	}
}

func TestRunWindowsPowerShellStdout_DistinguishesErrorFromEmpty(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	stdout, err := runWindowsPowerShellStdout("throw 'test certificate query failure'")
	if err == nil || len(parseWindowsCertLines(stdout)) != 0 {
		t.Fatalf("expected failed query without certificate, got stdout=%q, err=%v", stdout, err)
	}
}

func TestRunWindowsPowerShellStdout_SeparatesStderr(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	stdout, err := runWindowsPowerShellStdout("[Console]::Error.WriteLine('profile noise'); 'D70CD039051F77C30673B8209FC15EFA650ED52C|CN=SunnyNet'")
	if err != nil || len(parseWindowsCertLines(stdout)) != 1 {
		t.Fatalf("expected one certificate: stdout=%q, err=%v", stdout, err)
	}
	if strings.Contains(stdout, "profile noise") {
		t.Fatalf("stderr mixed into stdout: %q", stdout)
	}
}
