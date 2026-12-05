# Graph Report - wt-next3  (2026-12-05)

## Corpus Check
- 392 files · ~688,793 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6739 nodes · 24864 edges · 254 communities (200 shown, 54 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 4990 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `c9a0c0b3`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- go_pkg_time
- main
- RegisterExtension
- net/http.Request
- bxNew
- mind.js
- newFixture
- platform.go
- go_pkg_strings
- newFix
- AppDelegate
- .GetSettings
- chat.js
- Mind
- job
- Usage
- API
- String
- app.js
- entrySorter
- smoke.py
- mac-check.sh
- passageStore
- .Chat
- Visible
- tools.go
- Credentials
- Run
- main
- run
- go_pkg_errors
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- NativeExtractBridge
- ollama_launch_test.go
- StromWebView
- ExtractPDFBytes
- NewService
- mcp_filter.go
- Fold
- invalidate
- newMindFix
- Test
- Segment
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- parseTIFFExif
- downscale
- PowerState
- open_chat
- StaleError
- Service
- time.Time
- StromNotifier
- attach
- .actionsRun
- syncTree
- context.Context
- updateChrome
- tools.js
- .archLookup
- 21. v1.1.3 — Safety release (review of 1.1.2)
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- Gardener
- ollamaManager
- instanceBackend
- bindPane
- h
- normalizeSmart
- displayName
- treedata.js
- Tag
- look.test.js
- Strom
- native.js
- keyed.go
- watch_test.go
- NewTest
- sync.Mutex
- main
- os.FileInfo
- .replaceInto
- ref_node_assert
- pilot.js
- draw
- go_pkg_errors
- ContinuityImporter
- Privacy
- openUsage
- openRules
- FileKeys
- badRequest
- docs_screenshots.py
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- newMCPFixture
- api
- ai/settings.go
- New
- Changelog
- Runner
- Server
- newChatFix
- fmtSize
- icon
- treecam.js
- archIndex
- bplist.go
- favorites.go
- OllamaInstall
- mind/chat_test.go
- defaultsStore
- fakeFS
- PullRegistry
- extractKind
- rename_mask.go
- metaData
- os.FileInfo
- TestReadGateEverySiteDataless
- privacy_test.go
- session
- Building and releasing Strom
- claimDataFolder
- cmpItem
- Command
- FakeOllama
- session
- previewEntry
- createPage
- build
- TestE2EHandoverToApp
- Pilot
- log.Logger
- mcp/schema.go
- fixture
- auth.test.js
- animTo
- mask.test.js
- mcpGuards
- TransLog
- fsapi/settings.go
- thumbState
- MindAsk
- smoke.py
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- time.Duration
- Strom privacy statement
- El
- 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp)
- t_mind_undo
- sseWriter
- fatmerge/main.go
- Contributing to Strom
- openRename
- Experimental features
- 11. v0.5 — "Feels like part of macOS": system language + Finder setup
- 10. Automation
- dirPoller
- t_mind_data
- theme.js
- live.js
- treeview.js
- api
- Read
- compileCondition
- dictValue
- copyTree
- watchHub
- finder/xattr_linux.go
- ExitError
- .eval
- run
- LoadPolicy
- nonTestAPI
- jsNum
- 8. Strom Mind
- maskCtx
- isMissingRoute
- Security policy
- 20. v1.1 — Chat with your files (grounded answers with sources)
- Load
- watchBackend
- openConnect
- t_mind_undo
- plistFragment
- 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp)
- ParsePlist
- ChunkSegments
- mkicon.go
- Agents (MCP)
- StromDev
- stromFSEvents
- metaData
- makeBigDir
- .close
- redirectTransport
- NormalizePrefs
- .undo
- Save
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- routeMux
- WriteError
- readError
- pathGate
- UnreadableError
- abortError
- TargetExistsError
- SetXattr
- main.go
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 308 edges
2. `Mind` - 205 edges
3. `main()` - 181 edges
4. `writeJSON()` - 131 edges
5. `newFixture()` - 120 edges
6. `fail()` - 108 edges
7. `newFix()` - 91 edges
8. `AppDelegate` - 88 edges
9. `badRequest()` - 79 edges
10. `h()` - 76 edges

