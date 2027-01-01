# Docker progress

Status: Approved <!-- Draft | Approved | Implemented -->

## Prompt

Add docker status/progress output to solo's start, stop, restart, destroy, rebuild and wflogs subcommands as lifecycle events

Added later: Add the clean subcommand to the scope

Added later: Remove healthcheck handling from the scope

Added later: Add the failed state to the spec

## Problem

Users of Solo cannot see what Docker is doing while a lifecycle command runs, or find out afterwards. The live display and `wflogs` show only workflows, so a slow image build or a Docker failure looks like nothing is happening.

## Terms

- **Lifecycle command**: `solo start`, `stop`, `restart`, `rebuild`, `destroy` or `clean`.
- **Docker action**: something Docker does to one resource during a lifecycle command, such as creating a network. It is in progress until Docker reports that it is done or has failed.
- **Live display**: what a lifecycle command shows while it runs.
- **Orchestrator**: the tool that Solo uses to run containers. Only Docker is supported at the moment.
- **Orchestrator entry**: the new entry in the container list for what does not belong to one container. Its name includes the orchestrator, e.g. `Orchestrator (Docker)`.

## Constraints

- C1 (existing behaviour): Docker reports a failure as a general error message. It also marks the resource that failed when a container fails to start or an image pull fails, but not when an image build fails.
- C2 (existing behaviour): Commands recorded before this feature have no Docker actions, and must still open in `wflogs`.
- C3 (existing behaviour): A container's timeline is shown in the order in which things happened.
- C4 (existing behaviour): Solo misreads the progress messages of current Docker Compose versions (seen with 5.8.1), and treats every action as unknown.
- C5 (existing behaviour): A container with a failed workflow is marked as failed, even if something else in it is incomplete.
- C6 (existing behaviour): `solo clean` has no live display. It is not recorded, because it deletes all of the project's state, including the recorded commands, so it never appears in `wflogs`.
- C7 (owner): Fix constraint C4 at the same time, as this will need resolving to implement the feature.
- C8 (owner): The Docker part in brackets should be detected by the orchestrator used, which will need to be logged. At the moment, only docker is supported.
- C9 (existing behaviour): Solo detects the orchestrator each time a command runs, from those configured, but does not record which one it used.

## Assumptions

- A1: Only the progress messages of the Docker Compose version in use now (5.8.1) need to be understood, not the older format.

## Requirements

### Docker actions

- R1 (prompt, C6): Every lifecycle command, including `solo clean`, MUST have a live display, which MUST show each Docker action of the lifecycle command when Docker reports it.
- R2 (prompt, C6): `wflogs` MUST show the Docker actions of each lifecycle command, except `solo clean`, recorded since this feature was added.
- R3 (prompt, answer, C1, C4, C7): Solo MUST correctly interpret Docker's progress messages, so that each Docker action shows the resource, the action, and whether it is in progress, done or failed. It is shown as failed only if Docker marks its resource as failed. The actions are:
    - container: create, start, stop, remove
    - network and volume: create, remove
    - image: build, pull

### Containers

- R4 (answer, C3): The Docker actions of a container MUST appear in that container's timeline, in time order with its workflows.
- R5 (answer): A container with Docker actions MUST be listed, even if it has no workflows to show.
- R6 (answer, C5): A container with a failed Docker action MUST be marked as failed. Otherwise, a container with an unfinished Docker action MUST be marked as incomplete, unless it has a failed workflow.

### Orchestrator

- R7 (answer): The container list MUST have an Orchestrator entry, at the same level as the `Containers` entry and directly above it, which shows the Docker actions of networks, volumes and images.
- R8 (answer, C1): If Docker fails, its error message MUST appear under the Orchestrator entry, and the Orchestrator entry MUST be marked as failed.
- R9 (answer, C2): The Orchestrator entry MUST always be listed, and MUST say so when it has nothing to show.
- R10 (answer): The Orchestrator entry MUST be marked as incomplete while it has an unfinished Docker action, unless it is marked as failed.
- R11 (answer, C8, C9): The Orchestrator entry MUST be named `Orchestrator (<name>)`, where the name is that of the orchestrator detected for the command, e.g. `Orchestrator (Docker)`. The orchestrator MUST be recorded with the command, so that `wflogs` shows the one that was used. While the orchestrator is not known, the entry MUST be named `Orchestrator`.

