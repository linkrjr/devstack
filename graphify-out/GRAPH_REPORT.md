# Graph Report - attempt-to-setup-docker-swarm-cIuxter  (2026-11-13)

## Corpus Check
- 93 files · ~71,594 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 2 file(s) not represented in the graph (top: (none) 2)

## Summary
- 1086 nodes · 4479 edges · 38 communities (37 shown, 1 thin omitted)
- Extraction: 84% EXTRACTED · 16% INFERRED · 0% AMBIGUOUS · INFERRED: 724 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `5d3aadfc`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- inProjectWithContainers
- Package Imports And Entry
- Project Config Validation
- HTTP And Ollama Host Tests
- Config Compose Host Ollama Docs
- Service Additions Intents
- Catalog Tests
- definition_test.go
- checklist_test.go
- CLI Dispatch
- Ollama Models CLI
- .SyncProxy
- Floci And Hostnames
- Cluster
- testing.T
- run
- All
- Resolved Service Specs
- swarm/swarm_test.go
- Intent: `devstack swarm start` and `swarm stop`
- .Down
- Render
- create_test.go
- Stack
- check
- Module Root
- startstop_test.go
- withRecorded
- Service
- Container
- .Compose
- swarm_vm_test.go
- healthy
- projectServices
- .SyncProxy
- recorder
- .Containers
- CheckLima

## God Nodes (most connected - your core abstractions)
1. `run()` - 147 edges
2. `inProjectWithContainers()` - 87 edges
3. `healthy()` - 65 edges
4. `Resolve()` - 55 edges
5. `Resolved` - 46 edges
6. `byName()` - 40 edges
7. `Load()` - 39 edges
8. `up()` - 39 edges
9. `defaults()` - 39 edges
10. `writeConfig()` - 38 edges

## Surprising Connections (you probably didn't know these)
- `Affected users and systems` --references--> `status()`  [INFERRED]
  intent/2026-11-12-swarm-command-status-delete.md → internal/cli/inspect.go
- `Proposed outcome` --references--> `ollama()`  [INFERRED]
  intent/2026-11-12-swarm-command-status-delete.md → internal/cli/ollama.go
- `Constraints` --references--> `down()`  [INFERRED]
  intent/2026-11-12-swarm-command-status-delete.md → internal/cli/down.go
- `Proposed outcome` --references--> `down()`  [INFERRED]
  intent/2026-11-12-swarm-command-status-delete.md → internal/cli/down.go
- `Constraints` --references--> `status()`  [INFERRED]
  intent/2026-11-12-swarm-command-status-delete.md → internal/cli/inspect.go

## Import Cycles
- None detected.

## Hyperedges (group relationships)
- **Checklist sub-option rows (replication, host Ollama, floci cloud/regions)** — readme_interactive_checklist, readme_read_replicas, readme_ollama_on_host, readme_floci, docs_specs_devstack_config_compose_host_ollama_checklist_sub_options [EXTRACTED 1.00]
- **devstack v1 task DAG (T1-T7 intents)** — intent_2026_11_01_scaffold_cli_catalog_and_list_intent, intent_2026_11_01_project_config_and_service_resolution_intent, intent_2026_11_01_docker_check_and_project_stack_intent, intent_2026_11_01_up_command_intent, intent_2026_11_01_down_command_intent, intent_2026_11_01_status_env_logs_commands_intent, intent_2026_11_01_interactive_checklist_intent [EXTRACTED 1.00]
- **Read replica support across postgres, mysql and checklist** — intent_2026_11_02_postgres_read_replica_replication_seam, intent_2026_11_02_postgres_read_replica_postgres_reader, intent_2026_11_02_mysql_read_replica_mysql_reader, intent_2026_11_02_checklist_replica_prompt_read_replica_prompt, intent_2026_11_03_checklist_sub_options_checklist_sub_options, intent_2026_11_02_postgres_read_replica_replica_config_key [EXTRACTED 1.00]
- **Host Ollama integration across commands** — intent_2026_11_03_host_ollama_mode_host_ollama_mode, intent_2026_11_03_host_ollama_mode_host_config_key, intent_2026_11_03_host_gateway_and_kafka_internal_listener_host_gateway_mapping, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_project_compose_project_compose_command, intent_2026_11_03_config_create_config_create_command [INFERRED 0.85]
- **Ollama model management** — intent_2026_11_02_add_ollama_service_and_models_key_models_config_key, intent_2026_11_02_pull_ollama_models_during_up_model_pull_during_up, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_ollama_ls_and_pull_ollama_go_client [INFERRED 0.85]
- **Hostname routing through shared Traefik proxy** — readme_devstack_proxy, docs_specs_floci_clouds_and_proxy_traefik_proxy, docs_specs_floci_clouds_and_proxy_localhost_hostnames, readme_project_compose, readme_global_config [INFERRED 0.85]