## Surprising Connections (you probably didn't know these)
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go)` --references--> `API`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/api.go

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (254 total, 54 thin omitted)

### Community 0 - "go_pkg_time"
Cohesion: 0.10
Nodes (15): exitErr, HTTPError, Runner, RejectedError, codedError, License, pickTree, treeFile (+7 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (80): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+72 more)

### Community 2 - "RegisterExtension"
Cohesion: 0.04
Nodes (44): agentPackEntry, ChangeHook, Extension, SysRunner, sysRunnerBox, treeLearned, treeSlot, EnsurePrivateDir() (+36 more)

### Community 3 - "net/http.Request"
Cohesion: 0.09
Nodes (25): tagsReq, allow(), init(), decode(), decodeLimit(), fail(), method(), queryBool() (+17 more)

### Community 4 - "bxNew"
Cohesion: 0.04
Nodes (112): 3. Unfinished parts: finish or remove, bxExit, bxRun, bxSSE, codeResp, TestStopExternalNeverKillsByNameB11(), TestActionsSelectFromStdout(), bxFind() (+104 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (108): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), afterDataChange(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask() (+100 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (114): arcEnt, errResp, jobStart, aiChatSpec(), TestAIAppleBridgeRoutes(), TestAISettingsRoute(), setBsdtarPath(), TestBsdtarBackedArchive() (+106 more)

### Community 7 - "platform.go"
Cohesion: 0.14
Nodes (28): ckResult, createReq, httpError, opResp, opResult, pickRoots, place, section (+20 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.17
Nodes (19): jsonMember, linkReq, rootsResp, detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig() (+11 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (105): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), folders(), TestLearnAcceptAddsLearnedRootAndQueuesIndexing() (+97 more)

### Community 10 - "AppDelegate"
Cohesion: 0.05
Nodes (4): AppDelegate, .appVersion, .logPath, Info

### Community 11 - ".GetSettings"
Cohesion: 0.04
Nodes (32): mindState, transferLabel(), plural(), containsStr(), walkSkipped(), PassageExtractable(), decayWeight(), nameHash() (+24 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Mind"
Cohesion: 0.07
Nodes (25): cloneNode(), cloneProposal(), copyEdge(), IsAgentSource(), outProposal(), SourceLabel(), undoableLocked(), undoKind() (+17 more)

### Community 14 - "job"
Cohesion: 0.08
Nodes (33): job, JobCounts, jobDecision, jobManager, JobResult, jobUndo, placeCtx, placeResult (+25 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (24): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest (+16 more)

### Community 16 - "API"
Cohesion: 0.05
Nodes (41): API, brItem, finderState, movePair, Pin, pinsDoc, pinsResp, replacedItem (+33 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.06
Nodes (69): ancestors(), applyThumb(), buildNav(), cancelAddress(), canDropInto(), clearNativeDrag(), closeInfo(), collapseNode() (+61 more)

### Community 19 - "entrySorter"
Cohesion: 0.08
Nodes (32): branchEntry, Entry, entrySorter, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher (+24 more)

### Community 20 - "smoke.py"
Cohesion: 0.05
Nodes (19): make_home(), office(), pdf(), png(), sized(), text(), serve(), main() (+11 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (54): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+46 more)

### Community 22 - "passageStore"
Cohesion: 0.06
Nodes (25): bm25Tokens(), NewBM25(), sortHits(), newWorkQueue(), newPassageStore(), passageKey(), passageTexts(), quantize() (+17 more)

### Community 23 - ".Chat"
Cohesion: 0.06
Nodes (41): 21.7 Window (web/static), Chat history, Shared shapes, chatBody, chatPrompt(), chatPromptFor(), cloneSources(), containsInt() (+33 more)

### Community 24 - "Visible"
Cohesion: 0.05
Nodes (33): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), OpObserver, RegisterOpObserver(), cloneEvidence(), ctxRank(), nameOf(), round3(), typeRank() (+25 more)

### Community 25 - "tools.go"
Cohesion: 0.16
Nodes (26): withIdempotencyKey(), resourceURI(), allPaths(), asObject(), chatScopeArg(), compactPassages(), entityNames(), fileFrom() (+18 more)

### Community 26 - "Credentials"
Cohesion: 0.09
Nodes (25): authSetup, Credential, Credentials, credInfo, GuardWith(), NewCredentials(), NewSecret(), authAllowed() (+17 more)

### Community 27 - "Run"
Cohesion: 0.09
Nodes (25): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), Result, Spec, buildEnv(), Find(), find(), isExecutable(), MinimalEnv() (+17 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "run"
Cohesion: 0.13
Nodes (37): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, afterMutation() (+29 more)

### Community 30 - "go_pkg_errors"
Cohesion: 0.13
Nodes (13): RuleMatch, RulePlanEntry, ruleTestResp, savedSearch, getxattr(), mapXattrErr(), removexattr(), setxattr() (+5 more)

### Community 31 - "Service"
Cohesion: 0.06
Nodes (28): AskQuery, AskVocabulary, ChatRequestSpec, healthCache, Meta, Provider, ProviderHealth, RecommendedModel (+20 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.12
Nodes (16): 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window, 2. Browsing (+8 more)

### Community 34 - "newRulesFix"
Cohesion: 0.09
Nodes (38): rulesFix, TestFRuleCloudOnlyCompressExtract(), TestFRuleCloudOnlyHandledAfterDownload(), TestRuleProposePlace(), TestQA2QuarantineBsdtarAndOpen(), cond(), newRulesFix(), newRulesFixIn() (+30 more)

### Community 35 - "NativeChrome"
Cohesion: 0.09
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "NativeExtractBridge"
Cohesion: 0.13
Nodes (9): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome (+1 more)

### Community 37 - "ollama_launch_test.go"
Cohesion: 0.15
Nodes (26): fakeLauncher, fakeProc, ollamaAt, OllamaStatus, testClock, sysLocaleCache, freeAddr(), launchService() (+18 more)

### Community 38 - "StromWebView"
Cohesion: 0.11
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.13
Nodes (20): applyDifferences(), ascii85Decode(), beInt(), dictInt(), ExtractPDFBytes(), glyphRune(), inflate(), intBE() (+12 more)

### Community 40 - "NewService"
Cohesion: 0.14
Nodes (17): darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked(), NewService() (+9 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.08
Nodes (30): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), 3. Security, MCPPolicy, mcpScope, authorize(), CredentialOf(), credentialsOf(), forceAgent() (+22 more)

### Community 42 - "Fold"
Cohesion: 0.04
Nodes (50): allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1(), namedFiles() (+42 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "newMindFix"
Cohesion: 0.08
Nodes (25): canaryFix, mindFix, p1Agent, p1Exchange, p1Session, TestNativePDFBridge(), TestLearnedFoldersAPI(), has() (+17 more)

### Community 45 - "Test"
Cohesion: 0.06
Nodes (19): fakePlatform, finderLikePlatform, nonRestorable, nonTestPlatform, Options, replaceResult, pathPresent(), finderTrash() (+11 more)

### Community 46 - "Segment"
Cohesion: 0.15
Nodes (21): ctlReader, readCloser, readTagger, toolsCtxReader, attr(), docxXML(), drawingText(), extractDocx() (+13 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), field(), fmtDate(), has(), hook(), openHistory(), doUndo() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.08
Nodes (50): fakeServer, recorded, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+42 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.11
Nodes (12): Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription, timeout (+4 more)

### Community 51 - "parseTIFFExif"
Cohesion: 0.17
Nodes (12): exifInfo, tiffBO, tiffBuilder, tiffEntry, tiffReader, tiffTag, parseExifTime(), parseTIFFExif() (+4 more)

### Community 52 - "downscale"
Cohesion: 0.33
Nodes (5): downscale(), encodeThumb(), newRowConverter(), orient(), thumbDims()

### Community 53 - "PowerState"
Cohesion: 0.33
Nodes (6): PowerState, staticPower, SystemPower, ParsePower(), runOut(), TestLoadPolicy()

### Community 54 - "open_chat"
Cohesion: 0.12
Nodes (32): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+24 more)

### Community 55 - "StaleError"
Cohesion: 0.06
Nodes (22): 21.1 Tooling (scripts), 21.5 Proposal safety (internal/mind proposals, m_*.go), 21.8 Verification and what moved to 1.2.0, 21.9 Strom Mind data controls (internal/mind/o_datacontrols.go, o_backup.go, internal/fsapi/mind_data.go), 21. v1.1.3 — Safety release (review of 1.1.2), jaccard(), mergeableNames(), mergeKey() (+14 more)

### Community 56 - "Service"
Cohesion: 0.09
Nodes (18): FavCandidate, FavDiag, Options, Prefs, Runner, Service, Snapshot, candidateNames() (+10 more)

### Community 57 - "time.Time"
Cohesion: 0.05
Nodes (32): parentEntry, compiledRule, ruleCond, bg(), fileKindFor(), humanSize(), renderContextMD(), sanitizePackName() (+24 more)

### Community 58 - "StromNotifier"
Cohesion: 0.16
Nodes (4): 19.17 Native as built (v1.0, Swift shell), StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.08
Nodes (28): Action, actRun, bxActions, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath() (+20 more)

### Community 61 - "syncTree"
Cohesion: 0.19
Nodes (20): 12.1 Settings — Apple HIG, TestPrivacyRecoversFromBackup(), IssueOf(), BackupPath(), corruptCopies(), corruptKey(), decodeInto(), DropCopies() (+12 more)

### Community 62 - "context.Context"
Cohesion: 0.04
Nodes (33): MindModels, ModelInfo, Streamer, Implementation notes, deviations and tests, recModels, ExecRunner(), execStdin(), pathsOf() (+25 more)

### Community 63 - "updateChrome"
Cohesion: 0.09
Nodes (50): 17.12 Frontend as built (v0.8, web UI), 19.16 Frontend as built (v1.0, web UI), activatePane(), announce(), applyDualLayout(), assignPaneIds(), closeResultView(), closeTab() (+42 more)

### Community 64 - "tools.js"
Cohesion: 0.10
Nodes (41): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+33 more)

### Community 65 - ".archLookup"
Cohesion: 0.14
Nodes (11): errArchive(), extOf(), looksBinary(), openRegular(), RawContentType(), trimPartialRune(), thumbFromReader(), init() (+3 more)

### Community 66 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.11
Nodes (14): 21.2 Privacy evaluator and provider locality (internal/ai), max64(), dateOf(), newProvenance(), trimEntity(), migrateSnapshot(), DigestCluster, DigestDecision (+6 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.09
Nodes (6): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.15
Nodes (22): cancelConflictJob(), cfCard(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs() (+14 more)

### Community 70 - "Gardener"
Cohesion: 0.14
Nodes (11): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, Routes (token-protected; JSON; errors `{"error": msg}` with 400/404/409/502) (+3 more)

### Community 71 - "ollamaManager"
Cohesion: 0.09
Nodes (4): validEntityType(), extraction, scanCtx, TreeNode

### Community 72 - "instanceBackend"
Cohesion: 0.17
Nodes (8): p1Backend, idempotencyKey(), isConnErr(), releasePipe(), fakeCall, fakeMind, httpBackend, instanceBackend

### Community 73 - "bindPane"
Cohesion: 0.16
Nodes (24): addRecent(), applyColumnWidths(), applyNav(), bindFilter(), bindPane(), emitSelection(), entryOf(), filterFn() (+16 more)

### Community 74 - "h"
Cohesion: 0.21
Nodes (31): copyText(), h(), maybe(), openAbout(), fill(), openSettings(), checkbox(), copyable() (+23 more)

### Community 75 - "normalizeSmart"
Cohesion: 0.13
Nodes (14): init(), normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable(), cleanJSONErr(), dropNulls(), jsonConvert() (+6 more)

### Community 76 - "displayName"
Cohesion: 0.10
Nodes (40): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), ejectableVolume(), ejectTarget(), ejectVolume() (+32 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "Tag"
Cohesion: 0.24
Nodes (19): tagsResp, FuzzBplist(), TestReadWriteTags(), TestTagCodec(), xattrDir(), ChangeTags(), colorIndex(), colorName() (+11 more)

### Community 79 - "look.test.js"
Cohesion: 0.09
Nodes (14): assert, fs, path, STATIC, test, assert, fs, INFO (+6 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "keyed.go"
Cohesion: 0.13
Nodes (18): ArchivedObject, bmReader, BookmarkURL, kaDecoder, MutableData, URLString, UUIDBytes, plistDate() (+10 more)

### Community 83 - "watch_test.go"
Cohesion: 0.17
Nodes (18): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchActivity() (+10 more)

### Community 84 - "NewTest"
Cohesion: 0.08
Nodes (23): bxFix, TestActionsShortcuts(), newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable() (+15 more)

### Community 85 - "sync.Mutex"
Cohesion: 0.07
Nodes (24): fakeRun, actShortcutsCache, evHub, handoverState, openTemps, qlState, stallMap, thumbEntry (+16 more)

### Community 86 - "main"
Cohesion: 0.10
Nodes (28): privateConfigDir(), resolveConfigDir(), TestResolveConfigDir(), FinderNewWindowFunc, ExpandPath(), TestMain(), DefaultConfigDir(), NewSettings() (+20 more)

### Community 87 - "os.FileInfo"
Cohesion: 0.09
Nodes (27): brPlan, ruleSig, ruleWalkItem, actPermProblem(), actScriptBlocked(), cloudOnlyPath(), contentReadable(), pathContentReadable() (+19 more)

### Community 88 - ".replaceInto"
Cohesion: 0.18
Nodes (19): TestRestoreFromTrashRemovesTrashinfo(), forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFFinderTrashFailureFallsBackToHomeTrash() (+11 more)

### Community 89 - "ref_node_assert"
Cohesion: 0.10
Nodes (8): assert, test, assert, test, assert, test, assert, test

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.12
Nodes (34): branchPoint(), capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph() (+26 more)

### Community 92 - "go_pkg_errors"
Cohesion: 0.14
Nodes (14): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.18 Learned working folders (1.1.2, internal/mind/learn.go), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation (+6 more)

### Community 94 - "Privacy"
Cohesion: 0.17
Nodes (6): nativeBridge, NativeJob, NativeResult, Segment, fakeNative, NativePDF

### Community 95 - "openUsage"
Cohesion: 0.26
Nodes (20): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+12 more)

### Community 96 - "openRules"
Cohesion: 0.25
Nodes (23): openRules(), actRow(), changed(), condRow(), confirmDiscard(), ensureIphoneInbox(), load(), newFrom() (+15 more)

### Community 97 - "FileKeys"
Cohesion: 0.07
Nodes (20): FileKeys, Hardware, HardwareProbe, Keychain, KeyStore, Options, PowerProbe, StaticProbe (+12 more)

### Community 98 - "badRequest"
Cohesion: 0.16
Nodes (12): jobReq, mindOps, badRequest(), requireDir(), validName(), guardWritable(), isVirtualPath(), validateServerURL() (+4 more)

### Community 99 - "docs_screenshots.py"
Cohesion: 0.19
Nodes (15): actionsSub(), canPaste(), checkPasteboard(), copyPathSub(), externalPasteboardFiles(), openBackgroundMenu(), openRowMenu(), openWith() (+7 more)

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.14
Nodes (14): 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture, 6. Build, run, test (+6 more)

### Community 103 - "newMCPFixture"
Cohesion: 0.11
Nodes (16): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), mcpFixture, mcpRoute, claudeFixture(), TestClaudeDesktopCreate(), TestClaudeDesktopInvalid(), TestMCPScopeForUI(), mcpRouteFor() (+8 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (26): api(), entryIcon(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash(), runVerify() (+18 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.25
Nodes (14): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+6 more)

### Community 106 - "New"
Cohesion: 0.07
Nodes (19): init(), ForDir(), newGraph(), New(), TestEventLogRotation(), TestInitHook(), TestVectorsFileFormat(), RegisterInitHook() (+11 more)

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "Server"
Cohesion: 0.16
Nodes (11): maskVector, maskVectorMeta, TestReadLineLimits(), decodeParams(), errf(), readLine(), validID(), inMsg (+3 more)

### Community 110 - "newChatFix"
Cohesion: 0.13
Nodes (15): sseFrame, streamingOllama, fakeOllama(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes(), TestAIPrivacyAndLogRoutes(), newChatFix(), newStreamingOllama() (+7 more)

### Community 111 - "fmtSize"
Cohesion: 0.17
Nodes (17): ariaLabel(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), normTag(), paintTags(), rowHtml() (+9 more)

### Community 112 - "icon"
Cohesion: 0.16
Nodes (22): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+14 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "archIndex"
Cohesion: 0.06
Nodes (34): archCache, archIndex, archNode, archRef, bsdtarReader, capReader, mtreeEntry, archiveFormatOf() (+26 more)

### Community 115 - "bplist.go"
Cohesion: 0.16
Nodes (18): bpReader, Dict, Set, encCount(), encInt(), encString(), encUint(), IsBplist() (+10 more)

### Community 116 - "favorites.go"
Cohesion: 0.17
Nodes (22): FixtureItem, rawFavorite, finderResp, fileURLPath(), BuildFavoritesSFL(), classify(), classifyAll(), field() (+14 more)

### Community 117 - "OllamaInstall"
Cohesion: 0.07
Nodes (15): noLauncher, OllamaInstall, OllamaLauncher, ollamaManager, OllamaProcess, sysProcess, SystemLauncher, isDefaultOllamaHost() (+7 more)

### Community 118 - "mind/chat_test.go"
Cohesion: 0.09
Nodes (33): chatFixAt(), TestBM25(), TestChatExtractiveAndFallbacks(), TestChatModelCloudGatingAndHistory(), TestChunkSegments(), TestPassageIndexRetrieveAndPrivacy(), TestPassagesNativeTruncated(), TestRetrieveVectorsAndDeterminism() (+25 more)

### Community 119 - "defaultsStore"
Cohesion: 0.31
Nodes (4): defaultsError, defaultsStore, settingsSortedKeys(), isDefaultsNotFound()

### Community 120 - "fakeFS"
Cohesion: 0.10
Nodes (33): applyIconSize(), applySettings(), closeMenu(), closeMenus(), closeSub(), fillMenu(), finderPref(), loadSettings() (+25 more)

### Community 121 - "PullRegistry"
Cohesion: 0.24
Nodes (7): pull, PullProgress, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "extractKind"
Cohesion: 0.12
Nodes (20): charsetReader(), collapseSpace(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16() (+12 more)

### Community 123 - "rename_mask.go"
Cohesion: 0.18
Nodes (22): maskEntry, MaskOptions, maskResult, MaskRow, compileFind(), computeMask(), jsCased(), jsCaseIgnorable() (+14 more)

### Community 124 - "metaData"
Cohesion: 0.17
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 125 - "os.FileInfo"
Cohesion: 0.06
Nodes (32): CloseHook, Rule, RuleAction, ruleBaseline, RuleCondition, ruleExec, RuleLogEntry, RuleResult (+24 more)

### Community 126 - "TestReadGateEverySiteDataless"
Cohesion: 0.17
Nodes (17): extractOffice(), readLimited(), cleanText(), DefaultMetadata(), extOf(), DefaultMetadata(), readPlain(), TestReadPlainText() (+9 more)

### Community 127 - "privacy_test.go"
Cohesion: 0.06
Nodes (41): fakeFS, fakeInfo, fnode, folderID, FolderLevel, fsOps, match, pathGate (+33 more)

### Community 128 - "session"
Cohesion: 0.24
Nodes (10): writeFileAtomic(), keepCopy(), writeStreamAtomic(), syncDir(), WriteAtomic(), writeAtomic(), WriteStreamAtomic(), pruneCorrupt() (+2 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "claimDataFolder"
Cohesion: 0.24
Nodes (8): engineRole, Client, AcquireLock(), LockOwner(), TestLockExclusiveAndReleased(), TestLockReleasedOnProcessExit(), claimDataFolder(), Lock

### Community 131 - "cmpItem"
Cohesion: 0.17
Nodes (12): bxCmp, cmpItem, cmpState, TestFCloudOnlyNeverRead(), buildSyncPlan(), syncDecide(), syncEntrySize(), ckNewHash() (+4 more)

### Community 132 - "Command"
Cohesion: 0.25
Nodes (10): Command(), ProcessGroup(), gone(), TestContextCancelKillsProcessGroup(), TestDetachedSurvivesContext(), TestSecretNotInArgv(), headlessStarter(), keepPipe() (+2 more)

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 134 - "session"
Cohesion: 0.25
Nodes (6): startSession(), NewServer(), Backend, resp, session, toolResult

### Community 135 - "previewEntry"
Cohesion: 0.13
Nodes (27): appendMarked(), applyPreviewVisibility(), displayName(), folderIcon(), mapFavorite(), markPassageIn(), openCrumbMenu(), openOverflowMenu() (+19 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "TestE2EHandoverToApp"
Cohesion: 0.23
Nodes (11): e2eEnv(), startMCP(), stromBinary(), TestE2EAgainstRunningServer(), TestE2EStartsHeadlessServer(), testHome(), pidAlive(), TestE2EHandoverToApp() (+3 more)

### Community 140 - "log.Logger"
Cohesion: 0.15
Nodes (9): validSecret(), SetAppLogger(), SetLogger(), appExists(), launchDarwin(), LaunchBrowser(), readShellHandshake(), TestWatchIdleSSELiveness() (+1 more)

### Community 141 - "mcp/schema.go"
Cohesion: 0.23
Nodes (12): TestSchemaValidate(), arr(), boolp(), enum(), integer(), intp(), nonEmpty(), num() (+4 more)

### Community 142 - "fixture"
Cohesion: 0.09
Nodes (18): fixture, JobConflict, JobView, searchResp, textResp, undoResp, expandRuleTokens(), startOfDay() (+10 more)

### Community 143 - "auth.test.js"
Cohesion: 0.14
Nodes (5): assert, fs, path, STATIC, test

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "mask.test.js"
Cohesion: 0.18
Nodes (8): assert, fs, page, path, sink(), test, { vectors }, vm

### Community 146 - "mcpGuards"
Cohesion: 0.16
Nodes (4): CapBuffer, mcpGuards, mcpIdemEntry, mcpRecorder

### Community 147 - "TransLog"
Cohesion: 0.31
Nodes (6): LogEntry, LogFilter, TransLog, under(), TestTransLogForgetUnder(), NewTransLog()

### Community 148 - "fsapi/settings.go"
Cohesion: 0.13
Nodes (11): fileStore, settingKind, Settings, settingSpec, SettingsStore, checkUnknownValue(), effectiveSettings(), normalizeSetting() (+3 more)

### Community 149 - "thumbState"
Cohesion: 0.11
Nodes (14): SyncItem, syncPair, syncPlanResp, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep (+6 more)

### Community 150 - "MindAsk"
Cohesion: 0.24
Nodes (7): mindGarden, MindAsk(), newPathGate(), uniquePaths(), TestOffFolderNamesNeverInPromptsB03(), QueueStatus, Status

### Community 151 - "smoke.py"
Cohesion: 0.09
Nodes (26): base_config(), free_port(), host_has_ollama(), kill_fakes(), kill_pid(), calls_of(), iapi(), instance() (+18 more)

### Community 152 - "LogWriter"
Cohesion: 0.16
Nodes (8): LogWriter, RedactWriter, TestLogWriterRotation(), TestRedact(), OpenLog(), Redact(), actReadCapped(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.15
Nodes (12): 21.3 Content gates (internal/platform, internal/mind), 0. Status, 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages (+4 more)

### Community 154 - "time.Duration"
Cohesion: 0.08
Nodes (24): httpBase, TimeoutError, bxDup, dupFile, dupGroup, NewAnthropic(), TestChatStreamProviders(), NewOllama() (+16 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp)"
Cohesion: 0.29
Nodes (7): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages`, Settings added to `ai-settings.json` (`GET/POST /api/mind/settings`)

