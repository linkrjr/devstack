# Graph Report - infrastructure  (2026-12-27)

## Corpus Check
- 172 files · ~174,760 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 1 file(s) not represented in the graph (top: (none) 1)

## Summary
- 2364 nodes · 10235 edges · 81 communities (80 shown, 1 thin omitted)
- Extraction: 82% EXTRACTED · 18% INFERRED · 0% AMBIGUOUS · INFERRED: 1889 edges (avg confidence: 0.85)
- Token cost: 84,452 input · 21,113 output

## Graph Freshness
- Built from commit: `3deef7f4`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- inProjectWithContainers
- Package Imports And Entry
- config/config_test.go
- HTTP And Ollama Host Tests
- Config Compose Host Ollama Docs
- Service Additions Intents
- catalog_test.go
- definition_test.go
- runChecklist
- checkLima
- hostOllama
- devstack: Arcane on the local Swarm cluster
- Floci And Hostnames
- Options
- run
- withFakeOllama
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
- Intent: `devstack swarm` command, Lima checks, status and delete
- projectServices
- context.Context
- swarm_vm_test.go
- devstack
- .AgentIDs
- Stack
- testing.T
- .Down
- route_test.go
- down
- Detailed behaviour
- Intent: Local image build support in up
- Values
- label
- env
- serveSuperset
- Intent: Arcane agents with automatic enrollment
- Intent: Arcane manager on create, password and --no-arcane
- Intent: Arcane repair on create re-run
- Intent: swarm start waits for Arcane
- Intent: Arcane in swarm status
- Intent: Superset catalog service behind Traefik
- Intent: Auto-register postgres/mysql connections in Superset after up
- Resolve
- Intent: Build superset from a local image with the MySQL driver
- .Compose
- Intent: Arcane route on the devstack proxy
- .Down
- stack/litellm_sync_test.go
- io.Writer
- litellmWith
- catalog.go
- Intent: Keycloak, OpenFGA and NocoDB services with a database choice
- Marshal
- .validate
- up
- checklist_group_test.go
- Container
- devstack: n8n workflow automation service
- n8nClient
- devstack: LiteLLM AI gateway service
- supersetConnections
- N8NCredentials
- File
- cachingLiteLLM
- .addConnections
- Intent: `devstack swarm create` builds a new cluster
- Intent: `swarm create` on an existing cluster
- Intent: lgtm integration tests
- inHostOllamaProject
- runReaderEntrypoint
- CheckModelList

## God Nodes (most connected - your core abstractions)
1. `run()` - 270 edges
2. `inProjectWithContainers()` - 136 edges
3. `spec()` - 109 edges
4. `Resolve()` - 104 edges
5. `createCluster()` - 93 edges
6. `newSim()` - 91 edges
7. `byName()` - 89 edges
8. `inProject()` - 83 edges
9. `Resolved` - 77 edges
10. `definition()` - 72 edges

## Surprising Connections (you probably didn't know these)
- `Affected users and systems` --references--> `status()`  [INFERRED]
  intent/2026-11-12-swarm-command-status-delete.md → internal/cli/inspect.go
- `list` --references--> `grafana`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/stack/lgtm_integration_test.go
- `Business rules` --references--> `grafana`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/stack/lgtm_integration_test.go
- `Affected users and systems` --references--> `down()`  [INFERRED]
  intent/2026-11-16-arcane-proxy-route.md → internal/cli/down.go
- `Proposed outcome` --references--> `status()`  [INFERRED]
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

## Communities (81 total, 1 thin omitted)

### Community 0 - "inProjectWithContainers"
Cohesion: 0.09
Nodes (64): TestConfigCreateLeavesOutHostOllamaWhenItDoesNotAnswer(), TestConfigCreatePrefersARunningOllamaContainerOverHostTrue(), TestConfigCreateSetsHostTrueAndListsTheHostModelsWhenTheFileSetsItAndTheHostOllamaAnswers(), healthy(), inProjectWithContainers(), TestEnvAddsTheReaderURLWhenTheProjectRunsAReader(), TestEnvPrintsKeyValueLinesOfEachRunningService(), TestEnvPrintsNothingAndSucceedsWhenNothingIsRunning() (+56 more)

