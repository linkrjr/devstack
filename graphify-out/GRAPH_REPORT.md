# Graph Report - setup-superset  (2026-11-20)

## Corpus Check
- 116 files · ~106,841 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 2 file(s) not represented in the graph (top: (none) 2)

## Summary
- 1606 nodes · 6379 edges · 62 communities (60 shown, 2 thin omitted)
- Extraction: 83% EXTRACTED · 17% INFERRED · 0% AMBIGUOUS · INFERRED: 1064 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `f00a7758`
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
- CLI Dispatch
- Ollama Models CLI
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
- Cluster
- Module Root
- startstop_test.go
- withRecorded
- Service
- All
- context.Context
- swarm_vm_test.go
- healthy
- createWithArcane
- Stack
- runner
- writeConfig
- route_test.go
- Marshal
- Detailed behaviour
- .validate
- Render
- env
- Detailed behaviour
- .Create
- Intent: Arcane agents with automatic enrollment
- Intent: Arcane manager on create, password and --no-arcane
- Intent: Arcane repair on create re-run
- Intent: swarm start waits for Arcane
- Intent: Arcane in swarm status
- Intent: Keycloak, OpenFGA and NocoDB services with a database choice
- Superset service
- Intent: `devstack swarm create` builds a new cluster
- Intent: `swarm create` on an existing cluster
- Intent: Arcane route on the devstack proxy
- mustLoad
- Intent: `devstack swarm` command, Lima checks, status and delete
- check
- ProjectName
- withFakeDown
- withFakeCommand
- .Validate

## God Nodes (most connected - your core abstractions)
1. `run()` - 158 edges
2. `createCluster()` - 93 edges
3. `newSim()` - 91 edges
4. `inProjectWithContainers()` - 87 edges
5. `healthy()` - 65 edges
6. `Resolve()` - 62 edges
7. `createWithArcane()` - 53 edges
8. `Resolved` - 52 edges
9. `defaults()` - 50 edges
10. `spec()` - 42 edges

## Surprising Connections (you probably didn't know these)
- `Affected users and systems` --references--> `down()`  [INFERRED]
  intent/2026-11-16-arcane-proxy-route.md → internal/cli/down.go
- `Acceptance criteria` --references--> `down()`  [INFERRED]
  docs/specs/devstack-swarm-arcane.md → internal/cli/down.go
- `Data` --references--> `down()`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/cli/down.go
- `Acceptance criteria` --references--> `down()`  [INFERRED]
  docs/specs/superset.md → internal/cli/down.go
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

## Communities (62 total, 2 thin omitted)

### Community 0 - "inProjectWithContainers"
Cohesion: 0.10
Nodes (38): inProjectWithContainers(), TestEnvAddsTheReaderURLWhenTheProjectRunsAReader(), TestEnvPrintsKeyValueLinesOfEachRunningService(), TestEnvPrintsNothingAndSucceedsWhenNothingIsRunning(), TestEnvPrintsNothingWhenTheConfigIsBrokenAndTheProjectHasNoContainers(), TestEnvPrintsNothingWhenTheProjectHasNoContainers(), TestEnvPrintsOnlyTheWriterURLWhenTheProjectRunsNoReader(), TestEnvQuotesValuesThatAnEnvFileWouldMisread() (+30 more)

### Community 1 - "Package Imports And Entry"
Cohesion: 0.14
Nodes (21): command, written, IsFlociContainer(), TestIsFlociContainer(), TestMain(), arcaneRouteDefinition(), arcaneRouteLeftover(), TestArcaneRouteDefinitionServesTheArcaneHostnameFromTheHostPort() (+13 more)

### Community 2 - "config/config_test.go"
Cohesion: 0.15
Nodes (42): Load(), Resolve(), TestLoadFailsWhenTheFileIsUnreadable(), TestLoadRejectsAFileWithMoreThanOneYAMLDocument(), TestLoadRejectsInvalidFilesNamingTheFile(), TestLoadReturnsNilWhenThereIsNoConfigFile(), TestLoadTreatsAnEmptyFileAsNoServices(), TestMarshalOutputLoadsAndResolvesToTheSameSettings() (+34 more)

