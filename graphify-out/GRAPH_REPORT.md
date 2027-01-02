# Graph Report - homepage-dashboard  (2027-01-02)

## Corpus Check
- 693 files · ~244,067 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 19 file(s) not represented in the graph (top: (none) 11, .example 5, .lock 1)

## Summary
- 3854 nodes · 13792 edges · 552 communities (153 shown, 399 thin omitted)
- Extraction: 81% EXTRACTED · 19% INFERRED · 0% AMBIGUOUS · INFERRED: 2586 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `bf2fd3e0`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- healthy
- Package Imports And Entry
- config/config_test.go
- up
- Config Compose Host Ollama Docs
- Service Additions Intents
- catalog_test.go
- spec
- runChecklist
- checkLima
- ollamaAPI
- devstack: Arcane on the local Swarm cluster
- Floci And Hostnames
- Cluster
- run
- withFakeOllama
- createCluster
- Resolved
- status_arcane_test.go
- Intent: `devstack swarm start` and `swarm stop`
- arcane_start_test.go
- arcane_repair_test.go
- create_test.go
- homepage_test.go
- evals/generate.ts
- deploy
- integration
- withContainers
- Intent: `devstack swarm` command, Lima checks, status and delete
- up
- context.Context
- swarm_vm_test.go
- devstack
- node-ts/project/package.json
- serveOllama
- testing.T
- .Down
- route_test.go
- Detailed behaviour
- Detailed behaviour
- Intent: Local image build support in up
- Values
- label
- api/package.json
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
- TestLGTMStackServesGrafanaAndStoresOTLPTelemetry
- signedInFake
- io.Writer
- litellmWith
- catalog.go
- Intent: Keycloak, OpenFGA and NocoDB services with a database choice
- Marshal
- .validate
- decoy/project/package.json
- worker/package.json
- All
- devstack: n8n workflow automation service
- n8nAPI
- devstack: LiteLLM AI gateway service
- supersetConnections
- N8NCredentials
- cache.ts
- tasks.py
- .addConnections
- Intent: `devstack swarm create` builds a new cluster
- Intent: `swarm create` on an existing cluster
- Intent: lgtm integration tests
- apAPI
- devstack: shared stack with a Homepage dashboard
- composeDown
- spring
- test
- devstack: Activepieces workflow automation service
- check-dist.ts
- ActivepiecesConnections
- site/package.json
- db
- monorepo/project/package.json
- steps
- datasource
- go/project/main.go
- e2e.ts
- stack/up_test.go
- devstack command shortcuts and help
- devstack-init: set up a project's local services from its code
- api/src/index.ts
- Answer key: go
- Detection signals
- devstack/SKILL.md
- approval-decoy-baseline/case.yaml
- approval-decoy/case.yaml
- approval-go-baseline/case.yaml
- approval-go/case.yaml
- approval-monorepo-baseline/case.yaml
- approval-monorepo/case.yaml
- approval-node-ts-baseline/case.yaml
- approval-node-ts/case.yaml
- approval-nothing-baseline/case.yaml
- approval-nothing/case.yaml
- approval-python-baseline/case.yaml
- approval-python/case.yaml
- approval-spring-baseline/case.yaml
- approval-spring/case.yaml
- e2e-decoy-baseline/case.yaml
- e2e-decoy/case.yaml
- e2e-node-ts-baseline/case.yaml
- e2e-node-ts/case.yaml
- Answer key: decoy
- Answer key: node-ts
- Answer key: python
- Answer key: spring
- devstack-init/SKILL.md
- LiteLLM
- analytics.ts
- Answer key: monorepo
- mysqlStack
- readme.ts
- liteLLMRoutes
- Docker Swarm on Lima
- clickhouse
- Manual steps
- OrdersApplication.java
- logger/package.json
- turbo.json
- Answer key: nothing
- .SyncShared
- Project config: `devstack.yaml`
- Install
- Services
- .swarmNodeNames
- approval-decoy-baseline/scaffold.sh
- approval-decoy/scaffold.sh
- approval-go-baseline/scaffold.sh
- approval-go/scaffold.sh
- approval-monorepo-baseline/scaffold.sh
- approval-monorepo/scaffold.sh
- approval-node-ts-baseline/scaffold.sh
- approval-node-ts/scaffold.sh
- approval-nothing-baseline/scaffold.sh
- approval-nothing/scaffold.sh
- approval-python-baseline/scaffold.sh
- approval-python/scaffold.sh
- approval-spring-baseline/scaffold.sh
- approval-spring/scaffold.sh
- e2e-decoy-baseline/scaffold.sh
- e2e-decoy/scaffold.sh
- e2e-node-ts-baseline/scaffold.sh
- e2e-node-ts/scaffold.sh
- project/README.md
- com.example:orders-service
- example.com/eventsink
- example.com/wordcount
- ledger
- devstack documentation site on GitHub Pages
- shared_integration_test.go
- projectWith
- Documentation site
- scripts
- tsconfig.json
- homepage_labels_test.go
- index.mdx
- github.com/linkrjr/devstack
- simLima
- hero-style.test.ts
- Landing page AI hero background
- dashboard_test.go
- runner
- check
- Hero background prompt
- TestResolveAcceptsAnActivepiecesPasswordOfEightToSixtyFourCharsWithEveryKindOfCharacter

## God Nodes (most connected - your core abstractions)
1. `run()` - 316 edges
2. `healthy()` - 175 edges
3. `inProjectWithContainers()` - 151 edges
4. `spec()` - 128 edges
5. `Resolved` - 123 edges
6. `Resolve()` - 120 edges
7. `inProject()` - 103 edges
8. `byName()` - 100 edges
9. `definition()` - 95 edges
10. `createCluster()` - 93 edges

## Surprising Connections (you probably didn't know these)
- `Business rules` --references--> `grafana`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/stack/lgtm_integration_test.go
- `list` --references--> `grafana`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/stack/lgtm_integration_test.go
- `Services` --references--> `grafana`  [INFERRED]
  skills/devstack/devstack-readme.md → internal/stack/lgtm_integration_test.go
- `Constraints` --references--> `grafana`  [INFERRED]
  intent/2026-11-20-lgtm-catalog-service.md → internal/stack/lgtm_integration_test.go
- `Acceptance criteria` --references--> `grafana`  [INFERRED]
  docs/specs/grafana-lgtm.md → internal/stack/lgtm_integration_test.go

## Import Cycles
- None detected.