## Communities (38 total, 1 thin omitted)

### Community 0 - "inProjectWithContainers"
Cohesion: 0.09
Nodes (54): TestConfigCreateKeepsTheConfiguredModelsWithoutListingThemWhenOllamaIsNotRunningYet(), TestConfigCreateLeavesOutHostOllamaWhenItDoesNotAnswer(), TestConfigCreatePrefersARunningOllamaContainerOverHostTrue(), TestConfigCreateSetsHostTrueAndListsTheHostModelsWhenTheFileSetsItAndTheHostOllamaAnswers(), TestEnvPrintsFlociAsItWasStartedNotAsTheConfigSays(), inProjectWithContainers(), TestEnvPrintsNothingAndSucceedsWhenNothingIsRunning(), TestEnvPrintsNothingWhenTheConfigIsBrokenAndTheProjectHasNoContainers() (+46 more)

### Community 1 - "Package Imports And Entry"
Cohesion: 0.18
Nodes (9): command, written, TestMain(), TestMain(), composeDependency, composeFile, composeHealthcheck, composeService (+1 more)

### Community 2 - "Project Config Validation"
Cohesion: 0.07
Nodes (69): File, Override, TestFlociWritesItsStateToDiskInsteadOfMemory(), CloudNames(), up(), boolValue(), checkKnown(), keys() (+61 more)

### Community 3 - "HTTP And Ollama Host Tests"
Cohesion: 0.08
Nodes (60): exposedOllama(), tagsJSON(), TestHostModelsListsTheModelsOfTheHostOllama(), TestModelsIsEmptyWhenTheServerHasNoModels(), TestModelsListsNameSizeAndModifiedLikeOllamaListThroughTheProxy(), serveOllama(), TestCheckProxyPortAcceptsThePortTheProxyAlreadyHas(), portConflicts() (+52 more)

### Community 4 - "Config Compose Host Ollama Docs"
Cohesion: 0.06
Nodes (67): Checklist sub-option rows, config create, Host Ollama mode, Host API and in-container reachability checks, Kafka second in-network listener, ollama ls / ollama pull, project compose, Spec: config create, checklist sub-options, project compose, host Ollama (+59 more)

### Community 5 - "Service Additions Intents"
Cohesion: 0.07
Nodes (48): Intent: Add mongodb catalog service, mongodb catalog service, MONGODB_URL env key, docs/specs/more-services.md, Intent: Add mysql catalog service (single node), mysql catalog service, MYSQL_URL env key, Intent: Add ollama catalog service and models config key (+40 more)

### Community 6 - "Catalog Tests"
Cohesion: 0.09
Nodes (43): byName(), containerByName(), dataDirWith(), logstashEnv(), replicationPassword(), runMySQLReaderEntrypoint(), runReaderEntrypoint(), TestActiveContainersAreAWriterAndAReaderWhenReplicating() (+35 more)

### Community 7 - "definition_test.go"
Cohesion: 0.15
Nodes (34): definition(), replicating(), spec(), TestDefinitionAddsAReaderWithItsOwnVolumeAndPortWhenReplicating(), TestDefinitionAdvertisesKafkaToTheHostAndToTheStackNetwork(), TestDefinitionContainsOnlyTheRequestedServices(), TestDefinitionCreatesOneComposeServiceForEveryContainerOfAService(), TestDefinitionEscapesDollarSignsInEntrypointsSoComposeDoesNotInterpolateThem() (+26 more)

### Community 8 - "checklist_test.go"
Cohesion: 0.13
Nodes (23): keyReader, row, subOption, cloudKey(), fit(), interactiveChoose(), runChecklist(), subOptions() (+15 more)