### Community 3 - "HTTP And Ollama Host Tests"
Cohesion: 0.08
Nodes (61): exposedOllama(), tagsJSON(), TestHostModelsListsTheModelsOfTheHostOllama(), TestModelsIsEmptyWhenTheServerHasNoModels(), TestModelsListsNameSizeAndModifiedLikeOllamaListThroughTheProxy(), TestPullModelsPullsOnlyTheRequestedModelsIntoTheSpecsOllama(), serveOllama(), TestCheckProxyPortAcceptsThePortTheProxyAlreadyHas() (+53 more)

### Community 4 - "Config Compose Host Ollama Docs"
Cohesion: 0.06
Nodes (67): Checklist sub-option rows, config create, Host Ollama mode, Host API and in-container reachability checks, Kafka second in-network listener, ollama ls / ollama pull, project compose, Spec: config create, checklist sub-options, project compose, host Ollama (+59 more)

### Community 5 - "Service Additions Intents"
Cohesion: 0.07
Nodes (48): Intent: Add mongodb catalog service, mongodb catalog service, MONGODB_URL env key, docs/specs/more-services.md, Intent: Add mysql catalog service (single node), mysql catalog service, MYSQL_URL env key, Intent: Add ollama catalog service and models config key (+40 more)

### Community 6 - "Catalog Tests"
Cohesion: 0.09
Nodes (60): byName(), containerByName(), dataDirWith(), logstashEnv(), replicationPassword(), runMySQLReaderEntrypoint(), runReaderEntrypoint(), TestActiveContainersAreAWriterAndAReaderWhenReplicating() (+52 more)

### Community 7 - "definition_test.go"
Cohesion: 0.05
Nodes (87): TestAppContainerFromProjectComposeReachesEveryRunningService(), Definition(), definition(), replicating(), spec(), TestDefinitionAddsAReaderWithItsOwnVolumeAndPortWhenReplicating(), TestDefinitionAdvertisesKafkaToTheHostAndToTheStackNetwork(), TestDefinitionContainsOnlyTheRequestedServices() (+79 more)

### Community 8 - "checklist_test.go"
Cohesion: 0.14
Nodes (23): keyReader, fit(), interactiveChoose(), runChecklist(), lastFrame(), TestDatabaseSubOptionsAreRadioButtonsDefaultingToTheEmbeddedStore(), TestHostSubOptionComesFromTheCatalog(), TestInteractiveChooseFailsWithAHintWhenInputIsNotATerminal() (+15 more)

### Community 9 - "CLI Dispatch"
Cohesion: 0.11
Nodes (15): countingCluster, swarmCluster, main(), Run(), usage(), ollamaPull(), project(), projectCompose() (+7 more)

### Community 10 - "Ollama Models CLI"
Cohesion: 0.12
Nodes (15): servicesWith(), lastLine(), hostOllama(), HostOllamaReachable(), humanAge(), humanBytes(), pullFailed(), TestOllamaAPIHasReportsWhetherTheModelIsDownloaded() (+7 more)

### Community 11 - "devstack: Arcane on the local Swarm cluster"
Cohesion: 0.20
Nodes (9): Access and permissions, Business rules, Detailed behaviour, devstack: Arcane on the local Swarm cluster, Problem, Scope, User stories, Affected users and systems (+1 more)

### Community 12 - "Floci And Hostnames"
Cohesion: 0.15
Nodes (16): TestFlociWritesItsStateToDiskInsteadOfMemory(), CloudByName(), Clouds(), Floci(), RegionEnvKey(), routeAddr(), routeURL(), renderEnv() (+8 more)

### Community 13 - "Options"
Cohesion: 0.19
Nodes (9): Options, arcaneChoice(), Cluster, plural(), formatMemory(), Cluster, arcaneView, node (+1 more)

### Community 14 - "testing.T"
Cohesion: 0.13
Nodes (29): startCall, TestUpStartsFlociInOneRegionForAWSWhenNoSubOptionIsPicked(), inProject(), TestUpAcceptsFlagsAfterServiceNames(), TestUpAddsPostgresSingleNodeWhenAChecklistServiceKeepsItsDataThere(), TestUpFailsBeforeStartingAnythingAndListsValidNamesForAnUnknownService(), TestUpFailsBeforeStartingAnythingWhenTheConfigFileIsInvalid(), TestUpFailsBeforeStartingWhenHostIsSetOnAServiceThatIsNotOllama() (+21 more)