## Hyperedges (group relationships)
- **Checklist sub-option rows (replication, host Ollama, floci cloud/regions)** — readme_interactive_checklist, readme_read_replicas, readme_ollama_on_host, readme_floci, docs_specs_devstack_config_compose_host_ollama_checklist_sub_options [EXTRACTED 1.00]
- **devstack v1 task DAG (T1-T7 intents)** — intent_2026_11_01_scaffold_cli_catalog_and_list_intent, intent_2026_11_01_project_config_and_service_resolution_intent, intent_2026_11_01_docker_check_and_project_stack_intent, intent_2026_11_01_up_command_intent, intent_2026_11_01_down_command_intent, intent_2026_11_01_status_env_logs_commands_intent, intent_2026_11_01_interactive_checklist_intent [EXTRACTED 1.00]
- **Read replica support across postgres, mysql and checklist** — intent_2026_11_02_postgres_read_replica_replication_seam, intent_2026_11_02_postgres_read_replica_postgres_reader, intent_2026_11_02_mysql_read_replica_mysql_reader, intent_2026_11_02_checklist_replica_prompt_read_replica_prompt, intent_2026_11_03_checklist_sub_options_checklist_sub_options, intent_2026_11_02_postgres_read_replica_replica_config_key [EXTRACTED 1.00]
- **Host Ollama integration across commands** — intent_2026_11_03_host_ollama_mode_host_ollama_mode, intent_2026_11_03_host_ollama_mode_host_config_key, intent_2026_11_03_host_gateway_and_kafka_internal_listener_host_gateway_mapping, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_project_compose_project_compose_command, intent_2026_11_03_config_create_config_create_command [INFERRED 0.85]
- **Ollama model management** — intent_2026_11_02_add_ollama_service_and_models_key_models_config_key, intent_2026_11_02_pull_ollama_models_during_up_model_pull_during_up, intent_2026_11_03_ollama_ls_and_pull_ollama_command, intent_2026_11_03_ollama_ls_and_pull_ollama_go_client [INFERRED 0.85]
- **Hostname routing through shared Traefik proxy** — readme_devstack_proxy, docs_specs_floci_clouds_and_proxy_traefik_proxy, docs_specs_floci_clouds_and_proxy_localhost_hostnames, readme_project_compose, readme_global_config [INFERRED 0.85]

## Communities (552 total, 399 thin omitted)

### Community 0 - "healthy"
Cohesion: 0.06
Nodes (115): TestConfigCreateKeepsActivepiecesFlowsFolderAndPasswordFromTheExistingFile(), TestConfigCreateWritesActivepiecesDatabaseQueueAndWorkersAndCredentialsOnlyWhereTheyDiffer(), TestConfigCreateWritesNoWorkersForTheDefaultOfOneAndNothingForAPlainActivepieces(), TestConfigCreateWritesTheFlowsFolderActivepiecesWasStartedWith(), TestConfigCreateWritesTheVersionWhenItDiffers(), TestConfigCreateNotesThatActivepiecesOverriddenAdminPasswordIsNotRecorded(), TestEnvPrintsAConfiguredActivepiecesAdmin(), TestStatusListsActivepiecesWorkersWithTheirStateAndTheQueueMode() (+107 more)

### Community 1 - "Package Imports And Entry"
Cohesion: 0.23
Nodes (6): command, TestMain(), TestMain(), newPassword(), pick(), pullEvent

### Community 2 - "config/config_test.go"
Cohesion: 0.12
Nodes (40): Load(), TestLoadFailsWhenTheFileIsUnreadable(), TestLoadRejectsAFileWithMoreThanOneYAMLDocument(), TestLoadRejectsInvalidFilesNamingTheFile(), TestLoadReturnsNilWhenThereIsNoConfigFile(), TestLoadTreatsAnEmptyFileAsNoServices(), TestResolveAcceptsAForgejoPasswordOfExactlyTheMinimumLength(), TestResolveAcceptsAnElkPasswordOverride() (+32 more)

### Community 3 - "up"
Cohesion: 0.14
Nodes (27): TestUpFailsBeforeStartingAnythingNamingRedisAndQueueWhenActivepiecesQueueModeHasNoRedis(), TestUpAcceptsCacheWhenRedisIsBeingStartedOrAlreadyRunning(), TestUpDoesNotRequireRedisWithoutCache(), TestUpFailsBeforeStartingAnythingNamingRedisWhenCacheHasNoRedis(), TestUpFailsForCacheWhenRedisExistsButIsStopped(), TestUpStillFailsNamingRedisForCacheWhenLiteLLMAlreadyExistsAndRedisIsNotInTheStack(), TestUpDoesNotSuggestALongerTimeoutForOtherServices(), TestUpDoesNotNoteNoModelsWhenAnAlreadyRunningOllamaIsRouted() (+19 more)

### Community 4 - "Config Compose Host Ollama Docs"
Cohesion: 0.05
Nodes (69): Checklist sub-option rows, config create, Host Ollama mode, Host API and in-container reachability checks, Kafka second in-network listener, ollama ls / ollama pull, project compose, Spec: config create, checklist sub-options, project compose, host Ollama (+61 more)

### Community 5 - "Service Additions Intents"
Cohesion: 0.06
Nodes (53): Intent: Add mongodb catalog service, mongodb catalog service, MONGODB_URL env key, docs/specs/more-services.md, Intent: Add mysql catalog service (single node), mysql catalog service, MYSQL_URL env key, Intent: Add ollama catalog service and models config key (+45 more)

### Community 6 - "catalog_test.go"
Cohesion: 0.04
Nodes (114): TestActivepiecesEnvAndConnectionDetails(), TestActivepiecesHasAnAdminLoginWithDefaults(), TestActivepiecesIsServedOnlyThroughTheProxyAtItsOwnHostname(), TestActivepiecesKeepsItsDataInAVolume(), TestActivepiecesKeepsItsDataInPGliteOrThePostgresDatabaseNamedActivepieces(), TestActivepiecesQueueModeUsesRedisAndAllowsOneToEightWorkers(), TestActivepiecesSendsItsEmailToMailpitsSMTPPortOnTheStackNetwork(), TestEveryActivepiecesContainerIncludesTheWorkersTheServiceCanRun() (+106 more)

### Community 7 - "spec"
Cohesion: 0.05
Nodes (95): activepiecesSpec(), queuedActivepieces(), TestDefinitionGivesActivepiecesFixedSecretsThatDoNotChangeBetweenRuns(), TestDefinitionGivesActivepiecesNoWorkersOutsideQueueMode(), TestDefinitionKeepsTheMailSettingOfAnActivepiecesAlreadyCreatedWithIt(), TestDefinitionNeverPutsTheActivepiecesPasswordInTheContainerEnvironmentOrLabels(), TestDefinitionPointsActivepiecesAtTheActivepiecesDatabaseOnPostgresAfterCreatingIt(), TestDefinitionRunsActivepiecesBehindTheProxyWithNoHostPort() (+87 more)

### Community 8 - "runChecklist"
Cohesion: 0.06
Nodes (67): keyReader, row, subOption, aiAgentSvcs(), TestActivepiecesHasNoRowsForWorkersOrFlows(), TestCheckingActivepiecesShowsItsDatabaseChoiceAndQueueModeRightUnderIt(), TestPickingPostgreSQLForActivepiecesChecksPostgres(), TestTheAIAgentsGroupHoldsN8NThenActivepieces() (+59 more)