### Community 9 - "CLI Dispatch"
Cohesion: 0.12
Nodes (15): countingCluster, swarmCluster, main(), Run(), usage(), ollama(), ollamaLs(), ollamaPull() (+7 more)

### Community 10 - "Ollama Models CLI"
Cohesion: 0.12
Nodes (20): realSettings(), realDown(), listContainers(), streamLogs(), realListModels(), realPullModels(), servicesWith(), Model (+12 more)

### Community 11 - ".SyncProxy"
Cohesion: 0.12
Nodes (14): Affected users and systems, Constraints, Intent: `devstack swarm create` builds a new cluster, Open questions, Out of scope, Problem, Proposed outcome, Affected users and systems (+6 more)

### Community 12 - "Floci And Hostnames"
Cohesion: 0.20
Nodes (16): CloudByName(), Clouds(), Floci(), RegionEnvKey(), routeAddr(), routeURL(), renderEnv(), TestFlociAWSEnvPointsAtTheFirstRegionAndListsEachRegion() (+8 more)

### Community 13 - "Cluster"
Cohesion: 0.18
Nodes (10): Options, nodesOf(), parseSize(), plural(), formatMemory(), nodeName(), Cluster, node (+2 more)

### Community 14 - "testing.T"
Cohesion: 0.19
Nodes (28): startCall, run(), TestUpStartsFlociForTheCloudAndRegionsPickedInTheChecklist(), TestUpStartsFlociInOneRegionForAWSWhenNoSubOptionIsPicked(), inProject(), TestUpAcceptsFlagsAfterServiceNames(), TestUpFailsBeforeStartingAnythingAndListsValidNamesForAnUnknownService(), TestUpFailsBeforeStartingAnythingWhenTheConfigFileIsInvalid() (+20 more)

### Community 15 - "run"
Cohesion: 0.07
Nodes (45): TestCommandFailsBeforeRunningWhenDockerIsUnavailable(), TestCommandRunsWhenDockerIsAvailable(), TestHelpFlagsPrintUsageToStdoutAndExitZero(), TestListNotesThatTheMySQLReaderPortIsUsedOnlyWithReplication(), TestListNotesThatTheReaderPortIsUsedOnlyWithReplication(), TestListPrintsNameVersionPortsAndDescriptionForEachService(), TestListWorksWithoutDocker(), TestNoArgumentsPrintsUsageAndExitsZero() (+37 more)

### Community 16 - "All"
Cohesion: 0.15
Nodes (13): Port, All(), Route, Values, HostName(), TestAllReturnsEveryV1ServiceInOrder(), TestDefaultHostPortsDoNotCollideAcrossServices(), TestEveryServiceHasTheDataLaterCommandsNeed() (+5 more)

### Community 17 - "Resolved Service Specs"
Cohesion: 0.19
Nodes (12): printConnectionDetails(), Resolved, needsProxy(), routes(), TestCheckHostClashRejectsAHostnameAnotherProjectServes(), allHealthy(), checkNoHostContainers(), containerStates() (+4 more)

### Community 18 - "swarm/swarm_test.go"
Cohesion: 0.19
Nodes (24): checkLima(), newCluster(), TestCheckLimaFailsWithInstallHintWhenLimactlIsMissing(), TestCheckLimaFailsWithUpgradeHintWhenLimaIsOlderThanOne(), TestCheckLimaPassesForLimaOneOrNewer(), TestDeleteErrorNamesTheNodeAndTheLimactlMessage(), TestDeleteForceDeletesEveryNodeVM(), TestDeletePrintsNoSwarmClusterAndRemovesNothingWhenNothingExists() (+16 more)

### Community 19 - "Intent: `devstack swarm start` and `swarm stop`"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `devstack swarm start` and `swarm stop`, Open questions, Out of scope, Problem, Proposed outcome

### Community 20 - ".Down"
Cohesion: 0.24
Nodes (11): downRunner(), TestDownRemovesTheProjectContainersButKeepsItsVolumes(), TestDownReportsWhatItRemovedAndWhetherDataWasKept(), TestDownReturnsTheComposeError(), TestDownSaysNothingIsRunningAndSkipsComposeDownWhenThereAreNoContainers(), TestDownStopsBeforeDownWhenListingContainersFails(), TestDownWithVolumesAlsoDeletesTheProjectVolumes(), TestDownWithVolumesStillDeletesVolumesWhenNoContainersExist() (+3 more)

