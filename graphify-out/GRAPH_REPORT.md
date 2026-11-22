# Graph Report - grafana-lgtm  (2026-11-21)

## Corpus Check
- 127 files · ~119,743 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 2 file(s) not represented in the graph (top: (none) 2)

## Summary
- 1787 nodes · 7128 edges · 59 communities (58 shown, 1 thin omitted)
- Extraction: 84% EXTRACTED · 16% INFERRED · 0% AMBIGUOUS · INFERRED: 1161 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `44d92d32`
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
- catalog.go
- Cluster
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
- .Routes
- Module Root
- startstop_test.go
- withRecorded
- Intent: `devstack swarm` command, Lima checks, status and delete
- projectServices
- context.Context
- swarm_vm_test.go
- envLine
- .AgentIDs
- Stack
- ProjectName
- withFakeDown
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
- withFakeCommand
- Intent: Build superset from a local image with the MySQL driver
- Intent: Arcane route on the devstack proxy
- .Down
- check
- io.Writer
- Intent: Keycloak, OpenFGA and NocoDB services with a database choice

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
10. `spec()` - 50 edges

## Surprising Connections (you probably didn't know these)
- `Affected users and systems` --references--> `down()`  [INFERRED]
  intent/2026-11-16-arcane-proxy-route.md → internal/cli/down.go
- `Affected users and systems` --references--> `status()`  [INFERRED]
  intent/2026-11-12-swarm-command-status-delete.md → internal/cli/inspect.go
- `Business rules` --references--> `grafana`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/stack/lgtm_integration_test.go
- `list` --references--> `grafana`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/stack/lgtm_integration_test.go
- `Acceptance criteria` --references--> `down()`  [INFERRED]
  docs/specs/devstack-swarm-arcane.md → internal/cli/down.go

## Import Cycles
- None detected.

## Hyperedges (group relationships)
- **Checklist sub-option rows (replication, host Ollama, floci cloud/regions)** — readme_interactive_checklist, readme_read_replicas, readme_ollama_on_host, readme_floci, docs_specs_devstack_config_compose_host_ollama_checklist_sub_options [EXTRACTED 1.00]
- **devstack v1 task DAG (T1-T7 intents)** — intent_2026_11_01_scaffold_cli_catalog_and_list_intent, intent_2026_11_01_project_config_and_service_resolution_intent, intent_2026_11_01_docker_check_and_project_stack_intent, intent_2026_11_01_up_command_intent, intent_2026_11_01_down_command_intent, intent_2026_11_01_status_env_logs_commands_intent, intent_2026_11_01_interactive_checklist_intent [EXTRACTED 1.00]
- **Read replica support across postgres, mysql and checklist** — intent_2026_11_02_postgres_read_replica_replication_seam, intent_2026_11_02_postgres_read_replica_postgres_reader, intent_2026_11_02_mysql_read_replica_mysql_reader, intent_2026_11_02_checklist_replica_prompt_read_replica_prompt, intent_2026_11_03_checklist_sub_options_checklist_sub_options, intent_2026_11_02_postgres_read_replica_replica_config_key [EXTRACTED 1.00]
- **Host Ollama integration across commands** — intent_2026_11_03_host_ollama_mode_host_ollama_mode, intent_2026_11_03_host_ollama_mode_host_config_key, intent_2026_11_03_host_gateway_and_kafka_internal_listener_host_gateway_mapping, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_project_compose_project_compose_command, intent_2026_11_03_config_create_config_create_command [INFERRED 0.85]
- **Ollama model management** — intent_2026_11_02_add_ollama_service_and_models_key_models_config_key, intent_2026_11_02_pull_ollama_models_during_up_model_pull_during_up, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_ollama_ls_and_pull_ollama_go_client [INFERRED 0.85]
- **Hostname routing through shared Traefik proxy** — readme_devstack_proxy, docs_specs_floci_clouds_and_proxy_traefik_proxy, docs_specs_floci_clouds_and_proxy_localhost_hostnames, readme_project_compose, readme_global_config [INFERRED 0.85]

