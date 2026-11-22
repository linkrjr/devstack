# Graph Report - grafana-lgtm  (2026-11-20)

## Corpus Check
- 126 files · ~116,857 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 2 file(s) not represented in the graph (top: (none) 2)

## Summary
- 1760 nodes · 6981 edges · 65 communities (63 shown, 2 thin omitted)
- Extraction: 84% EXTRACTED · 16% INFERRED · 0% AMBIGUOUS · INFERRED: 1136 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `aa40133c`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- inProjectWithContainers
- Package Imports And Entry
- config/config_test.go
- HTTP And Ollama Host Tests
- Config Compose Host Ollama Docs
- Service Additions Intents
- Catalog Tests
- definition_test.go
- checklist_test.go
- checklist.go
- hostOllama
- devstack: Arcane on the local Swarm cluster
- Floci And Hostnames
- Options
- testing.T
- run
- createCluster
- Resolved
- status_arcane_test.go
- Intent: `devstack swarm start` and `swarm stop`
- arcane_start_test.go
- arcane_repair_test.go
- create_test.go
- time.Duration
- All
- Module Root
- startstop_test.go
- withRecorded
- catalog.go
- projectServices
- context.Context
- swarm_vm_test.go
- env
- .AgentIDs
- Stack
- runner
- Intent: lgtm integration tests
- route_test.go
- down
- Detailed behaviour
- Intent: Local image build support in up
- Render
- composeFor
- status
- supersetConnections
- Intent: Arcane agents with automatic enrollment
- Intent: Arcane manager on create, password and --no-arcane
- Intent: Arcane repair on create re-run
- Intent: swarm start waits for Arcane
- Intent: Arcane in swarm status
- Intent: Superset catalog service behind Traefik
- Intent: Auto-register postgres/mysql connections in Superset after up
- .Compose
- Intent: Build superset from a local image with the MySQL driver
- Container
- Intent: Arcane route on the devstack proxy
- .Down
- testing.T
- io.Writer
- Intent: `devstack swarm create` builds a new cluster
- Intent: `swarm create` on an existing cluster
- Intent: Keycloak, OpenFGA and NocoDB services with a database choice
- CloudByName
- runReaderEntrypoint
- .EnrollmentToken

## God Nodes (most connected - your core abstractions)
1. `run()` - 166 edges
2. `inProjectWithContainers()` - 93 edges
3. `createCluster()` - 93 edges
4. `newSim()` - 91 edges
5. `healthy()` - 71 edges
6. `Resolve()` - 66 edges
7. `byName()` - 60 edges
8. `Resolved` - 59 edges
9. `createWithArcane()` - 53 edges
10. `defaults()` - 50 edges

## Surprising Connections (you probably didn't know these)
- `Affected users and systems` --references--> `down()`  [INFERRED]
  intent/2026-11-16-arcane-proxy-route.md → internal/cli/down.go
- `Acceptance criteria` --references--> `env()`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/cli/inspect.go
- `Acceptance criteria` --references--> `down()`  [INFERRED]
  docs/specs/devstack-swarm-arcane.md → internal/cli/down.go
- `Data` --references--> `down()`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/cli/down.go
- `up` --references--> `down()`  [INFERRED]
  docs/specs/superset.md → internal/cli/down.go

## Import Cycles
- None detected.

