package certificate

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
)

type Subject struct {
	CN string
	OU string
	O  string
	L  string
	S  string
	C  string
}
type Certificate struct {
	Thumbprint string
	Subject    Subject
}

const windowsCertCmdTimeout = 20 * time.Second

func parseWindowsCertLines(stdout string) []Certificate {
	var certificates []Certificate
	for _, rawLine := range strings.Split(stdout, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		if len(parts) != 2 {
			continue
		}
		thumbprint := strings.TrimSpace(parts[0])
		subjectStr := strings.TrimSpace(parts[1])
		if len(thumbprint) != 40 || strings.IndexFunc(thumbprint, func(r rune) bool { return !strings.ContainsRune("0123456789ABCDEFabcdef", r) }) >= 0 || subjectStr == "" {
			continue
		}
		cn := extractCNFromSubject(subjectStr)
		if cn == "" {
			cn = subjectStr
		}
		certificates = append(certificates, Certificate{
			Thumbprint: thumbprint,
			Subject: Subject{
				CN: cn,
				O:  cn,
			},
		})
	}
	return certificates
}

func extractCNFromSubject(subject string) string {
	for _, part := range strings.Split(subject, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(strings.ToUpper(part), "CN=") {
			return strings.TrimSpace(part[3:])
		}
	}
	return ""
}

func runWindowsPowerShellStdout(script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), windowsCertCmdTimeout)
	defer cancel()
	wrapped := "$ProgressPreference = 'SilentlyContinue'; $ErrorActionPreference = 'Stop'; try { Import-Module (Join-Path $PSHOME 'Modules\\Microsoft.PowerShell.Security\\Microsoft.PowerShell.Security.psd1') -ErrorAction Stop; " + script + "; exit 0 } catch { [Console]::Error.WriteLine($_.Exception.Message); exit 1 }"
	encoded := utf16.Encode([]rune(wrapped))
	buf := make([]byte, len(encoded)*2)
	for i, ch := range encoded {
		binary.LittleEndian.PutUint16(buf[i*2:], ch)
	}
	// Windows PowerShell parses its native command-line quoting differently
	// from Go's default Windows quoting. Pass UTF-16LE to keep scripts intact.
	ps := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(buf))
	output, err := ps.Output()
	return string(output), err
}

func fetchCertificatesInWindows() ([]Certificate, error) {
	script := `Get-ChildItem Cert:\LocalMachine\Root, Cert:\CurrentUser\Root -ErrorAction Stop | Where-Object { $_.Subject -like '*SunnyNet*' -or $_.Subject -like '*Sunny*' } | ForEach-Object { "$($_.Thumbprint)|$($_.Subject)" }`
	stdout, err := runWindowsPowerShellStdout(script)
	if err != nil {
		return nil, err
	}
	return parseWindowsCertLines(stdout), nil
}

// CheckMisplacedCACertificate 检查证书是否被误装到中间证书颁发机构 (CA) 存储中
func CheckMisplacedCACertificate(certName string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	script := fmt.Sprintf(`Get-ChildItem Cert:\CurrentUser\CA, Cert:\LocalMachine\CA -ErrorAction Stop | Where-Object { $_.Subject -like '*%s*' } | ForEach-Object { "$($_.Thumbprint)|$($_.Subject)" }`, certName)
	stdout, err := runWindowsPowerShellStdout(script)
	if err != nil {
		return false
	}
	return len(parseWindowsCertLines(stdout)) > 0
}
func fetchCertificatesInMacOS() ([]Certificate, error) {
	cmd := exec.Command("security", "find-certificate", "-a")
	output, err2 := cmd.Output()
	if err2 != nil {
		return nil, errors.New(fmt.Sprintf("获取证书时发生错误，%v\n", err2.Error()))
	}
	var certificates []Certificate
	lines := strings.Split(string(output), "\n")
	for i := 0; i < len(lines)-1; i += 13 {
		if lines[i] == "" {
			continue
		}
		// if i > len(lines)-1 {
		// 	continue
		// }
		cenc := lines[i+5]
		ctyp := lines[i+6]
		hpky := lines[i+7]
		labl := lines[i+9]
		subj := lines[i+12]
		re := regexp.MustCompile(`="([^"]{1,})"`)
		// 找到匹配的字符串
		matches := re.FindStringSubmatch(labl)
		if len(matches) < 1 {
			continue
		}
		label := matches[1]
		certificates = append(certificates, Certificate{
			Thumbprint: "",
			Subject: Subject{
				CN: label,
				OU: cenc,
				O:  ctyp,
				L:  hpky,
				S:  subj,
				C:  cenc,
			},
		})
	}
	return certificates, nil
}

