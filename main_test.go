package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeBackupFixture(t *testing.T, dir, name string, size int) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), size), 0644); err != nil {
		t.Fatalf("write backup fixture %q: %v", path, err)
	}
	return path
}

func TestFindBackupsClassifiesByAgeAndMinimumSize(t *testing.T) {
	dir := t.TempDir()
	newest := writeBackupFixture(t, dir, "z-new.manual.backup", 20)
	middle := writeBackupFixture(t, dir, "m-middle.manual.backup", 20)
	small := writeBackupFixture(t, dir, "a-small.manual.backup", 4)
	writeBackupFixture(t, dir, "y-newer.daily.backup", 20)

	softDelete, hardDelete := findBackups(dir, 10, "manual")
	if want := []string{newest}; !reflect.DeepEqual(softDelete, want) {
		t.Errorf("soft delete files = %v, want %v", softDelete, want)
	}
	if want := []string{middle, small}; !reflect.DeepEqual(hardDelete, want) {
		t.Errorf("hard delete files = %v, want %v", hardDelete, want)
	}
}

func TestFindBackupsWithNoMatchingFiles(t *testing.T) {
	softDelete, hardDelete := findBackups(t.TempDir(), 10, "manual")
	if len(softDelete) != 0 || len(hardDelete) != 0 {
		t.Fatalf("findBackups returned (%v, %v), want empty slices", softDelete, hardDelete)
	}
}

func TestFindBackupsIgnoresInvalidGlobPattern(t *testing.T) {
	softDelete, hardDelete := findBackups(filepath.Join(t.TempDir(), "["), 10, "manual")
	if len(softDelete) != 0 || len(hardDelete) != 0 {
		t.Fatalf("findBackups returned (%v, %v) for invalid pattern, want empty slices", softDelete, hardDelete)
	}
}

func TestSoftDeleteAndRestoreFiles(t *testing.T) {
	dir := t.TempDir()
	original := writeBackupFixture(t, dir, "backup.manual.backup", 12)

	softDeleted := softDeleteFiles([]string{original})
	if len(softDeleted) != 1 {
		t.Fatalf("soft delete returned %d files, want 1", len(softDeleted))
	}
	deletedPath := filepath.Join(dir, "backup.manual.delete.backup")
	if softDeleted[0] != deletedPath {
		t.Fatalf("soft-deleted path = %q, want %q", softDeleted[0], deletedPath)
	}
	if _, err := os.Stat(original); !os.IsNotExist(err) {
		t.Fatalf("original file should be renamed, stat error = %v", err)
	}
	if _, err := os.Stat(deletedPath); err != nil {
		t.Fatalf("soft-deleted file should exist: %v", err)
	}

	restored := unSoftDeleteFiles(softDeleted)
	if len(restored) != 1 || restored[0] != original {
		t.Fatalf("restored paths = %v, want [%s]", restored, original)
	}
	if _, err := os.Stat(original); err != nil {
		t.Fatalf("restored file should exist: %v", err)
	}
	if _, err := os.Stat(deletedPath); !os.IsNotExist(err) {
		t.Fatalf("soft-deleted file should be renamed away, stat error = %v", err)
	}
}

func TestDeleteFilesRemovesFiles(t *testing.T) {
	path := writeBackupFixture(t, t.TempDir(), "backup.manual.backup", 12)
	deleteFiles([]string{path})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("deleted backup still exists, stat error = %v", err)
	}
}

func TestRunBackupBuildsDockerCommand(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	installFakeDocker(t, "printf '%s\\n' \"$@\" > \"$DOCKER_ARGS_FILE\"")
	t.Setenv("DOCKER_ARGS_FILE", argsFile)

	if _, err := runBackup("modbot-db", "r_anime", "dump.backup", 3); err != nil {
		t.Fatalf("runBackup returned error: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read captured docker arguments: %v", err)
	}
	want := strings.Join([]string{
		"exec",
		"modbot-db",
		"pg_dump",
		"-U",
		"r_anime",
		"--compress=zstd:level=3,long=1",
		"-Fc",
		"-f",
		"/mnt/backup/dump.backup",
		"r_anime",
	}, "\n") + "\n"
	if got := string(data); got != want {
		t.Errorf("docker arguments = %q, want %q", got, want)
	}
}

func TestRunBackupReturnsDockerError(t *testing.T) {
	installFakeDocker(t, "exit 7")
	if _, err := runBackup("modbot-db", "r_anime", "dump.backup", 3); err == nil {
		t.Fatal("runBackup succeeded, want docker command error")
	}
}