### Community 9 - "checkLima"
Cohesion: 0.20
Nodes (12): parseCreateFlags(), parseStartFlags(), realSwarm(), swarmCommand(), CheckLima(), checkLima(), execRunner(), execStdinRunner() (+4 more)

### Community 10 - "ollamaAPI"
Cohesion: 0.33
Nodes (4): humanAge(), humanBytes(), pullFailed(), ollamaAPI

### Community 11 - "devstack: Arcane on the local Swarm cluster"
Cohesion: 0.22
Nodes (8): Acceptance criteria, Access and permissions, Business rules, Detailed behaviour, devstack: Arcane on the local Swarm cluster, Problem, Scope, User stories

### Community 12 - "Floci And Hostnames"
Cohesion: 0.14
Nodes (23): TestEveryServiceHasADashboardIcon(), CloudByName(), Clouds(), Floci(), flociDash(), flociUI(), RegionEnvKey(), routeAddr() (+15 more)

### Community 13 - "Cluster"
Cohesion: 0.09
Nodes (21): arcaneError(), newArcaneLogin(), randomHex(), startAdvice(), startError(), nodesOf(), parseSize(), arcaneChoice() (+13 more)

### Community 14 - "run"
Cohesion: 0.06
Nodes (77): startCall, TestUpFromTheChecklistWithoutTheDatabaseTickedStartsActivepiecesOnPGlite(), TestUpFromTheChecklistWithQueueModeTickedStartsActivepiecesInQueueModeWithOneWorker(), activepiecesOf(), TestUpSaysActivepiecesEmailsGoToMailpitWhenMailpitIsBeingStartedOrAlreadyRuns(), TestUpSendsNoActivepiecesEmailWhenMailpitIsAbsent(), run(), TestUpPrintsNoDashboardURLForAStackOnTheHostOnly() (+69 more)

### Community 15 - "withFakeOllama"
Cohesion: 0.18
Nodes (11): TestOllamaLsFailsSuggestingUpOllamaWhenTheOllamaContainerIsStopped(), TestOllamaLsFailsSuggestingUpOllamaWhenThereIsNoOllamaContainer(), TestOllamaLsFailsWithTheListingErrorWhenOllamaCannotBeListed(), TestOllamaLsPrintsAModelTableWithNameSizeAndModified(), TestOllamaLsPrintsNoModelsAndExitsZeroWhenThereAreNone(), TestOllamaPullFailsSuggestingUpOllamaAndPullsNothingWhenOllamaIsNotRunning(), TestOllamaPullFailsWithThePullError(), TestOllamaPullPullsTheNamedModelsInOrderOnceEach() (+3 more)

### Community 16 - "createCluster"
Cohesion: 0.07
Nodes (88): TestCreateAsksArcaneForOneEnrollmentTokenPerOtherNodeUsingTheSavedAPIKey(), TestCreateBindsAgainUntilArcaneHasBoundEverySwarmNode(), TestCreateBindsTheAgentsToTheirSwarmNodesOnceEveryAgentIsConnected(), TestCreateEndsTheAgentWaitWithTheLastArcaneErrorWhenTheAgentListFailsForTheWholeWait(), TestCreateFailsNamingEveryNodeWhoseAgentNeverConnects(), TestCreateFailsNamingTheFirstManagerWhenTheAgentsCannotBeBoundToTheirNodes(), TestCreateFailsNamingTheNodeAndThePullWhenTheAgentImageCannotBePulled(), TestCreateFailsNamingTheNodeAndTheStartWhenTheAgentCannotBeStarted() (+80 more)

### Community 17 - "Resolved"
Cohesion: 0.05
Nodes (49): apImport, apSync, n8nImport, syncCall, Resolved, printConnectionDetails(), printDashboard(), CheckModelList() (+41 more)

### Community 18 - "status_arcane_test.go"
Cohesion: 0.11
Nodes (49): arcaneCell(), arcaneCluster(), arcaneStatus(), statusOf(), TestStatusAddsAnArcaneColumnWhenTheClusterHasArcane(), TestStatusAddsNoNoteWhenTheAgentListIsRead(), TestStatusAsksArcaneForTheAgentsWithTheSavedAPIKey(), TestStatusAsksNoAgentListOfAClusterWithoutAgentNodes() (+41 more)

### Community 19 - "Intent: `devstack swarm start` and `swarm stop`"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `devstack swarm start` and `swarm stop`, Open questions, Out of scope, Problem, Proposed outcome

### Community 20 - "arcane_start_test.go"
Cohesion: 0.10
Nodes (50): agentStates(), startWith(), stoppedArcaneCluster(), stuckAgents(), TestStartAddsTheArcaneRoute(), TestStartAddsTheRouteEvenWhenArcaneDoesNotAnswer(), TestStartAddsTheRouteOnTheRecordedLocalContextWhileTheSwarmContextIsCurrent(), TestStartBindsTheSwarmNodesAgainAfterEnrollingAnAgentAgain() (+42 more)

### Community 21 - "arcane_repair_test.go"
Cohesion: 0.11
Nodes (45): finishedArcaneCluster(), rerun(), rerunErr(), TestCreateRerunAfterRepairingANodeAddsTheRoute(), TestCreateRerunBindsTheNodesAgainAfterEnrollingTheRecreatedNodesAgent(), TestCreateRerunDeletesEveryStaleAgentEntryOfANodeWhoseAgentContainerIsGone(), TestCreateRerunDeletesTheStaleAgentEntriesBeforeEnrollingTheNodesAgentAgain(), TestCreateRerunDoesNotEnrollARunningAgentAgainWhileItIsConnected() (+37 more)

### Community 22 - "create_test.go"
Cohesion: 0.13
Nodes (31): TestCreateRerunOnAClusterWithNoArcaneRunsNoArcaneStep(), noArcane(), template(), defaults3(), healthyCluster(), TestCreateFailsNamingTheNodeWhenItsStaleEntryCannotBeRemoved(), TestCreateFailsNamingTheStaleManagerWhenItCannotBeDemoted(), TestCreateFailsSuggestingDeleteWhenNoManagerSurvives() (+23 more)

### Community 23 - "homepage_test.go"
Cohesion: 0.15
Nodes (18): dockerFilterConf(), homepageConfigDir(), homepageSettings(), homepageDir(), sharedFile(), TestDockerFilterConfShowsOnlyDevstackContainersAndRefusesWrites(), TestSharedDefinitionAllowsTheDashboardHostWithAndWithoutThePort(), TestSharedDefinitionGivesHomepageOnlyAFilteredViewOfDocker() (+10 more)

