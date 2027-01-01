package container

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"google.golang.org/grpc/metadata"

	commoncontainer "github.com/spaulg/solo/internal/pkg/common/domain/container"
	domain2 "github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/container/progress"
)

type ComposeServiceStatus struct {
	Service string `json:"Service"`
	State   string `json:"State"`
}

type DockerInspect struct {
	Name   string `json:"Name"`
	Config struct {
		WorkingDir string `json:"WorkingDir"`
	} `json:"Config"`
}

type DockerOrchestrator struct {
	logger            *slog.Logger
	config            *domain2.Config
	project           domain2.Project
	eventManager      events.Manager
	dockerCommandPath string
	projectDirectory  string
	composeFile       string
}

func NewDockerOrchestrator(
	logger *slog.Logger,
	config *domain2.Config,
	project domain2.Project,
	eventManager events.Manager,
	dockerCommandPath string,
) *DockerOrchestrator {
	return &DockerOrchestrator{
		logger:            logger,
		config:            config,
		project:           project,
		eventManager:      eventManager,
		dockerCommandPath: dockerCommandPath,
		projectDirectory:  project.GetDirectory(),
		composeFile:       project.GetGeneratedComposeFilePath(),
	}
}

// Name returns the name to show for the orchestrator.
func (t *DockerOrchestrator) Name() string {
	return "Docker"
}

func (t *DockerOrchestrator) runComposeCommandWithProgress(arguments ...string) error {
	// nolint:gosec
	composeCmd := exec.Command(t.dockerCommandPath, append([]string{"compose"}, arguments...)...)

	stderr, err := composeCmd.StderrPipe()
	if err != nil {
		return err
	}

	defer stderr.Close()

	if err := composeCmd.Start(); err != nil {
		return err
	}

	// Stream the progress events
	eventStreamReader := progress.NewProgressEventPublisher(
		t.logger,
		t.config,
		t.project,
		t.eventManager,
		t.project.Name(),
		stderr,
		time.Now,
	)

	// Read everything before waiting, because Wait closes the stream
	eventStreamReader.PublishStreamedProgressEvents()

	if err := composeCmd.Wait(); err != nil {
		return err
	}

	return nil
}

// publishFailure publishes the error output of a Docker command that failed.
func (t *DockerOrchestrator) publishFailure(errorOutput string) {
	message := strings.TrimSpace(errorOutput)
	if message == "" {
		return
	}

	t.eventManager.Publish(&progress.OrchestratorFailedEvent{
		OccurredAt: time.Now(),
		Message:    message,
	})
}

func (t *DockerOrchestrator) ComposeUp(serviceNames []string) error {
	arguments := append([]string{
		"--progress", "json",
		"-f", t.composeFile,
		"--project-directory", t.projectDirectory,
		"up", "-d",
	}, serviceNames...)

	return t.runComposeCommandWithProgress(arguments...)
}

func (t *DockerOrchestrator) ComposeStop(serviceNames []string) error {
	arguments := append([]string{
		"--progress", "json",
		"-f", t.composeFile,
		"--project-directory", t.projectDirectory,
		"stop",
	}, serviceNames...)

	return t.runComposeCommandWithProgress(arguments...)
}

func (t *DockerOrchestrator) ComposeDown(serviceNames []string) error {
	arguments := append([]string{
		"--progress", "json",
		"-f", t.composeFile,
		"--project-directory", t.projectDirectory,
		"down", "-v",
	}, serviceNames...)

	return t.runComposeCommandWithProgress(arguments...)
}

func (t *DockerOrchestrator) ComposeForkAndExecute(
	serviceName string,
	index int,
	command string,
	arguments []string,
	workingDirectory string,
) error {
	// Verify service is running
	status, err := t.ServicesStatus([]string{serviceName})
	if err != nil {
		return fmt.Errorf("failed to get service status: %w", err)
	}

	if len(status.RunningServices) != 1 {
		return fmt.Errorf("service %s is not running", serviceName)
	}

	argv := []string{
		t.dockerCommandPath, "compose",
		"-f", t.composeFile,
		"--project-directory", t.projectDirectory,
		"exec",
		"--index", strconv.Itoa(index),
	}

	if workingDirectory != "" {
		argv = append(argv, "--workdir", workingDirectory)
	}

	argv = append(argv, serviceName, command)
	argv = append(argv, arguments...)

	// nolint:gosec
	return syscall.Exec(t.dockerCommandPath, argv, os.Environ())
}