## Hyperedges (group relationships)
- **Checklist sub-option rows (replication, host Ollama, floci cloud/regions)** — readme_interactive_checklist, readme_read_replicas, readme_ollama_on_host, readme_floci, docs_specs_devstack_config_compose_host_ollama_checklist_sub_options [EXTRACTED 1.00]
- **devstack v1 task DAG (T1-T7 intents)** — intent_2026_11_01_scaffold_cli_catalog_and_list_intent, intent_2026_11_01_project_config_and_service_resolution_intent, intent_2026_11_01_docker_check_and_project_stack_intent, intent_2026_11_01_up_command_intent, intent_2026_11_01_down_command_intent, intent_2026_11_01_status_env_logs_commands_intent, intent_2026_11_01_interactive_checklist_intent [EXTRACTED 1.00]
- **Read replica support across postgres, mysql and checklist** — intent_2026_11_02_postgres_read_replica_replication_seam, intent_2026_11_02_postgres_read_replica_postgres_reader, intent_2026_11_02_mysql_read_replica_mysql_reader, intent_2026_11_02_checklist_replica_prompt_read_replica_prompt, intent_2026_11_03_checklist_sub_options_checklist_sub_options, intent_2026_11_02_postgres_read_replica_replica_config_key [EXTRACTED 1.00]
- **Host Ollama integration across commands** — intent_2026_11_03_host_ollama_mode_host_ollama_mode, intent_2026_11_03_host_ollama_mode_host_config_key, intent_2026_11_03_host_gateway_and_kafka_internal_listener_host_gateway_mapping, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_project_compose_project_compose_command, intent_2026_11_03_config_create_config_create_command [INFERRED 0.85]
- **Ollama model management** — intent_2026_11_02_add_ollama_service_and_models_key_models_config_key, intent_2026_11_02_pull_ollama_models_during_up_model_pull_during_up, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_ollama_ls_and_pull_ollama_go_client [INFERRED 0.85]
- **Hostname routing through shared Traefik proxy** — readme_devstack_proxy, docs_specs_floci_clouds_and_proxy_traefik_proxy, docs_specs_floci_clouds_and_proxy_localhost_hostnames, readme_project_compose, readme_global_config [INFERRED 0.85]

## Communities (65 total, 2 thin omitted)

### Community 0 - "inProjectWithContainers"
Cohesion: 0.10
Nodes (51): TestLogsFollowsEveryFlociRegionContainer(), TestStatusShowsFlociOnceForBothRegionContainers(), healthy(), inProjectWithContainers(), TestEnvAddsTheReaderURLWhenTheProjectRunsAReader(), TestEnvPrintsKeyValueLinesOfEachRunningService(), TestEnvPrintsNothingAndSucceedsWhenNothingIsRunning(), TestEnvPrintsNothingWhenTheConfigIsBrokenAndTheProjectHasNoContainers() (+43 more)

### Community 1 - "Package Imports And Entry"
Cohesion: 0.14
Nodes (27): command, main(), written, Run(), usage(), TestMain(), realSwarm(), arcaneRouteDefinition() (+19 more)

### Community 2 - "config/config_test.go"
Cohesion: 0.07
Nodes (76): File, Override, CloudNames(), boolValue(), checkKnown(), keys(), Load(), Marshal() (+68 more)

### Community 3 - "HTTP And Ollama Host Tests"
Cohesion: 0.08
Nodes (71): exposedOllama(), tagsJSON(), TestHostModelsListsTheModelsOfTheHostOllama(), TestModelsIsEmptyWhenTheServerHasNoModels(), TestModelsListsNameSizeAndModifiedLikeOllamaListThroughTheProxy(), TestPullModelsPullsOnlyTheRequestedModelsIntoTheSpecsOllama(), serveOllama(), TestCheckProxyPortAcceptsThePortTheProxyAlreadyHas() (+63 more)

### Community 4 - "Config Compose Host Ollama Docs"
Cohesion: 0.06
Nodes (67): Checklist sub-option rows, config create, Host Ollama mode, Host API and in-container reachability checks, Kafka second in-network listener, ollama ls / ollama pull, project compose, Spec: config create, checklist sub-options, project compose, host Ollama (+59 more)

### Community 5 - "Service Additions Intents"
Cohesion: 0.07
Nodes (48): Intent: Add mongodb catalog service, mongodb catalog service, MONGODB_URL env key, docs/specs/more-services.md, Intent: Add mysql catalog service (single node), mysql catalog service, MYSQL_URL env key, Intent: Add ollama catalog service and models config key (+40 more)

### Community 6 - "Catalog Tests"
Cohesion: 0.08
Nodes (47): byName(), containerByName(), logstashEnv(), TestActiveContainersAreAWriterAndAReaderWhenReplicating(), TestActiveContainersAreTheSingleNodeOnesWhenNotReplicating(), TestContainerRefAppendsTagSuffixToVersion(), TestDefaultHostPortsDoNotCollideAcrossServices(), TestEveryServiceHasTheDataLaterCommandsNeed() (+39 more)