### Community 24 - "evals/generate.ts"
Cohesion: 0.14
Nodes (25): Answer, answerKey(), anyOf(), approvalCase(), Case, casesDir, E2E, e2eCase() (+17 more)

### Community 25 - "deploy"
Cohesion: 0.05
Nodes (40): name, runs-on, steps, timeout-minutes, concurrency, cancel-in-progress, group, environment (+32 more)

### Community 26 - "integration"
Cohesion: 0.06
Nodes (34): concurrency, cancel-in-progress, group, integration, default, description, if, name (+26 more)

### Community 27 - "withContainers"
Cohesion: 0.09
Nodes (50): projectWithFlows(), TestUpAddsActivepiecesConnectionsEvenWhenThatUpDidNotStartActivepieces(), TestUpAddsActivepiecesConnectionsForTheRunningServicesWhenActivepiecesRuns(), TestUpAddsNoActivepiecesConnectionsWhenActivepiecesIsNotRunning(), TestUpCreatesTheActivepiecesAdminWithTheLoginTheContainerWasCreatedWith(), TestUpExitsWithAnErrorPerFlowFileThatCannotBeImported(), TestUpExitsWithAnErrorWhenAnActivepiecesConnectionCannotBeAdded(), TestUpExitsWithAnErrorWhenTheActivepiecesAdminCannotBeCreated() (+42 more)

### Community 28 - "Intent: `devstack swarm` command, Lima checks, status and delete"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `devstack swarm` command, Lima checks, status and delete, Open questions, Out of scope, Problem, Proposed outcome

### Community 29 - "up"
Cohesion: 0.08
Nodes (44): notRunning, projectService, workerState, File, syncActivepieces(), expose(), configCommand(), configCreate() (+36 more)

### Community 30 - "context.Context"
Cohesion: 0.07
Nodes (26): realAddActivepiecesConnections(), realEnsureActivepiecesAdmin(), realImportActivepiecesFlows(), realSettings(), realDown(), listContainers(), streamLogs(), realSyncLiteLLMModels() (+18 more)

### Community 31 - "swarm_vm_test.go"
Cohesion: 0.10
Nodes (46): swarmInfo, Global, deleteSwarm(), dropSharedSwarm(), requireNoSwarm(), sharedSwarm(), testSwarmCreateDefaultBuildsAWorkingThreeNodeCluster(), testSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers() (+38 more)

### Community 32 - "devstack"
Cohesion: 0.11
Nodes (19): Activepieces, Choosing services for `up`, Cloud emulator: floci, Commands, Data and isolation, devstack, Documentation site, `env` output (+11 more)

### Community 33 - "node-ts/project/package.json"
Cohesion: 0.08
Nodes (34): @aws-sdk/client-s3, prisma, @prisma/client, @types/express, dependencies, @aws-sdk/client-s3@^3.600.0, dotenv@^16.4.5, express@^4.19.2 (+26 more)

### Community 34 - "serveOllama"
Cohesion: 0.13
Nodes (24): exposedOllama(), tagsJSON(), TestModelsIsEmptyWhenTheServerHasNoModels(), TestModelsListsNameSizeAndModifiedLikeOllamaListThroughTheProxy(), serveOllama(), TestUpChecksTheProxyPortForAStackWithoutHostnames(), composeCalls(), hostOllamaSpec() (+16 more)

### Community 35 - "testing.T"
Cohesion: 0.03
Nodes (114): TestListShowsActivepiecesWithVersionNoHostPortTheProxyHostnameAndADescription(), TestLogsOfActivepiecesFollowTheMainContainerAndEveryWorkerThatExists(), TestCommandFailsBeforeRunningWhenDockerIsUnavailable(), TestCommandHelpPrintsOnlyThatSectionWithoutCheckingDocker(), TestCommandRunsWhenDockerIsAvailable(), TestHelpFlagOnlyCountsAsTheFirstArgumentAfterTheCommand(), TestHelpFlagsPrintUsageToStdoutAndExitZero(), TestHelpScreenListsEveryCommandInOrderWithShortcutNameAndUsage() (+106 more)

### Community 36 - ".Down"
Cohesion: 0.12
Nodes (50): apFlag(), apRequest(), apSignUp(), healthyContainers(), TestActivepiecesAdminIsSignedUpOnceAndAChangedLoginIsOnlyWarnedAbout(), TestActivepiecesAndN8NRunInQueueModeSideBySideOnTheSameRedis(), TestActivepiecesEmailArrivesInMailpitWhenMailpitIsInTheStack(), TestActivepiecesGetsOneConnectionPerRunningServiceAndAddsThemOnlyOnce() (+42 more)

### Community 37 - "route_test.go"
Cohesion: 0.22
Nodes (16): routedCluster(), swarmCurrent(), TestCreateAddsTheArcaneRouteAndPrintsItsURL(), TestCreateRoutesTheMacPortArcaneAnswersOn(), TestCreateWarnsNamingTheDirectURLAndSucceedsWhenTheRouteCannotBeAdded(), TestCreateWithoutArcaneAddsNoRoute(), TestDeleteDoesNotLookForALeftoverRouteOnAClusterWithoutArcane(), TestDeleteFallsBackToDefaultWhenTheRecordedContextCannotBeUsed() (+8 more)

### Community 38 - "Detailed behaviour"
Cohesion: 0.11
Nodes (18): Acceptance criteria, Access and permissions, Business rules, config create, Connection details (up and status), Detailed behaviour, env, Error states (+10 more)

### Community 39 - "Detailed behaviour"
Cohesion: 0.12
Nodes (16): Access and permissions, Business rules, config create, Connection details (up and status), Data, Detailed behaviour, env, Error states (+8 more)

### Community 40 - "Intent: Local image build support in up"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Local image build support in up, Open questions, Out of scope, Problem, Proposed outcome

### Community 41 - "Values"
Cohesion: 0.14
Nodes (13): Route, Values, activepiecesEnv(), TestActivepiecesRunsOnPGliteWithAnInMemoryQueueByDefault(), TestActivepiecesUsesTheProxyURLSendsNoTelemetryAndFixedSecrets(), HostName(), TestExposeLeavesPort80OutOfURLsButNotAddrs(), n8nEnv() (+5 more)

### Community 42 - "label"
Cohesion: 0.11
Nodes (22): appCompose, TestEnvPrintsActivepiecesURLWebhookURLAndAdminLogin(), TestProjectComposeHasTheSameActivepiecesKeysAsEnvWithURLsOnPort80(), TestStatusShowsActivepiecesUIURLWebhookBaseURLAndAdminLogin(), TestEnvPrintsFlociAsItWasStartedNotAsTheConfigSays(), TestStatusShowsSupersetsURLAndMetadataStore(), TestEnvPrintsAConfiguredLiteLLMMasterKey(), TestEnvPrintsLiteLLMURLOpenAIBaseURLAndTheMasterKeyAsTheOpenAIKey() (+14 more)