func (t *DockerOrchestrator) ForkAndExecute(
	containerName string,
	command string,
	arguments []string,
	workingDirectory string,
) error {
	argv := []string{
		t.dockerCommandPath,
		"exec", "-it",
	}

	if workingDirectory != "" {
		argv = append(argv, "--workdir", workingDirectory)
	}

	argv = append(argv, containerName, command)
	argv = append(argv, arguments...)

	// nolint:gosec
	return syscall.Exec(t.dockerCommandPath, argv, append(os.Environ(), "DOCKER_CLI_HINTS=false"))
}

func (t *DockerOrchestrator) StartCommand(containerName string, command []string) error {
	// nolint:gosec
	containerCmd := exec.Command(t.dockerCommandPath, append([]string{
		"exec", "-d", containerName,
	}, command...)...)

	var stderrBuf bytes.Buffer
	containerCmd.Stderr = &stderrBuf

	if err := containerCmd.Run(); err != nil {
		t.publishFailure(stderrBuf.String())
		return err
	}

	return nil
}

func (t *DockerOrchestrator) RunCommand(containerName string, command []string) (string, error) {
	// nolint:gosec
	containerCmd := exec.Command(t.dockerCommandPath, append([]string{
		"exec", "-t", containerName,
	}, command...)...)

	var stdoutBuf bytes.Buffer
	var stderrBuf bytes.Buffer

	containerCmd.Stdout = &stdoutBuf
	containerCmd.Stderr = &stderrBuf

	if err := containerCmd.Run(); err != nil {
		// Include stderr in error message for better debugging
		return "", fmt.Errorf("failed to execute command %v in container %s: %w (stderr: %s)",
			command, containerName, err, stderrBuf.String())
	}

	return stdoutBuf.String(), nil
}

func (t *DockerOrchestrator) ServicesStatus(serviceNames []string) (*ServiceStatus, error) {
	arguments := []string{
		"compose",
		"--profile", strings.Join(t.project.Profiles(), ","),
		"-f", t.composeFile,
		"--project-directory", t.projectDirectory,
		"ps",
		"--format", "json",
		"--all",
	}

	if len(serviceNames) > 0 {
		arguments = append(arguments, serviceNames...)
	}

	// nolint:gosec
	composeCmd := exec.Command(t.dockerCommandPath, arguments...)

	var stdoutBuf bytes.Buffer
	var stderrBuf bytes.Buffer
	composeCmd.Stdout = &stdoutBuf
	composeCmd.Stderr = &stderrBuf

	if err := composeCmd.Run(); err != nil {
		t.publishFailure(stderrBuf.String())
		return nil, err
	}

	return t.extractServiceStatus(serviceNames, stdoutBuf)
}

func (t *DockerOrchestrator) GetHostGatewayHostname() string {
	return "host.docker.internal"
}