### Community 158 - "t_mind_undo"
Cohesion: 0.48
Nodes (5): t_mind_undo(), accept(), click(), wait(), why()

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 162 - "Contributing to Strom"
Cohesion: 0.29
Nodes (7): Before you open a pull request, Contributing to Strom, Getting started, License, Principles, Reporting bugs, Test data and examples

### Community 163 - "openRename"
Cohesion: 0.33
Nodes (10): openRename(), loadMeta(), paint(), render(), rowEl(), schedule(), showRenameErrors(), tokenBtn() (+2 more)

### Community 164 - "Experimental features"
Cohesion: 0.29
Nodes (7): Agents (MCP), Ask, context packs and the gardener, Build an experimental Strom, Chat with your files, Experimental features, Language models, Privacy levels with models

### Community 165 - "11. v0.5 — "Feels like part of macOS": system language + Finder setup"
Cohesion: 0.19
Nodes (12): bmWriter, BookmarkSpec, BuildBookmark(), ParseBookmark(), TestBookmarkCorrupt(), TestBookmarkRelativeURL(), TestBookmarkRoundtrip(), FuzzBookmark() (+4 more)

### Community 166 - "10. Automation"
Cohesion: 0.33
Nodes (6): 10. Automation, Actions, Apple Shortcuts, Folder rules, Links, Local API for scripts

