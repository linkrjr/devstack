# Graph Report - attempt-to-setup-docker-swarm-cIuxter  (2026-11-12)

## Corpus Check
- 76 files · ~58,801 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 2 file(s) not represented in the graph (top: (none) 2)

## Summary
- 864 nodes · 3604 edges · 26 communities (25 shown, 1 thin omitted)
- Extraction: 83% EXTRACTED · 17% INFERRED · 0% AMBIGUOUS · INFERRED: 624 edges (avg confidence: 0.85)
- Token cost: 84,452 input · 21,113 output

## Community Hubs (Navigation)
- CLI Command Tests
- Package Imports And Entry
- Project Config Validation
- HTTP And Ollama Host Tests
- Config Compose Host Ollama Docs
- Service Additions Intents
- Catalog Tests
- Compose Definition
- Interactive Checklist
- CLI Dispatch
- Ollama Models CLI
- Model Pull And Proxy Sync
- Floci And Hostnames
- Config Create And Env
- Stack Integration Tests
- Compose PS And Logs
- Catalog Service Model
- Resolved Service Specs
- Catalog Types
- MySQL Reader Entrypoint
- Down Command
- Template Rendering
- Global Config
- Postgres Reader Entrypoint
- Recorded Settings
- Module Root

## God Nodes (most connected - your core abstractions)
1. `run()` - 129 edges
2. `inProjectWithContainers()` - 87 edges
3. `healthy()` - 65 edges
4. `Resolve()` - 55 edges
5. `Resolved` - 46 edges
6. `byName()` - 40 edges
7. `Load()` - 39 edges
8. `up()` - 39 edges
9. `writeConfig()` - 38 edges
10. `spec()` - 36 edges

## Surprising Connections (you probably didn't know these)
- `devstack-swarm docker context` --semantically_similar_to--> `Per-project stack isolation`  [INFERRED] [semantically similar]
  docs/specs/devstack-swarm-lima.md → README.md
- `devstack status` --implements--> `Intent T6: status, env and logs commands`  [INFERRED]
  README.md → intent/2026-11-01-status-env-logs-commands.md
- `devstack logs` --implements--> `Intent T6: status, env and logs commands`  [INFERRED]
  README.md → intent/2026-11-01-status-env-logs-commands.md
- `devstack list` --implements--> `Intent T1: scaffold CLI, service catalog and list`  [INFERRED]
  README.md → intent/2026-11-01-scaffold-cli-catalog-and-list.md
- `main()` --calls--> `Run()`  [EXTRACTED]
  cmd/devstack/main.go → internal/cli/cli.go

## Import Cycles
- None detected.

## Hyperedges (group relationships)
- **devstack v1 task DAG (T1-T7 intents)** — intent_2026_11_01_scaffold_cli_catalog_and_list_intent, intent_2026_11_01_project_config_and_service_resolution_intent, intent_2026_11_01_docker_check_and_project_stack_intent, intent_2026_11_01_up_command_intent, intent_2026_11_01_down_command_intent, intent_2026_11_01_status_env_logs_commands_intent, intent_2026_11_01_interactive_checklist_intent [EXTRACTED 1.00]
- **Checklist sub-option rows (replication, host Ollama, floci cloud/regions)** — readme_interactive_checklist, readme_read_replicas, readme_ollama_on_host, readme_floci, docs_specs_devstack_config_compose_host_ollama_checklist_sub_options [EXTRACTED 1.00]
- **Hostname routing through shared Traefik proxy** — readme_devstack_proxy, docs_specs_floci_clouds_and_proxy_traefik_proxy, docs_specs_floci_clouds_and_proxy_localhost_hostnames, readme_project_compose, readme_global_config [INFERRED 0.85]
- **Read replica support across postgres, mysql and checklist** — intent_2026_11_02_postgres_read_replica_replication_seam, intent_2026_11_02_postgres_read_replica_postgres_reader, intent_2026_11_02_mysql_read_replica_mysql_reader, intent_2026_11_02_checklist_replica_prompt_read_replica_prompt, intent_2026_11_03_checklist_sub_options_checklist_sub_options, intent_2026_11_02_postgres_read_replica_replica_config_key [EXTRACTED 1.00]
- **Host Ollama integration across commands** — intent_2026_11_03_host_ollama_mode_host_ollama_mode, intent_2026_11_03_host_ollama_mode_host_config_key, intent_2026_11_03_host_gateway_and_kafka_internal_listener_host_gateway_mapping, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_project_compose_project_compose_command, intent_2026_11_03_config_create_config_create_command [INFERRED 0.85]
- **Ollama model management** — intent_2026_11_02_add_ollama_service_and_models_key_models_config_key, intent_2026_11_02_pull_ollama_models_during_up_model_pull_during_up, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_ollama_ls_and_pull_ollama_go_client [INFERRED 0.85]