### Community 7 - "definition_test.go"
Cohesion: 0.11
Nodes (48): definition(), replicating(), spec(), TestDefinitionAddsAReaderWithItsOwnVolumeAndPortWhenReplicating(), TestDefinitionAdvertisesKafkaToTheHostAndToTheStackNetwork(), TestDefinitionContainsOnlyTheRequestedServices(), TestDefinitionCreatesOneComposeServiceForEveryContainerOfAService(), TestDefinitionCreatesTheSupersetAdminFromTheCredentials() (+40 more)

### Community 8 - "checklist_test.go"
Cohesion: 0.17
Nodes (21): keyReader, runChecklist(), lastFrame(), TestCheckingSupersetShowsASQLiteOrPostgresChoice(), TestDatabaseSubOptionsAreRadioButtonsDefaultingToTheEmbeddedStore(), TestHostSubOptionComesFromTheCatalog(), TestPickingADatabaseServiceThatIsAlreadyRunningDoesNotCheckIt(), TestPickingTheDatabaseServiceChecksItWithoutReplication() (+13 more)

### Community 9 - "checklist.go"
Cohesion: 0.24
Nodes (11): row, subOption, cloudKey(), databaseKey(), fit(), subOptions(), visibleRows(), expose() (+3 more)

### Community 10 - "hostOllama"
Cohesion: 0.12
Nodes (14): lastLine(), hostOllama(), HostOllamaReachable(), humanAge(), humanBytes(), pullFailed(), TestOllamaAPIHasReportsWhetherTheModelIsDownloaded(), TestOllamaAPIPullStreamsTheLastErrorAsTheFinalLineAndFails() (+6 more)

### Community 11 - "devstack: Arcane on the local Swarm cluster"
Cohesion: 0.22
Nodes (8): Acceptance criteria, Access and permissions, Business rules, Detailed behaviour, devstack: Arcane on the local Swarm cluster, Problem, Scope, User stories

### Community 12 - "Floci And Hostnames"
Cohesion: 0.22
Nodes (15): TestFlociWritesItsStateToDiskInsteadOfMemory(), Floci(), IsFlociContainer(), RegionEnvKey(), renderEnv(), TestExposeLeavesPort80OutOfURLsButNotAddrs(), TestFlociAWSEnvPointsAtTheFirstRegionAndListsEachRegion(), TestFlociAzureEnvBuildsAConnectionString() (+7 more)

### Community 13 - "Options"
Cohesion: 0.11
Nodes (16): Options, nodesOf(), arcaneChoice(), Cluster, plural(), Cluster, vmsByName(), formatMemory() (+8 more)

### Community 14 - "testing.T"
Cohesion: 0.12
Nodes (30): startCall, TestUpStartsFlociInOneRegionForAWSWhenNoSubOptionIsPicked(), inProject(), TestUpAcceptsFlagsAfterServiceNames(), TestUpAddsPostgresSingleNodeWhenAChecklistServiceKeepsItsDataThere(), TestUpFailsBeforeStartingAnythingAndListsValidNamesForAnUnknownService(), TestUpFailsBeforeStartingAnythingWhenTheConfigFileIsInvalid(), TestUpFailsBeforeStartingWhenHostIsSetOnAServiceThatIsNotOllama() (+22 more)

### Community 15 - "run"
Cohesion: 0.07
Nodes (44): run(), TestHelpFlagsPrintUsageToStdoutAndExitZero(), TestListNotesThatTheMySQLReaderPortIsUsedOnlyWithReplication(), TestListNotesThatTheReaderPortIsUsedOnlyWithReplication(), TestListShowsSupersetWithNoHostPorts(), TestNoArgumentsPrintsUsageAndExitsZero(), TestUnknownCommandFailsNamingItAndShowingUsage(), TestConfigRejectsAnythingButCreate() (+36 more)