## Acceptance criteria

- AC1 (R1)
    - Given a project with an image that takes several seconds to build,
    - When `solo start` is building the image,
    - Then the live display shows the build as in progress before it finishes.
- AC2 (R1)
    - Given a project with running containers,
    - When each of `solo stop`, `restart`, `rebuild`, `destroy` and `clean` is run,
    - Then its live display shows the Docker action that stops each container.
- AC3 (R2, C2)
    - Given a command recorded before this feature,
    - When it is opened in `wflogs`,
    - Then its workflows are shown as they were before this feature.
- AC4 (R2)
    - Given a completed lifecycle command other than `solo clean`,
    - When it is opened in `wflogs`,
    - Then it shows the same Docker actions as the live display did.
- AC5 (R3)
    - Given each resource and action listed in R3,
    - When Docker Compose 5.8.1 reports that the action has begun,
    - Then the resource and action are shown as in progress.
- AC6 (R3)
    - Given a Docker action shown as in progress,
    - When Docker Compose 5.8.1 reports that it has finished,
    - Then the same action is shown as done, not added a second time.
- AC7 (R4)
    - Given a container with a `pre_execute_container` workflow that has steps,
    - When `solo start` creates and starts the container,
    - Then its timeline lists the Docker actions and the workflow in the order in which they began.
- AC8 (R5)
    - Given a service with no workflows,
    - When `solo start` creates its container,
    - Then the container is listed.
- AC9 (R6)
    - Given a container with no failed workflows or Docker actions,
    - When the command ends before one of its Docker actions is done,
    - Then the container is marked as incomplete.
- AC10 (R6, C5)
    - Given a container with a failed workflow,
    - When the command ends before one of its Docker actions is done,
    - Then the container is marked as failed.
- AC11 (R7)
    - Given a command that creates a network and a volume and builds an image,
    - When the Orchestrator entry is selected,
    - Then the actions for all three are shown.
- AC12 (R7)
    - Given a command with Docker actions for a network and a container,
    - When the container list is shown,
    - Then the Orchestrator entry is directly above `Containers`, at the same level.
- AC13 (R8)
    - Given a project with an image that fails to build,
    - When the Orchestrator entry is selected after `solo start` fails,
    - Then Docker's error message is shown.
- AC14 (R8)
    - Given a project with an image that fails to build,
    - When `solo start` fails,
    - Then the Orchestrator entry is marked as failed.
- AC15 (R9)
    - Given a command recorded before this feature,
    - When its Orchestrator entry is selected in `wflogs`,
    - Then a message says that there is nothing to show.
- AC16 (R9)
    - Given a project with running containers,
    - When `solo stop` is run,
    - Then the live display lists the Orchestrator entry.
- AC17 (R10)
    - Given a command in which Docker has not failed,
    - When the command ends before a network, volume or image action is done,
    - Then the Orchestrator entry is marked as incomplete.
- AC18 (R11)
    - Given that Docker is the orchestrator detected,
    - When a lifecycle command is run,
    - Then its live display names the entry `Orchestrator (Docker)`.
- AC19 (R11)
    - Given a recorded command that used Docker,
    - When it is opened in `wflogs` while no orchestrator can be detected,
    - Then the entry is named `Orchestrator (Docker)`.
- AC20 (R11, C2)
    - Given a command recorded before this feature,
    - When it is opened in `wflogs`,
    - Then the entry is named `Orchestrator`.
- AC21 (R11)
    - Given that no orchestrator can be detected,
    - When `solo start` fails,
    - Then its live display names the entry `Orchestrator`.
- AC22 (R3, C1)
    - Given a container start or image pull shown as in progress,
    - When Docker Compose 5.8.1 reports that it has failed,
    - Then the same action is shown as failed, not added a second time.
- AC23 (R6)
    - Given a container with no failed workflows,
    - When Docker fails to start it,
    - Then the container is marked as failed.

## Out of scope

- The output of image builds and pulls, which the owner will add in a later spec.
- Health checks, including showing that Docker is waiting for one, or that one has failed.

## Extension features

| Feature prompt | Description |
|----------------|-------------|
| Show the output of image builds under the build action in the live display and wflogs | Shows why a build is slow or has failed, without running Docker by hand |
| Show download progress while images are pulled | Shows how much of a long download remains |

## Open questions

None.