## Communities (26 total, 1 thin omitted)

### Community 0 - "CLI Command Tests"
Cohesion: 0.05
Nodes (155): appCompose, startCall, run(), TestCommandFailsBeforeRunningWhenDockerIsUnavailable(), TestCommandRunsWhenDockerIsAvailable(), TestHelpFlagsPrintUsageToStdoutAndExitZero(), TestListNotesThatTheMySQLReaderPortIsUsedOnlyWithReplication(), TestListNotesThatTheReaderPortIsUsedOnlyWithReplication() (+147 more)

### Community 1 - "Package Imports And Entry"
Cohesion: 0.18
Nodes (11): command, written, TestMain(), proxyDefinition(), TestMain(), TestProxyDefinitionPublishesOnBothLoopbacksAndServesTheDashboard(), composeDependency, composeFile (+3 more)

### Community 2 - "Project Config Validation"
Cohesion: 0.07
Nodes (68): File, Override, TestFlociWritesItsStateToDiskInsteadOfMemory(), CloudNames(), boolValue(), checkKnown(), keys(), Load() (+60 more)

### Community 3 - "HTTP And Ollama Host Tests"
Cohesion: 0.08
Nodes (61): exposedOllama(), tagsJSON(), TestHostModelsListsTheModelsOfTheHostOllama(), TestModelsIsEmptyWhenTheServerHasNoModels(), TestModelsListsNameSizeAndModifiedLikeOllamaListThroughTheProxy(), serveOllama(), TestCheckProxyPortAcceptsThePortTheProxyAlreadyHas(), portConflicts() (+53 more)

### Community 4 - "Config Compose Host Ollama Docs"
Cohesion: 0.06
Nodes (67): Checklist sub-option rows, config create, Host Ollama mode, Host API and in-container reachability checks, Kafka second in-network listener, ollama ls / ollama pull, project compose, Spec: config create, checklist sub-options, project compose, host Ollama (+59 more)

### Community 5 - "Service Additions Intents"
Cohesion: 0.07
Nodes (48): Intent: Add mongodb catalog service, mongodb catalog service, MONGODB_URL env key, docs/specs/more-services.md, Intent: Add mysql catalog service (single node), mysql catalog service, MYSQL_URL env key, Intent: Add ollama catalog service and models config key (+40 more)

### Community 6 - "Catalog Tests"
Cohesion: 0.11
Nodes (36): byName(), containerByName(), logstashEnv(), TestActiveContainersAreAWriterAndAReaderWhenReplicating(), TestActiveContainersAreTheSingleNodeOnesWhenNotReplicating(), TestContainerRefAppendsTagSuffixToVersion(), TestKafkaBrokerNamesItsInNetworkPortAndOtherServicesHaveNone(), TestKibanaPasswordIsRenderedAsAJSONStringSoQuotesAndBackslashesSurvive() (+28 more)

### Community 7 - "Compose Definition"
Cohesion: 0.15
Nodes (34): definition(), replicating(), spec(), TestDefinitionAddsAReaderWithItsOwnVolumeAndPortWhenReplicating(), TestDefinitionAdvertisesKafkaToTheHostAndToTheStackNetwork(), TestDefinitionContainsOnlyTheRequestedServices(), TestDefinitionCreatesOneComposeServiceForEveryContainerOfAService(), TestDefinitionEscapesDollarSignsInEntrypointsSoComposeDoesNotInterpolateThem() (+26 more)