### Community 1 - "Package Imports And Entry"
Cohesion: 0.18
Nodes (12): command, TestMain(), arcaneRouteDefinition(), TestArcaneRouteDefinitionServesTheArcaneHostnameFromTheHostPort(), TestMain(), newPassword(), pick(), composeDependency (+4 more)

### Community 2 - "config/config_test.go"
Cohesion: 0.10
Nodes (46): TestConfigCreateWritesTheModelListEntriesAndNeverAKeyValue(), TestStatusAndEnvNeverShowTheKeyValueAndStatusListsTheModelListNames(), TestStatusShowsNoModelsForAHostOllamaThatDoesNotAnswer(), TestStatusShowsTheModelsLiteLLMRoutesWhenOllamaRuns(), TestStatusShowsTheModelsOfAHostOllamaThatAnswers(), TestEnvPrintsAConfiguredN8NOwner(), Load(), TestLoadFailsWhenTheFileIsUnreadable() (+38 more)

### Community 3 - "HTTP And Ollama Host Tests"
Cohesion: 0.09
Nodes (69): TestUpFailsBeforeStartingAnythingNamingRedisWhenCacheHasNoRedis(), TestUpFailsBeforeStartingAnythingNamingRedisAndQueueWhenQueueModeHasNoRedis(), exposedOllama(), tagsJSON(), TestHostModelsListsTheModelsOfTheHostOllama(), TestModelsIsEmptyWhenTheServerHasNoModels(), TestModelsListsNameSizeAndModifiedLikeOllamaListThroughTheProxy(), TestPullModelsPullsOnlyTheRequestedModelsIntoTheSpecsOllama() (+61 more)

### Community 4 - "Config Compose Host Ollama Docs"
Cohesion: 0.06
Nodes (67): Checklist sub-option rows, config create, Host Ollama mode, Host API and in-container reachability checks, Kafka second in-network listener, ollama ls / ollama pull, project compose, Spec: config create, checklist sub-options, project compose, host Ollama (+59 more)

### Community 5 - "Service Additions Intents"
Cohesion: 0.07
Nodes (48): Intent: Add mongodb catalog service, mongodb catalog service, MONGODB_URL env key, docs/specs/more-services.md, Intent: Add mysql catalog service (single node), mysql catalog service, MYSQL_URL env key, Intent: Add ollama catalog service and models config key (+40 more)

### Community 6 - "catalog_test.go"
Cohesion: 0.06
Nodes (83): Render(), byName(), containerByName(), containerEnv(), exposed(), logstashEnv(), TestActiveContainersAreAWriterAndAReaderWhenReplicating(), TestActiveContainersAreTheSingleNodeOnesWhenNotReplicating() (+75 more)

### Community 7 - "definition_test.go"
Cohesion: 0.06
Nodes (80): definition(), replicating(), spec(), TestDefinitionAddsAReaderWithItsOwnVolumeAndPortWhenReplicating(), TestDefinitionAdvertisesKafkaToTheHostAndToTheStackNetwork(), TestDefinitionContainsOnlyTheRequestedServices(), TestDefinitionCreatesOneComposeServiceForEveryContainerOfAService(), TestDefinitionCreatesTheSupersetAdminFromTheCredentials() (+72 more)

### Community 8 - "runChecklist"
Cohesion: 0.08
Nodes (44): keyReader, row, subOption, cloudKey(), databaseKey(), fit(), TestGroupRowsNeverWrapOnNarrowTerminals(), indent() (+36 more)

### Community 9 - "checkLima"
Cohesion: 0.22
Nodes (11): realSwarm(), CheckLima(), checkLima(), execRunner(), execStdinRunner(), New(), TestCheckLimaFailsWithInstallHintWhenLimactlIsMissing(), TestCheckLimaFailsWithUpgradeHintWhenLimaIsOlderThanOne() (+3 more)