## Communities (59 total, 1 thin omitted)

### Community 0 - "inProjectWithContainers"
Cohesion: 0.10
Nodes (51): TestLogsFollowsEveryFlociRegionContainer(), TestStatusShowsFlociOnceForBothRegionContainers(), healthy(), inProjectWithContainers(), TestEnvAddsTheReaderURLWhenTheProjectRunsAReader(), TestEnvPrintsKeyValueLinesOfEachRunningService(), TestEnvPrintsNothingAndSucceedsWhenNothingIsRunning(), TestEnvPrintsNothingWhenTheConfigIsBrokenAndTheProjectHasNoContainers() (+43 more)

### Community 1 - "Package Imports And Entry"
Cohesion: 0.17
Nodes (17): command, written, TestMain(), arcaneRouteDefinition(), arcaneRouteLeftover(), TestArcaneRouteDefinitionServesTheArcaneHostnameFromTheHostPort(), TestLeftoverRouteErrorNamesTheContainerAndTheRetry(), TestLeftoverRouteErrorSaysHowToPointDockerAtTheMacsContext() (+9 more)

### Community 2 - "config/config_test.go"
Cohesion: 0.06
Nodes (82): File, Override, CloudByName(), CloudNames(), Clouds(), routeAddr(), routeURL(), up() (+74 more)

### Community 3 - "HTTP And Ollama Host Tests"
Cohesion: 0.08
Nodes (70): exposedOllama(), tagsJSON(), TestHostModelsListsTheModelsOfTheHostOllama(), TestModelsIsEmptyWhenTheServerHasNoModels(), TestModelsListsNameSizeAndModifiedLikeOllamaListThroughTheProxy(), serveOllama(), TestCheckProxyPortAcceptsThePortTheProxyAlreadyHas(), proxyAt() (+62 more)

### Community 4 - "Config Compose Host Ollama Docs"
Cohesion: 0.06
Nodes (67): Checklist sub-option rows, config create, Host Ollama mode, Host API and in-container reachability checks, Kafka second in-network listener, ollama ls / ollama pull, project compose, Spec: config create, checklist sub-options, project compose, host Ollama (+59 more)

### Community 5 - "Service Additions Intents"
Cohesion: 0.07
Nodes (48): Intent: Add mongodb catalog service, mongodb catalog service, MONGODB_URL env key, docs/specs/more-services.md, Intent: Add mysql catalog service (single node), mysql catalog service, MYSQL_URL env key, Intent: Add ollama catalog service and models config key (+40 more)

### Community 6 - "Catalog Tests"
Cohesion: 0.08
Nodes (66): byName(), containerByName(), dataDirWith(), logstashEnv(), replicationPassword(), runMySQLReaderEntrypoint(), runReaderEntrypoint(), TestActiveContainersAreAWriterAndAReaderWhenReplicating() (+58 more)

### Community 7 - "definition_test.go"
Cohesion: 0.06
Nodes (84): TestAppContainerFromProjectComposeReachesEveryRunningService(), Definition(), linkDatabase(), definition(), replicating(), spec(), TestDefinitionAddsAReaderWithItsOwnVolumeAndPortWhenReplicating(), TestDefinitionAdvertisesKafkaToTheHostAndToTheStackNetwork() (+76 more)

### Community 8 - "catalog.go"
Cohesion: 0.06
Nodes (58): Build, Cloud, Credential, HostMode, Port, Replica, keyReader, row (+50 more)

### Community 9 - "Cluster"
Cohesion: 0.15
Nodes (10): realSwarm(), Cluster, execRunner(), execStdinRunner(), Cluster, New(), Prober, record (+2 more)