func (t *DockerOrchestrator) ExportComposeConfiguration(config *domain2.Config, project domain2.Project) ([]byte, error) {
	var err error
	soloEntrypoint := path.Join(project.GetStateDirectoryRoot(), "solo-entrypoint")

	allServicesDataPath := project.GetAllServicesStateDirectory()
	_, err = os.Stat(allServicesDataPath)
	if err != nil {
		if os.IsNotExist(err) {
			if err := os.MkdirAll(allServicesDataPath, 0750); err != nil {
				return nil, fmt.Errorf("failed to create all services data directory: %w", err)
			}
		} else {
			return nil, fmt.Errorf("failed to create all services data directory: %w", err)
		}
	}

	compose := project.GetCompose()
	compose, err = compose.WithProfiles([]string{"*"})
	if err != nil {
		return nil, fmt.Errorf("failed to reload compose with all services: %w", err)
	}

	for index, service := range compose.Services {
		// Replace the entrypoint of each service. if an existing entrypoint has been set, prepend this to command
		if len(service.Entrypoint) > 0 {
			service.Command = append(service.Entrypoint, service.Command...)
		}

		service.Entrypoint = []string{config.Entrypoint.ContainerEntrypointPath, "entrypoint"}

		// Run all containers as root so the entrypoint has the privileges it needs
		// (e.g. returning ownership of bind mounted files to the host user)
		service.User = "0"

		serviceLogPath := project.GetServiceLogDirectory(service.Name)
		_, err := os.Stat(serviceLogPath)
		if err != nil {
			if os.IsNotExist(err) {
				if err := os.MkdirAll(serviceLogPath, 0750); err != nil {
					return nil, fmt.Errorf("failed to create service data directory: %w", err)
				}
			} else {
				return nil, fmt.Errorf("failed to create service data directory: %w", err)
			}
		}

		serviceDataPath := project.GetServiceMountDirectory(service.Name)
		_, err = os.Stat(serviceDataPath)
		if err != nil {
			if os.IsNotExist(err) {
				if err := os.MkdirAll(serviceDataPath, 0750); err != nil {
					return nil, fmt.Errorf("failed to create service data directory: %w", err)
				}
			} else {
				return nil, fmt.Errorf("failed to create service data directory: %w", err)
			}
		}

		// Append volume mounts for the new entrypoint
		service.Volumes = append(service.Volumes, types.ServiceVolumeConfig{
			Type:     "bind",
			Source:   soloEntrypoint,
			Target:   config.Entrypoint.ContainerEntrypointPath,
			ReadOnly: true,
		}, types.ServiceVolumeConfig{
			Type:     "bind",
			Source:   serviceLogPath,
			Target:   "/solo/service/logs",
			ReadOnly: false,
		}, types.ServiceVolumeConfig{
			Type:     "bind",
			Source:   serviceDataPath,
			Target:   "/solo/service/data",
			ReadOnly: true,
		}, types.ServiceVolumeConfig{
			Type:     "bind",
			Source:   allServicesDataPath,
			Target:   "/solo/services_all",
			ReadOnly: true,
		})

		// Pass the host user identity so the entrypoint can return ownership
		// of files written to bind mounts back to the host user
		if service.Environment == nil {
			service.Environment = types.MappingWithEquals{}
		}

		hostUID := strconv.Itoa(os.Getuid())
		hostGID := strconv.Itoa(os.Getgid())
		service.Environment[commoncontainer.HostUIDEnvVar] = &hostUID
		service.Environment[commoncontainer.HostGIDEnvVar] = &hostGID

		service.ExtraHosts = types.HostsList{}
		service.ExtraHosts["host.docker.internal"] = []string{"host-gateway"}

		compose.Services[index] = service
	}

	return compose.MarshalYAML()
}

func (t *DockerOrchestrator) ResolveContainerNameFromMetadata(md metadata.MD) (string, string, error) {
	containerNames := md.Get("hostname")

	if len(containerNames) == 0 {
		return "", "", fmt.Errorf("unable to resolve container name")
	}

	return t.resolveContainerNameFromIDOrName(containerNames[0])
}

func (t *DockerOrchestrator) ResolveImageWorkingDirectory(serviceName string) (string, error) {
	// nolint:gosec
	composeCmd := exec.Command(t.dockerCommandPath,
		"compose",
		"-f", t.composeFile,
		"--project-directory", t.projectDirectory,
		"images",
		"-q",
		serviceName,
	)

	var stdoutBuf bytes.Buffer
	composeCmd.Stdout = &stdoutBuf

	if err := composeCmd.Run(); err != nil {
		return "", fmt.Errorf("failed to lookup image from service %s: %w", serviceName, err)
	}

	imageNameOrID := strings.TrimSpace(stdoutBuf.String())
	inspect, err := t.dockerInspect("image", imageNameOrID)
	if err != nil {
		return "", fmt.Errorf("failed to inspect image %s: %w", imageNameOrID, err)
	}

	workingDirectory := "/"
	if inspect.Config.WorkingDir != "" {
		workingDirectory = inspect.Config.WorkingDir
	}

	return workingDirectory, nil
}