### Community 8 - "Interactive Checklist"
Cohesion: 0.13
Nodes (23): keyReader, row, subOption, cloudKey(), fit(), interactiveChoose(), runChecklist(), subOptions() (+15 more)

### Community 9 - "CLI Dispatch"
Cohesion: 0.11
Nodes (24): main(), expose(), list(), Run(), usage(), down(), realDown(), streamLogs() (+16 more)

### Community 10 - "Ollama Models CLI"
Cohesion: 0.12
Nodes (17): realListModels(), lastLine(), Model, hostOllama(), HostOllamaReachable(), humanAge(), humanBytes(), HostModels() (+9 more)

### Community 11 - "Model Pull And Proxy Sync"
Cohesion: 0.18
Nodes (9): TestPullModelsPullsOnlyTheRequestedModelsIntoTheSpecsOllama(), hasCall(), proxyRunner(), TestCheckHostClashRejectsAHostnameAnotherProjectServes(), TestSyncProxyAttachesItToEachRoutedProjectUnderItsHostnames(), TestSyncProxyReattachesAProjectWhoseHostnamesChanged(), TestSyncProxyRemovesTheProxyWhenNoProjectNeedsIt(), TestNetworkIsTheProjectsDefaultComposeNetwork() (+1 more)

### Community 12 - "Floci And Hostnames"
Cohesion: 0.18
Nodes (18): HostName(), CloudByName(), Clouds(), Floci(), RegionEnvKey(), routeAddr(), routeURL(), renderEnv() (+10 more)

### Community 13 - "Config Create And Env"
Cohesion: 0.12
Nodes (21): projectService, IsFlociContainer(), TestIsFlociContainer(), configCommand(), configCreate(), realSettings(), TestEnvLineQuotesValuesWithSemicolons(), containerOwners() (+13 more)

### Community 14 - "Stack Integration Tests"
Cohesion: 0.21
Nodes (19): TestAppContainerFromProjectComposeReachesEveryRunningService(), Definition(), eventually(), mysqlStack(), sendBeatsEvent(), startMySQLReplica(), TestContainersAndLogsSeeARunningService(), TestContainersResolveHostDockerInternalAndKafkaServesTheHostAndTheStackNetwork() (+11 more)

### Community 15 - "Compose PS And Logs"
Cohesion: 0.12
Nodes (18): outputting(), TestContainersAsksComposeForEveryContainerOfTheProjectIncludingStoppedOnes(), TestContainersIsEmptyWhenTheProjectHasNone(), TestContainersParsesOneRecordPerLineOfComposePs(), TestLogsFollowsTheNamedComposeServices(), TestLogsWithNoServicesFollowsTheWholeProject(), check(), recorder() (+10 more)

### Community 16 - "Catalog Service Model"
Cohesion: 0.15
Nodes (15): Port, All(), Container, Route, TestAllReturnsEveryV1ServiceInOrder(), TestDefaultHostPortsDoNotCollideAcrossServices(), TestEveryServiceHasTheDataLaterCommandsNeed(), TestOnlyOllamaDeclaresDefaultModels() (+7 more)

### Community 17 - "Resolved Service Specs"
Cohesion: 0.23
Nodes (10): Resolved, needsProxy(), routes(), allHealthy(), checkNoHostContainers(), containerStates(), containsState(), notHealthy() (+2 more)

### Community 18 - "Catalog Types"
Cohesion: 0.29
Nodes (9): Cloud, Credential, HostMode, Replica, Detail, EnvVar, Service, TestMySQLReplicatingConnectionShowsWriterAndReaderURLsAndEnvAddsTheReaderURL() (+1 more)

### Community 19 - "MySQL Reader Entrypoint"
Cohesion: 0.14
Nodes (14): replicationPassword(), runMySQLReaderEntrypoint(), TestMySQLReaderCopiesTheWritersDataBeforeReplicatingWhenNotYetConfigured(), TestMySQLReaderCopyDoesNotExpandGlobsInADatabaseName(), TestMySQLReaderCopyDoesNotReadADatabaseNameStartingWithADashAsAnOption(), TestMySQLReaderCopyKeepsADatabaseNameWithASpaceInOneArgument(), TestMySQLReaderCopyListsDatabaseNamesRaw(), TestMySQLReaderCopyReportsEachFailedAttemptSoTheLogsShowWhy() (+6 more)