### Community 10 - "hostOllama"
Cohesion: 0.13
Nodes (14): lastLine(), hostOllama(), HostOllamaReachable(), humanAge(), humanBytes(), pullFailed(), TestOllamaAPIHasReportsWhetherTheModelIsDownloaded(), TestOllamaAPIPullStreamsTheLastErrorAsTheFinalLineAndFails() (+6 more)

### Community 11 - "devstack: Arcane on the local Swarm cluster"
Cohesion: 0.11
Nodes (16): Access and permissions, Business rules, Detailed behaviour, devstack: Arcane on the local Swarm cluster, Problem, Scope, User stories, Constraints (+8 more)

### Community 12 - "Floci And Hostnames"
Cohesion: 0.23
Nodes (15): TestFlociWritesItsStateToDiskInsteadOfMemory(), Floci(), IsFlociContainer(), RegionEnvKey(), renderEnv(), TestFlociAWSEnvPointsAtTheFirstRegionAndListsEachRegion(), TestFlociAzureEnvBuildsAConnectionString(), TestFlociContainerEnvNamespacesAndPointsBackThroughTheProxy() (+7 more)

### Community 13 - "Options"
Cohesion: 0.18
Nodes (9): Options, arcaneChoice(), Cluster, plural(), formatMemory(), Cluster, arcaneView, node (+1 more)

### Community 14 - "testing.T"
Cohesion: 0.12
Nodes (30): startCall, TestUpStartsFlociInOneRegionForAWSWhenNoSubOptionIsPicked(), inProject(), TestUpAcceptsFlagsAfterServiceNames(), TestUpAddsPostgresSingleNodeWhenAChecklistServiceKeepsItsDataThere(), TestUpFailsBeforeStartingAnythingAndListsValidNamesForAnUnknownService(), TestUpFailsBeforeStartingAnythingWhenTheConfigFileIsInvalid(), TestUpFailsBeforeStartingWhenHostIsSetOnAServiceThatIsNotOllama() (+22 more)

### Community 15 - "run"
Cohesion: 0.07
Nodes (44): run(), TestHelpFlagsPrintUsageToStdoutAndExitZero(), TestListNotesThatTheMySQLReaderPortIsUsedOnlyWithReplication(), TestListNotesThatTheReaderPortIsUsedOnlyWithReplication(), TestListShowsSupersetWithNoHostPorts(), TestNoArgumentsPrintsUsageAndExitsZero(), TestUnknownCommandFailsNamingItAndShowingUsage(), TestConfigRejectsAnythingButCreate() (+36 more)

### Community 16 - "createCluster"
Cohesion: 0.09
Nodes (67): simLima, TestCreateAsksArcaneForOneEnrollmentTokenPerOtherNodeUsingTheSavedAPIKey(), TestCreateBindsAgainUntilArcaneHasBoundEverySwarmNode(), TestCreateBindsTheAgentsToTheirSwarmNodesOnceEveryAgentIsConnected(), TestCreateEndsTheAgentWaitWithTheLastArcaneErrorWhenTheAgentListFailsForTheWholeWait(), TestCreateFailsNamingEveryNodeWhoseAgentNeverConnects(), TestCreateFailsNamingTheFirstManagerWhenTheAgentsCannotBeBoundToTheirNodes(), TestCreateFailsNamingTheNodeAndThePullWhenTheAgentImageCannotBePulled() (+59 more)

### Community 17 - "Resolved"
Cohesion: 0.09
Nodes (27): expose(), realSettings(), realDown(), listContainers(), streamLogs(), realListModels(), realPullModels(), printConnectionDetails() (+19 more)

### Community 18 - "status_arcane_test.go"
Cohesion: 0.09
Nodes (54): arcaneCell(), arcaneCluster(), arcaneStatus(), statusOf(), TestStatusAddsAnArcaneColumnWhenTheClusterHasArcane(), TestStatusAddsNoNoteWhenTheAgentListIsRead(), TestStatusAsksArcaneForTheAgentsWithTheSavedAPIKey(), TestStatusAsksNoAgentListOfAClusterWithoutAgentNodes() (+46 more)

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
Nodes (48): noArcane(), parseSize(), template(), defaults(), defaults3(), simLima, healthyCluster(), shellNode() (+40 more)

