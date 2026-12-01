package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseArgsUsesProfileDefaultsAndPerRunOverrides(t *testing.T) {
	setTestConfigDir(t)
	backupDir := t.TempDir()
	args := []string{
		"create", "profile",
		"--docker-container", "profile-db",
		"--db-name", "profile_database",
		"--backup-dir", backupDir,
		"--min-save-size", "4096",
		"--compression-level", "7",
	}
	if err := runConfigCommand(args, io.Discard); err != nil {
		t.Fatalf("create profile: %v", err)
	}
	installFakeDocker(t, "printf 'container-id\\n'")

	previousArgs := os.Args
	t.Cleanup(func() { os.Args = previousArgs })

	os.Args = []string{"db_backup", "profile"}
	container, dbName, backupType, compressionLevel, dir, minSaveSize := ParseArgs()
	if container != "profile-db" || dbName != "profile_database" || backupType != "manual" ||
		compressionLevel != 7 || dir != backupDir || minSaveSize != 4096*1024*1024 {
		t.Fatalf("profile defaults resolved to (%q, %q, %q, %d, %q, %d)",
			container, dbName, backupType, compressionLevel, dir, minSaveSize)
	}

	os.Args = []string{
		"db_backup", "profile",
		"--db-name", "override_database",
		"--backup-type", "daily",
		"--compression-level", "9",
		"--min-save-size", "2",
	}
	container, dbName, backupType, compressionLevel, dir, minSaveSize = ParseArgs()
	if container != "profile-db" || dbName != "override_database" || backupType != "daily" ||
		compressionLevel != 9 || dir != backupDir || minSaveSize != 2*1024*1024 {
		t.Fatalf("overrides resolved to (%q, %q, %q, %d, %q, %d)",
			container, dbName, backupType, compressionLevel, dir, minSaveSize)
	}
}
func installFakeDocker(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake docker fixture uses a Unix shell script")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "docker")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0755); err != nil {
		t.Fatalf("write fake docker executable: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestRunDockerContainerValidation(t *testing.T) {
	tests := []struct {
		name       string
		script     string
		wantErrors int
		wantText   string
	}{
		{"running container", "printf 'container-id\\n'", 0, ""},
		{"not running", "exit 0", 1, "is not running"},
		{"docker command error", "exit 7", 1, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			installFakeDocker(t, test.script)
			var errs []error
			runDockerContainerValidation(&errs, "modbot-db")
			if len(errs) != test.wantErrors {
				t.Fatalf("validation returned %d errors, want %d: %v", len(errs), test.wantErrors, errs)
			}
			if test.wantText != "" && !strings.Contains(errs[0].Error(), test.wantText) {
				t.Errorf("validation error = %q, want it to contain %q", errs[0], test.wantText)
			}
		})
	}
}

func TestDockerCommandCanBeFoundOnPath(t *testing.T) {
	installFakeDocker(t, "exit 0")
	path, err := exec.LookPath("docker")
	if err != nil {
		t.Fatalf("find fake docker command: %v", err)
	}
	if filepath.Dir(path) == "" {
		t.Fatalf("fake docker path is not absolute: %q", path)
	}
}

func TestRunBackupTypeValidation(t *testing.T) {
	for _, backupType := range []string{"yearly", "monthly", "weekly", "daily", "manual"} {
		var errs []error
		runBackupTypeValidation(&errs, backupType)
		if len(errs) != 0 {
			t.Errorf("valid backup type %q returned errors: %v", backupType, errs)
		}
	}
	var errs []error
	runBackupTypeValidation(&errs, "hourly")
	if len(errs) != 1 {
		t.Fatalf("invalid backup type returned %d errors, want 1", len(errs))
	}
}

func TestRunCompressionLevelValidation(t *testing.T) {
	for _, level := range []int8{1, 3, 19} {
		var errs []error
		runCompressionLevelValidation(&errs, level)
		if len(errs) != 0 {
			t.Errorf("valid compression level %d returned errors: %v", level, errs)
		}
	}
	for _, level := range []int8{0, 20} {
		var errs []error
		runCompressionLevelValidation(&errs, level)
		if len(errs) != 1 {
			t.Errorf("invalid compression level %d returned %d errors, want 1", level, len(errs))
		}
	}
}

func TestRunBackupDirValidation(t *testing.T) {
	var errs []error
	runBackupDirValidation(&errs, t.TempDir())
	if len(errs) != 0 {
		t.Fatalf("valid backup directory returned errors: %v", errs)
	}

	var missingErrs []error
	runBackupDirValidation(&missingErrs, filepath.Join(t.TempDir(), "missing"))
	if len(missingErrs) != 1 {
		t.Fatalf("missing backup directory returned %d errors, want 1", len(missingErrs))
	}
}