### Community 167 - "dirPoller"
Cohesion: 0.06
Nodes (25): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+17 more)

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 172 - "api"
Cohesion: 0.33
Nodes (5): api(), ApiError, checkRestart(), quitApp(), serverRestarted()

### Community 173 - "Read"
Cohesion: 0.14
Nodes (30): Instance, TestPrivateConfigPlainLaunchForwards(), TestShellModeHonoursStromConfig(), Forward(), NewClient(), Path(), pidAlive(), Read() (+22 more)

### Community 174 - "compileCondition"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 175 - "dictValue"
Cohesion: 0.18
Nodes (10): asciiHex(), dictValue(), isDelim(), isHex(), pdfLength(), readValue(), skipString(), streamStart() (+2 more)

### Community 176 - "copyTree"
Cohesion: 0.13
Nodes (16): TestCrossDeviceMoveChecks(), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), binaryFallback(), TempSibling(), CheckRemovable(), copyFile(), copyTree(), CopyTreeReport() (+8 more)

### Community 177 - "watchHub"
Cohesion: 0.29
Nodes (7): 8. Strom Mind, Forget a folder, delete Strom Mind data, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 178 - "finder/xattr_linux.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 180 - ".eval"
Cohesion: 0.42
Nodes (3): ruleItem, ruleNumMatch(), ruleStrMatch()

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "LoadPolicy"
Cohesion: 0.29
Nodes (4): Default(), Resolve(), TestResolve(), TestSystemEndpoint()