### Community 10 - "hostOllama"
Cohesion: 0.09
Nodes (21): expose(), realListModels(), lastLine(), Model, hostOllama(), HostOllamaReachable(), humanAge(), humanBytes() (+13 more)

### Community 11 - "devstack: Arcane on the local Swarm cluster"
Cohesion: 0.25
Nodes (7): Access and permissions, Business rules, Detailed behaviour, devstack: Arcane on the local Swarm cluster, Problem, Scope, User stories

### Community 12 - "Floci And Hostnames"
Cohesion: 0.14
Nodes (18): CloudByName(), Clouds(), Floci(), flociDash(), flociUI(), RegionEnvKey(), routeAddr(), routeURL() (+10 more)

### Community 13 - "Options"
Cohesion: 0.11
Nodes (15): nodesOf(), arcaneChoice(), Cluster, plural(), Cluster, vmsByName(), formatMemory(), Cluster (+7 more)

### Community 14 - "run"
Cohesion: 0.05
Nodes (100): startCall, run(), TestHelpFlagsPrintUsageToStdoutAndExitZero(), TestListNotesThatTheMySQLReaderPortIsUsedOnlyWithReplication(), TestListNotesThatTheReaderPortIsUsedOnlyWithReplication(), TestListShowsSupersetWithNoHostPorts(), TestNoArgumentsPrintsUsageAndExitsZero(), TestUnknownCommandFailsNamingItAndShowingUsage() (+92 more)

### Community 15 - "withFakeOllama"
Cohesion: 0.12
Nodes (27): litellmOn(), pullAndLs(), TestOllamaLsNeverSyncs(), TestOllamaPullAndLsPrintExactlyWhatTheyDidWhenLiteLLMIsNotRunningOrHasNoDatabase(), TestOllamaPullDoesNotSyncWhenAPullFails(), TestOllamaPullFailsWithTheSyncErrorAfterThePullsSucceeded(), TestOllamaPullSyncsTheModelsAfterAllPullsSucceed(), TestUpDoesNotSyncWhenLiteLLMIsNotRunningOrHasNoDatabase() (+19 more)

### Community 16 - "createCluster"
Cohesion: 0.10
Nodes (62): simLima, TestCreateAsksArcaneForOneEnrollmentTokenPerOtherNodeUsingTheSavedAPIKey(), TestCreateBindsAgainUntilArcaneHasBoundEverySwarmNode(), TestCreateBindsTheAgentsToTheirSwarmNodesOnceEveryAgentIsConnected(), TestCreateEndsTheAgentWaitWithTheLastArcaneErrorWhenTheAgentListFailsForTheWholeWait(), TestCreateFailsNamingEveryNodeWhoseAgentNeverConnects(), TestCreateFailsNamingTheFirstManagerWhenTheAgentsCannotBeBoundToTheirNodes(), TestCreateFailsNamingTheNodeAndThePullWhenTheAgentImageCannotBePulled() (+54 more)

### Community 17 - "Resolved"
Cohesion: 0.08
Nodes (35): notRunning, syncCall, Resolved, reachableOllama(), syncLiteLLM(), ollamaLs(), ollamaPull(), ollamaTarget() (+27 more)

### Community 18 - "status_arcane_test.go"
Cohesion: 0.11
Nodes (48): arcaneCell(), arcaneCluster(), arcaneStatus(), statusOf(), TestStatusAddsAnArcaneColumnWhenTheClusterHasArcane(), TestStatusAddsNoNoteWhenTheAgentListIsRead(), TestStatusAsksArcaneForTheAgentsWithTheSavedAPIKey(), TestStatusAsksNoAgentListOfAClusterWithoutAgentNodes() (+40 more)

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
Nodes (49): TestCreateRerunOnAClusterWithNoArcaneRunsNoArcaneStep(), noArcane(), Options, parseSize(), template(), defaults(), defaults3(), simLima (+41 more)

### Community 23 - "time.Duration"
Cohesion: 0.14
Nodes (12): Cluster, arcaneError(), Cluster, newArcaneLogin(), randomHex(), Cluster, startAdvice(), startError() (+4 more)