### Community 15 - "run"
Cohesion: 0.10
Nodes (31): run(), TestHelpFlagsPrintUsageToStdoutAndExitZero(), TestListNotesThatTheMySQLReaderPortIsUsedOnlyWithReplication(), TestListNotesThatTheReaderPortIsUsedOnlyWithReplication(), TestNoArgumentsPrintsUsageAndExitsZero(), TestUnknownCommandFailsNamingItAndShowingUsage(), TestConfigRejectsAnythingButCreate(), inHostOllamaProject() (+23 more)

### Community 16 - "createCluster"
Cohesion: 0.09
Nodes (57): simLima, TestCreateAsksArcaneForOneEnrollmentTokenPerOtherNodeUsingTheSavedAPIKey(), TestCreateBindsAgainUntilArcaneHasBoundEverySwarmNode(), TestCreateBindsTheAgentsToTheirSwarmNodesOnceEveryAgentIsConnected(), TestCreateEndsTheAgentWaitWithTheLastArcaneErrorWhenTheAgentListFailsForTheWholeWait(), TestCreateFailsNamingEveryNodeWhoseAgentNeverConnects(), TestCreateFailsNamingTheFirstManagerWhenTheAgentsCannotBeBoundToTheirNodes(), TestCreateFailsNamingTheNodeAndThePullWhenTheAgentImageCannotBePulled() (+49 more)

### Community 17 - "Resolved"
Cohesion: 0.09
Nodes (32): projectService, expose(), configCommand(), configCreate(), containerOwners(), hasContainers(), hostState(), logs() (+24 more)

### Community 18 - "status_arcane_test.go"
Cohesion: 0.10
Nodes (48): arcaneCell(), arcaneCluster(), arcaneStatus(), statusOf(), TestStatusAddsAnArcaneColumnWhenTheClusterHasArcane(), TestStatusAddsNoNoteWhenTheAgentListIsRead(), TestStatusAsksArcaneForTheAgentsWithTheSavedAPIKey(), TestStatusAsksNoAgentListOfAClusterWithoutAgentNodes() (+40 more)

### Community 19 - "Intent: `devstack swarm start` and `swarm stop`"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `devstack swarm start` and `swarm stop`, Open questions, Out of scope, Problem, Proposed outcome

### Community 20 - "arcane_start_test.go"
Cohesion: 0.10
Nodes (40): TestHTTPArcaneCreatesAnEnrollmentTokenNamedAfterTheNodeWithTheAPIKey(), TestHTTPArcaneDeletesAnAgentEntryByID(), TestHTTPArcaneFailsWithTheStatusWhenAnAgentEntryCannotBeDeleted(), TestHTTPArcaneFailsWithTheStatusWhenTheTokenRequestIsRefused(), TestHTTPArcaneListsTheIDsOfTheAgentEntriesNamedAfterANode(), TestHTTPArcaneNeverListsTheLocalEnvironmentAsAnAgentEntry(), agentStates(), startWith() (+32 more)

### Community 21 - "arcane_repair_test.go"
Cohesion: 0.10
Nodes (45): finishedArcaneCluster(), rerun(), rerunErr(), TestCreateRerunAfterRepairingANodeAddsTheRoute(), TestCreateRerunBindsTheNodesAgainAfterEnrollingTheRecreatedNodesAgent(), TestCreateRerunDeletesEveryStaleAgentEntryOfANodeWhoseAgentContainerIsGone(), TestCreateRerunDeletesTheStaleAgentEntriesBeforeEnrollingTheNodesAgentAgain(), TestCreateRerunDoesNotEnrollARunningAgentAgainWhileItIsConnected() (+37 more)

### Community 22 - "create_test.go"
Cohesion: 0.12
Nodes (34): noArcane(), template(), defaults3(), simLima, healthyCluster(), shellNode(), TestCreateFailsNamingNodesNotReadyWithinTheTimeout(), TestCreateFailsNamingTheNodeWhenItsStaleEntryCannotBeRemoved() (+26 more)

### Community 23 - "time.Duration"
Cohesion: 0.14
Nodes (14): Cluster, arcaneError(), Cluster, newArcaneLogin(), randomHex(), Cluster, startAdvice(), startError() (+6 more)

### Community 24 - "Cluster"
Cohesion: 0.11
Nodes (15): realSwarm(), Cluster, CheckLima(), checkLima(), execRunner(), execStdinRunner(), Cluster, New() (+7 more)