### Community 43 - "api/package.json"
Cohesion: 0.09
Nodes (25): drizzle-kit, drizzle-orm, dependencies, @acme/logger@*, dotenv@^16.4.5, drizzle-orm@^0.33.0, express@^4.19.2, ioredis@^5.4.1 (+17 more)

### Community 44 - "serveSuperset"
Cohesion: 0.22
Nodes (13): proxyAt(), serveSuperset(), supersetAndPostgres(), TestAddConnectionsAddsOnlyTheMissingOneWhenAnotherExists(), TestAddConnectionsCreatesTheMissingOnesAndPrintsALineForEach(), TestAddConnectionsFailsNamingTheConnectionAndSupersetsReason(), TestAddConnectionsFailsNamingTheConnectionWhenTheLoginIsRefused(), TestAddConnectionsLeavesAnExistingConnectionAloneAndPrintsNothing() (+5 more)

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

### Community 52 - "Resolve"
Cohesion: 0.08
Nodes (49): TestActivepiecesInQueueModeRunsAWorkerPerWorkerAfterTheMainContainerWithoutRoutes(), TestActivepiecesInQueueModeShowsTheModeAndWorkerCount(), TestN8NAndActivepiecesCanBothRunInQueueModeSharingRedis(), TestResolveAddsPostgresForActivepiecesKeepingItsDataThereAndNotWhenNamedOnTheCommandLine(), TestResolveDoesNotStartActivepiecesInQueueModeWhenNamedOnTheCommandLine(), TestResolveGivesActivepiecesTheFlowsFolderRelativeToTheProjectFolder(), TestResolveRejectsAnActivepiecesDatabaseThatIsNotPGliteOrPostgres(), TestResolveRejectsInvalidActivepiecesQueueSettings() (+41 more)

### Community 53 - "Intent: Build superset from a local image with the MySQL driver"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Build superset from a local image with the MySQL driver, Open questions, Out of scope, Problem, Proposed outcome

### Community 54 - ".Compose"
Cohesion: 0.10
Nodes (27): TestAppContainerFromProjectComposeReachesEveryRunningService(), Definition(), TestDefinitionFailsWhenTheDatabaseServiceIsMissing(), sendBeatsEvent(), TestContainersAndLogsSeeARunningService(), TestContainersResolveHostDockerInternalAndKafkaServesTheHostAndTheStackNetwork(), TestEveryCatalogServiceBecomesHealthy(), TestLogstashForwardsABeatsEventToElasticsearchAndTheLogs() (+19 more)

### Community 55 - "Intent: Arcane route on the devstack proxy"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Arcane route on the devstack proxy, Open questions, Out of scope, Problem, Proposed outcome

### Community 56 - "TestLGTMStackServesGrafanaAndStoresOTLPTelemetry"
Cohesion: 0.11
Nodes (25): Acceptance criteria, Affected users and systems, Constraints, Intent: lgtm catalog service with unit tests, Open questions, Out of scope, Problem, Proposed outcome (+17 more)

### Community 57 - "signedInFake"
Cohesion: 0.07
Nodes (44): fastPieces(), pgAndRedisConnections(), signedInFake(), TestAddConnectionsAddsOnlyWhenTheProjectHasNoConnectionOfThatNameAndPiece(), TestAddConnectionsDoesNotEvenSignInWithNothingToAdd(), TestAddConnectionsFailsNamingTheConnectionAndThePieceWhenItNeverLoads(), TestAddConnectionsFailsNamingTheConnectionAndTheReasonAndStops(), TestAddConnectionsFailsNamingTheFirstConnectionWhenTheLoginIsRefused() (+36 more)

### Community 58 - "io.Writer"
Cohesion: 0.12
Nodes (13): countingCluster, helpSection, helpSub, swarmCluster, main(), Run(), down(), usage() (+5 more)

### Community 59 - "litellmWith"
Cohesion: 0.29
Nodes (12): litellmWith(), mustJSON(), TestDefinitionDoesNotFailForAnUnsetKeyVariable(), TestDefinitionPassesOneVariableForEntriesThatShareAKeyVariable(), TestDefinitionPassesTheKeyValueOnlyAsAContainerEnvironmentVariable(), TestLiteLLMRoutesEachModelListEntryUnderItsNameToItsModelWithAPIBaseAndKeyFromTheEnvironment(), TestUpChecksTheKeyVariablesBeforeStartingAnyServiceOfTheStack(), TestUpDoesNotNoteNoModelsForAModelList() (+4 more)

### Community 60 - "catalog.go"
Cohesion: 0.10
Nodes (29): Build, CacheMode, Cloud, Container, Credential, Database, Detail, EnvVar (+21 more)

### Community 61 - "Intent: Keycloak, OpenFGA and NocoDB services with a database choice"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: Keycloak, OpenFGA and NocoDB services with a database choice, Open questions, Out of scope, Problem, Proposed outcome

### Community 62 - "Marshal"
Cohesion: 0.15
Nodes (19): Marshal(), resolved(), TestMarshalKeepsTheOrderOfTheServices(), TestMarshalLeavesOutQueueAndWorkersForN8NWithoutQueueMode(), TestMarshalListsOnlyTheVersionPortsAndCredentialsThatDifferFromTheDefaults(), TestMarshalListsTheModelsOfAService(), TestMarshalOutputLoadsAndResolvesToTheSameSettings(), TestMarshalSetsHostTrueForAServiceOnTheHost() (+11 more)

### Community 63 - ".validate"
Cohesion: 0.14
Nodes (13): ModelEntry, Override, written, TestFlociWritesItsStateToDiskInsteadOfMemory(), CloudNames(), boolValue(), keys(), servicesWith() (+5 more)

### Community 64 - "decoy/project/package.json"
Cohesion: 0.10
Nodes (26): @clickhouse/client, testcontainers, @testcontainers/postgresql, dependencies, @clickhouse/client@^1.4.0, dotenv@^16.4.5, express@^4.19.2, devDependencies (+18 more)

### Community 65 - "worker/package.json"
Cohesion: 0.13
Nodes (18): amqplib, nodemailer, dependencies, @acme/logger@*, amqplib@^0.10.4, dotenv@^16.4.5, nodemailer@^6.9.14, devDependencies (+10 more)

### Community 66 - "All"
Cohesion: 0.09
Nodes (23): All(), TestAllReturnsEveryV1ServiceInOrder(), TestDefaultHostPortsDoNotCollideAcrossServices(), TestEveryContainerEnvRendersWithDefaultValues(), TestEveryServiceHasTheDataLaterCommandsNeed(), TestEveryTemplateRendersWithDefaultValues(), TestOnlyLiteLLMCanCacheResponsesAndItDoesSoInRedis(), TestOnlyLiteLLMSendsTracesAndItSendsThemToLGTM() (+15 more)