### Community 24 - "All"
Cohesion: 0.10
Nodes (23): All(), TestAllReturnsEveryV1ServiceInOrder(), TestDefaultHostPortsDoNotCollideAcrossServices(), TestEveryServiceHasTheDataLaterCommandsNeed(), TestOnlyLiteLLMCanCacheResponsesAndItDoesSoInRedis(), TestOnlyLiteLLMSendsTracesAndItSendsThemToLGTM(), TestOnlyOllamaDeclaresDefaultModels(), TestPortNamesAreUniquePerService() (+15 more)

### Community 26 - "startstop_test.go"
Cohesion: 0.19
Nodes (18): allStopped(), clusterWith(), TestStartErrorNamesTheNodeAndTheLimactlMessage(), TestStartFailsNamingNodesNotReadyWithinTheTimeoutAndLeavesVMsRunning(), TestStartFailsSuggestingCreateWhenNoVMExists(), TestStartOnARunningClusterPrintsTheStatusAndStartsNothing(), TestStartPrintsTheStatusTableWhenEveryNodeIsReady(), TestStartSkipsVMsThatAreAlreadyRunning() (+10 more)

### Community 27 - "withRecorded"
Cohesion: 0.07
Nodes (51): n8nImport, n8nSync, readConfig(), TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer(), TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists(), TestConfigCreateKeepsTheConfiguredModelsWithoutListingThemWhenOllamaIsNotRunningYet(), TestConfigCreateListsTheModelsCurrentlyInOllama(), TestConfigCreateListsTheRecordedSettingsThatDifferFromTheDefaults() (+43 more)

### Community 28 - "Intent: `devstack swarm` command, Lima checks, status and delete"
Cohesion: 0.33
Nodes (5): Affected users and systems, Intent: `devstack swarm` command, Lima checks, status and delete, Open questions, Out of scope, Problem

### Community 29 - "projectServices"
Cohesion: 0.20
Nodes (14): configCommand(), configCreate(), hostState(), needsRecordedSettings(), noContainersOr(), projectServices(), useRecordedDatabase(), useRecordedFloci() (+6 more)

### Community 30 - "context.Context"
Cohesion: 0.10
Nodes (9): liteLLMMessage(), httpProbe(), Cluster, Cluster, liteLLMAPI, ArcaneAPI, delayedArcane, fakeRoute (+1 more)

### Community 31 - "swarm_vm_test.go"
Cohesion: 0.12
Nodes (40): swarmInfo, Global, deleteSwarm(), dropSharedSwarm(), requireNoSwarm(), sharedSwarm(), testSwarmCreateDefaultBuildsAWorkingThreeNodeCluster(), testSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers() (+32 more)

### Community 32 - "devstack"
Cohesion: 0.04
Nodes (43): Cache and traces, Changing config, Changing LiteLLM's settings, Choosing services for `up`, Claude Code skill, Cloud emulator: floci, Cloud models: `model_list`, Commands (+35 more)

### Community 33 - ".AgentIDs"
Cohesion: 0.12
Nodes (11): TestHTTPArcaneBindsTheSwarmNodesToTheirAgentsWithAnEmptyBody(), TestHTTPArcaneCreatesAnEnrollmentTokenNamedAfterTheNodeWithTheAPIKey(), TestHTTPArcaneDeletesAnAgentEntryByID(), TestHTTPArcaneFailsWithTheStatusWhenAnAgentEntryCannotBeDeleted(), TestHTTPArcaneFailsWithTheStatusWhenTheTokenRequestIsRefused(), TestHTTPArcaneListsAgentsByNameWithTheirConnectedFlag(), TestHTTPArcaneListsTheIDsOfTheAgentEntriesNamedAfterANode(), TestHTTPArcaneNeverListsTheLocalEnvironmentAsAnAgentEntry() (+3 more)

### Community 34 - "Stack"
Cohesion: 0.08
Nodes (32): AddArcaneRoute(), ArcaneRouteExists(), local(), localDocker(), pinned(), RemoveArcaneRoute(), composeDown(), composeUp() (+24 more)