### Community 26 - "startstop_test.go"
Cohesion: 0.19
Nodes (18): allStopped(), clusterWith(), TestStartErrorNamesTheNodeAndTheLimactlMessage(), TestStartFailsNamingNodesNotReadyWithinTheTimeoutAndLeavesVMsRunning(), TestStartFailsSuggestingCreateWhenNoVMExists(), TestStartOnARunningClusterPrintsTheStatusAndStartsNothing(), TestStartPrintsTheStatusTableWhenEveryNodeIsReady(), TestStartSkipsVMsThatAreAlreadyRunning() (+10 more)

### Community 27 - "withRecorded"
Cohesion: 0.23
Nodes (15): readConfig(), TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer(), TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists(), TestConfigCreateKeepsTheConfiguredModelsWithoutListingThemWhenOllamaIsNotRunningYet(), TestConfigCreateListsTheModelsCurrentlyInOllama(), TestConfigCreateListsTheRecordedSettingsThatDifferFromTheDefaults(), TestConfigCreateOverwritesAFileThatFailsValidationWithForce(), TestConfigCreateOverwritesAnExistingFileWithForce() (+7 more)

### Community 28 - "Service"
Cohesion: 0.16
Nodes (16): Cloud, Credential, HostMode, Replica, row, subOption, Database, Detail (+8 more)

### Community 29 - "All"
Cohesion: 0.13
Nodes (19): Port, All(), createDatabase(), Container, HostName(), openfgaMigrate(), TestAllReturnsEveryV1ServiceInOrder(), TestDefaultHostPortsDoNotCollideAcrossServices() (+11 more)

### Community 30 - "context.Context"
Cohesion: 0.08
Nodes (21): realSettings(), realDown(), listContainers(), streamLogs(), realListModels(), realPullModels(), AddArcaneRoute(), local() (+13 more)

### Community 31 - "swarm_vm_test.go"
Cohesion: 0.12
Nodes (40): swarmInfo, Global, deleteSwarm(), dropSharedSwarm(), requireNoSwarm(), sharedSwarm(), testSwarmCreateDefaultBuildsAWorkingThreeNodeCluster(), testSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers() (+32 more)

### Community 32 - "healthy"
Cohesion: 0.13
Nodes (23): appCompose, TestLogsFollowsEveryFlociRegionContainer(), healthy(), TestOllamaLsFailsSuggestingUpOllamaWhenTheOllamaContainerIsStopped(), TestOllamaLsFailsSuggestingUpOllamaWhenThereIsNoOllamaContainer(), TestOllamaLsFailsWithTheListingErrorWhenOllamaCannotBeListed(), TestOllamaLsPrintsAModelTableWithNameSizeAndModified(), TestOllamaLsPrintsNoModelsAndExitsZeroWhenThereAreNone() (+15 more)

### Community 33 - "createWithArcane"
Cohesion: 0.19
Nodes (19): TestCreateRerunAfterRepairingANodePrintsThePasswordExactlyOnce(), createWithArcane(), meetsArcanePolicy(), savedLogin(), TestCreateGeneratesADifferentLoginForEachCluster(), TestCreateGivesArcaneTheSavedLoginThroughAnEnvFileOnStdin(), TestCreateKeepsTheArcaneSecretsOutOfEveryLimactlAndDockerArgument(), TestCreatePrintsTheDirectURLTheUsernameAndThePassword() (+11 more)

### Community 34 - "Stack"
Cohesion: 0.11
Nodes (20): composeDown(), composeUp(), routeRunner(), TestAddArcaneRouteFailsNamingTheBusyProxyPort(), TestAddArcaneRouteStartsTheRouteThenTheProxy(), TestArcaneRouteDoesNotExistWhenNoContainerIsListed(), TestDownInAnotherProjectKeepsTheProxyWhileTheArcaneRouteExists(), TestOtherProjectsDownKeepsTheProxyWhileTheArcaneRouteExists() (+12 more)

### Community 35 - "runner"
Cohesion: 0.21
Nodes (12): ArcaneRouteExists(), localDocker(), pinned(), contextRunner(), TestArcaneRouteLookupAsksDockerOnlyOnceOnTheGivenContext(), TestLocalDockerLeavesCallsAloneWhenTheCurrentContextCannotBeRead(), TestLocalDockerPinsTheCurrentContextWhenItIsNotTheSwarmOne(), TestLocalDockerPinsTheGivenContextWithoutReadingTheCurrentOne() (+4 more)