### Community 183 - "nonTestAPI"
Cohesion: 0.26
Nodes (10): fakeCall, fakeRunner, appleScriptString(), nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable() (+2 more)

### Community 185 - "jsNum"
Cohesion: 0.18
Nodes (8): jsNum, jsNumberString(), jn(), sp(), TestComputeMaskConflicts(), TestComputeMaskTable(), TestMaskRename(), TestJSNumberString()

### Community 186 - "8. Strom Mind"
Cohesion: 0.25
Nodes (8): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 187 - "maskCtx"
Cohesion: 0.25
Nodes (11): maskCtx, formatDuration(), parseDurationValue(), applyMask(), maskMetaToken(), maskMetaValue(), maskToken(), pad2() (+3 more)

### Community 188 - "isMissingRoute"
Cohesion: 0.27
Nodes (9): isMissingRoute(), isNotFound(), TestHTTPBackendErrors(), resourceErr(), limitArg(), mindGet(), toolErrText(), Tool (+1 more)

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 191 - "Load"
Cohesion: 0.40
Nodes (9): cleanTemps(), errText(), Load(), loadBackup(), parse(), Peek(), readSmall(), Result (+1 more)

### Community 192 - "watchBackend"
Cohesion: 0.18
Nodes (4): LoadPolicy, alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "t_mind_undo"
Cohesion: 0.29
Nodes (7): usageCache, usageCacheEntry, UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 195 - "plistFragment"
Cohesion: 0.33
Nodes (7): marshalPlistXML(), parsePlistXML(), plistEscape(), plistFragment(), writePlistValue(), defaultsWriteArgs(), TestPlistRoundTrip()

