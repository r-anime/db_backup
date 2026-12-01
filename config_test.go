package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func setTestConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DB_BACKUP_CONFIG_DIR", dir)
	return dir
}

func createTestConfig(t *testing.T, name string) {
	t.Helper()
	args := []string{
		"create", name,
		"--docker-container", name + "-db",
		"--db-name", name + "_database",
		"--backup-dir", filepath.Join(string(filepath.Separator), "srv", name),
		"--min-save-size", "4096",
		"--compression-level", "7",
	}
	if err := runConfigCommand(args, &bytes.Buffer{}); err != nil {
		t.Fatalf("create config %q: %v", name, err)
	}
}

func TestCreateConfigPersistsValues(t *testing.T) {
	dir := setTestConfigDir(t)
	var output bytes.Buffer
	err := runConfigCommand([]string{
		"create", "modbot",
		"--docker-container", "modbot-db",
		"--db-name", "r_anime",
		"--backup-dir", "/srv/prod/backup",
		"--min-save-size", "2048",
		"--compression-level", "3",
	}, &output)
	if err != nil {
		t.Fatalf("create config: %v", err)
	}
	if got, want := output.String(), "Created configuration \"modbot\"\n"; got != want {
		t.Fatalf("create output = %q, want %q", got, want)
	}

	got, err := loadBackupConfig("modbot")
	if err != nil {
		t.Fatalf("load saved config: %v", err)
	}
	want := BackupConfig{
		DockerContainer:  "modbot-db",
		DBName:           "r_anime",
		BackupDir:        "/srv/prod/backup",
		MinSaveSizeMiB:   2048,
		CompressionLevel: 3,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("saved config = %#v, want %#v", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "modbot.json")); err != nil {
		t.Errorf("expected profile file to exist: %v", err)
	}
}

func TestConfigListShowsProfilesInNameOrder(t *testing.T) {
	setTestConfigDir(t)
	createTestConfig(t, "zeta")
	createTestConfig(t, "alpha")

	var output bytes.Buffer
	if err := runConfigCommand([]string{"list"}, &output); err != nil {
		t.Fatalf("list configs: %v", err)
	}
	text := output.String()
	alphaIndex := strings.Index(text, "alpha\n")
	zetaIndex := strings.Index(text, "zeta\n")
	if alphaIndex < 0 || zetaIndex < 0 || alphaIndex >= zetaIndex {
		t.Fatalf("list output is missing profiles or is not name-sorted:\n%s", text)
	}
	for _, want := range []string{
		"docker-container: alpha-db",
		"db-name: alpha_database",
		"backup-dir: " + string(filepath.Separator) + "srv" + string(filepath.Separator) + "alpha",
		"min-save-size: 4096 MiB",
		"compression-level: 7",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("list output missing %q:\n%s", want, text)
		}
	}
}

func TestCreateConfigRequiresEveryValue(t *testing.T) {
	dir := setTestConfigDir(t)
	err := runConfigCommand([]string{
		"create", "incomplete",
		"--docker-container", "db",
		"--db-name", "example",
		"--backup-dir", "/srv/backup",
		"--min-save-size", "100",
	}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--compression-level is required") {
		t.Fatalf("create error = %v, want missing compression-level error", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "incomplete.json")); !os.IsNotExist(err) {
		t.Fatalf("incomplete profile should not be saved, stat error = %v", err)
	}
}

func TestCreateConfigRejectsDuplicateName(t *testing.T) {
	setTestConfigDir(t)
	createTestConfig(t, "repeat")

	err := runConfigCommand([]string{
		"create", "repeat",
		"--docker-container", "other-db",
		"--db-name", "other_database",
		"--backup-dir", "/srv/other",
		"--min-save-size", "1",
		"--compression-level", "5",
	}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate create error = %v, want already exists error", err)
	}
}

func TestCreateConfigRejectsUnsafeName(t *testing.T) {
	setTestConfigDir(t)
	err := runConfigCommand([]string{
		"create", "../escape",
		"--docker-container", "db",
		"--db-name", "example",
		"--backup-dir", "/srv/backup",
		"--min-save-size", "1",
		"--compression-level", "5",
	}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid configuration name") {
		t.Fatalf("unsafe name error = %v, want invalid configuration name error", err)
	}
}