### Community 35 - "testing.T"
Cohesion: 0.04
Nodes (84): replicationPassword(), runMySQLReaderEntrypoint(), TestFlociWritesItsStateToDiskInsteadOfMemory(), TestMySQLReaderCopiesTheWritersDataBeforeReplicatingWhenNotYetConfigured(), TestMySQLReaderCopyDoesNotExpandGlobsInADatabaseName(), TestMySQLReaderCopyDoesNotReadADatabaseNameStartingWithADashAsAnOption(), TestMySQLReaderCopyKeepsADatabaseNameWithASpaceInOneArgument(), TestMySQLReaderCopyListsDatabaseNamesRaw() (+76 more)

### Community 36 - ".Down"
Cohesion: 0.12
Nodes (39): downRunner(), TestDownRemovesTheProjectContainersButKeepsItsVolumes(), TestDownReportsWhatItRemovedAndWhetherDataWasKept(), TestDownReturnsTheComposeError(), TestDownSaysNothingIsRunningAndSkipsComposeDownWhenThereAreNoContainers(), TestDownStopsBeforeDownWhenListingContainersFails(), TestDownWithVolumesAlsoDeletesTheProjectVolumes(), TestDownWithVolumesStillDeletesVolumesWhenNoContainersExist() (+31 more)

### Community 37 - "route_test.go"
Cohesion: 0.15
Nodes (20): routedCluster(), swarmCurrent(), TestCreateAddsNoRouteWhenArcaneFailsToStart(), TestCreateAddsTheArcaneRouteAndPrintsItsURL(), TestCreateRecordsNoLocalContextWhenTheRouteCannotBeAdded(), TestCreateRoutesOnTheCurrentLocalContextAndRecordsIt(), TestCreateRoutesTheMacPortArcaneAnswersOn(), TestCreateWarnsNamingTheDirectURLAndSucceedsWhenTheRouteCannotBeAdded() (+12 more)

### Community 38 - "down"
Cohesion: 0.13
Nodes (14): Access and permissions, Business rules, config create, Connection details (up and status), Detailed behaviour, env, Error states, list (+6 more)

### Community 39 - "Detailed behaviour"
Cohesion: 0.12
Nodes (16): Access and permissions, Business rules, config create, Connection details (up and status), Data, Detailed behaviour, env, Error states (+8 more)

### Community 40 - "Intent: Local image build support in up"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Local image build support in up, Open questions, Out of scope, Problem, Proposed outcome

### Community 41 - "Values"
Cohesion: 0.18
Nodes (7): Port, Route, Values, HostName(), TestExposeLeavesPort80OutOfURLsButNotAddrs(), list(), chatRaw()

### Community 42 - "label"
Cohesion: 0.09
Nodes (24): appCompose, TestEnvPrintsFlociAsItWasStartedNotAsTheConfigSays(), TestUpStartsFlociForTheCloudAndRegionsPickedInTheChecklist(), TestStatusShowsTheAdminUIOfALiteLLMStartedOnPostgres(), TestUpFromTheChecklistWithPostgresChosenStartsLiteLLMOnPostgres(), TestUpPrintsTheAdminUIWithItsLoginWhenTheFileAsksForPostgres(), TestEnvPrintsAConfiguredLiteLLMMasterKey(), TestEnvPrintsLiteLLMURLOpenAIBaseURLAndTheMasterKeyAsTheOpenAIKey() (+16 more)

### Community 43 - "env"
Cohesion: 0.19
Nodes (17): Acceptance criteria, Acceptance criteria, Scope, up, up: metadata store, Constraints, Proposed outcome, Affected users and systems (+9 more)

### Community 44 - "serveSuperset"
Cohesion: 0.16
Nodes (17): scripted(), TestSettingsIsEmptyWithoutInspectingWhenTheProjectHasNoContainers(), TestSettingsReadsTheRecordedSettingsOfEachServiceFromItsContainerLabels(), proxyAt(), serveSuperset(), supersetAndPostgres(), TestAddConnectionsAddsOnlyTheMissingOneWhenAnotherExists(), TestAddConnectionsCreatesTheMissingOnesAndPrintsALineForEach() (+9 more)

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
Cohesion: 0.29
Nodes (6): Affected users and systems, Constraints, Intent: Superset catalog service behind Traefik, Open questions, Out of scope, Problem