### Community 21 - "Render"
Cohesion: 0.20
Nodes (15): Render(), exposed(), TestEveryContainerEnvRendersWithDefaultValues(), TestMongodbURLAuthenticatesAgainstTheAdminDatabaseWithDefaultCredentials(), TestMongodbURLEscapesReservedCharactersInOverriddenCredentials(), TestMySQLEnvPrintsMYSQLURLFromDefaultsAndNotDATABASE_URL(), TestMySQLRunsVersion84AndCreatesTheConfiguredDatabaseAndRootPassword(), TestMySQLSupportsReplicationWithAReaderOnPort3307() (+7 more)

### Community 22 - "create_test.go"
Cohesion: 0.13
Nodes (49): template(), createCluster(), defaults(), defaults3(), healthyCluster(), newSim(), TestCreateBuildsTheDefaultThreeNodeClusterInOrder(), TestCreateErrorNamesTheNodeAndTheLimactlMessage() (+41 more)

### Community 23 - "Stack"
Cohesion: 0.17
Nodes (8): lastLine(), TestPullModelsPullsOnlyTheRequestedModelsIntoTheSpecsOllama(), TestOllamaAPIPullStreamsTheLastErrorAsTheFinalLineAndFails(), TestNetworkIsTheProjectsDefaultComposeNetwork(), dockerCause(), TestLastLine(), modelTarget, Stack

### Community 24 - "check"
Cohesion: 0.18
Nodes (11): Settings, scripted(), TestSettingsIsEmptyWithoutInspectingWhenTheProjectHasNoContainers(), TestSettingsReadsTheRecordedSettingsOfEachServiceFromItsContainerLabels(), check(), TestCheckDockerFailsNamingNotInstalledWhenBinaryIsMissing(), TestCheckDockerFailsNamingNotRunningWhenDaemonDoesNotAnswer(), TestCheckDockerFailsNamingTheComposePluginWhenItIsMissing() (+3 more)

### Community 26 - "startstop_test.go"
Cohesion: 0.23
Nodes (19): allStopped(), clusterWith(), TestStartErrorNamesTheNodeAndTheLimactlMessage(), TestStartFailsNamingNodesNotReadyWithinTheTimeoutAndLeavesVMsRunning(), TestStartFailsSuggestingCreateWhenNoVMExists(), TestStartOnARunningClusterPrintsTheStatusAndStartsNothing(), TestStartPrintsTheStatusTableWhenEveryNodeIsReady(), TestStartSkipsVMsThatAreAlreadyRunning() (+11 more)

### Community 27 - "withRecorded"
Cohesion: 0.24
Nodes (14): readConfig(), TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer(), TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists(), TestConfigCreateListsTheModelsCurrentlyInOllama(), TestConfigCreateListsTheRecordedSettingsThatDifferFromTheDefaults(), TestConfigCreateOverwritesAFileThatFailsValidationWithForce(), TestConfigCreateOverwritesAnExistingFileWithForce(), TestConfigCreateOverwritesAnInvalidFileWithForce() (+6 more)

### Community 28 - "Service"
Cohesion: 0.26
Nodes (9): Cloud, Credential, HostMode, Replica, Detail, EnvVar, Service, TestMySQLReplicatingConnectionShowsWriterAndReaderURLsAndEnvAddsTheReaderURL() (+1 more)

### Community 29 - "Container"
Cohesion: 0.29
Nodes (7): Container, TestActiveContainersAreTheSingleNodeOnesWhenNotReplicating(), containerService(), escape(), escapeAll(), routeLabels(), volumeName()

### Community 30 - ".Compose"
Cohesion: 0.21
Nodes (19): TestAppContainerFromProjectComposeReachesEveryRunningService(), Definition(), eventually(), mysqlStack(), sendBeatsEvent(), startMySQLReplica(), TestContainersAndLogsSeeARunningService(), TestContainersResolveHostDockerInternalAndKafkaServesTheHostAndTheStackNetwork() (+11 more)

### Community 31 - "swarm_vm_test.go"
Cohesion: 0.44
Nodes (11): TestSwarmStopThenStartKeepsTheClusterAndItsServices(), vmStatuses(), countRole(), freshSwarm(), nodeLs(), sh(), swarmVMs(), TestSwarmCreateDefaultBuildsAWorkingThreeNodeCluster() (+3 more)