### Community 67 - "devstack: n8n workflow automation service"
Cohesion: 0.13
Nodes (14): Acceptance criteria, Access and permissions, Business rules, Checklist, Detailed behaviour, devstack: n8n workflow automation service, devstack.yaml, Errors (all exit 1 with `devstack:`) (+6 more)

### Community 68 - "n8nAPI"
Cohesion: 0.24
Nodes (7): jsonRequest(), jsonRequestOnce(), readWorkflow(), readWorkflows(), n8nAPI, n8nClient, n8nWorkflow

### Community 69 - "devstack: LiteLLM AI gateway service"
Cohesion: 0.14
Nodes (13): Acceptance criteria, Access and permissions, Business rules, Detailed behaviour, devstack: LiteLLM AI gateway service, devstack.yaml, Errors (all exit 1 with `devstack:`), Problem (+5 more)

### Community 70 - "supersetConnections"
Cohesion: 0.22
Nodes (12): scripted(), TestSettingsIsEmptyWithoutInspectingWhenTheProjectHasNoContainers(), TestSettingsReadsTheRecordedSettingsOfEachServiceFromItsContainerLabels(), supersetConnections(), running(), TestRegisterConnectionsDoesNothingWithoutAnyConnectionToAdd(), TestSupersetConnectionsAreEmptyWhenSupersetIsNotRunning(), TestSupersetConnectionsAreThePostgresAndMySQLWritersByStackNetworkNameWithTheDriverSchemes() (+4 more)

### Community 71 - "N8NCredentials"
Cohesion: 0.20
Nodes (13): n8nSync, N8NCredentials(), serviceEndpoint(), byCredentialName(), credentialNames(), TestN8NCredentialForLiteLLMIsOpenAIOnItsProxyURLWithV1(), TestN8NCredentialForTheHostOllamaPointsAtTheHostGateway(), TestN8NCredentialsAreOneForEachRunningServiceInCatalogOrderNamedAfterIt() (+5 more)

### Community 72 - "cache.ts"
Cohesion: 0.15
Nodes (7): cached(), redis, config, listProducts(), pool, app, s3

### Community 73 - "tasks.py"
Cohesion: 0.13
Nodes (3): Migration, Entry, reconcile()

### Community 74 - ".addConnections"
Cohesion: 0.38
Nodes (5): sqlLab(), supersetMessage(), connection, supersetAPI, supersetClient

### Community 75 - "Intent: `devstack swarm create` builds a new cluster"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `devstack swarm create` builds a new cluster, Open questions, Out of scope, Problem, Proposed outcome

### Community 76 - "Intent: `swarm create` on an existing cluster"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: `swarm create` on an existing cluster, Open questions, Out of scope, Problem, Proposed outcome

### Community 77 - "Intent: lgtm integration tests"
Cohesion: 0.25
Nodes (7): Affected users and systems, Constraints, Intent: lgtm integration tests, Open questions, Out of scope, Problem, Proposed outcome

### Community 78 - "apAPI"
Cohesion: 0.23
Nodes (6): newExternalID(), readFlowFile(), readFlows(), apAPI, apClient, apFlow

### Community 79 - "devstack: shared stack with a Homepage dashboard"
Cohesion: 0.12
Nodes (16): Acceptance criteria, Access and permissions, Business rules, Catalog, Decisions, Detailed behaviour, devstack: shared stack with a Homepage dashboard, Errors (all exit 1 with `devstack:`) (+8 more)

### Community 80 - "composeDown"
Cohesion: 0.20
Nodes (14): arcaneRouteDefinition(), composeDown(), composeUp(), routeRunner(), TestAddArcaneRouteFailsNamingTheBusyProxyPort(), TestAddArcaneRouteStartsTheRouteThenTheProxy(), TestArcaneRouteDefinitionServesTheArcaneHostnameFromTheHostPort(), TestArcaneRouteDoesNotExistWhenNoContainerIsListed() (+6 more)

### Community 81 - "spring"
Cohesion: 0.12
Nodes (15): password, url, username, enabled, locations, issuer-uri, resourceserver, jwt (+7 more)

### Community 82 - "test"
Cohesion: 0.13
Nodes (14): jobs, test, image, ports, name, on, mongo, run (+6 more)

### Community 83 - "devstack: Activepieces workflow automation service"
Cohesion: 0.14
Nodes (13): Acceptance criteria, Access and permissions, Business rules, Checklist, Detailed behaviour, devstack: Activepieces workflow automation service, devstack.yaml, Errors (all exit 1 with `devstack:`) (+5 more)

### Community 84 - "check-dist.ts"
Cohesion: 0.12
Nodes (11): dist, htmlFiles(), ids, problems, dir, prompt, svg, webpPath (+3 more)

### Community 85 - "ActivepiecesConnections"
Cohesion: 0.23
Nodes (11): apConnections, ActivepiecesConnections(), connectionNamed(), connectionNames(), TestActivepiecesConnectionsAreOneForEachRunningServiceOfAC21InCatalogOrderNamedAfterIt(), TestActivepiecesConnectionsGiveNoConnectionToRedisOllamaOrLiteLLM(), TestActivepiecesConnectionsOnlyCoverServicesThatAreRunning(), TestActivepiecesConnectionsUseTheConfiguredCredentialsOfTheRunningServices() (+3 more)

### Community 86 - "site/package.json"
Cohesion: 0.09
Nodes (24): astro, @astrojs/starlight, github-slugger, mdast-util-from-markdown, mdast-util-gfm, mdast-util-to-string, micromark-extension-gfm, @types/bun (+16 more)

### Community 87 - "db"
Cohesion: 0.17
Nodes (11): environment, image, ports, volumes, POSTGRES_DB, POSTGRES_PASSWORD, POSTGRES_USER, services (+3 more)

### Community 88 - "monorepo/project/package.json"
Cohesion: 0.22
Nodes (10): turbo, devDependencies, turbo@^2.0.0, typescript@^5.5.0, typescript, name, private, scripts (+2 more)

### Community 89 - "steps"
Cohesion: 0.18
Nodes (10): jobs, test, name, on, run, uses, with, runs-on (+2 more)

### Community 90 - "datasource"
Cohesion: 0.18
Nodes (10): password, url, username, issuer-uri, resourceserver, jwt, oauth2, spring (+2 more)

### Community 92 - "e2e.ts"
Cohesion: 0.14
Nodes (19): args, cases, casesDir, changedFiles(), grade(), Grader, Json, judge() (+11 more)

### Community 93 - "stack/up_test.go"
Cohesion: 0.16
Nodes (30): TestCheckProxyPortAcceptsThePortTheProxyAlreadyHas(), portConflicts(), busy(), execCalls(), ollamaWithModels(), resolved(), TestPortConflictsChecksTheReaderPortOnlyWhenReplicating(), TestPortConflictsIgnoresPortsOfContainersAlreadyRunningInTheProject() (+22 more)