### Community 51 - "Intent: Auto-register postgres/mysql connections in Superset after up"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Auto-register postgres/mysql connections in Superset after up, Open questions, Out of scope, Problem, Proposed outcome

### Community 52 - "Resolve"
Cohesion: 0.10
Nodes (38): TestLiteLLMConnectionSaysResponsesAreCachedInRedisOnlyWithCache(), TestMarshalWritesCacheTrueOnlyWhenOn(), TestResolveAppliesTheFilesLiteLLMCacheToTheServiceNamedOnTheCommandLine(), TestResolveLiteLLMCacheIsOffByDefaultAndOnWhenTrue(), TestResolveRejectsACacheThatIsNotABoolean(), TestResolveRejectsCacheOnAnyServiceButLiteLLM(), Resolve(), mustLoad() (+30 more)

### Community 53 - "Intent: Build superset from a local image with the MySQL driver"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Build superset from a local image with the MySQL driver, Open questions, Out of scope, Problem, Proposed outcome

### Community 54 - ".Compose"
Cohesion: 0.09
Nodes (33): TestAppContainerFromProjectComposeReachesEveryRunningService(), Definition(), TestDefinitionFailsWhenTheDatabaseServiceIsMissing(), eventually(), mysqlStack(), sendBeatsEvent(), startMySQLReplica(), TestContainersAndLogsSeeARunningService() (+25 more)

### Community 55 - "Intent: Arcane route on the devstack proxy"
Cohesion: 0.29
Nodes (6): Affected users and systems, Constraints, Intent: Arcane route on the devstack proxy, Open questions, Out of scope, Problem

### Community 56 - ".Down"
Cohesion: 0.12
Nodes (25): Acceptance criteria, Affected users and systems, Constraints, Intent: lgtm catalog service with unit tests, Open questions, Out of scope, Problem, Proposed outcome (+17 more)

### Community 57 - "stack/litellm_sync_test.go"
Cohesion: 0.14
Nodes (21): newFakeLiteLLM(), runSync(), TestOllamaBaseIsTheNetworkNameForTheContainerAndHostDockerInternalForTheHost(), TestSyncAddsEachOllamaModelLiteLLMLacksUnderItsBareNameAndPrintsALinePerModel(), TestSyncAddsNothingAndDoesNotEvenAddWhenOllamaHasNoModels(), TestSyncAddsNothingForAModelLiteLLMRoutesUnderItsBareNameFromModels(), TestSyncDoesNotMatchATaggedModelAgainstItsLatestNamedRoute(), TestSyncDoesNotRetryAnAnswerFromLiteLLMItself() (+13 more)

### Community 58 - "io.Writer"
Cohesion: 0.08
Nodes (25): countingCluster, projectService, swarmCluster, main(), Run(), usage(), realSettings(), realDown() (+17 more)

### Community 59 - "litellmWith"
Cohesion: 0.11
Nodes (28): ModelEntry, written, LiteLLMModelNames(), litellmWith(), mustJSON(), TestDefinitionDoesNotFailForAnUnsetKeyVariable(), TestDefinitionPassesOneVariableForEntriesThatShareAKeyVariable(), TestDefinitionPassesTheKeyValueOnlyAsAContainerEnvironmentVariable() (+20 more)

### Community 60 - "catalog.go"
Cohesion: 0.18
Nodes (16): CacheMode, Cloud, Credential, Database, Detail, EnvVar, HostMode, MailMode (+8 more)

### Community 61 - "Intent: Keycloak, OpenFGA and NocoDB services with a database choice"
Cohesion: 0.29
Nodes (6): Constraints, Intent: Keycloak, OpenFGA and NocoDB services with a database choice, Open questions, Out of scope, Problem, Proposed outcome

