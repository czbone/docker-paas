package validate

import (
	"net/url"
	"path"
	"strings"
	"unicode"
)

// DestinationInput is a backup destination draft.
type DestinationInput struct {
	Endpoint       string `json:"endpoint"`
	Bucket         string `json:"bucket"`
	Prefix         string `json:"prefix"`
	Region         string `json:"region"`
	AccessKey      string `json:"access_key"`
	SecretKey      string `json:"secret_key"`
	ResticPassword string `json:"restic_password"`
}

// BackupSettingsInput is one application's backup settings.
type BackupSettingsInput struct {
	Directories      []string `json:"directories"`
	DirectoryMode    string   `json:"directory_mode"`
	DatabaseEnabled  bool     `json:"database_enabled"`
	DatabaseService  string   `json:"database_service"`
	DatabaseKind     string   `json:"database_kind"`
	DatabaseMode     string   `json:"database_mode"`
	DatabaseDataPath string   `json:"database_data_path"`
	CustomExecutable string   `json:"custom_executable"`
	CustomArgs       []string `json:"custom_args"`
	CustomOutput     string   `json:"custom_output"`
	CustomTimeoutSec *int     `json:"custom_timeout_sec"`
	StopScope        string   `json:"stop_scope"`
}

// RestoreInput is a manual restore request.
type RestoreInput struct {
	SnapshotID string   `json:"snapshot_id"`
	Units      []string `json:"units"`
	Confirm    bool     `json:"confirm"`
}

// NormalizeDestination checks an S3-compatible destination.
func NormalizeDestination(in DestinationInput, requireSecrets bool) (DestinationInput, error) {
	in.Endpoint = strings.TrimSpace(in.Endpoint)
	in.Bucket = strings.TrimSpace(in.Bucket)
	in.Prefix = strings.Trim(strings.TrimSpace(in.Prefix), "/")
	in.Region = strings.TrimSpace(in.Region)
	in.AccessKey = strings.TrimSpace(in.AccessKey)
	in.SecretKey = strings.TrimSpace(in.SecretKey)
	in.ResticPassword = strings.TrimSpace(in.ResticPassword)
	if in.Region == "" {
		in.Region = "us-east-1"
	}
	parsed, err := url.Parse(in.Endpoint)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return DestinationInput{}, coded("invalid", "保存先のエンドポイントを確認してください")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return DestinationInput{}, coded("invalid", "保存先のエンドポイントを確認してください")
	}
	in.Endpoint = parsed.Scheme + "://" + parsed.Host
	if !validBucket(in.Bucket) {
		return DestinationInput{}, coded("invalid", "バケット名を確認してください")
	}
	if in.Prefix != "" && !validPrefix(in.Prefix) {
		return DestinationInput{}, coded("invalid", "プレフィックスを確認してください")
	}
	if !validRegion(in.Region) {
		return DestinationInput{}, coded("invalid", "リージョンを確認してください")
	}
	if requireSecrets && (in.AccessKey == "" || in.SecretKey == "" || in.ResticPassword == "") {
		return DestinationInput{}, coded("invalid", "保存先の認証情報を確認してください")
	}
	return in, nil
}