### Community 36 - "writeConfig"
Cohesion: 0.17
Nodes (20): TestConfigCreateLeavesOutHostOllamaWhenItDoesNotAnswer(), TestConfigCreatePrefersARunningOllamaContainerOverHostTrue(), TestConfigCreateSetsHostTrueAndListsTheHostModelsWhenTheFileSetsItAndTheHostOllamaAnswers(), TestEnvPrintsFlociAsItWasStartedNotAsTheConfigSays(), TestUpStartsFlociForTheCloudAndRegionsPickedInTheChecklist(), TestEnvPrintsOllamaHostForHostOllamaEvenWhenTheHostDoesNotAnswer(), TestEnvPrintsOllamaHostForHostOllamaOnItsAPIPort(), TestEnvPrintsOllamaHostForOllama() (+12 more)

### Community 37 - "route_test.go"
Cohesion: 0.17
Nodes (18): routedCluster(), swarmCurrent(), TestCreateAddsTheArcaneRouteAndPrintsItsURL(), TestCreateRecordsNoLocalContextWhenTheRouteCannotBeAdded(), TestCreateRoutesTheMacPortArcaneAnswersOn(), TestCreateWarnsNamingTheDirectURLAndSucceedsWhenTheRouteCannotBeAdded(), TestCreateWithoutArcaneAddsNoRoute(), TestDeleteDoesNotLookForALeftoverRouteOnAClusterWithoutArcane() (+10 more)

### Community 38 - "Marshal"
Cohesion: 0.15
Nodes (19): Marshal(), resolved(), TestMarshalKeepsTheOrderOfTheServices(), TestMarshalListsOnlyTheVersionPortsAndCredentialsThatDifferFromTheDefaults(), TestMarshalListsTheModelsOfAService(), TestMarshalSetsHostTrueForAServiceOnTheHost(), TestMarshalSetsReplicaTrueForAReplicatingService(), TestMarshalWritesAServiceUsingOnlyDefaultsAsAKeyWithNothingAfterIt() (+11 more)

### Community 39 - "Detailed behaviour"
Cohesion: 0.12
Nodes (15): Access and permissions, Business rules, config create, Connection details (up and status), Detailed behaviour, env, Error states, Grafana LGTM observability service (+7 more)

### Community 40 - ".validate"
Cohesion: 0.25
Nodes (6): File, Override, CloudNames(), boolValue(), checkKnown(), keys()

### Community 41 - "Render"
Cohesion: 0.28
Nodes (10): Route, Values, Render(), exposed(), TestEveryContainerEnvRendersWithDefaultValues(), TestEveryTemplateRendersWithDefaultValues(), TestOllamaDefaultsToLlama32AndRendersItsAPIAndModelDetails(), TestOllamaEnvPrintsOllamaHost() (+2 more)

### Community 42 - "env"
Cohesion: 0.22
Nodes (13): Acceptance criteria, Acceptance criteria, Scope, Affected users and systems, Proposed outcome, Proposed outcome, TestEnvLineQuotesValuesWithSemicolons(), env() (+5 more)

### Community 43 - "Detailed behaviour"
Cohesion: 0.17
Nodes (13): Data, config create, Connection details (up and status), Detailed behaviour, env, Error states, list, logs (+5 more)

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

### Community 50 - "Intent: Keycloak, OpenFGA and NocoDB services with a database choice"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Keycloak, OpenFGA and NocoDB services with a database choice, Open questions, Out of scope, Problem, Proposed outcome

### Community 51 - "Superset service"
Cohesion: 0.29
Nodes (6): Acceptance criteria, Access and permissions, Business rules, Problem, Superset service, User stories

### Community 52 - "Intent: `devstack swarm create` builds a new cluster"
Cohesion: 0.29
Nodes (6): Constraints, Intent: `devstack swarm create` builds a new cluster, Open questions, Out of scope, Problem, Proposed outcome

### Community 53 - "Intent: `swarm create` on an existing cluster"
Cohesion: 0.29
Nodes (6): Constraints, Intent: `swarm create` on an existing cluster, Open questions, Out of scope, Problem, Proposed outcome

### Community 54 - "Intent: Arcane route on the devstack proxy"
Cohesion: 0.29
Nodes (6): Affected users and systems, Constraints, Intent: Arcane route on the devstack proxy, Open questions, Out of scope, Problem

### Community 55 - "mustLoad"
Cohesion: 0.33
Nodes (7): mustLoad(), names(), TestAServiceInPostgresWaitsForItsDatabaseToBeCreated(), TestResolveAddsPostgresSingleNodeForAServiceKeepingItsDataThere(), TestResolveKeepsAServiceInItsEmbeddedDatabaseByDefault(), TestResolveKeepsServicesNamedOnTheCommandLineInTheirEmbeddedDatabase(), TestResolveRejectsInvalidDatabases()