### Community 62 - "Marshal"
Cohesion: 0.12
Nodes (23): Marshal(), resolved(), TestMarshalKeepsTheOrderOfTheServices(), TestMarshalLeavesOutQueueAndWorkersForN8NWithoutQueueMode(), TestMarshalListsOnlyTheVersionPortsAndCredentialsThatDifferFromTheDefaults(), TestMarshalListsTheModelsOfAService(), TestMarshalOutputLoadsAndResolvesToTheSameSettings(), TestMarshalSetsHostTrueForAServiceOnTheHost() (+15 more)

### Community 63 - ".validate"
Cohesion: 0.18
Nodes (8): Override, CloudNames(), boolValue(), keys(), servicesWith(), validateN8NCredential(), workflowsDir(), httpURL()

### Community 64 - "up"
Cohesion: 0.21
Nodes (16): workerState, IsFlociContainer(), TestIsFlociContainer(), containerOwners(), hasContainers(), serviceStates(), TestServiceStatesIgnoresAOneShotThatFinishedButNotOneThatFailed(), workerStates() (+8 more)

### Community 65 - "checklist_group_test.go"
Cohesion: 0.32
Nodes (15): aiSvcs(), contains(), rowsOf(), TestACollapsedGroupKeepsItsTicksAndShowsHowManyAreSelected(), TestCheckingN8NShowsItsDatabaseChoiceAndQueueModeRightUnderIt(), TestN8NHasNoRowsForWorkersOrWorkflows(), TestPickingPostgreSQLForN8NChecksPostgres(), TestPickingSQLiteAfterQueueModeUnticksQueueMode() (+7 more)

### Community 66 - "Container"
Cohesion: 0.20
Nodes (10): Build, Container, createDatabase(), containerService(), escape(), escapeAll(), ownerPasswordSet(), recordedCredentials() (+2 more)

### Community 67 - "devstack: n8n workflow automation service"
Cohesion: 0.13
Nodes (14): Acceptance criteria, Access and permissions, Business rules, Checklist, Detailed behaviour, devstack: n8n workflow automation service, devstack.yaml, Errors (all exit 1 with `devstack:`) (+6 more)

### Community 68 - "n8nClient"
Cohesion: 0.23
Nodes (6): n8nMessage(), readWorkflow(), readWorkflows(), n8nAPI, n8nClient, n8nWorkflow

### Community 69 - "devstack: LiteLLM AI gateway service"
Cohesion: 0.14
Nodes (13): Acceptance criteria, Access and permissions, Business rules, Detailed behaviour, devstack: LiteLLM AI gateway service, devstack.yaml, Errors (all exit 1 with `devstack:`), Problem (+5 more)

### Community 70 - "supersetConnections"
Cohesion: 0.26
Nodes (10): Proposed outcome, isRunning(), supersetConnections(), running(), TestSupersetConnectionsAreEmptyWhenSupersetIsNotRunning(), TestSupersetConnectionsAreThePostgresAndMySQLWritersByStackNetworkNameWithTheDriverSchemes(), TestSupersetConnectionsIncludeTheReaderOnlyWhenItsContainerRuns(), TestSupersetConnectionsSkipAServiceThatIsNotRunning() (+2 more)

### Community 71 - "N8NCredentials"
Cohesion: 0.27
Nodes (11): N8NCredentials(), byCredentialName(), credentialNames(), TestN8NCredentialForLiteLLMIsOpenAIOnItsProxyURLWithV1(), TestN8NCredentialForTheHostOllamaPointsAtTheHostGateway(), TestN8NCredentialsAreOneForEachRunningServiceInCatalogOrderNamedAfterIt(), TestN8NCredentialsOnlyCoverServicesThatAreRunning(), TestN8NCredentialsUseTheConfiguredCredentialsOfTheRunningServices() (+3 more)

### Community 72 - "File"
Cohesion: 0.22
Nodes (8): File, runningN8N(), AddDatabases(), checkKnown(), projectWith(), TestResolveGivesN8NTheWorkflowsFolderRelativeToTheProjectFolder(), TestResolveRejectsAWorkflowsFolderThatDoesNotExist(), TestResolveRejectsWorkflowsOnAnyServiceButN8N()