func TestRunConfigCommandRejectsInvalidCommands(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no command", nil, "usage:"},
		{"unknown command", []string{"remove"}, "unknown config command"},
		{"list extra argument", []string{"list", "extra"}, "usage:"},
		{"create missing name", []string{"create"}, "usage:"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := runConfigCommand(test.args, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("command error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func TestCreateConfigRejectsInvalidFieldsAndArguments(t *testing.T) {
	setTestConfigDir(t)
	validArgs := []string{
		"create", "invalid",
		"--docker-container", "db",
		"--db-name", "example",
		"--backup-dir", "/srv/backup",
		"--min-save-size", "1",
		"--compression-level", "3",
	}
	tests := []struct {
		name string
		edit func([]string) []string
		want string
	}{
		{"empty container", func(args []string) []string { return replaceFlagValue(args, "--docker-container", "") }, "docker-container is required"},
		{"empty database", func(args []string) []string { return replaceFlagValue(args, "--db-name", " ") }, "db-name is required"},
		{"empty backup directory", func(args []string) []string { return replaceFlagValue(args, "--backup-dir", "") }, "backup-dir is required"},
		{"compression too low", func(args []string) []string { return replaceFlagValue(args, "--compression-level", "0") }, "compression-level must be between"},
		{"compression too high", func(args []string) []string { return replaceFlagValue(args, "--compression-level", "20") }, "compression-level must be between"},
		{"size overflow", func(args []string) []string { return replaceFlagValue(args, "--min-save-size", "8796093022208") }, "min-save-size is too large"},
		{"unknown flag", func(args []string) []string { return append(args, "--unknown") }, "unknown flag"},
		{"extra argument", func(args []string) []string { return append(args, "unexpected") }, "unexpected argument"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			args := test.edit(append([]string(nil), validArgs...))
			err := runConfigCommand(args, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("create error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func replaceFlagValue(args []string, flagName, value string) []string {
	for i, arg := range args {
		if arg == flagName && i+1 < len(args) {
			args[i+1] = value
			return args
		}
	}
	panic("test flag not found: " + flagName)
}

func TestConfigListEmptyDirectory(t *testing.T) {
	setTestConfigDir(t)
	err := runConfigCommand([]string{"list"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no configurations found") {
		t.Fatalf("list error = %v, want no configurations found", err)
	}
}

func TestConfigListMissingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv("DB_BACKUP_CONFIG_DIR", dir)
	err := runConfigCommand([]string{"list"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no configurations found") {
		t.Fatalf("list error = %v, want no configurations found", err)
	}
}

func TestConfigListReportsInvalidProfilesAndSkipsOtherEntries(t *testing.T) {
	dir := setTestConfigDir(t)
	createTestConfig(t, "valid")
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0644); err != nil {
		t.Fatalf("write malformed profile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not a profile"), 0644); err != nil {
		t.Fatalf("write non-profile file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.json"), 0755); err != nil {
		t.Fatalf("create non-file entry: %v", err)
	}

	var output bytes.Buffer
	if err := runConfigCommand([]string{"list"}, &output); err != nil {
		t.Fatalf("list configs: %v", err)
	}
	text := output.String()
	if !strings.Contains(text, "broken: invalid") || !strings.Contains(text, "valid\n") {
		t.Fatalf("list output should report malformed and valid profiles:\n%s", text)
	}
	if strings.Contains(text, "notes") || strings.Contains(text, "folder") {
		t.Fatalf("list output included entries that are not profile files:\n%s", text)
	}
}

type failingWriter struct{}

func TestConfigCommandsReturnOutputErrors(t *testing.T) {
	setTestConfigDir(t)
	args := []string{
		"create", "created",
		"--docker-container", "db",
		"--db-name", "example",
		"--backup-dir", "/srv/backup",
		"--min-save-size", "1",
		"--compression-level", "3",
	}
	if err := runConfigCommand(args, failingWriter{}); err == nil {
		t.Fatal("create should return output writer error")
	}
	if _, err := os.Stat(filepath.Join(configDirectory(), "created.json")); err != nil {
		t.Fatalf("created profile should persist even when output fails: %v", err)
	}
	if err := runConfigCommand([]string{"list"}, failingWriter{}); err == nil {
		t.Fatal("list should return output writer error")
	}
}

func TestCreateConfigFailsWhenConfigDirectoryIsFile(t *testing.T) {
	parent := t.TempDir()
	blocker := filepath.Join(parent, "not-a-directory")
	if err := os.WriteFile(blocker, []byte("file"), 0644); err != nil {
		t.Fatalf("create config directory blocker: %v", err)
	}
	t.Setenv("DB_BACKUP_CONFIG_DIR", blocker)

	err := runConfigCommand([]string{
		"create", "profile",
		"--docker-container", "db",
		"--db-name", "example",
		"--backup-dir", "/srv/backup",
		"--min-save-size", "1",
		"--compression-level", "3",
	}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "create config directory") {
		t.Fatalf("create error = %v, want config directory error", err)
	}
}

func TestConfigListReturnsInvalidProfileWriterError(t *testing.T) {
	dir := setTestConfigDir(t)
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0644); err != nil {
		t.Fatalf("write malformed profile: %v", err)
	}
	err := runConfigCommand([]string{"list"}, failingWriter{})
	if err == nil {
		t.Fatal("list should return output writer error for malformed profile")
	}
}

func TestConfigListHandlesFileAsConfigDirectory(t *testing.T) {
	parent := t.TempDir()
	configDir := filepath.Join(parent, "not-a-directory")
	if err := os.WriteFile(configDir, []byte("file"), 0644); err != nil {
		t.Fatalf("create config directory blocker: %v", err)
	}
	t.Setenv("DB_BACKUP_CONFIG_DIR", configDir)

	err := runConfigCommand([]string{"list"}, &bytes.Buffer{})
	if err == nil ||
		(!strings.Contains(err.Error(), "list configurations") && !strings.Contains(err.Error(), "no configurations found")) {
		t.Fatalf("list error = %v, want a directory-read or no-configurations error", err)
	}
}

func (failingWriter) Write([]byte) (int, error) {
	return 0, os.ErrClosed
}
func TestConfigDirectoryDefaultsToEtc(t *testing.T) {
	t.Setenv("DB_BACKUP_CONFIG_DIR", "")
	if got := configDirectory(); got != "/etc/db_backup" {
		t.Fatalf("config directory = %q, want /etc/db_backup", got)
	}
}

func TestConfigPathRejectsUnsafeNames(t *testing.T) {
	setTestConfigDir(t)
	for _, name := range []string{"", "../escape", "two words", "name.json", "a/b"} {
		if _, err := configPath(name); err == nil {
			t.Errorf("configPath(%q) succeeded, want invalid name error", name)
		}
	}
}

func TestValidateConfigRejectsInvalidValues(t *testing.T) {
	valid := BackupConfig{
		DockerContainer:  "db",
		DBName:           "example",
		BackupDir:        "/srv/backup",
		MinSaveSizeMiB:   1,
		CompressionLevel: 3,
	}
	maxMiB := uint64(^uint64(0)>>1) / (1024 * 1024)
	tests := []struct {
		name string
		edit func(*BackupConfig)
		want string
	}{
		{"empty container", func(c *BackupConfig) { c.DockerContainer = "  " }, "docker-container is required"},
		{"empty database", func(c *BackupConfig) { c.DBName = "" }, "db-name is required"},
		{"empty backup directory", func(c *BackupConfig) { c.BackupDir = " " }, "backup-dir is required"},
		{"compression too low", func(c *BackupConfig) { c.CompressionLevel = 0 }, "compression-level must be between 1 and 19"},
		{"compression too high", func(c *BackupConfig) { c.CompressionLevel = 20 }, "compression-level must be between 1 and 19"},
		{"size overflow", func(c *BackupConfig) { c.MinSaveSizeMiB = maxMiB + 1 }, "min-save-size is too large"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := valid
			test.edit(&config)
			err := validateConfig(config)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("validateConfig error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func TestLoadBackupConfigErrors(t *testing.T) {
	dir := setTestConfigDir(t)
	if _, err := loadBackupConfig("missing"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing profile error = %v, want does not exist", err)
	}

	files := map[string]string{
		"malformed": "{",
		"trailing":  "{\"docker-container\":\"db\",\"db-name\":\"x\",\"backup-dir\":\"/srv\",\"min-save-size\":1,\"compression-level\":3} {}",
		"invalid":   "{}",
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(contents), 0644); err != nil {
			t.Fatalf("write %s fixture: %v", name, err)
		}
		if _, err := loadBackupConfig(name); err == nil {
			t.Errorf("loadBackupConfig(%q) succeeded, want an error", name)
		}
	}
}

func TestLoadBackupConfigHandlesFileAsConfigDirectory(t *testing.T) {
	parent := t.TempDir()
	configDir := filepath.Join(parent, "not-a-directory")
	if err := os.WriteFile(configDir, []byte("file"), 0644); err != nil {
		t.Fatalf("create config directory blocker: %v", err)
	}
	t.Setenv("DB_BACKUP_CONFIG_DIR", configDir)

	_, err := loadBackupConfig("profile")
	if err == nil ||
		(!strings.Contains(err.Error(), "open configuration") && !strings.Contains(err.Error(), "does not exist")) {
		t.Fatalf("load error = %v, want an open or not-found error", err)
	}
}

func TestLoadBackupConfigReturnsReadErrorWhenProfilePathIsDirectory(t *testing.T) {
	configDir := setTestConfigDir(t)
	if err := os.Mkdir(filepath.Join(configDir, "directory.json"), 0755); err != nil {
		t.Fatalf("create profile directory: %v", err)
	}

	_, err := loadBackupConfig("directory")
	if err == nil ||
		(!strings.Contains(err.Error(), "read configuration") && !strings.Contains(err.Error(), "open configuration")) {
		t.Fatalf("load error = %v, want a profile open or read error", err)
	}
}