### Community 196 - "20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp)"
Cohesion: 0.24
Nodes (9): Schema, GardenSchema(), TestSchemaValidate(), contains(), extractJSONText(), F(), MarshalSchema(), ParseSchema() (+1 more)

### Community 197 - "ParsePlist"
Cohesion: 0.22
Nodes (11): KeyedArchiver, UID, TestKeyedArchiveXMLAndUnknownClass(), TestXMLPlist(), ParsePlist(), ParseXMLPlist(), xmlText(), xmlValue() (+3 more)

### Community 198 - "ChunkSegments"
Cohesion: 0.40
Nodes (6): breakPoint(), ChunkSegments(), chunkText(), isSpaceByte(), overlapStart(), skipSpace()

### Community 199 - "mkicon.go"
Cohesion: 0.60
Nodes (5): main(), render(), roundRect(), shade(), rgba

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 203 - "metaData"
Cohesion: 0.16
Nodes (10): metaData, MetaItem, metaResp, parseMdlsPlist(), plistNum(), plistStr(), readLocalMeta(), maskSplitName() (+2 more)

### Community 206 - ".close"
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 208 - "NormalizePrefs"
Cohesion: 0.50
Nodes (5): boolPref(), DefaultPrefs(), NormalizePrefs(), TestNormalizePrefs(), targetPath()