### Community 56 - "Intent: `devstack swarm` command, Lima checks, status and delete"
Cohesion: 0.33
Nodes (5): Constraints, Intent: `devstack swarm` command, Lima checks, status and delete, Open questions, Out of scope, Problem

### Community 57 - "check"
Cohesion: 0.33
Nodes (6): check(), TestCheckDockerFailsNamingNotInstalledWhenBinaryIsMissing(), TestCheckDockerFailsNamingNotRunningWhenDaemonDoesNotAnswer(), TestCheckDockerFailsNamingTheComposePluginWhenItIsMissing(), TestCheckDockerGivesTheDaemonProbeATimeoutSoAStuckDaemonStillGetsAMessage(), TestCheckDockerPassesWhenDaemonAnswers()

### Community 58 - "ProjectName"
Cohesion: 0.33
Nodes (6): ProjectName(), TestProjectNameDiffersForSameFolderNameInDifferentParents(), TestProjectNameIsAValidComposeName(), TestProjectNameIsNamedAfterTheFolder(), TestProjectNameIsStableForTheSameFolder(), TestProjectNameIsTheSameWhenTheFolderIsReachedThroughASymlink()

### Community 59 - "withFakeDown"
Cohesion: 0.40
Nodes (5): TestDownFailsBeforeRunningWhenDockerIsUnavailable(), TestDownKeepsVolumesByDefault(), TestDownRejectsUnexpectedArgumentsWithoutTouchingTheStack(), TestDownVolumesFlagDeletesVolumes(), withFakeDown()

### Community 60 - "withFakeCommand"
Cohesion: 0.50
Nodes (4): TestCommandFailsBeforeRunningWhenDockerIsUnavailable(), TestCommandRunsWhenDockerIsAvailable(), TestListWorksWithoutDocker(), withFakeCommand()

### Community 61 - ".Validate"
Cohesion: 0.50
Nodes (3): parseSize(), TestValidateAcceptsTheBoundaryValues(), TestValidateRejectsEachBadFlagNamingTheFlagAndItsAllowedValues()

## Knowledge Gaps
- **15 isolated node(s):** `github.com/linkrjr/infrastructure`, `Cluster`, `Pinned Docker Engine on Ubuntu 24.04 nodes`, `Port forwarding from manager-1 via routing mesh`, `Path-style S3 Host: localhost rewrite` (+10 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 140 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **2 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Resolved` connect `Resolved` to `Package Imports And Entry`, `config/config_test.go`, `HTTP And Ollama Host Tests`, `Stack`, `Marshal`, `definition_test.go`, `Render`, `CLI Dispatch`, `Ollama Models CLI`, `Floci And Hostnames`, `testing.T`, `run`, `mustLoad`, `Service`, `All`, `context.Context`?**
  _High betweenness centrality (0.035) - this node is a cross-community bridge._
- **Are the 148 inferred relationships involving `run()` (e.g. with `Run()` and `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()`) actually correct?**
  _`run()` has 148 INFERRED edges - model-reasoned connections that need verification._
- **What connects `github.com/linkrjr/infrastructure`, `Cluster`, `Pinned Docker Engine on Ubuntu 24.04 nodes` to the rest of the system?**
  _15 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `inProjectWithContainers` be split into smaller, more focused modules?**
  _Cohesion score 0.09871794871794871 - nodes in this community are weakly interconnected._
- **Why does `Resolve()` connect `config/config_test.go` to `Package Imports And Entry`, `HTTP And Ollama Host Tests`, `Marshal`, `.validate`, `Floci And Hostnames`, `Resolved`, `mustLoad`, `All`?**
  _High betweenness centrality (0.033) - this node is a cross-community bridge._
- **Are the 68 inferred relationships involving `createCluster()` (e.g. with `TestCreateAsksArcaneForOneEnrollmentTokenPerOtherNodeUsingTheSavedAPIKey()` and `TestCreateBindsAgainUntilArcaneHasBoundEverySwarmNode()`) actually correct?**
  _`createCluster()` has 68 INFERRED edges - model-reasoned connections that need verification._
- **Should `Package Imports And Entry` be split into smaller, more focused modules?**
  _Cohesion score 0.14416475972540047 - nodes in this community are weakly interconnected._