### Community 94 - "devstack command shortcuts and help"
Cohesion: 0.22
Nodes (8): Acceptance criteria, Access and permissions, Business rules, Detailed behaviour, devstack command shortcuts and help, Problem, Scope, User stories

### Community 95 - "devstack-init: set up a project's local services from its code"
Cohesion: 0.22
Nodes (8): Acceptance criteria, Access and permissions, Business rules, Detailed behaviour, devstack-init: set up a project's local services from its code, Problem, Scope, User stories

### Community 96 - "api/src/index.ts"
Cohesion: 0.31
Nodes (5): app, db, redis, transport, logger

### Community 97 - "Answer key: go"
Cohesion: 0.22
Nodes (8): Answer key: go, Env files, Evidence categories, Existing devstack.yaml entries kept, Must never appear in output or written files, Proposed services, Warnings, Weak findings (listed, not proposed)

### Community 98 - "Detection signals"
Cohesion: 0.22
Nodes (8): Catalog mapping, Credentials and ports, Detection signals, Env loaders, Evidence categories, Monorepos, Strong and weak, Versions

### Community 99 - "devstack/SKILL.md"
Cohesion: 0.25
Nodes (6): Changing a running stack, Connecting an app, Logs, Reference, Shortcuts, Starting services

### Community 100 - "approval-decoy-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 101 - "approval-decoy/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 102 - "approval-go-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 103 - "approval-go/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 104 - "approval-monorepo-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 105 - "approval-monorepo/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 106 - "approval-node-ts-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 107 - "approval-node-ts/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 108 - "approval-nothing-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 109 - "approval-nothing/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 110 - "approval-python-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 111 - "approval-python/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 112 - "approval-spring-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 113 - "approval-spring/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 114 - "e2e-decoy-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 115 - "e2e-decoy/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 116 - "e2e-node-ts-baseline/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 117 - "e2e-node-ts/case.yaml"
Cohesion: 0.25
Nodes (7): context, scaffold_script, description, name, runs, schema_version, tags

### Community 118 - "Answer key: decoy"
Cohesion: 0.25
Nodes (7): Answer key: decoy, End to end (Docker), Evidence categories, Must never appear in output or written files, Proposed services, Unsupported dependencies, Weak findings (listed, not proposed)

### Community 119 - "Answer key: node-ts"
Cohesion: 0.25
Nodes (7): Answer key: node-ts, End to end (Docker), Env files, Evidence categories, Manual steps (never run), Must never appear in output or written files, Proposed services

### Community 120 - "Answer key: python"
Cohesion: 0.25
Nodes (7): Answer key: python, Env files, Evidence categories, Manual steps (never run), Must never appear in output or written files, Proposed services, Warnings

### Community 121 - "Answer key: spring"
Cohesion: 0.25
Nodes (7): Answer key: spring, Env files, Evidence categories, Manual steps (never run), Must never appear in output or written files, Proposed services, Warnings

### Community 122 - "devstack-init/SKILL.md"
Cohesion: 0.25
Nodes (7): 0. Preflight, 1. Analyse, 2. Map, 3. Propose and wait, 4. Set up, 5. Wire the app, 6. Report

### Community 123 - "LiteLLM"
Cohesion: 0.29
Nodes (7): Cache and traces, Changing LiteLLM's settings, Cloud models: `model_list`, Database, LiteLLM, Model sync (postgres mode only), Ollama routing

### Community 124 - "analytics.ts"
Cohesion: 0.48
Nodes (4): clickhouse, pageViews(), config, app

### Community 125 - "Answer key: monorepo"
Cohesion: 0.29
Nodes (6): Answer key: monorepo, Env files, Evidence categories, Manual steps (never run), Must never appear in output or written files, Proposed services

### Community 126 - "mysqlStack"
Cohesion: 0.43
Nodes (7): eventually(), mysqlStack(), startMySQLReplica(), TestMySQLReaderCopiesTheDataOfASingleNodeWriterThatReplicationIsTurnedOnFor(), TestMySQLReaderReplicatesAgainAfterDownAndUpKeepingTheData(), TestMySQLReaderReplicatesAgainWhenRestartedWithNoReplicationConfigured(), TestMySQLReplicaStreamsWritesToAReadOnlyReader()

### Community 127 - "readme.ts"
Cohesion: 0.10
Nodes (24): { pages }, docsDir, generate(), GENERATED_MARK, renderPage(), loadReadme(), repoRoot, BASE (+16 more)

### Community 128 - "liteLLMRoutes"
Cohesion: 0.18
Nodes (16): LiteLLMModelNames(), liteLLMModels(), TestLiteLLMModelNamesIncludeTheModelListNames(), TestLiteLLMRoutesTheModelListAfterOllamasRoutes(), ollamaRoutes(), liteLLMRoutes(), route(), TestLiteLLMModelNamesAreTheWildcardThenTheBareOllamaModels() (+8 more)

### Community 129 - "Docker Swarm on Lima"
Cohesion: 0.33
Nodes (6): Docker context, Docker Swarm on Lima, Nodes and VMs, Other behavior, Reaching services, Running `create` again

### Community 130 - "clickhouse"
Cohesion: 0.33
Nodes (5): clickhouse, database, url, server, port

### Community 131 - "Manual steps"
Cohesion: 0.33
Nodes (5): Cloud resources named in infrastructure code, Manual steps, Migrations, Other manual steps, Seed data

### Community 133 - "logger/package.json"
Cohesion: 0.40
Nodes (4): main, name, private, version

### Community 134 - "turbo.json"
Cohesion: 0.40
Nodes (4): dependsOn, $schema, tasks, build

### Community 135 - "Answer key: nothing"
Cohesion: 0.50
Nodes (3): Answer key: nothing, Evidence categories, Proposed services

### Community 136 - ".SyncShared"
Cohesion: 0.18
Nodes (12): composeLsCalls(), hasCall(), proxyRunner(), TestCheckHostClashRejectsAHostnameAnotherProjectServes(), TestSyncSharedAttachesItToEachRoutedProjectUnderItsHostnames(), TestSyncSharedDoesNotCountItsOwnContainersAsNeedingIt(), TestSyncSharedFailsNamingTheOldProjectWhenItCannotRemoveIt(), TestSyncSharedMigrationCostsOneListingAndNothingElseWhenThereIsNoOldProject() (+4 more)

### Community 137 - "Project config: `devstack.yaml`"
Cohesion: 0.67
Nodes (3): Changing config, Project config: `devstack.yaml`, Saving the running stack

### Community 138 - "Install"
Cohesion: 0.67
Nodes (3): Claude Code skill, Install, Set up a project with `/devstack-init`

### Community 139 - "Services"
Cohesion: 0.67
Nodes (3): Local images, Services, Superset connections