func (t *DockerOrchestrator) ResolveContainerNameFromServiceName(serviceName string, index int) (string, string, error) {
	service := t.project.Services().GetService(serviceName).GetConfig()
	replicas := 1

	if service.Deploy != nil && service.Deploy.Replicas != nil {
		replicas = *service.Deploy.Replicas
	}

	containerName := ""
	if len(service.ContainerName) > 0 && replicas == 1 {
		containerName = service.ContainerName
	} else {
		containerName = fmt.Sprintf("%s-%s-%d", t.project.Name(), serviceName, index)
	}

	return t.resolveContainerNameFromIDOrName(containerName)
}

func (t *DockerOrchestrator) resolveContainerNameFromIDOrName(containerNameOrID string) (string, string, error) {
	inspect, err := t.dockerInspect("container", containerNameOrID)
	if err != nil {
		return "", "", fmt.Errorf("failed to inspect container %s: %w", containerNameOrID, err)
	}

	projectName := t.project.Name()

	fullContainerName := inspect.Name
	fullContainerName = strings.TrimLeft(fullContainerName, "/")
	containerName := strings.TrimPrefix(fullContainerName, projectName+"-")

	return fullContainerName, containerName, nil
}

func (t *DockerOrchestrator) dockerInspect(artifactName string, nameOrID string) (*DockerInspect, error) {
	// nolint:gosec
	composeCmd := exec.Command(t.dockerCommandPath, "inspect",
		"--format", "{{ json . }}",
		"--type", artifactName,
		nameOrID,
	)

	var stdoutBuf bytes.Buffer
	composeCmd.Stdout = &stdoutBuf

	if err := composeCmd.Run(); err != nil {
		t.logger.Error("Failed to run")
		return nil, err
	}

	inspect := DockerInspect{}
	if err := json.Unmarshal(stdoutBuf.Bytes(), &inspect); err != nil {
		t.logger.Error("Failed to unmarshall")
		return nil, err
	}

	return &inspect, nil
}

func (t *DockerOrchestrator) extractServiceStatus(serviceNames []string, outputBuf bytes.Buffer) (*ServiceStatus, error) {
	var runningServiceNames []string
	runningServiceNameMap := make(map[string]bool)

	var stoppedServiceNames []string
	stoppedServiceNameMap := make(map[string]bool)

	var exitedServiceNames []string
	exitedServiceNameMap := make(map[string]bool)

	var absentServiceNames []string
	var notRunningServiceNames []string

	buffer := outputBuf.Bytes()
	reader := bufio.NewReader(bytes.NewReader(buffer))

	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				break
			}

			return nil, err
		}

		serviceStatus := ComposeServiceStatus{}
		if err := json.Unmarshal(line, &serviceStatus); err != nil {
			return nil, err
		}

		// Filter for running/stopped services
		if serviceStatus.State == "running" && !runningServiceNameMap[serviceStatus.Service] {
			runningServiceNameMap[serviceStatus.Service] = true
			runningServiceNames = append(runningServiceNames, serviceStatus.Service)
		} else if serviceStatus.State == "stopped" && !stoppedServiceNameMap[serviceStatus.Service] {
			stoppedServiceNameMap[serviceStatus.Service] = true
			stoppedServiceNames = append(stoppedServiceNames, serviceStatus.Service)
			notRunningServiceNames = append(notRunningServiceNames, serviceStatus.Service)
		} else if serviceStatus.State == "exited" && !exitedServiceNameMap[serviceStatus.Service] {
			exitedServiceNameMap[serviceStatus.Service] = true
			exitedServiceNames = append(exitedServiceNames, serviceStatus.Service)
			notRunningServiceNames = append(notRunningServiceNames, serviceStatus.Service)
		}
	}

	// Add services with no container
	if serviceNames == nil {
		serviceNames = t.project.Services().ServiceNames()
	}

	for _, service := range serviceNames {
		if !runningServiceNameMap[service] && !stoppedServiceNameMap[service] {
			// Service is neither running nor stopped
			absentServiceNames = append(absentServiceNames, service)
			notRunningServiceNames = append(notRunningServiceNames, service)
		}
	}

	return &ServiceStatus{
		RunningServices:    runningServiceNames,
		StoppedServices:    stoppedServiceNames,
		ExitedServices:     exitedServiceNames,
		AbsentServices:     absentServiceNames,
		NotRunningServices: notRunningServiceNames,
	}, nil
}
