# Graph Report - strom  (2026-12-05)

## Corpus Check
- 352 files · ~640,562 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 8 file(s) not represented in the graph (top: (none) 5, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6357 nodes · 22013 edges · 265 communities (194 shown, 71 thin omitted)
- Extraction: 81% EXTRACTED · 19% INFERRED · 0% AMBIGUOUS · INFERRED: 4247 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `2637ec03`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- main.go
- main
- API
- net/http.Request
- testing.T
- mind.js
- newFixture
- go_pkg_errors
- go_pkg_strings
- newFix
- AppDelegate
- .GetSettings
- chat.js
- Proposal
- job
- Usage
- .checksum
- String
- app.js
- Entry
- smoke.py
- mac-check.sh
- passageStore
- mind/chat.go
- Visible
- tools.go
- Node
- NativeExtractBridge
- main
- refresh
- go_pkg_errors
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- os.FileInfo
- errMessage
- StromWebView
- ExtractPDFBytes
- NewService
- mcp_filter.go
- Fold
- invalidate
- session
- TrashResult
- io.Reader
- toast
- mustSettings
- NativeExtractBridge
- QuickLookController
- v08_test.go
- thumbs_test.go
- docs_screenshots.py
- a11y
- watchHub
- Service
- sortedKeys
- StromNotifier
- attach
- .actionsRun
- buildNav
- context.Context
- onPane
- tools.js
- ollama_launch_test.go
- GardenDigest
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- Gardener
- .nowMs
- net/url.Values
- renderList
- h
- workspaces.go
- run
- treedata.js
- tags.go
- look.test.js
- Strom
- native.js
- MarshalBplist
- watch_test.go
- extractKind
- time.Time
- main
- privacy_test.go
- MovePathCtl
- pilot.test.js
- pilot.js
- draw
- 19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native
- ContinuityImporter
- nativeBridge
- openUsage
- openRules
- FileKeys
- Read
- onPane
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- extract.go
- api
- ai/settings.go
- logf
- Changelog
- Runner
- fakeProc
- OllamaInstall
- fmtSize
- icon
- treecam.js
- archIndex
- sprintf
- RegisterExtension
- ollamaManager
- extractWith
- self_contained
- testModels
- PullRegistry
- bsdtarExtractCtx
- computeMask
- run
- rulesEngine
- SettingsStore
- Privacy
- MovePath
- Building and releasing Strom
- mcpProc
- cmpItem
- Guard
- FakeOllama
- parseTIFFExif
- previewEntry
- createPage
- build
- metaData
- Pilot
- log.Logger
- NewTest
- archive.go
- setDropTarget
- animTo
- newMCPFixture
- ParsePlist
- kaDecoder
- Settings
- syncPlans
- Mind
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- time.Duration
- Strom privacy statement
- El
- thumbState
- PowerState
- mcp/schema.go
- fatmerge/main.go
- mcpGuards
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- 10. Automation
- os.File
- defaultsStore
- theme.js
- live.js
- treeview.js
- .decode
- .ChatJSON
- 19.14 AI layer as built (internal/ai, internal/fsapi/ai_api.go)
- maskCtx
- CopyControl
- 8. Strom Mind
- bxFix
- compileCondition
- .eval
- run
- Dirs
- thumbFromReader
- fakeOps
- .__init__
- connectEvents
- jsNum
- Security policy
- darwinSvc
- .next
- LoadPolicy
- openConnect
- 21. v1.1.3 — Safety release (review of 1.1.2)
- plistFragment
- Schema
- xmlValue
- Readable
- makeBigDir
- Agents (MCP)
- StromDev
- stromFSEvents
- mdlsBatch
- t_quarantine
- OllamaStatus
- redirectTransport
- .undo
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- go_pkg_time
- WriteError
- readError
- UnreadableError
- abortError
- TargetExistsError
- .mkdirB
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 301 edges
2. `main()` - 182 edges
3. `writeJSON()` - 125 edges
4. `newFixture()` - 119 edges
5. `fail()` - 103 edges
6. `AppDelegate` - 88 edges
7. `badRequest()` - 78 edges
8. `newFix()` - 77 edges
9. `h()` - 76 edges
10. `wait_fn()` - 67 edges

## Surprising Connections (you probably didn't know these)
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `1. Architecture decisions (AD)` --references--> `Privacy`  [INFERRED]
  docs/PLAN.md → internal/ai/privacy.go
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (265 total, 71 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.07
Nodes (17): RejectedError, brResult, bxBR, ckResult, claudeResp, cmpReq, diagReq, errResp (+9 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (78): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+70 more)

### Community 2 - "API"
Cohesion: 0.04
Nodes (30): agentPackEntry, API, finderState, Options, Pin, pinsDoc, pinsResp, SysRunner (+22 more)

### Community 3 - "net/http.Request"
Cohesion: 0.09
Nodes (22): allow(), init(), decode(), decodeLimit(), fail(), method(), statusOf(), writeErr() (+14 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (131): bxActions, bxRun, bxSSE, sseFrame, streamingOllama, TestStopExternalNeverKillsByNameB11(), mustRead(), TestServiceTestMode() (+123 more)

### Community 5 - "mind.js"
Cohesion: 0.07
Nodes (101): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask(), askSpec() (+93 more)

### Community 6 - "newFixture"
Cohesion: 0.03
Nodes (113): arcEnt, fakeCall, fakeRunner, aiChatSpec(), fakeOllama(), TestAIAppleBridgeRoutes(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes() (+105 more)

### Community 7 - "go_pkg_errors"
Cohesion: 0.15
Nodes (31): createReq, httpError, License, opResp, opResult, pickRoots, place, section (+23 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.17
Nodes (21): jsonMember, linkReq, detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), objectMembers() (+13 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (91): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks(), TestChatModelCloudGatingAndHistory() (+83 more)

### Community 10 - "AppDelegate"
Cohesion: 0.04
Nodes (4): AppDelegate, .appVersion, .logPath, Info

### Community 11 - ".GetSettings"
Cohesion: 0.06
Nodes (13): decayWeight(), nameHash(), newAgg(), underAny(), equalStrings(), ignored(), within(), resolveExistingPath() (+5 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.05
Nodes (27): 21.5 Proposal safety (internal/mind proposals, m_*.go), plural(), jaccard(), cloneProposal(), PrivacyLabel(), mergeableNames(), mergeKey(), mergeTokens() (+19 more)

### Community 14 - "job"
Cohesion: 0.06
Nodes (38): job, JobConflict, JobCounts, jobDecision, jobManager, jobReq, JobResult, jobStart (+30 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (27): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, ChatMsg, ChatRequest, ChatResponse (+19 more)

### Community 16 - ".checksum"
Cohesion: 0.22
Nodes (9): isDataless(), cloudOnlyPath(), contentReadable(), looksBinary(), openRegular(), trimPartialRune(), ckNewHash(), init() (+1 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.05
Nodes (71): actionsSub(), api(), ApiError, applyThumb(), canPaste(), cfCard(), checkPasteboard(), checkRestart() (+63 more)

### Community 19 - "Entry"
Cohesion: 0.07
Nodes (35): branchEntry, Entry, entrySorter, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher (+27 more)

### Community 20 - "smoke.py"
Cohesion: 0.05
Nodes (22): serve(), main(), notes_html(), main(), report(), base_config(), check(), check() (+14 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (51): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+43 more)

### Community 22 - "passageStore"
Cohesion: 0.07
Nodes (26): bm25Tokens(), NewBM25(), sortHits(), TestBM25(), newPassageStore(), passageKey(), passageTexts(), quantize() (+18 more)

### Community 23 - "mind/chat.go"
Cohesion: 0.04
Nodes (52): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages`, Settings added to `ai-settings.json` (`GET/POST /api/mind/settings`) (+44 more)

### Community 24 - "Visible"
Cohesion: 0.05
Nodes (21): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), cloneEvidence(), ctxRank(), round3(), typeRank(), validEntityType(), firstVis(), Visible (+13 more)

### Community 25 - "tools.go"
Cohesion: 0.08
Nodes (45): isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), TestP1ProcessRules(), resourceErr(), resourceURI(), cleanClientName() (+37 more)

### Community 26 - "Node"
Cohesion: 0.06
Nodes (19): containsFold(), cloneNode(), nameOf(), aliasKey(), edgeKey(), entityID(), srcRank(), symmetric() (+11 more)

### Community 27 - "NativeExtractBridge"
Cohesion: 0.13
Nodes (9): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), Foundation, Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome, PageText (+1 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "refresh"
Cohesion: 0.14
Nodes (34): 19.16 Frontend as built (v1.0, web UI), afterMutation(), afterUndo(), cancelRename(), closeResultView(), commitRename(), compressSelection(), createNew() (+26 more)

### Community 30 - "go_pkg_errors"
Cohesion: 0.12
Nodes (16): ArchivedObject, Dict, MutableData, Set, UUIDBytes, RuleMatch, RulePlanEntry, ruleTestResp (+8 more)

### Community 31 - "Service"
Cohesion: 0.07
Nodes (18): HardwareProbe, healthCache, Options, PowerProbe, ProviderHealth, RecommendedModel, step, validKey() (+10 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.12
Nodes (16): 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window, 2. Browsing (+8 more)

### Community 34 - "newRulesFix"
Cohesion: 0.12
Nodes (32): TestQA2QuarantineBsdtarAndOpen(), cond(), newRulesFix(), newRulesFixIn(), rulesZip(), TestRulesConflictPolicies(), TestRulesDryRun(), TestRulesEngineApplyAllAndMemo() (+24 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (13): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+5 more)

### Community 36 - "os.FileInfo"
Cohesion: 0.10
Nodes (19): brPlan, UsageNode, usageResp, usageResult, usageWalker, actPermProblem(), actScriptBlocked(), statFlags() (+11 more)

### Community 37 - "errMessage"
Cohesion: 0.05
Nodes (54): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), brItem, maskEntry, mindOps, movePair, OpObserver, replacedItem, ruleUndoStep (+46 more)

### Community 38 - "StromWebView"
Cohesion: 0.12
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.11
Nodes (26): applyDifferences(), ascii85Decode(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune(), inflate() (+18 more)

### Community 40 - "NewService"
Cohesion: 0.15
Nodes (16): FixtureItem, Options, Runner, BuildFavoritesSFL(), fixtureFavorites(), seedSFL(), NewService(), NewWindowTarget() (+8 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.12
Nodes (23): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpRoute, mcpScope, TestChatMCPScope(), init(), withMCPHeader(), LevelFromMap() (+15 more)

### Community 42 - "Fold"
Cohesion: 0.05
Nodes (49): allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1(), namedFiles() (+41 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "session"
Cohesion: 0.08
Nodes (20): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix() (+12 more)

### Community 45 - "TrashResult"
Cohesion: 0.08
Nodes (15): fakePlatform, finderLikePlatform, nonRestorable, pathPresent(), finderTrash(), Platform, Test, isDir() (+7 more)

### Community 46 - "io.Reader"
Cohesion: 0.17
Nodes (20): readCloser, readTagger, toolsCtxReader, attr(), docxXML(), drawingText(), extractDocx(), extractODF() (+12 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), fmtDate(), has(), hook(), openHistory(), doUndo(), load() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.07
Nodes (58): fakeServer, MindModels, recorded, NewAnthropic(), collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases() (+50 more)

### Community 49 - "NativeExtractBridge"
Cohesion: 0.09
Nodes (13): 19.17 Native as built (v1.0, Swift shell), FoundationModels, StromServerInfo, .current, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError (+5 more)

### Community 51 - "v08_test.go"
Cohesion: 0.07
Nodes (38): savedSearch, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp, TestFSavedSearchOptionInjection(), parseDurationValue() (+30 more)

### Community 52 - "thumbs_test.go"
Cohesion: 0.20
Nodes (16): decodeResp(), gradient(), TestJPEGOrientation(), TestThumbArchive(), TestThumbErrors(), TestThumbGuardToken(), TestThumbLRUEviction(), TestThumbQuickLookAndSingleflight() (+8 more)

### Community 53 - "docs_screenshots.py"
Cohesion: 0.19
Nodes (6): make_home(), office(), pdf(), png(), sized(), text()

### Community 54 - "a11y"
Cohesion: 0.12
Nodes (33): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+25 more)

### Community 55 - "watchHub"
Cohesion: 0.06
Nodes (25): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+17 more)

### Community 56 - "Service"
Cohesion: 0.05
Nodes (37): FavCandidate, FavDiag, Prefs, rawFavorite, Snapshot, finderResp, fileURLPath(), candidateNames() (+29 more)

### Community 57 - "sortedKeys"
Cohesion: 0.07
Nodes (18): sortedKeys(), isWordRune(), namePatternOf(), uniqueStrings(), wordsOf(), levelRank(), VirtualList, monthGroups() (+10 more)

### Community 58 - "StromNotifier"
Cohesion: 0.25
Nodes (3): StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.10
Nodes (25): Action, actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath() (+17 more)

### Community 61 - "buildNav"
Cohesion: 0.10
Nodes (29): ancestors(), buildNav(), collapseNode(), decorateHead(), deferNav(), directChild(), expandNode(), loadPlaces() (+21 more)

### Community 62 - "context.Context"
Cohesion: 0.05
Nodes (22): autoOllama, recModels, ExecRunner(), ExecRunner(), hash32(), LexicalVector(), tokenWeight(), execRunner() (+14 more)

### Community 63 - "onPane"
Cohesion: 0.13
Nodes (31): activatePane(), applyDualLayout(), assignPaneIds(), cancelAddress(), closeTab(), commandList(), currentArea(), cycleArea() (+23 more)

### Community 64 - "tools.js"
Cohesion: 0.09
Nodes (45): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+37 more)

### Community 65 - "ollama_launch_test.go"
Cohesion: 0.30
Nodes (19): freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart(), TestOllamaLazyStartOnConnectionRefused(), TestOllamaMindTrigger(), TestOllamaNoStartWhenNotAllowed(), TestOllamaRateLimitAndGiveUp() (+11 more)

### Community 66 - "GardenDigest"
Cohesion: 0.13
Nodes (11): 21.2 Privacy evaluator and provider locality (internal/ai), max64(), dateOf(), newProvenance(), trimEntity(), DigestCluster, DigestDecision, DigestFolder (+3 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.07
Nodes (13): AVFoundation, Carbon.HIToolbox, Cocoa, experimental(), MainMenu, MenuCommand, FileDragSource, Updates (+5 more)

### Community 69 - "onJobEvent"
Cohesion: 0.16
Nodes (20): cancelConflictJob(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs(), jobControl() (+12 more)

### Community 70 - "Gardener"
Cohesion: 0.14
Nodes (10): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, gardenProblem() (+2 more)

### Community 71 - ".nowMs"
Cohesion: 0.06
Nodes (10): 19.18 Learned working folders (1.1.2, internal/mind/learn.go), fileKey(), fileKey(), newLearnState(), bg(), fileKindFor(), isPackageName(), learnFolder (+2 more)

### Community 72 - "net/url.Values"
Cohesion: 0.10
Nodes (15): searchResp, textResp, fixture, fixture, idempotencyKey(), isConnErr(), Main(), startSession() (+7 more)

### Community 73 - "renderList"
Cohesion: 0.10
Nodes (32): addRecent(), announce(), applyColumnWidths(), applyNav(), collapseBreadcrumb(), fetchVisibleTags(), filterFn(), gridMetrics() (+24 more)

### Community 74 - "h"
Cohesion: 0.28
Nodes (26): copyText(), h(), openSettings(), checkbox(), copyable(), diagLines(), finderDefaultLabel(), finderWhy() (+18 more)

### Community 75 - "workspaces.go"
Cohesion: 0.16
Nodes (15): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable() (+7 more)

### Community 76 - "run"
Cohesion: 0.12
Nodes (35): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), displayName(), ejectableVolume(), ejectTarget() (+27 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "tags.go"
Cohesion: 0.16
Nodes (23): tagsReq, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir(), ChangeTags() (+15 more)

### Community 79 - "look.test.js"
Cohesion: 0.09
Nodes (14): assert, fs, path, STATIC, test, assert, fs, INFO (+6 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "MarshalBplist"
Cohesion: 0.24
Nodes (14): URLString, encCount(), encInt(), encString(), encUint(), MarshalBplist(), minBytes(), writeUintBE() (+6 more)

### Community 83 - "watch_test.go"
Cohesion: 0.16
Nodes (18): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchActivity() (+10 more)

### Community 84 - "extractKind"
Cohesion: 0.17
Nodes (19): extractKind(), extractOffice(), readLimited(), cleanText(), DefaultMetadata(), extOf(), DefaultMetadata(), readPlain() (+11 more)

### Community 85 - "time.Time"
Cohesion: 0.08
Nodes (18): LoadPolicy, testClock, fakeRun, actShortcutsCache, evHub, openTemps, stallMap, treeLearned (+10 more)

### Community 86 - "main"
Cohesion: 0.12
Nodes (18): FinderNewWindowFunc, ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow(), SettingsDefaults(), StartFolder(), TestStartFolder() (+10 more)

### Community 87 - "privacy_test.go"
Cohesion: 0.11
Nodes (23): fakeFS, fakeInfo, fnode, NewPrivacy(), BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault() (+15 more)

### Community 88 - "MovePathCtl"
Cohesion: 0.16
Nodes (15): TestCrossDeviceMoveChecks(), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), binaryFallback(), TempSibling(), CheckRemovable(), copyFile(), copyTree(), CopyTreeReport() (+7 more)

### Community 89 - "pilot.test.js"
Cohesion: 0.10
Nodes (8): assert, test, assert, test, assert, test, assert, test

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.12
Nodes (34): branchPoint(), capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph() (+26 more)

### Community 92 - "19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native"
Cohesion: 0.15
Nodes (13): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation, 19.5 Views (+5 more)

### Community 94 - "nativeBridge"
Cohesion: 0.21
Nodes (5): nativeBridge, NativeJob, NativeResult, Segment, fakeNative

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.26
Nodes (22): openRules(), actRow(), changed(), condRow(), confirmDiscard(), load(), newFrom(), opsFor() (+14 more)

### Community 97 - "FileKeys"
Cohesion: 0.14
Nodes (7): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), TestKeychainCommands(), writeFileAtomic()

### Community 98 - "Read"
Cohesion: 0.16
Nodes (20): Client, Instance, Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+12 more)

### Community 99 - "onPane"
Cohesion: 0.18
Nodes (21): applyIconSize(), applySettings(), bindFilter(), bindPane(), emitSelection(), entryOf(), moveFocusTo(), onDragStart() (+13 more)

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.04
Nodes (56): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness", 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices (+48 more)

### Community 103 - "extract.go"
Cohesion: 0.11
Nodes (24): TestChunkSegments(), charsetReader(), collapseSpace(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText() (+16 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (27): api(), entryIcon(), field(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash() (+19 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.19
Nodes (15): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+7 more)

### Community 106 - "logf"
Cohesion: 0.09
Nodes (14): 21.3 Content gates (internal/platform, internal/mind), 0. Status, bxFix, writeFileAtomicMode(), PassageExtractable(), TestVectorsFileFormat(), dropCopyIf(), logf() (+6 more)

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "fakeProc"
Cohesion: 0.17
Nodes (3): fakeProc, ollamaAt, sysLocaleCache

### Community 110 - "OllamaInstall"
Cohesion: 0.26
Nodes (5): fakeLauncher, noLauncher, OllamaInstall, OllamaLauncher, NoOllamaLauncher()

### Community 111 - "fmtSize"
Cohesion: 0.27
Nodes (11): ariaLabel(), fmtSize(), isCut(), locLabel(), markCutAll(), rowHtml(), shownName(), sizeCell() (+3 more)

### Community 112 - "icon"
Cohesion: 0.18
Nodes (21): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+13 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "archIndex"
Cohesion: 0.18
Nodes (6): archNode, archVPath(), extractPerm(), skipOnExtract(), archParent(), nonRegular()

### Community 115 - "sprintf"
Cohesion: 0.11
Nodes (13): PackRequest, humanSize(), renderContextMD(), sanitizePackName(), uniqueDir(), uniqueName(), applyPattern(), sprintfErr() (+5 more)

### Community 116 - "RegisterExtension"
Cohesion: 0.07
Nodes (25): ChangeHook, CloseHook, Extension, RegisterCloseHook(), RegisterExtension(), init(), init(), init() (+17 more)

### Community 117 - "ollamaManager"
Cohesion: 0.16
Nodes (5): ollamaManager, OllamaProcess, sysProcess, newOllamaManager(), isLoopbackURL()

### Community 118 - "extractWith"
Cohesion: 0.17
Nodes (13): Streamer, Implementation notes, deviations and tests, extractWith(), runGoExtractor(), extractT(), mustContain(), segText(), TestExtractEML() (+5 more)

### Community 119 - "self_contained"
Cohesion: 0.26
Nodes (3): Client, run(), self_contained()

### Community 120 - "testModels"
Cohesion: 0.18
Nodes (6): ChatModels, ChatStep, extractModels, fakeChat, histModels, testModels

### Community 121 - "PullRegistry"
Cohesion: 0.27
Nodes (6): pull, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "bsdtarExtractCtx"
Cohesion: 0.27
Nodes (8): bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), globEscape(), mtreeUnvis(), parseMtree(), TestParseMtree(), FuzzMtree()

### Community 123 - "computeMask"
Cohesion: 0.19
Nodes (13): MaskOptions, maskResult, MaskRow, compileFind(), computeMask(), formatJSNumber(), jsExpand(), jsIsSpace() (+5 more)

### Community 124 - "run"
Cohesion: 0.23
Nodes (7): SystemLauncher, isDefaultOllamaHost(), ollamaHost(), serveDetached(), TestOllamaDetectMatrix(), TestOllamaHostAndAppLaunch(), run()

### Community 125 - "rulesEngine"
Cohesion: 0.08
Nodes (19): compiledRule, Rule, RuleAction, ruleBaseline, ruleExec, RuleLogEntry, RuleResult, ruleRunOut (+11 more)

### Community 126 - "SettingsStore"
Cohesion: 0.17
Nodes (7): fileStore, SettingsStore, NewSettings(), NewSettingsStore(), fakeDefaults(), TestSettingsDefaultsMissingDomain(), TestSettingsDefaultsStore()

### Community 127 - "Privacy"
Cohesion: 0.12
Nodes (16): folderID, FolderLevel, fsOps, match, parentEntry, pathGate, Privacy, PrivacyInfo (+8 more)

### Community 128 - "MovePath"
Cohesion: 0.21
Nodes (16): TestRestoreFromTrashRemovesTrashinfo(), forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFFinderTrashFailureFallsBackToHomeTrash() (+8 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "mcpProc"
Cohesion: 0.13
Nodes (7): bsdtarReader, capReader, qlState, syscallKillGroup(), TestQuicklookDarwin(), headlessStarter(), mcpProc

### Community 131 - "cmpItem"
Cohesion: 0.19
Nodes (12): bxCmp, cmpItem, cmpState, SyncItem, syncPlanResp, SyncSummary, buildSyncPlan(), syncDecide() (+4 more)

### Community 132 - "Guard"
Cohesion: 0.12
Nodes (15): Guard(), TestGuardEventsTokenParam(), TestFSecurityHeaders(), TestGuard(), TestGuardRefusesForeignOrigins(), TestGuardRawTokenParam(), contentType(), injectMeta() (+7 more)

### Community 134 - "parseTIFFExif"
Cohesion: 0.29
Nodes (8): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated(), TestExifReader()

### Community 135 - "previewEntry"
Cohesion: 0.16
Nodes (20): appendMarked(), applyPreviewVisibility(), folderIcon(), markPassageIn(), openPassage(), passageTermsRe(), previewCurrent(), previewEntry() (+12 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "metaData"
Cohesion: 0.20
Nodes (9): metaData, MetaItem, metaResp, pathContentReadable(), TestFCloudOnlyNeverRead(), readLocalMeta(), maskSplitName(), expandRuleTokensMeta() (+1 more)

### Community 140 - "log.Logger"
Cohesion: 0.22
Nodes (7): SetAppLogger(), SetLogger(), appExists(), launchDarwin(), LaunchBrowser(), TestWatchIdleSSELiveness(), watchIdle()

### Community 141 - "NewTest"
Cohesion: 0.16
Nodes (13): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+5 more)

### Community 142 - "archive.go"
Cohesion: 0.18
Nodes (10): archCache, archIndex, archRef, mtreeEntry, decodeCP437(), errTooManyEntries(), newArchIndex(), normalizeMemberName() (+2 more)

### Community 143 - "setDropTarget"
Cohesion: 0.25
Nodes (15): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+7 more)

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "newMCPFixture"
Cohesion: 0.14
Nodes (13): mcpFixture, claudeFixture(), TestClaudeDesktopCreate(), TestClaudeDesktopInvalid(), TestMCPScopeForUI(), newMCPFixture(), TestMCPGate(), TestMCPPolicyRootsFileAndOverride() (+5 more)

### Community 146 - "ParsePlist"
Cohesion: 0.20
Nodes (13): KeyedArchiver, UID, IsBplist(), ParseBplist(), sortedKeys(), toAny(), TestBplistCorruptNoPanic(), TestBplistPythonVector() (+5 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "Settings"
Cohesion: 0.15
Nodes (10): settingKind, Settings, settingSpec, checkUnknownValue(), effectiveSettings(), normalizeSetting(), sameSettingValue(), settingsSortedKeys() (+2 more)

### Community 149 - "syncPlans"
Cohesion: 0.24
Nodes (9): syncPair, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep, stampNow(), stampOfEntry() (+1 more)

### Community 150 - "Mind"
Cohesion: 0.05
Nodes (27): mindGarden, mindFix, mindState, rootsResp, init(), MindAsk(), newPathGate(), uniquePaths() (+19 more)

### Community 151 - "iapi"
Cohesion: 0.26
Nodes (14): free_port(), host_has_ollama(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart() (+6 more)

### Community 152 - "LogWriter"
Cohesion: 0.20
Nodes (7): RedactWriter, TestLogWriterRotation(), TestRedact(), LogWriter, OpenLog(), Redact(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.18
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "time.Duration"
Cohesion: 0.09
Nodes (16): httpBase, bxDup, dupFile, dupGroup, rulesFix, sseWriter, retryable(), SweepOpenTemps() (+8 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "thumbState"
Cohesion: 0.29
Nodes (6): thumbEntry, thumbFlight, thumbState, SecureAppSupport(), TestSecureAppSupport(), WriteFileAtomic()

### Community 158 - "PowerState"
Cohesion: 0.36
Nodes (5): PowerState, staticPower, SystemPower, ParsePower(), runOut()

### Community 159 - "mcp/schema.go"
Cohesion: 0.23
Nodes (12): TestSchemaValidate(), arr(), boolp(), enum(), integer(), intp(), nonEmpty(), num() (+4 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "mcpGuards"
Cohesion: 0.29
Nodes (3): mcpGuards, mcpIdemEntry, mcpRecorder

### Community 162 - "Contributing to Strom"
Cohesion: 0.29
Nodes (7): Before you open a pull request, Contributing to Strom, Getting started, License, Principles, Reporting bugs, Test data and examples

### Community 163 - "openRename"
Cohesion: 0.39
Nodes (9): openRename(), loadMeta(), paint(), render(), rowEl(), schedule(), showRenameErrors(), tokenBtn() (+1 more)

### Community 164 - "Experimental features"
Cohesion: 0.29
Nodes (7): Agents (MCP), Ask, context packs and the gardener, Build an experimental Strom, Chat with your files, Experimental features, Language models, Privacy levels with models

### Community 165 - "ParseBookmark"
Cohesion: 0.12
Nodes (17): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, bmWriter, Bookmark, BookmarkSpec, capBuffer, BuildBookmark() (+9 more)

### Community 166 - "10. Automation"
Cohesion: 0.33
Nodes (6): 10. Automation, Actions, Apple Shortcuts, Folder rules, Links, Local API for scripts

### Community 167 - "os.File"
Cohesion: 0.40
Nodes (3): actReadCapped(), TestEventLogRotation(), eventLog

### Community 168 - "defaultsStore"
Cohesion: 0.36
Nodes (3): defaultsError, defaultsStore, isDefaultsNotFound()

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 173 - ".ChatJSON"
Cohesion: 0.19
Nodes (8): AskQuery, AskVocabulary, Meta, AskSchema(), jsonList(), isConnRefused(), privacyGate(), truncateUTF8()

### Community 174 - "19.14 AI layer as built (internal/ai, internal/fsapi/ai_api.go)"
Cohesion: 0.12
Nodes (14): Hardware, LogEntry, LogFilter, StaticProbe, SystemProbe, TierInfo, TierModels, TransLog (+6 more)

### Community 175 - "maskCtx"
Cohesion: 0.33
Nodes (9): maskCtx, formatDuration(), applyMask(), maskMetaToken(), maskMetaValue(), maskToken(), pad2(), substrSpec() (+1 more)

### Community 176 - "CopyControl"
Cohesion: 0.22
Nodes (6): ctlReader, ctlItem(), skippable(), writeZip(), writeZipCtl(), CopyControl

### Community 177 - "8. Strom Mind"
Cohesion: 0.33
Nodes (6): 8. Strom Mind, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 179 - "compileCondition"
Cohesion: 0.25
Nodes (9): ruleCond, RuleCondition, compileCondition(), compileRule(), parseRuleDay(), parseRuleDays(), parseRuleSize(), ruleGlobOK() (+1 more)

### Community 180 - ".eval"
Cohesion: 0.42
Nodes (3): ruleItem, ruleNumMatch(), ruleStrMatch()

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "Dirs"
Cohesion: 0.33
Nodes (4): Default(), Dirs, Resolve(), TestResolve()

### Community 183 - "thumbFromReader"
Cohesion: 0.28
Nodes (8): downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), thumbFromReader(), tiffOrientation()

### Community 185 - "fakeOps"
Cohesion: 0.28
Nodes (3): fakeOps, FileOps, Options

### Community 186 - ".__init__"
Cohesion: 0.36
Nodes (5): _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 187 - "connectEvents"
Cohesion: 0.12
Nodes (18): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, 17.12 Frontend as built (v0.8, web UI) (+10 more)

### Community 188 - "jsNum"
Cohesion: 0.25
Nodes (5): jsNum, jn(), sp(), TestComputeMaskConflicts(), TestComputeMaskTable()

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "darwinSvc"
Cohesion: 0.32
Nodes (7): darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked()

### Community 191 - ".next"
Cohesion: 0.32
Nodes (4): asciiHex(), isHex(), pdfLexer, pdfTok

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.33
Nodes (7): 21.1 Tooling (scripts), 21.6 File operations (internal/fsapi, internal/platform, internal/finder), 21.7 Window (web/static), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), skippedNote(), RenameNoReplace()

### Community 195 - "plistFragment"
Cohesion: 0.33
Nodes (6): marshalPlistXML(), plistEscape(), plistFragment(), writePlistValue(), defaultsWriteArgs(), TestPlistRoundTrip()

### Community 196 - "Schema"
Cohesion: 0.33
Nodes (5): Schema, TestSchemaValidate(), extractJSONText(), ParseSchema(), ValidateJSON()

### Community 197 - "xmlValue"
Cohesion: 0.39
Nodes (6): xmlText(), xmlValue(), parsePlistXML(), plistNext(), plistText(), plistValue()

### Community 198 - "Readable"
Cohesion: 0.50
Nodes (3): Readable(), TestReadable(), TestReadableFIFOReturnsImmediately()

### Community 199 - "makeBigDir"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 203 - "mdlsBatch"
Cohesion: 0.33
Nodes (6): mdlsBatch(), parseMdlsPlist(), plistNum(), plistStr(), runMdls(), splitPlists()

### Community 206 - "OllamaStatus"
Cohesion: 0.40
Nodes (3): OllamaStatus, 1.0.1: Ollama auto-start, Stop Ollama, "Use AI models", TestAIOllamaStartStopRoutes()

### Community 215 - "go_pkg_time"
Cohesion: 0.13
Nodes (11): exitErr, HTTPError, pickTree, treeFile, treePlace, GardenSchema(), detachedAttr(), signalGroup() (+3 more)

## Knowledge Gaps
- **35 isolated node(s):** `bxFix`, `bxFix`, `fixture`, `.appVersion`, `.logPath` (+30 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 899 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **71 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `errMessage`, `Strom — Explorer-style file manager for macOS`, `.nowMs`, `mcp_filter.go`, `19.14 AI layer as built (internal/ai, internal/fsapi/ai_api.go)`, `NativeExtractBridge`, `refresh`?**
  _High betweenness centrality (0.211) - this node is a cross-community bridge._
- **Are the 139 inferred relationships involving `main()` (e.g. with `_reset()` and `t_a11y_dialogs()`) actually correct?**
  _`main()` has 139 INFERRED edges - model-reasoned connections that need verification._
- **What connects `bxFix`, `bxFix`, `fixture` to the rest of the system?**
  _35 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.0678095238095238 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `refresh` to `api`, `renderList`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `FakeOllama`?**
  _High betweenness centrality (0.172) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.03111111111111111 - nodes in this community are weakly interconnected._
- **Why does `FakeOllama` connect `FakeOllama` to `main`, `smoke.py`, `iapi`, `.__init__`, `refresh`?**
  _High betweenness centrality (0.109) - this node is a cross-community bridge._