### Community 23 - "time.Duration"
Cohesion: 0.13
Nodes (16): Cluster, arcaneError(), Cluster, newArcaneLogin(), newPassword(), pick(), randomHex(), Cluster (+8 more)

### Community 24 - ".Routes"
Cohesion: 0.33
Nodes (5): TestDefaultHostPortsDoNotCollideAcrossServices(), TestEveryServiceHasTheDataLaterCommandsNeed(), TestLGTMRunsOneContainerAtVersion0410WithDescriptionAndHostOTLPPorts(), TestPortNamesAreUniquePerService(), TestSupersetIsServedOnlyThroughTheProxyAtTheSupersetHostname()

### Community 26 - "startstop_test.go"
Cohesion: 0.19
Nodes (18): allStopped(), clusterWith(), TestStartErrorNamesTheNodeAndTheLimactlMessage(), TestStartFailsNamingNodesNotReadyWithinTheTimeoutAndLeavesVMsRunning(), TestStartFailsSuggestingCreateWhenNoVMExists(), TestStartOnARunningClusterPrintsTheStatusAndStartsNothing(), TestStartPrintsTheStatusTableWhenEveryNodeIsReady(), TestStartSkipsVMsThatAreAlreadyRunning() (+10 more)

### Community 27 - "withRecorded"
Cohesion: 0.14
Nodes (32): readConfig(), TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer(), TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists(), TestConfigCreateKeepsTheConfiguredModelsWithoutListingThemWhenOllamaIsNotRunningYet(), TestConfigCreateLeavesOutHostOllamaWhenItDoesNotAnswer(), TestConfigCreateListsTheModelsCurrentlyInOllama(), TestConfigCreateListsTheRecordedSettingsThatDifferFromTheDefaults(), TestConfigCreateOverwritesAFileThatFailsValidationWithForce() (+24 more)

### Community 28 - "Intent: `devstack swarm` command, Lima checks, status and delete"
Cohesion: 0.33
Nodes (5): Affected users and systems, Intent: `devstack swarm` command, Lima checks, status and delete, Open questions, Out of scope, Problem

### Community 29 - "projectServices"
Cohesion: 0.15
Nodes (19): projectService, configCommand(), configCreate(), containerOwners(), hasContainers(), hostState(), needsRecordedSettings(), noContainersOr() (+11 more)

### Community 30 - "context.Context"
Cohesion: 0.10
Nodes (10): TestHTTPArcaneBindsTheSwarmNodesToTheirAgentsWithAnEmptyBody(), TestHTTPArcaneReportsTheSwarmNodesTheReconcileLeftWithoutAConnectedAgent(), httpProbe(), Cluster, Cluster, ArcaneAPI, delayedArcane, fakeRoute (+2 more)

### Community 31 - "swarm_vm_test.go"
Cohesion: 0.11
Nodes (40): swarmInfo, Global, deleteSwarm(), dropSharedSwarm(), requireNoSwarm(), sharedSwarm(), testSwarmCreateDefaultBuildsAWorkingThreeNodeCluster(), testSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers() (+32 more)

### Community 32 - "envLine"
Cohesion: 0.67
Nodes (3): TestEnvLineQuotesValuesWithSemicolons(), envLine(), TestEnvQuotesValuesThatContainASingleQuoteWithDoubleQuotes()

### Community 33 - ".AgentIDs"
Cohesion: 0.17
Nodes (6): TestHTTPArcaneCreatesAnEnrollmentTokenNamedAfterTheNodeWithTheAPIKey(), TestHTTPArcaneDeletesAnAgentEntryByID(), TestHTTPArcaneFailsWithTheStatusWhenAnAgentEntryCannotBeDeleted(), TestHTTPArcaneFailsWithTheStatusWhenTheTokenRequestIsRefused(), TestHTTPArcaneListsTheIDsOfTheAgentEntriesNamedAfterANode(), TestHTTPArcaneNeverListsTheLocalEnvironmentAsAnAgentEntry()