// NormalizeBackupSettings checks application backup settings.
func NormalizeBackupSettings(in BackupSettingsInput, runtime string) (BackupSettingsInput, error) {
	in.DirectoryMode = strings.TrimSpace(in.DirectoryMode)
	in.DatabaseService = strings.TrimSpace(in.DatabaseService)
	in.DatabaseKind = strings.TrimSpace(in.DatabaseKind)
	in.DatabaseMode = strings.TrimSpace(in.DatabaseMode)
	in.DatabaseDataPath = strings.TrimSpace(in.DatabaseDataPath)
	in.CustomExecutable = strings.TrimSpace(in.CustomExecutable)
	in.CustomOutput = strings.TrimSpace(in.CustomOutput)
	in.StopScope = strings.TrimSpace(in.StopScope)
	if in.DirectoryMode == "" {
		in.DirectoryMode = "hot"
	}
	if in.DatabaseMode == "" {
		in.DatabaseMode = "hot"
	}
	if in.StopScope == "" {
		in.StopScope = "application"
	}
	if in.DirectoryMode != "hot" && in.DirectoryMode != "cold" {
		return BackupSettingsInput{}, coded("invalid", "ディレクトリのバックアップ方式を確認してください")
	}
	if in.DatabaseMode != "hot" && in.DatabaseMode != "cold" {
		return BackupSettingsInput{}, coded("invalid", "Database のバックアップ方式を確認してください")
	}
	if in.StopScope != "application" && in.StopScope != "service" {
		return BackupSettingsInput{}, coded("invalid", "停止範囲を確認してください")
	}
	dirs := make([]string, 0, len(in.Directories))
	seen := map[string]bool{}
	for _, raw := range in.Directories {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if !ValidMountPath(item) {
			return BackupSettingsInput{}, coded("invalid", "ディレクトリはコンテナ内の絶対パスで指定してください")
		}
		if seen[item] {
			continue
		}
		seen[item] = true
		dirs = append(dirs, item)
	}
	in.Directories = dirs
	if in.DatabaseEnabled {
		switch in.DatabaseKind {
		case "postgres", "mysql", "mariadb", "custom":
		default:
			return BackupSettingsInput{}, coded("invalid", "Database の種別を確認してください")
		}
		if runtime == "compose" {
			if !ValidServiceName(in.DatabaseService) {
				return BackupSettingsInput{}, coded("invalid", "Database のサービス名を確認してください")
			}
		} else {
			in.DatabaseService = ""
		}
		if in.DatabaseMode == "cold" {
			if !ValidMountPath(in.DatabaseDataPath) {
				return BackupSettingsInput{}, coded("invalid", "Database のデータディレクトリを確認してください")
			}
			in.CustomExecutable = ""
			in.CustomArgs = nil
			in.CustomOutput = ""
			in.CustomTimeoutSec = nil
		}
		if in.DatabaseKind == "custom" && in.DatabaseMode == "hot" {
			if err := validateCustomCommand(in); err != nil {
				return BackupSettingsInput{}, err
			}
		} else if in.DatabaseKind != "custom" {
			in.CustomExecutable = ""
			in.CustomArgs = nil
			in.CustomOutput = ""
			in.CustomTimeoutSec = nil
		}
	} else {
		in.DatabaseService = ""
		in.DatabaseKind = ""
		in.DatabaseDataPath = ""
		in.CustomExecutable = ""
		in.CustomArgs = nil
		in.CustomOutput = ""
		in.CustomTimeoutSec = nil
	}
	return in, nil
}

func validateCustomCommand(in BackupSettingsInput) error {
	if in.CustomExecutable == "" || strings.ContainsAny(in.CustomExecutable, " \t\n|&;<>$`\\\"'") {
		return coded("invalid", "カスタムコマンドの実行ファイルを確認してください")
	}
	if strings.Contains(in.CustomExecutable, "/") || strings.Contains(in.CustomExecutable, "\\") {
		if !strings.HasPrefix(in.CustomExecutable, "/") || strings.Contains(in.CustomExecutable, "..") {
			return coded("invalid", "カスタムコマンドの実行ファイルを確認してください")
		}
	}
	if strings.Contains(in.CustomExecutable, "docker.sock") {
		return coded("invalid", "カスタムコマンドの実行ファイルを確認してください")
	}
	for _, arg := range in.CustomArgs {
		if strings.ContainsAny(arg, "\n\r") || strings.Contains(arg, "docker.sock") {
			return coded("invalid", "カスタムコマンドの引数を確認してください")
		}
		if strings.Contains(arg, "&&") || strings.Contains(arg, "||") || strings.Contains(arg, ";") || strings.Contains(arg, "|") {
			return coded("invalid", "カスタムコマンドの引数を確認してください")
		}
		if strings.Contains(arg, ">") || strings.Contains(arg, "<") {
			return coded("invalid", "カスタムコマンドの引数を確認してください")
		}
	}
	if in.CustomOutput != "" && !ValidMountPath(in.CustomOutput) && !strings.HasPrefix(in.CustomOutput, "/tmp/") {
		return coded("invalid", "カスタムコマンドの出力先を確認してください")
	}
	if in.CustomTimeoutSec != nil && (*in.CustomTimeoutSec < 1 || *in.CustomTimeoutSec > 3600) {
		return coded("invalid", "カスタムコマンドのタイムアウトを確認してください")
	}
	return nil
}

func validBucket(name string) bool {
	if len(name) < 3 || len(name) > 63 {
		return false
	}
	for i, r := range name {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			if (i == 0 || i == len(name)-1) && (r == '.' || r == '-') {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func validPrefix(prefix string) bool {
	if len(prefix) > 200 || strings.Contains(prefix, "..") || strings.Contains(prefix, "\\") {
		return false
	}
	clean := path.Clean("/" + prefix)
	return strings.TrimPrefix(clean, "/") == prefix
}

func validRegion(region string) bool {
	if region == "" || len(region) > 64 {
		return false
	}
	for _, r := range region {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			continue
		}
		return false
	}
	return true
}
