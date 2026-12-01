package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/pflag"
)

type BackupType = string

var version = "dev"

func ParseArgs() (dockerContainer string, dbName string, backupType BackupType, compressionLevel int8, backupDir string, minSaveSize int64) {
	args := os.Args[1:]
	if len(args) == 0 {
		log.Fatal("a configuration name is required (usage: db_backup <name> [flags])")
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-v") {
		fmt.Println(version)
		os.Exit(0)
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("Usage: db_backup <configuration-name> [flags]")
		fmt.Println("       db_backup config <create|list> ...")
		os.Exit(0)
	}
	if strings.HasPrefix(args[0], "-") {
		log.Fatal("a configuration name is required (usage: db_backup <name> [flags])")
	}

	config, err := loadBackupConfig(args[0])
	if err != nil {
		log.Fatal(err)
	}

	flags := pflag.NewFlagSet("db_backup", pflag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	dockerContainerPtr := flags.StringP("docker-container", "d", config.DockerContainer, "the docker (not compose) container name for the db")
	dbNamePtr := flags.StringP("db-name", "n", config.DBName, "the name of the database")
	backupTypePtr := flags.StringP("backup-type", "t", "manual", "the backup series label (yearly, monthly, weekly, daily, manual)")
	compressionLevelPtr := flags.Int8P("compression-level", "c", config.CompressionLevel, "the compression level (1 - 19)")
	backupDirPtr := flags.StringP("backup-dir", "b", config.BackupDir, "the directory the backups are located in")
	minSaveSizePtr := flags.Uint64P("min-save-size", "m", config.MinSaveSizeMiB, "the minimum file size to consider for saving in MiB")
	versionPtr := flags.BoolP("version", "v", false, "print the version and exit")
	helpPtr := flags.BoolP("help", "h", false, "print usage and exit")

	if err := flags.Parse(args[1:]); err != nil {
		log.Fatal(err)
	}
	if *versionPtr {
		fmt.Println(version)
		os.Exit(0)
	}
	if *helpPtr {
		flags.PrintDefaults()
		os.Exit(0)
	}
	if flags.NArg() != 0 {
		log.Fatal("unexpected positional arguments after configuration name")
	}
	if *minSaveSizePtr > uint64(^uint64(0)>>1)/(1024*1024) {
		log.Fatal("min-save-size is too large")
	}

	resolved := BackupConfig{
		DockerContainer:  *dockerContainerPtr,
		DBName:           *dbNamePtr,
		BackupDir:        *backupDirPtr,
		MinSaveSizeMiB:   *minSaveSizePtr,
		CompressionLevel: *compressionLevelPtr,
	}
	if err := validateConfig(resolved); err != nil {
		log.Fatal(err)
	}
	runValidations(*dockerContainerPtr, *backupTypePtr, *compressionLevelPtr, *backupDirPtr)

	return *dockerContainerPtr, *dbNamePtr, *backupTypePtr, *compressionLevelPtr, *backupDirPtr, int64(*minSaveSizePtr) * 1024 * 1024
}

func runValidations(dockerContainer string, backupType BackupType, compressionLevel int8, backupDir string) {
	var errs []error

	runDockerContainerValidation(&errs, dockerContainer)
	runBackupTypeValidation(&errs, backupType)
	runCompressionLevelValidation(&errs, compressionLevel)
	runBackupDirValidation(&errs, backupDir)

	if len(errs) > 0 {
		log.Println("Invalid flags")
		for _, err := range errs {
			log.Println(err)
		}
		os.Exit(1)
	}
}

func runDockerContainerValidation(errs *[]error, dockerContainer string) {
	cmd := exec.Command("docker", "ps", "-q", "--filter", "name=^"+dockerContainer+"$", "--filter", "status=running")

	out, err := cmd.Output()
	if err != nil {
		*errs = append(*errs, err)
		return
	}

	if strings.TrimSpace(string(out)) == "" {
		*errs = append(*errs, fmt.Errorf("%s is not running", dockerContainer))
	}
}

func runBackupTypeValidation(errs *[]error, backupType BackupType) {
	switch backupType {
	case "yearly", "monthly", "weekly", "daily", "manual":
	default:
		*errs = append(*errs, fmt.Errorf("%s is not a valid backup type (yearly, monthly, weekly, daily, manual)", backupType))
	}
}

func runCompressionLevelValidation(errs *[]error, compressionLevel int8) {
	if compressionLevel < 1 {
		*errs = append(*errs, fmt.Errorf("%d is too low of a compression level (1-19)", compressionLevel))
	} else if compressionLevel > 19 {
		*errs = append(*errs, fmt.Errorf("%d is too high of a compression level (1-19)", compressionLevel))
	}
}

func runBackupDirValidation(errs *[]error, backupDir string) {
	info, err := os.Stat(backupDir)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s is not a valid directory: %w", backupDir, err))
		return
	}

	if !info.IsDir() {
		*errs = append(*errs, fmt.Errorf("%s is not a valid directory", backupDir))
	}

	testFile := filepath.Join(backupDir, ".root_check_tmp")

	// Try to create a file to test permissions for the rename
	f, err := os.Create(testFile)
	if err != nil {
		log.Println("Cannot write to", backupDir, "- are you running as root?")
		os.Exit(1)
	}
	err = f.Close()
	if err != nil {
		log.Println("Cannot close test file:", err)
		os.Exit(1)
	}

	// Try to remove the test file
	err = os.Remove(testFile)
	if err != nil {
		log.Println("Cannot remove test file:", err)
		os.Exit(1)
	}
}