### Community 34 - "Stack"
Cohesion: 0.09
Nodes (32): AddArcaneRoute(), ArcaneRouteExists(), local(), localDocker(), pinned(), RemoveArcaneRoute(), composeDown(), composeUp() (+24 more)

### Community 35 - "ProjectName"
Cohesion: 0.33
Nodes (6): ProjectName(), TestProjectNameDiffersForSameFolderNameInDifferentParents(), TestProjectNameIsAValidComposeName(), TestProjectNameIsNamedAfterTheFolder(), TestProjectNameIsStableForTheSameFolder(), TestProjectNameIsTheSameWhenTheFolderIsReachedThroughASymlink()

### Community 36 - "withFakeDown"
Cohesion: 0.40
Nodes (5): TestDownFailsBeforeRunningWhenDockerIsUnavailable(), TestDownKeepsVolumesByDefault(), TestDownRejectsUnexpectedArgumentsWithoutTouchingTheStack(), TestDownVolumesFlagDeletesVolumes(), withFakeDown()

### Community 37 - "route_test.go"
Cohesion: 0.20
Nodes (16): routedCluster(), swarmCurrent(), TestCreateAddsTheArcaneRouteAndPrintsItsURL(), TestCreateRoutesTheMacPortArcaneAnswersOn(), TestCreateWarnsNamingTheDirectURLAndSucceedsWhenTheRouteCannotBeAdded(), TestCreateWithoutArcaneAddsNoRoute(), TestDeleteDoesNotLookForALeftoverRouteOnAClusterWithoutArcane(), TestDeleteFallsBackToDefaultWhenTheRecordedContextCannotBeUsed() (+8 more)

### Community 38 - "down"
Cohesion: 0.11
Nodes (19): Data, Acceptance criteria, Access and permissions, Business rules, config create, Connection details (up and status), Detailed behaviour, env (+11 more)

### Community 39 - "Detailed behaviour"
Cohesion: 0.13
Nodes (14): Access and permissions, Business rules, config create, Connection details (up and status), Detailed behaviour, env, Error states, Grafana LGTM observability service (+6 more)

### Community 40 - "Intent: Local image build support in up"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Local image build support in up, Open questions, Out of scope, Problem, Proposed outcome

### Community 41 - "Render"
Cohesion: 0.14
Nodes (25): Values, Render(), containerEnv(), exposed(), TestEveryContainerEnvRendersWithDefaultValues(), TestEveryTemplateRendersWithDefaultValues(), TestLGTMConnectionShowsGrafanaWithLoginAndBothOTLPEndpoints(), TestLGTMDisablesAnonymousAccessAndTakesTheAdminLoginFromCredentials() (+17 more)

### Community 42 - "composeFor"
Cohesion: 0.29
Nodes (7): appCompose, composeFor(), TestProjectComposeDefinesOneAppServiceBuiltFromHereOnTheStackNetwork(), TestProjectComposeEnvironmentReachesServicesByContainerNameAndPort(), TestProjectComposeHasTheSameKeysAsEnv(), TestProjectComposeLeavesOutStoppedServices(), TestProjectComposeUsesTheReaderHostnameWhenTheServiceReplicates()

### Community 43 - "status"
Cohesion: 0.31
Nodes (13): Acceptance criteria, Scope, Scope, Proposed outcome, Proposed outcome, Affected users and systems, env(), logs() (+5 more)

### Community 44 - "supersetConnections"
Cohesion: 0.08
Nodes (29): proxyEndpoint(), Settings, scripted(), TestSettingsIsEmptyWithoutInspectingWhenTheProjectHasNoContainers(), TestSettingsReadsTheRecordedSettingsOfEachServiceFromItsContainerLabels(), isRunning(), supersetConnections(), supersetMessage() (+21 more)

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