### Community 209 - ".undo"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 210 - "Save"
Cohesion: 0.50
Nodes (4): copyFile(), indent(), keepBackup(), Save()

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 219 - "pathGate"
Cohesion: 0.50
Nodes (4): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, Bookmark

### Community 223 - "SetXattr"
Cohesion: 0.50
Nodes (4): 5. UI design, Behaviour, Element IDs (contract for smoke tests — must exist), Keyboard map (Ctrl and ⌘ both accepted)

### Community 226 - "main.go"
Cohesion: 0.09
Nodes (20): brResult, bxBR, claudeResp, cmpReq, credKey, diagReq, Handshake, pathResp (+12 more)

## Knowledge Gaps
- **32 isolated node(s):** `.appVersion`, `.logPath`, `AVFoundation`, `Vision`, `AppIntents` (+27 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 869 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **54 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `go_pkg_errors` to `Strom — Explorer-style file manager for macOS`, `mcp_filter.go`, `Visible`, `StromNotifier`, `Service`, `updateChrome`?**
  _High betweenness centrality (0.148) - this node is a cross-community bridge._
- **What connects `.appVersion`, `.logPath`, `AVFoundation` to the rest of the system?**
  _32 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `go_pkg_time` be split into smaller, more focused modules?**
  _Cohesion score 0.09599048589874278 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `updateChrome` to `run`, `displayName`, `FakeOllama`, `go_pkg_errors`?**
  _High betweenness centrality (0.116) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.031246094238220223 - nodes in this community are weakly interconnected._
- **Why does `FakeOllama` connect `FakeOllama` to `smoke.py`, `main`, `smoke.py`, `updateChrome`?**
  _High betweenness centrality (0.103) - this node is a cross-community bridge._
- **Should `RegisterExtension` be split into smaller, more focused modules?**
  _Cohesion score 0.03518518518518519 - nodes in this community are weakly interconnected._