### Community 73 - "cachingLiteLLM"
Cohesion: 0.25
Nodes (9): cachingLiteLLM(), liteLLMSettings(), TestDefinitionRecordsTheCacheInLiteLLMsSettingsLabel(), TestLiteLLMWithCacheCachesInTheRedisOfTheStackAtItsNetworkNameAndPort(), TestLiteLLMWithoutCacheHasNoCacheSettings(), TestUpAcceptsCacheWhenRedisIsBeingStartedOrAlreadyRunning(), TestUpFailsForCacheWhenRedisExistsButIsStopped(), TestUpStillFailsNamingRedisForCacheWhenLiteLLMAlreadyExistsAndRedisIsNotInTheStack() (+1 more)

### Community 74 - ".addConnections"
Cohesion: 0.42
Nodes (4): supersetMessage(), connection, supersetAPI, supersetClient

### Community 75 - "Intent: `devstack swarm create` builds a new cluster"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `devstack swarm create` builds a new cluster, Open questions, Out of scope, Problem, Proposed outcome

### Community 76 - "Intent: `swarm create` on an existing cluster"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `swarm create` on an existing cluster, Open questions, Out of scope, Problem, Proposed outcome

### Community 77 - "Intent: lgtm integration tests"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: lgtm integration tests, Open questions, Out of scope, Problem, Proposed outcome

### Community 78 - "inHostOllamaProject"
Cohesion: 0.40
Nodes (5): inHostOllamaProject(), TestOllamaLsFailsSuggestingUpOllamaWhenTheHostOllamaDoesNotAnswer(), TestOllamaLsListsTheHostOllamaOnItsApiPortWhenTheConfigSaysHostAndNoContainerRuns(), TestOllamaLsPrefersARunningContainerOverHostTrue(), TestOllamaPullPullsIntoTheHostOllamaWhenTheConfigSaysHostAndNoContainerRuns()

### Community 79 - "runReaderEntrypoint"
Cohesion: 0.67
Nodes (4): dataDirWith(), runReaderEntrypoint(), TestPostgresReaderEntrypointClonesAgainWhenAnInterruptedCloneLeftPGVersionButNoStandbySignal(), TestPostgresReaderEntrypointKeepsAFinishedClone()

### Community 80 - "CheckModelList"
Cohesion: 0.67
Nodes (3): CheckModelList(), checkModelLists(), TestCheckModelListNamesAgainstTheRunningOllama()

## Knowledge Gaps
- **15 isolated node(s):** `github.com/linkrjr/infrastructure`, `Cluster`, `Pinned Docker Engine on Ubuntu 24.04 nodes`, `Port forwarding from manager-1 via routing mesh`, `Path-style S3 Host: localhost rewrite` (+10 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 240 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **1 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `grafana` connect `.Down` to `devstack`, `Package Imports And Entry`, `testing.T`, `Detailed behaviour`?**
  _High betweenness centrality (0.088) - this node is a cross-community bridge._
- **Are the 259 inferred relationships involving `run()` (e.g. with `Run()` and `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()`) actually correct?**
  _`run()` has 259 INFERRED edges - model-reasoned connections that need verification._
- **What connects `github.com/linkrjr/infrastructure`, `Cluster`, `Pinned Docker Engine on Ubuntu 24.04 nodes` to the rest of the system?**
  _15 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `inProjectWithContainers` be split into smaller, more focused modules?**
  _Cohesion score 0.09324009324009325 - nodes in this community are weakly interconnected._
- **Why does `Services` connect `devstack` to `.Down`?**
  _High betweenness centrality (0.034) - this node is a cross-community bridge._
- **Are the 85 inferred relationships involving `inProjectWithContainers()` (e.g. with `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()` and `TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists()`) actually correct?**
  _`inProjectWithContainers()` has 85 INFERRED edges - model-reasoned connections that need verification._
- **Should `config/config_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.09990749306197964 - nodes in this community are weakly interconnected._