### Community 16 - "createCluster"
Cohesion: 0.09
Nodes (64): simLima, TestCreateAsksArcaneForOneEnrollmentTokenPerOtherNodeUsingTheSavedAPIKey(), TestCreateBindsAgainUntilArcaneHasBoundEverySwarmNode(), TestCreateBindsTheAgentsToTheirSwarmNodesOnceEveryAgentIsConnected(), TestCreateEndsTheAgentWaitWithTheLastArcaneErrorWhenTheAgentListFailsForTheWholeWait(), TestCreateFailsNamingEveryNodeWhoseAgentNeverConnects(), TestCreateFailsNamingTheFirstManagerWhenTheAgentsCannotBeBoundToTheirNodes(), TestCreateFailsNamingTheNodeAndThePullWhenTheAgentImageCannotBePulled() (+56 more)

### Community 17 - "Resolved"
Cohesion: 0.16
Nodes (13): Route, printConnectionDetails(), AddDatabases(), Resolved, pullableServices(), needsProxy(), routes(), checkNoHostContainers() (+5 more)

### Community 18 - "status_arcane_test.go"
Cohesion: 0.09
Nodes (53): arcaneCell(), arcaneCluster(), arcaneStatus(), statusOf(), TestStatusAddsAnArcaneColumnWhenTheClusterHasArcane(), TestStatusAddsNoNoteWhenTheAgentListIsRead(), TestStatusAsksArcaneForTheAgentsWithTheSavedAPIKey(), TestStatusAsksNoAgentListOfAClusterWithoutAgentNodes() (+45 more)

### Community 19 - "Intent: `devstack swarm start` and `swarm stop`"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `devstack swarm start` and `swarm stop`, Open questions, Out of scope, Problem, Proposed outcome

### Community 20 - "arcane_start_test.go"
Cohesion: 0.16
Nodes (33): agentStates(), startWith(), stoppedArcaneCluster(), stuckAgents(), TestStartAddsTheArcaneRoute(), TestStartAddsTheRouteEvenWhenArcaneDoesNotAnswer(), TestStartAddsTheRouteOnTheRecordedLocalContextWhileTheSwarmContextIsCurrent(), TestStartBindsTheSwarmNodesAgainAfterEnrollingAnAgentAgain() (+25 more)

### Community 21 - "arcane_repair_test.go"
Cohesion: 0.10
Nodes (45): finishedArcaneCluster(), rerun(), rerunErr(), TestCreateRerunAfterRepairingANodeAddsTheRoute(), TestCreateRerunBindsTheNodesAgainAfterEnrollingTheRecreatedNodesAgent(), TestCreateRerunDeletesEveryStaleAgentEntryOfANodeWhoseAgentContainerIsGone(), TestCreateRerunDeletesTheStaleAgentEntriesBeforeEnrollingTheNodesAgentAgain(), TestCreateRerunDoesNotEnrollARunningAgentAgainWhileItIsConnected() (+37 more)

### Community 22 - "create_test.go"
Cohesion: 0.09
Nodes (51): TestCreateRerunOnAClusterWithNoArcaneRunsNoArcaneStep(), noArcane(), parseSize(), template(), defaults(), defaults3(), simLima, healthyCluster() (+43 more)

### Community 23 - "time.Duration"
Cohesion: 0.13
Nodes (14): Cluster, arcaneError(), Cluster, newArcaneLogin(), newPassword(), pick(), randomHex(), Cluster (+6 more)

### Community 24 - "All"
Cohesion: 0.18
Nodes (11): All(), HostName(), supersetInit(), supersetShell(), interactiveChoose(), TestInteractiveChooseFailsWithAHintWhenInputIsNotATerminal(), list(), TestListPrintsNameVersionPortsAndDescriptionForEachService() (+3 more)

### Community 26 - "startstop_test.go"
Cohesion: 0.19
Nodes (18): allStopped(), clusterWith(), TestStartErrorNamesTheNodeAndTheLimactlMessage(), TestStartFailsNamingNodesNotReadyWithinTheTimeoutAndLeavesVMsRunning(), TestStartFailsSuggestingCreateWhenNoVMExists(), TestStartOnARunningClusterPrintsTheStatusAndStartsNothing(), TestStartPrintsTheStatusTableWhenEveryNodeIsReady(), TestStartSkipsVMsThatAreAlreadyRunning() (+10 more)