### Community 52 - "withFakeCommand"
Cohesion: 0.50
Nodes (4): TestCommandFailsBeforeRunningWhenDockerIsUnavailable(), TestCommandRunsWhenDockerIsAvailable(), TestListWorksWithoutDocker(), withFakeCommand()

### Community 53 - "Intent: Build superset from a local image with the MySQL driver"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Build superset from a local image with the MySQL driver, Open questions, Out of scope, Problem, Proposed outcome

### Community 55 - "Intent: Arcane route on the devstack proxy"
Cohesion: 0.29
Nodes (6): Affected users and systems, Constraints, Intent: Arcane route on the devstack proxy, Open questions, Out of scope, Problem

### Community 56 - ".Down"
Cohesion: 0.05
Nodes (53): Acceptance criteria, Constraints, Intent: `swarm create` on an existing cluster, Open questions, Out of scope, Problem, Proposed outcome, Affected users and systems (+45 more)

### Community 57 - "check"
Cohesion: 0.33
Nodes (6): check(), TestCheckDockerFailsNamingNotInstalledWhenBinaryIsMissing(), TestCheckDockerFailsNamingNotRunningWhenDaemonDoesNotAnswer(), TestCheckDockerFailsNamingTheComposePluginWhenItIsMissing(), TestCheckDockerGivesTheDaemonProbeATimeoutSoAStuckDaemonStillGetsAMessage(), TestCheckDockerPassesWhenDaemonAnswers()

### Community 58 - "io.Writer"
Cohesion: 0.15
Nodes (10): countingCluster, swarmCluster, main(), Run(), usage(), parseCreateFlags(), parseStartFlags(), swarmCommand() (+2 more)

### Community 61 - "Intent: Keycloak, OpenFGA and NocoDB services with a database choice"
Cohesion: 0.29
Nodes (6): Constraints, Intent: Keycloak, OpenFGA and NocoDB services with a database choice, Open questions, Out of scope, Problem, Proposed outcome

## Knowledge Gaps
- **15 isolated node(s):** `github.com/linkrjr/infrastructure`, `Cluster`, `Pinned Docker Engine on Ubuntu 24.04 nodes`, `Port forwarding from manager-1 via routing mesh`, `Path-style S3 Host: localhost rewrite` (+10 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 174 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **1 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Resolve()` connect `config/config_test.go` to `Package Imports And Entry`, `HTTP And Ollama Host Tests`, `catalog.go`, `status`, `supersetConnections`, `Resolved`, `projectServices`?**
  _High betweenness centrality (0.023) - this node is a cross-community bridge._
- **Are the 155 inferred relationships involving `run()` (e.g. with `Run()` and `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()`) actually correct?**
  _`run()` has 155 INFERRED edges - model-reasoned connections that need verification._
- **What connects `github.com/linkrjr/infrastructure`, `Cluster`, `Pinned Docker Engine on Ubuntu 24.04 nodes` to the rest of the system?**
  _15 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `inProjectWithContainers` be split into smaller, more focused modules?**
  _Cohesion score 0.09579100145137881 - nodes in this community are weakly interconnected._
- **Why does `Stack` connect `Stack` to `Package Imports And Entry`, `definition_test.go`, `hostOllama`, `devstack: Arcane on the local Swarm cluster`, `supersetConnections`, `Resolved`, `.Down`?**
  _High betweenness centrality (0.017) - this node is a cross-community bridge._
- **Are the 42 inferred relationships involving `inProjectWithContainers()` (e.g. with `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()` and `TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists()`) actually correct?**
  _`inProjectWithContainers()` has 42 INFERRED edges - model-reasoned connections that need verification._
- **Should `config/config_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.05960729312762973 - nodes in this community are weakly interconnected._