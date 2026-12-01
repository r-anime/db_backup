package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/pflag"
)

const defaultConfigDir = "/etc/db_backup"

type BackupConfig struct {
	DockerContainer  string `json:"docker-container"`
	DBName           string `json:"db-name"`
	BackupDir        string `json:"backup-dir"`
	MinSaveSizeMiB   uint64 `json:"min-save-size"`
	CompressionLevel int8   `json:"compression-level"`
}

var configNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

func configDirectory() string {
	if dir := os.Getenv("DB_BACKUP_CONFIG_DIR"); dir != "" {
		return dir
	}
	return defaultConfigDir
}

func configPath(name string) (string, error) {
	if !configNamePattern.MatchString(name) {
		return "", fmt.Errorf("invalid configuration name %q (use letters, numbers, hyphens, or underscores)", name)
	}
	return filepath.Join(configDirectory(), name+".json"), nil
}

func loadBackupConfig(name string) (config BackupConfig, err error) {
	path, err := configPath(name)
	if err != nil {
		return BackupConfig{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return BackupConfig{}, fmt.Errorf("configuration %q does not exist", name)
		}
		return BackupConfig{}, fmt.Errorf("open configuration %q: %w", name, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close configuration %q: %w", name, closeErr))
		}
	}()

	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&config); err != nil {
		return BackupConfig{}, fmt.Errorf("read configuration %q: %w", name, err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return BackupConfig{}, fmt.Errorf("configuration %q contains trailing data", name)
	}
	if err := validateConfig(config); err != nil {
		return BackupConfig{}, fmt.Errorf("configuration %q is invalid: %w", name, err)
	}
	return config, nil
}

func validateConfig(config BackupConfig) error {
	var problems []string
	if strings.TrimSpace(config.DockerContainer) == "" {
		problems = append(problems, "docker-container is required")
	}
	if strings.TrimSpace(config.DBName) == "" {
		problems = append(problems, "db-name is required")
	}
	if strings.TrimSpace(config.BackupDir) == "" {
		problems = append(problems, "backup-dir is required")
	}
	if config.CompressionLevel < 1 || config.CompressionLevel > 19 {
		problems = append(problems, "compression-level must be between 1 and 19")
	}
	if config.MinSaveSizeMiB > uint64(^uint64(0)>>1)/(1024*1024) {
		problems = append(problems, "min-save-size is too large")
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func runConfigCommand(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: db_backup config <create|list>")
	}
	switch args[0] {
	case "create":
		return createConfig(args[1:], stdout)
	case "list":
		if len(args) != 1 {
			return errors.New("usage: db_backup config list")
		}
		return listConfigs(stdout)
	default:
		return fmt.Errorf("unknown config command %q (use create or list)", args[0])
	}
}

func createConfig(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: db_backup config create NAME --docker-container NAME --db-name NAME --backup-dir PATH --min-save-size MIB --compression-level LEVEL")
	}
	name := args[0]
	path, err := configPath(name)
	if err != nil {
		return err
	}

	flags := pflag.NewFlagSet("db_backup config create", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	container := flags.String("docker-container", "", "Docker container name")
	dbName := flags.String("db-name", "", "Database name")
	backupDir := flags.String("backup-dir", "", "Backup directory")
	minSaveSize := flags.Uint64("min-save-size", 0, "Minimum backup size in MiB")
	compressionLevel := flags.Int8("compression-level", 0, "Compression level from 1 to 19")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	changed := map[string]bool{}
	flags.Visit(func(flag *pflag.Flag) { changed[flag.Name] = true })
	for _, field := range []string{"docker-container", "db-name", "backup-dir", "min-save-size", "compression-level"} {
		if !changed[field] {
			return fmt.Errorf("--%s is required when creating a configuration", field)
		}
	}

	config := BackupConfig{
		DockerContainer:  *container,
		DBName:           *dbName,
		BackupDir:        *backupDir,
		MinSaveSizeMiB:   *minSaveSize,
		CompressionLevel: *compressionLevel,
	}
	if err := validateConfig(config); err != nil {
		return err
	}
	if err := os.MkdirAll(configDirectory(), 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("encode configuration: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("configuration %q already exists", name)
		}
		return fmt.Errorf("create configuration %q: %w", name, err)
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		closeErr := file.Close()
		removeErr := os.Remove(path)
		return errors.Join(
			fmt.Errorf("write configuration %q: %w", name, err),
			wrapCleanupError("close configuration", name, closeErr),
			wrapCleanupError("remove incomplete configuration", name, removeErr),
		)
	}
	if err := file.Close(); err != nil {
		removeErr := os.Remove(path)
		return errors.Join(
			fmt.Errorf("close configuration %q: %w", name, err),
			wrapCleanupError("remove incomplete configuration", name, removeErr),
		)
	}
	_, err = fmt.Fprintf(stdout, "Created configuration %q\n", name)
	return err
}

func wrapCleanupError(operation, name string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s %q: %w", operation, name, err)
}

func listConfigs(stdout io.Writer) error {
	entries, err := os.ReadDir(configDirectory())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("no configurations found")
		}
		return fmt.Errorf("list configurations: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		if configNamePattern.MatchString(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return errors.New("no configurations found")
	}
	for _, name := range names {
		config, err := loadBackupConfig(name)
		if err != nil {
			if _, writeErr := fmt.Fprintf(stdout, "%s: invalid (%v)\n", name, err); writeErr != nil {
				return writeErr
			}
			continue
		}
		if _, err := fmt.Fprintf(stdout,
			"%s\n  docker-container: %s\n  db-name: %s\n  backup-dir: %s\n  min-save-size: %d MiB\n  compression-level: %d\n",
			name, config.DockerContainer, config.DBName, config.BackupDir, config.MinSaveSizeMiB, config.CompressionLevel); err != nil {
			return err
		}
	}
	return nil
}
