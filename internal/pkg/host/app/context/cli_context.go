package context

import (
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
	"github.com/spf13/cobra"

	logging2 "github.com/spaulg/solo/internal/pkg/common/infra/logging"
	"github.com/spaulg/solo/internal/pkg/host/app/project"
	domain2 "github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/infra/config"
)

const lockFileName = "locking_file"
const executionNameFormat = "2006-01-02T15-04-05.999999999Z"

type CliContext struct {
	configReader ConfigReader

	Project        domain2.Project
	ProjectLoadErr error

	Config        *domain2.Config
	ConfigLoadErr error

	Logger *slog.Logger

	lockFile *flock.Flock

	CommandPath string
	CommandArgs []string

	TriggerDateTime time.Time
}

func LoadCliContext() (*CliContext, error) {
	loadedConfigReader, configLoadErr := config.NewConfigReader()

	context := &CliContext{
		configReader:    loadedConfigReader,
		ConfigLoadErr:   configLoadErr,
		Logger:          slog.New(logging2.NewBlackHoleHandler()),
		TriggerDateTime: time.Now(),
	}

	if configLoadErr == nil {
		context.Config = context.configReader.GetConfig()

		loadedProject, projectLoadErr := project.FindProject("./", context.Config, []string{})
		if projectLoadErr == nil {
			context.ConfigLoadErr = context.configReader.AddConfigPath(loadedProject.GetDirectory())
			context.Config = context.configReader.GetConfig()
		}

		context.Project = loadedProject
		context.ProjectLoadErr = projectLoadErr

		// If logging is enabled override the default logger
		if context.Config.Logging.Enabled && context.ProjectLoadErr == nil {
			stateDirectory := path.Join(context.Project.GetStateDirectoryRoot(), "cli", "logs")
			if err := os.MkdirAll(stateDirectory, 0755); err != nil {
				return nil, fmt.Errorf("failed to create log directory: %v", err)
			}

			logFileName := path.Join(stateDirectory, time.Now().Format("2006-01-02.log"))

			builder := logging2.NewLogHandlerBuilder()
			handler, err := builder.
				WithLogFilePath(logFileName).
				WithLogLevel(context.Config.Logging.Level).
				WithLogHandlerName(context.Config.Logging.Handler).
				Build()

			if err != nil {
				return nil, err
			}

			context.Logger = slog.New(handler)
		}
	}

	return context, nil
}

func (t *CliContext) ProtectWithLock(impl func(*cobra.Command, []string) error) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if err := t.TryLock(); err != nil {
			return err
		}

		return impl(cmd, args)
	}
}

func (t *CliContext) TryLock() error {
	// Create the lock file if it does not already exist
	lockFileName := t.Project.ResolveStateDirectory(lockFileName)

	if err := os.MkdirAll(filepath.Dir(lockFileName), 0700); err != nil {
		return err
	}

	lockFile, err := os.OpenFile(lockFileName, os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}

	_ = lockFile.Close()

	// Lock the locking file with an optimistic exclusive write lock
	t.lockFile = flock.New(lockFileName)
	locked, err := t.lockFile.TryLock()
	if err != nil {
		return err
	}

	if !locked {
		return fmt.Errorf("could not acquire lock")
	}

	return nil
}

// Unlock releases the lock taken by TryLock, so that other commands can run on
// the project before this one exits. It does nothing if there is no lock.
func (t *CliContext) Unlock() error {
	if t.lockFile == nil {
		return nil
	}

	if err := t.lockFile.Unlock(); err != nil {
		return fmt.Errorf("failed to release lock: %w", err)
	}

	return nil
}

// ExecutionName identifies this run of the command. It is the name of the
// directory its audit logs are recorded in.
func (t *CliContext) ExecutionName() string {
	return t.TriggerDateTime.Format(executionNameFormat)
}