### Community 27 - "withRecorded"
Cohesion: 0.14
Nodes (32): readConfig(), TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer(), TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists(), TestConfigCreateKeepsTheConfiguredModelsWithoutListingThemWhenOllamaIsNotRunningYet(), TestConfigCreateLeavesOutHostOllamaWhenItDoesNotAnswer(), TestConfigCreateListsTheModelsCurrentlyInOllama(), TestConfigCreateListsTheRecordedSettingsThatDifferFromTheDefaults(), TestConfigCreateOverwritesAFileThatFailsValidationWithForce() (+24 more)

### Community 28 - "catalog.go"
Cohesion: 0.30
Nodes (10): Cloud, Credential, HostMode, Port, Replica, Database, Detail, EnvVar (+2 more)

### Community 29 - "projectServices"
Cohesion: 0.15
Nodes (18): projectService, configCommand(), configCreate(), containerOwners(), hasContainers(), hostState(), needsRecordedSettings(), noContainersOr() (+10 more)

### Community 30 - "context.Context"
Cohesion: 0.07
Nodes (21): realSettings(), realDown(), listContainers(), streamLogs(), realListModels(), realPullModels(), Model, HostModels() (+13 more)

### Community 31 - "swarm_vm_test.go"
Cohesion: 0.11
Nodes (40): swarmInfo, Global, deleteSwarm(), dropSharedSwarm(), requireNoSwarm(), sharedSwarm(), testSwarmCreateDefaultBuildsAWorkingThreeNodeCluster(), testSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers() (+32 more)

### Community 32 - "env"
Cohesion: 0.17
Nodes (11): Affected users and systems, Constraints, Intent: lgtm catalog service with unit tests, Open questions, Out of scope, Problem, Proposed outcome, TestEnvLineQuotesValuesWithSemicolons() (+3 more)

### Community 33 - ".AgentIDs"
Cohesion: 0.27
Nodes (4): TestHTTPArcaneDeletesAnAgentEntryByID(), TestHTTPArcaneFailsWithTheStatusWhenAnAgentEntryCannotBeDeleted(), TestHTTPArcaneListsTheIDsOfTheAgentEntriesNamedAfterANode(), TestHTTPArcaneNeverListsTheLocalEnvironmentAsAnAgentEntry()

### Community 34 - "Stack"
Cohesion: 0.11
Nodes (22): Affected users and systems, AddArcaneRoute(), local(), RemoveArcaneRoute(), composeDown(), composeUp(), routeRunner(), TestAddArcaneRouteFailsNamingTheBusyProxyPort() (+14 more)

### Community 35 - "runner"
Cohesion: 0.19
Nodes (12): ArcaneRouteExists(), localDocker(), pinned(), contextRunner(), TestArcaneRouteLookupAsksDockerOnlyOnceOnTheGivenContext(), TestLocalDockerLeavesCallsAloneWhenTheCurrentContextCannotBeRead(), TestLocalDockerPinsTheCurrentContextWhenItIsNotTheSwarmOne(), TestLocalDockerPinsTheGivenContextWithoutReadingTheCurrentOne() (+4 more)

### Community 36 - "Intent: lgtm integration tests"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: lgtm integration tests, Open questions, Out of scope, Problem, Proposed outcome

### Community 37 - "route_test.go"
Cohesion: 0.17
Nodes (17): routedCluster(), swarmCurrent(), TestCreateAddsTheArcaneRouteAndPrintsItsURL(), TestCreateRoutesTheMacPortArcaneAnswersOn(), TestCreateWarnsNamingTheDirectURLAndSucceedsWhenTheRouteCannotBeAdded(), TestCreateWithoutArcaneAddsNoRoute(), TestDeleteDoesNotLookForALeftoverRouteOnAClusterWithoutArcane(), TestDeleteFallsBackToDefaultWhenTheRecordedContextCannotBeUsed() (+9 more)

### Community 38 - "down"
Cohesion: 0.10
Nodes (20): Data, Acceptance criteria, Access and permissions, Business rules, config create, Connection details (up and status), Detailed behaviour, env (+12 more)

### Community 39 - "Detailed behaviour"
Cohesion: 0.12
Nodes (15): Acceptance criteria, Access and permissions, Business rules, config create, Connection details (up and status), Detailed behaviour, env, Error states (+7 more)

### Community 40 - "Intent: Local image build support in up"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Local image build support in up, Open questions, Out of scope, Problem, Proposed outcome