### Community 32 - "healthy"
Cohesion: 0.10
Nodes (28): appCompose, TestLogsFollowsEveryFlociRegionContainer(), healthy(), TestEnvAddsTheReaderURLWhenTheProjectRunsAReader(), TestEnvPrintsKeyValueLinesOfEachRunningService(), TestLogsFollowsTheContainersOfTheNamedService(), TestLogsWithNoNameFollowsTheWholeProject(), TestStatusReportsAServiceWithSomeContainersStoppedAsUnhealthy() (+20 more)

### Community 33 - "projectServices"
Cohesion: 0.07
Nodes (39): projectService, Global, Affected users and systems, Constraints, Intent: `devstack swarm` command, Lima checks, status and delete, Open questions, Out of scope, Problem (+31 more)

### Community 34 - ".SyncProxy"
Cohesion: 0.33
Nodes (7): proxyDefinition(), hasCall(), proxyRunner(), TestProxyDefinitionPublishesOnBothLoopbacksAndServesTheDashboard(), TestSyncProxyAttachesItToEachRoutedProjectUnderItsHostnames(), TestSyncProxyReattachesAProjectWhoseHostnamesChanged(), TestSyncProxyRemovesTheProxyWhenNoProjectNeedsIt()

### Community 35 - "recorder"
Cohesion: 0.29
Nodes (7): TestLogsFollowsTheNamedComposeServices(), TestLogsWithNoServicesFollowsTheWholeProject(), recorder(), TestComposePipesTheDefinitionOnStdinInsteadOfWritingAFile(), TestComposeRunsOutsideTheProjectFolderSoItsOwnComposeFilesAreIgnored(), TestComposeScopesEveryCommandToTheProjectName(), call

### Community 36 - ".Containers"
Cohesion: 0.60
Nodes (4): outputting(), TestContainersAsksComposeForEveryContainerOfTheProjectIncludingStoppedOnes(), TestContainersIsEmptyWhenTheProjectHasNone(), TestContainersParsesOneRecordPerLineOfComposePs()

### Community 37 - "CheckLima"
Cohesion: 0.50
Nodes (4): CheckLima(), execRunner(), New(), Runner

## Knowledge Gaps
- **14 isolated node(s):** `github.com/linkrjr/infrastructure`, `Pinned Docker Engine on Ubuntu 24.04 nodes`, `Port forwarding from manager-1 via routing mesh`, `Path-style S3 Host: localhost rewrite`, `mongodb service` (+9 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 57 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **1 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Resolved` connect `Resolved Service Specs` to `projectServices`, `Package Imports And Entry`, `Project Config Validation`, `HTTP And Ollama Host Tests`, `definition_test.go`, `CLI Dispatch`, `Ollama Models CLI`, `Floci And Hostnames`, `testing.T`, `run`, `All`, `Stack`, `Service`, `Container`, `.Compose`?**
  _High betweenness centrality (0.029) - this node is a cross-community bridge._
- **Are the 137 inferred relationships involving `run()` (e.g. with `Run()` and `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()`) actually correct?**
  _`run()` has 137 INFERRED edges - model-reasoned connections that need verification._
- **What connects `github.com/linkrjr/infrastructure`, `Pinned Docker Engine on Ubuntu 24.04 nodes`, `Port forwarding from manager-1 via routing mesh` to the rest of the system?**
  _14 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `inProjectWithContainers` be split into smaller, more focused modules?**
  _Cohesion score 0.09025974025974026 - nodes in this community are weakly interconnected._
- **Why does `Resolve()` connect `Project Config Validation` to `projectServices`, `Package Imports And Entry`, `HTTP And Ollama Host Tests`, `CLI Dispatch`, `Floci And Hostnames`, `All`, `Resolved Service Specs`?**
  _High betweenness centrality (0.017) - this node is a cross-community bridge._
- **Are the 41 inferred relationships involving `inProjectWithContainers()` (e.g. with `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()` and `TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists()`) actually correct?**
  _`inProjectWithContainers()` has 41 INFERRED edges - model-reasoned connections that need verification._
- **Should `Project Config Validation` be split into smaller, more focused modules?**
  _Cohesion score 0.06978253813696851 - nodes in this community are weakly interconnected._