func fetchCertificates() ([]Certificate, error) {
	os_env := runtime.GOOS
	switch os_env {
	case "linux":
		fmt.Println("Running on Linux")
	case "darwin":
		return fetchCertificatesInMacOS()
	case "windows":
		return fetchCertificatesInWindows()
	default:
		fmt.Printf("Running on %s\n", os_env)
	}
	return nil, errors.New(fmt.Sprintf("unknown OS\n"))

}
func CheckCertificate(cert_name string) (bool, error) {
	certificates, err := fetchCertificates()
	if err != nil {
		return false, err
	}

	for _, cert := range certificates {
		// 精确匹配
		if cert.Subject.CN == cert_name {
			return true, nil
		}
		// 模糊匹配（包含关键字）
		if strings.Contains(cert.Subject.CN, cert_name) || strings.Contains(cert_name, cert.Subject.CN) {
			return true, nil
		}
		// 检查组织名称
		if cert.Subject.O == cert_name || strings.Contains(cert.Subject.O, cert_name) {
			return true, nil
		}
	}
	return false, nil
}
func removeCertificateInWindows(cert_name string) error {
	// 首先尝试从当前用户存储删除
	ctx1, cancel1 := context.WithTimeout(context.Background(), windowsCertCmdTimeout)
	defer cancel1()
	cmd := fmt.Sprintf("Get-ChildItem Cert:\\CurrentUser\\Root -ErrorAction SilentlyContinue | Where-Object {$_.Subject -like '*%s*'} | Remove-Item", cert_name)
	ps := exec.CommandContext(ctx1, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", cmd)
	_, err := ps.CombinedOutput()
	if err == nil {
		return nil // 成功从当前用户存储删除
	}

	// 如果当前用户存储删除失败，尝试从系统级存储删除
	ctx2, cancel2 := context.WithTimeout(context.Background(), windowsCertCmdTimeout)
	defer cancel2()
	cmd = fmt.Sprintf("Get-ChildItem Cert:\\LocalMachine\\Root -ErrorAction SilentlyContinue | Where-Object {$_.Subject -like '*%s*'} | Remove-Item", cert_name)
	ps = exec.CommandContext(ctx2, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", cmd)
	output, err := ps.CombinedOutput()
	if err != nil {
		return errors.New(fmt.Sprintf("删除证书时发生错误，%v\n", string(output)))
	}
	return nil
}

func removeCertificateInMacOS(cert_name string) error {
	cmd := fmt.Sprintf("security delete-certificate -c '%s' /Library/Keychains/System.keychain", cert_name)
	ps := exec.Command("bash", "-c", cmd)
	output, err := ps.CombinedOutput()
	if err != nil {
		return errors.New(fmt.Sprintf("删除证书时发生错误，%v\n", output))
	}
	return nil
}

func RemoveCertificate(cert_name string) error {
	os_env := runtime.GOOS
	switch os_env {
	case "linux":
		return errors.New("Linux 系统暂不支持证书卸载功能")
	case "darwin":
		return removeCertificateInMacOS(cert_name)
	case "windows":
		return removeCertificateInWindows(cert_name)
	default:
		return errors.New(fmt.Sprintf("不支持的操作系统: %s\n", os_env))
	}
}
func installCertificateInWindows(cert_data []byte) error {
	cert_file, err := os.CreateTemp("", "SunnyRoot-*.cer")
	if err != nil {
		return fmt.Errorf("没有创建证书的权限，%w", err)
	}
	defer os.Remove(cert_file.Name())
	if _, err := cert_file.Write(cert_data); err != nil {
		return fmt.Errorf("写入证书失败，%w", err)
	}
	if err := cert_file.Close(); err != nil {
		return fmt.Errorf("生成证书失败，%w", err)
	}

	// 1. 优先使用 certutil 静默安装到 LocalMachine\Root（管理员权限下无安全警告弹窗）
	ctx1, cancel1 := context.WithTimeout(context.Background(), windowsCertCmdTimeout)
	defer cancel1()
	out1, err1 := exec.CommandContext(ctx1, "certutil", "-addstore", "-f", "Root", cert_file.Name()).CombinedOutput()
	if err1 == nil {
		return nil
	}

	// 2. 非管理员权限时尝试安装到 CurrentUser\Root（若系统允许交互确认）
	ctx2, cancel2 := context.WithTimeout(context.Background(), windowsCertCmdTimeout)
	defer cancel2()
	out2, err2 := exec.CommandContext(ctx2, "certutil", "-user", "-addstore", "-f", "Root", cert_file.Name()).CombinedOutput()
	if err2 == nil {
		return nil
	}

	return fmt.Errorf(
		"证书安装失败！\n\nLocalMachine\\Root 错误：%v (%s)\nCurrentUser\\Root 错误：%v (%s)\n\n解决方案：\n1. 请右键「以管理员身份运行」本程序以自动静默安装证书\n2. 或手动安装证书：\n   - 双击证书文件并选择「安装证书」\n   - 选择「本地计算机」→「将所有的证书都放入下列存储」→「受信任的根证书颁发机构」（切勿使用默认自动选择）",
		err1, strings.TrimSpace(string(out1)),
		err2, strings.TrimSpace(string(out2)),
	)
}
func installCertificateInMacOS(cert_data []byte) error {
	cert_file, err := os.CreateTemp("", "SunnyRoot.cer")
	if err != nil {
		return errors.New(fmt.Sprintf("没有创建证书的权限，%v\n", err.Error()))
	}
	defer os.Remove(cert_file.Name())
	if _, err := cert_file.Write(cert_data); err != nil {
		return errors.New(fmt.Sprintf("获取证书失败，%v\n", err.Error()))
	}
	if err := cert_file.Close(); err != nil {
		return errors.New(fmt.Sprintf("生成证书失败，%v\n", err.Error()))
	}
	cmd := fmt.Sprintf("security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain '%s'", cert_file.Name())
	ps := exec.Command("bash", "-c", cmd)
	output, err2 := ps.CombinedOutput()
	if err2 != nil {
		return errors.New(fmt.Sprintf("安装证书时发生错误，%v\n", output))
	}
	return nil
}

func InstallCertificate(cert_data []byte) error {
	os_env := runtime.GOOS
	switch os_env {
	case "linux":
		fmt.Println("Running on Linux")
	case "darwin":
		return installCertificateInMacOS(cert_data)
	case "windows":
		return installCertificateInWindows(cert_data)
	default:
		fmt.Printf("Running on %s\n", os_env)
	}
	return errors.New(fmt.Sprintf("unknown OS\n"))
}