### Community 41 - "Render"
Cohesion: 0.16
Nodes (23): Values, Render(), containerEnv(), exposed(), TestEveryContainerEnvRendersWithDefaultValues(), TestEveryTemplateRendersWithDefaultValues(), TestLGTMConnectionShowsGrafanaWithLoginAndBothOTLPEndpoints(), TestLGTMDisablesAnonymousAccessAndTakesTheAdminLoginFromCredentials() (+15 more)

### Community 42 - "composeFor"
Cohesion: 0.29
Nodes (7): appCompose, composeFor(), TestProjectComposeDefinesOneAppServiceBuiltFromHereOnTheStackNetwork(), TestProjectComposeEnvironmentReachesServicesByContainerNameAndPort(), TestProjectComposeHasTheSameKeysAsEnv(), TestProjectComposeLeavesOutStoppedServices(), TestProjectComposeUsesTheReaderHostnameWhenTheServiceReplicates()

### Community 43 - "status"
Cohesion: 0.17
Nodes (16): Scope, Affected users and systems, Constraints, Intent: `devstack swarm` command, Lima checks, status and delete, Open questions, Out of scope, Problem, Proposed outcome (+8 more)

### Community 44 - "supersetConnections"
Cohesion: 0.09
Nodes (23): scripted(), TestSettingsIsEmptyWithoutInspectingWhenTheProjectHasNoContainers(), TestSettingsReadsTheRecordedSettingsOfEachServiceFromItsContainerLabels(), isRunning(), supersetConnections(), running(), serveSuperset(), TestAddConnectionsAddsOnlyTheMissingOneWhenAnotherExists() (+15 more)

### Community 45 - "Intent: Arcane agents with automatic enrollment"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Arcane agents with automatic enrollment, Open questions, Out of scope, Problem, Proposed outcome

### Community 46 - "Intent: Arcane manager on create, password and --no-arcane"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Arcane manager on create, password and --no-arcane, Open questions, Out of scope, Problem, Proposed outcome

### Community 47 - "Intent: Arcane repair on create re-run"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Arcane repair on create re-run, Open questions, Out of scope, Problem, Proposed outcome

### Community 48 - "Intent: swarm start waits for Arcane"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: swarm start waits for Arcane, Open questions, Out of scope, Problem, Proposed outcome

### Community 49 - "Intent: Arcane in swarm status"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Arcane in swarm status, Open questions, Out of scope, Problem, Proposed outcome

### Community 50 - "Intent: Superset catalog service behind Traefik"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Superset catalog service behind Traefik, Open questions, Out of scope, Problem, Proposed outcome

### Community 51 - "Intent: Auto-register postgres/mysql connections in Superset after up"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Auto-register postgres/mysql connections in Superset after up, Open questions, Out of scope, Problem, Proposed outcome

### Community 52 - ".Compose"
Cohesion: 0.10
Nodes (35): TestAppContainerFromProjectComposeReachesEveryRunningService(), Definition(), linkDatabase(), eventually(), mysqlStack(), sendBeatsEvent(), startMySQLReplica(), TestContainersAndLogsSeeARunningService() (+27 more)

### Community 53 - "Intent: Build superset from a local image with the MySQL driver"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Build superset from a local image with the MySQL driver, Open questions, Out of scope, Problem, Proposed outcome

### Community 54 - "Container"
Cohesion: 0.27
Nodes (8): Build, createDatabase(), Container, containerService(), escape(), escapeAll(), routeLabels(), volumeName()

### Community 55 - "Intent: Arcane route on the devstack proxy"
Cohesion: 0.29
Nodes (6): Affected users and systems, Constraints, Intent: Arcane route on the devstack proxy, Open questions, Out of scope, Problem

### Community 56 - ".Down"
Cohesion: 0.12
Nodes (21): downRunner(), TestDownRemovesTheProjectContainersButKeepsItsVolumes(), TestDownReportsWhatItRemovedAndWhetherDataWasKept(), TestDownReturnsTheComposeError(), TestDownSaysNothingIsRunningAndSkipsComposeDownWhenThereAreNoContainers(), TestDownStopsBeforeDownWhenListingContainersFails(), TestDownWithVolumesAlsoDeletesTheProjectVolumes(), TestDownWithVolumesStillDeletesVolumesWhenNoContainersExist() (+13 more)