### Community 20 - "Down Command"
Cohesion: 0.24
Nodes (11): downRunner(), TestDownRemovesTheProjectContainersButKeepsItsVolumes(), TestDownReportsWhatItRemovedAndWhetherDataWasKept(), TestDownReturnsTheComposeError(), TestDownSaysNothingIsRunningAndSkipsComposeDownWhenThereAreNoContainers(), TestDownStopsBeforeDownWhenListingContainersFails(), TestDownWithVolumesAlsoDeletesTheProjectVolumes(), TestDownWithVolumesStillDeletesVolumesWhenNoContainersExist() (+3 more)

### Community 21 - "Template Rendering"
Cohesion: 0.39
Nodes (8): Values, Render(), exposed(), TestEveryContainerEnvRendersWithDefaultValues(), TestEveryTemplateRendersWithDefaultValues(), TestOllamaDefaultsToLlama32AndRendersItsAPIAndModelDetails(), TestOllamaEnvPrintsOllamaHost(), renderInNetwork()

### Community 22 - "Global Config"
Cohesion: 0.47
Nodes (6): Global, TestLoadGlobalDefaultsTheProxyPortTo80(), TestLoadGlobalReadsTheProxyPort(), TestLoadGlobalRejectsBadFiles(), withGlobal(), LoadGlobal()

### Community 23 - "Postgres Reader Entrypoint"
Cohesion: 0.67
Nodes (4): dataDirWith(), runReaderEntrypoint(), TestPostgresReaderEntrypointClonesAgainWhenAnInterruptedCloneLeftPGVersionButNoStandbySignal(), TestPostgresReaderEntrypointKeepsAFinishedClone()

### Community 24 - "Recorded Settings"
Cohesion: 0.67
Nodes (3): scripted(), TestSettingsIsEmptyWithoutInspectingWhenTheProjectHasNoContainers(), TestSettingsReadsTheRecordedSettingsOfEachServiceFromItsContainerLabels()

## Knowledge Gaps
- **14 isolated node(s):** `github.com/linkrjr/infrastructure`, `devstack.settings container label`, `~/.config/devstack/config.yaml (proxy port)`, `Port forwarding from manager-1 via routing mesh`, `Pinned Docker Engine on Ubuntu 24.04 nodes` (+9 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 34 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **1 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Resolved` connect `Resolved Service Specs` to `CLI Command Tests`, `Package Imports And Entry`, `Project Config Validation`, `HTTP And Ollama Host Tests`, `Compose Definition`, `CLI Dispatch`, `Ollama Models CLI`, `Model Pull And Proxy Sync`, `Floci And Hostnames`, `Config Create And Env`, `Stack Integration Tests`, `Catalog Service Model`, `Catalog Types`, `Template Rendering`?**
  _High betweenness centrality (0.029) - this node is a cross-community bridge._
- **Are the 119 inferred relationships involving `run()` (e.g. with `Run()` and `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()`) actually correct?**
  _`run()` has 119 INFERRED edges - model-reasoned connections that need verification._
- **What connects `github.com/linkrjr/infrastructure`, `devstack.settings container label`, `~/.config/devstack/config.yaml (proxy port)` to the rest of the system?**
  _14 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `CLI Command Tests` be split into smaller, more focused modules?**
  _Cohesion score 0.05182708383090518 - nodes in this community are weakly interconnected._
- **Why does `Resolve()` connect `Project Config Validation` to `Package Imports And Entry`, `HTTP And Ollama Host Tests`, `CLI Dispatch`, `Floci And Hostnames`, `Config Create And Env`, `Catalog Service Model`, `Resolved Service Specs`?**
  _High betweenness centrality (0.018) - this node is a cross-community bridge._
- **Are the 41 inferred relationships involving `inProjectWithContainers()` (e.g. with `TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer()` and `TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists()`) actually correct?**
  _`inProjectWithContainers()` has 41 INFERRED edges - model-reasoned connections that need verification._
- **Should `Project Config Validation` be split into smaller, more focused modules?**
  _Cohesion score 0.07059607059607059 - nodes in this community are weakly interconnected._