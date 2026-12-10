package app

import "davish/internal/docker"

// DockerList returns every container, running or not.
func (a *App) DockerList(serverID string) ([]docker.Container, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.docker.List(a.ctx, serverID)
}

// DockerStats samples CPU and memory of running containers; it takes about
// two seconds.
func (a *App) DockerStats(serverID string) ([]docker.Stats, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.docker.Stats(a.ctx, serverID)
}

// DockerInspect returns the detail of one container.
func (a *App) DockerInspect(serverID, name string) (docker.Detail, error) {
	if err := a.lock.Check(); err != nil {
		return docker.Detail{}, err
	}
	return a.docker.Inspect(a.ctx, serverID, name)
}

// DockerLogs returns a container's latest output.
func (a *App) DockerLogs(serverID, name string) (docker.Logs, error) {
	if err := a.lock.Check(); err != nil {
		return docker.Logs{}, err
	}
	return a.docker.Logs(a.ctx, serverID, name)
}

// DockerDiskUse returns Docker's version and data folder and every
// container's volumes and bind mounts, for Monitor's Disks card.
func (a *App) DockerDiskUse(serverID string) (docker.DiskUse, error) {
	if err := a.lock.Check(); err != nil {
		return docker.DiskUse{}, err
	}
	return a.docker.DiskUse(a.ctx, serverID)
}

// DockerStackIcon reads a compose project's folder for its icon or the
// framework its code uses, for the project's card. It only reads files.
func (a *App) DockerStackIcon(serverID, dir string) (docker.StackIcon, error) {
	if err := a.lock.Check(); err != nil {
		return docker.StackIcon{}, err
	}
	return a.docker.StackIcon(a.ctx, serverID, dir)
}

// DockerPlan returns the exact command an action would run, and whether
// the UI must confirm it first.
func (a *App) DockerPlan(serverID, name, action string) (docker.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return docker.Plan{}, err
	}
	return a.docker.PlanAction(a.ctx, serverID, name, action)
}

// DockerAct starts, stops or restarts a container. Stop and restart must
// have been confirmed with the command from DockerPlan.
func (a *App) DockerAct(serverID, name, action string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.docker.Act(a.change(), serverID, name, action)
}

// DockerImages lists the server's images and how many containers use each.
func (a *App) DockerImages(serverID string) ([]docker.Image, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.docker.Images(a.ctx, serverID)
}

// DockerImage reads an image's layers and config.
func (a *App) DockerImage(serverID, ref string) (docker.ImageDetail, error) {
	if err := a.lock.Check(); err != nil {
		return docker.ImageDetail{}, err
	}
	return a.docker.Image(a.ctx, serverID, ref)
}

// DockerPlanImage gives the remove and run commands for an image.
func (a *App) DockerPlanImage(serverID, ref string) (docker.ImagePlan, error) {
	if err := a.lock.Check(); err != nil {
		return docker.ImagePlan{}, err
	}
	return a.docker.PlanImage(a.ctx, serverID, ref)
}

// DockerRemoveImage runs docker rmi after the user confirmed command.
func (a *App) DockerRemoveImage(serverID, ref, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.docker.RemoveImage(a.change(), serverID, ref, command)
}

// DockerVolumes lists the server's volumes with their size and use.
func (a *App) DockerVolumes(serverID string) ([]docker.Volume, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.docker.Volumes(a.ctx, serverID)
}

// DockerPlanVolume gives the command that removes a volume.
func (a *App) DockerPlanVolume(serverID, name string) (docker.VolumePlan, error) {
	if err := a.lock.Check(); err != nil {
		return docker.VolumePlan{}, err
	}
	return a.docker.PlanVolume(a.ctx, serverID, name)
}

// DockerRemoveVolume runs docker volume rm after the user confirmed command.
func (a *App) DockerRemoveVolume(serverID, name, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.docker.RemoveVolume(a.change(), serverID, name, command)
}

// DockerPullCommand is the docker pull line for a terminal.
func (a *App) DockerPullCommand(serverID, ref string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.docker.PullCommand(a.ctx, serverID, ref)
}

// DockerPlanRun builds the docker run line for a new container, for the
// preview; it is typed into a terminal.
func (a *App) DockerPlanRun(serverID string, spec docker.RunSpec) (docker.RunPlan, error) {
	if err := a.lock.Check(); err != nil {
		return docker.RunPlan{}, err
	}
	return a.docker.PlanRun(a.ctx, serverID, spec)
}

// DockerComposeCommand is the docker compose line for an action on a
// project, for a terminal.
func (a *App) DockerComposeCommand(serverID, project, dir, file, action string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.docker.ComposeCommand(a.ctx, serverID, project, dir, file, action)
}

// DockerPlanStack describes writing a template as a new compose.yaml.
func (a *App) DockerPlanStack(dir, template string) (docker.StackPlan, error) {
	return docker.PlanStack(dir, template)
}

// DockerCreateStack runs the confirmed command of DockerPlanStack.
func (a *App) DockerCreateStack(serverID, dir, template, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.docker.CreateStack(a.change(), serverID, dir, template, command)
}

// DockerCreate makes a network or a volume.
func (a *App) DockerCreate(serverID, kind, name string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.docker.CreateObject(a.change(), serverID, kind, name)
}

// DockerRunCommand rebuilds the docker run line of a container.
func (a *App) DockerRunCommand(serverID, name string) (docker.RunPlan, error) {
	if err := a.lock.Check(); err != nil {
		return docker.RunPlan{}, err
	}
	return a.docker.RunCommand(a.ctx, serverID, name)
}

// DockerRuntimes says whether the server has docker, podman or both, and
// which one the Docker app uses there (ADR 0039).
func (a *App) DockerRuntimes(serverID string) (docker.Runtimes, error) {
	if err := a.lock.Check(); err != nil {
		return docker.Runtimes{}, err
	}
	return a.docker.Runtimes(a.ctx, serverID)
}

// DockerUseRuntime makes the Docker app use bin ("docker" or "podman") on
// the server.
func (a *App) DockerUseRuntime(serverID, bin string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.docker.UseRuntime(serverID, bin)
}