### Community 534 - "devstack documentation site on GitHub Pages"
Cohesion: 0.22
Nodes (8): Acceptance criteria, Access and permissions, Business rules, Detailed behaviour, devstack documentation site on GitHub Pages, Problem, Scope, User stories

### Community 535 - "shared_integration_test.go"
Cohesion: 0.32
Nodes (15): cleanShared(), composeProjects(), dashboardEntries(), dashboardGet(), devstackProjectsOtherThan(), dockerOut(), freePort(), hasEntry() (+7 more)

### Community 536 - "projectWith"
Cohesion: 0.29
Nodes (7): TestMarshalWritesActivepiecesFlowsAndResolvesBackToTheSameFolder(), TestResolveRejectsAFlowsFolderThatDoesNotExistOrIsEmptyOrAFile(), TestResolveRejectsFlowsOnAnyServiceButActivepiecesAndWorkflowsOnActivepieces(), projectWith(), TestResolveGivesN8NTheWorkflowsFolderRelativeToTheProjectFolder(), TestResolveRejectsAWorkflowsFolderThatDoesNotExist(), TestResolveRejectsWorkflowsOnAnyServiceButN8N()

### Community 537 - "Documentation site"
Cohesion: 0.22
Nodes (8): Analytics, Base path and URLs, Commands, Deployment, Documentation site, How the pages are made, Landing page hero image, Link rules

### Community 538 - "scripts"
Cohesion: 0.33
Nodes (6): scripts, build, dev, generate, preview, test

### Community 539 - "tsconfig.json"
Cohesion: 0.40
Nodes (4): astro/tsconfigs/strict, exclude, extends, include

### Community 540 - "homepage_labels_test.go"
Cohesion: 0.28
Nodes (14): exposedSpec(), homepageLabels(), TestDefinitionDoesNotListHostPortsOfARoutedContainerInItsDescription(), TestDefinitionFallsBackToAGenericIconForAServiceWithoutOne(), TestDefinitionGivesAContainerWithoutRoutesNoLinkAndEndsItsDescriptionWithItsHostEndpoints(), TestDefinitionGivesOneShotContainersNoDashboardEntry(), TestDefinitionKeepsTheServiceNameWhenTheOtherContainersAreOneShot(), TestDefinitionLabelsARoutedContainerForTheDashboardWithALinkToItsFirstRoute() (+6 more)

### Community 541 - "index.mdx"
Cohesion: 0.50
Nodes (3): Install, See it run, Services

### Community 545 - "hero-style.test.ts"
Cohesion: 0.18
Nodes (9): BLACK, config, contrast(), css, dark, light, luminance(), Rgb (+1 more)

### Community 546 - "Landing page AI hero background"
Cohesion: 0.22
Nodes (8): Acceptance criteria, Access and permissions, Business rules, Detailed behaviour, Landing page AI hero background, Problem, Scope, User stories

### Community 547 - "dashboard_test.go"
Cohesion: 0.39
Nodes (8): lastLine(), TestListDoesNotMentionTheDashboard(), TestStatusAddsTheProxyPortToTheDashboardURLWhenItIsNot80(), TestStatusPrintsNoDashboardURLWhenNothingRuns(), TestStatusPrintsTheDashboardURLAfterTheServices(), TestUpAddsTheProxyPortToTheDashboardURLWhenItIsNot80(), TestUpPrintsTheDashboardURLAfterTheConnectionDetails(), withProxyPort()

### Community 548 - "runner"
Cohesion: 0.39
Nodes (9): ArcaneRouteExists(), localDocker(), pinned(), contextRunner(), TestArcaneRouteLookupAsksDockerOnlyOnceOnTheGivenContext(), TestLocalDockerPinsTheCurrentContextWhenItIsNotTheSwarmOne(), TestLocalDockerPinsTheGivenContextWithoutReadingTheCurrentOne(), TestLocalDockerRefusesToGuessWhenTheSwarmContextIsCurrentAndNoContextIsGiven() (+1 more)

### Community 549 - "check"
Cohesion: 0.33
Nodes (6): check(), TestCheckDockerFailsNamingNotInstalledWhenBinaryIsMissing(), TestCheckDockerFailsNamingNotRunningWhenDaemonDoesNotAnswer(), TestCheckDockerFailsNamingTheComposePluginWhenItIsMissing(), TestCheckDockerGivesTheDaemonProbeATimeoutSoAStuckDaemonStillGetsAMessage(), TestCheckDockerPassesWhenDaemonAnswers()

### Community 550 - "Hero background prompt"
Cohesion: 0.50
Nodes (3): Constraints checked on the result, Hero background prompt, Prompt (exact)

### Community 551 - "TestResolveAcceptsAnActivepiecesPasswordOfEightToSixtyFourCharsWithEveryKindOfCharacter"
Cohesion: 0.67
Nodes (3): activepiecesPasswordYAML(), TestResolveAcceptsAnActivepiecesPasswordOfEightToSixtyFourCharsWithEveryKindOfCharacter(), TestResolveRejectsAnActivepiecesPasswordThatBreaksItsRules()

## Knowledge Gaps
- **18 isolated node(s):** `com.example:orders-service`, `example.com/eventsink`, `example.com/wordcount`, `ledger`, `astro/tsconfigs/strict` (+13 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 1136 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **399 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `grafana` connect `TestLGTMStackServesGrafanaAndStoresOTLPTelemetry` to `Package Imports And Entry`, `testing.T`, `Detailed behaviour`, `Services`?**
  _High betweenness centrality (0.042) - this node is a cross-community bridge._
- **Are the 298 inferred relationships involving `run()` (e.g. with `TestConfigCreateKeepsActivepiecesFlowsFolderAndPasswordFromTheExistingFile()` and `TestConfigCreateWritesActivepiecesDatabaseQueueAndWorkersAndCredentialsOnlyWhereTheyDiffer()`) actually correct?**
  _`run()` has 298 INFERRED edges - model-reasoned connections that need verification._
- **What connects `com.example:orders-service`, `example.com/eventsink`, `example.com/wordcount` to the rest of the system?**
  _18 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `healthy` be split into smaller, more focused modules?**
  _Cohesion score 0.05791335101679929 - nodes in this community are weakly interconnected._
- **Why does `Services` connect `Services` to `devstack`, `TestLGTMStackServesGrafanaAndStoresOTLPTelemetry`?**
  _High betweenness centrality (0.027) - this node is a cross-community bridge._
- **Are the 141 inferred relationships involving `healthy()` (e.g. with `TestConfigCreateKeepsActivepiecesFlowsFolderAndPasswordFromTheExistingFile()` and `TestConfigCreateWritesActivepiecesDatabaseQueueAndWorkersAndCredentialsOnlyWhereTheyDiffer()`) actually correct?**
  _`healthy()` has 141 INFERRED edges - model-reasoned connections that need verification._
- **Should `config/config_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.12317073170731707 - nodes in this community are weakly interconnected._