### Community 57 - "testing.T"
Cohesion: 0.08
Nodes (43): replicationPassword(), runMySQLReaderEntrypoint(), TestAllReturnsEveryV1ServiceInOrder(), TestMySQLReaderCopiesTheWritersDataBeforeReplicatingWhenNotYetConfigured(), TestMySQLReaderCopyDoesNotExpandGlobsInADatabaseName(), TestMySQLReaderCopyDoesNotReadADatabaseNameStartingWithADashAsAnOption(), TestMySQLReaderCopyKeepsADatabaseNameWithASpaceInOneArgument(), TestMySQLReaderCopyListsDatabaseNamesRaw() (+35 more)

### Community 58 - "io.Writer"
Cohesion: 0.18
Nodes (6): countingCluster, swarmCluster, parseCreateFlags(), parseStartFlags(), swarmCommand(), modelTarget

### Community 59 - "Intent: `devstack swarm create` builds a new cluster"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `devstack swarm create` builds a new cluster, Open questions, Out of scope, Problem, Proposed outcome

### Community 60 - "Intent: `swarm create` on an existing cluster"
Cohesion: 0.29
Nodes (6): Constraints, Intent: `swarm create` on an existing cluster, Open questions, Out of scope, Problem, Proposed outcome

### Community 61 - "Intent: Keycloak, OpenFGA and NocoDB services with a database choice"
Cohesion: 0.29
Nodes (6): Constraints, Intent: Keycloak, OpenFGA and NocoDB services with a database choice, Open questions, Out of scope, Problem, Proposed outcome

### Community 62 - "CloudByName"
Cohesion: 0.33
Nodes (5): CloudByName(), Clouds(), routeAddr(), routeURL(), useRecordedFloci()

### Community 63 - "runReaderEntrypoint"
Cohesion: 0.67
Nodes (4): dataDirWith(), runReaderEntrypoint(), TestPostgresReaderEntrypointClonesAgainWhenAnInterruptedCloneLeftPGVersionButNoStandbySignal(), TestPostgresReaderEntrypointKeepsAFinishedClone()

## Knowledge Gaps
- **15 isolated node(s):** `github.com/linkrjr/infrastructure`, `Cluster`, `Pinned Docker Engine on Ubuntu 24.04 nodes`, `Port forwarding from manager-1 via routing mesh`, `Path-style S3 Host: localhost rewrite` (+10 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 180 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **2 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `down()` connect `down` to `Package Imports And Entry`, `status`, `devstack: Arcane on the local Swarm cluster`, `Intent: Superset catalog service behind Traefik`, `Intent: Arcane route on the devstack proxy`, `io.Writer`?**
  _High betweenness centrality (0.035) - this node is a cross-community bridge._
- **Are the 155 inferred relationships involving `run()` (e.g. with `Run()` and `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()`) actually correct?**
  _`run()` has 155 INFERRED edges - model-reasoned connections that need verification._
- **What connects `github.com/linkrjr/infrastructure`, `Cluster`, `Pinned Docker Engine on Ubuntu 24.04 nodes` to the rest of the system?**
  _15 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `inProjectWithContainers` be split into smaller, more focused modules?**
  _Cohesion score 0.09579100145137881 - nodes in this community are weakly interconnected._
- **Why does `env()` connect `env` to `Package Imports And Entry`, `down`, `Detailed behaviour`, `Render`, `status`, `devstack: Arcane on the local Swarm cluster`, `Intent: Superset catalog service behind Traefik`, `io.Writer`, `projectServices`?**
  _High betweenness centrality (0.028) - this node is a cross-community bridge._
- **Are the 42 inferred relationships involving `inProjectWithContainers()` (e.g. with `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()` and `TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists()`) actually correct?**
  _`inProjectWithContainers()` has 42 INFERRED edges - model-reasoned connections that need verification._
- **Should `Package Imports And Entry` be split into smaller, more focused modules?**
  _Cohesion score 0.1425281127218534 - nodes in this community are weakly interconnected._