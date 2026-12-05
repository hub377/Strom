# Graph Report - strom  (2026-12-05)

## Corpus Check
- 353 files · ~640,317 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 8 file(s) not represented in the graph (top: (none) 5, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6354 nodes · 22006 edges · 265 communities (187 shown, 78 thin omitted)
- Extraction: 81% EXTRACTED · 19% INFERRED · 0% AMBIGUOUS · INFERRED: 4247 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `fed6a085`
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
- badRequest
- String
- app.js
- Entry
- smoke.py
- mac-check.sh
- passageStore
- mind/chat.go
- Node
- tools.go
- Graph
- main
- refresh
- finder/xattr_darwin.go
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
- extract_office.go
- toast
- mustSettings
- NativeExtractBridge
- QuickLookController
- v08_test.go
- thumbs_test.go
- docs_screenshots.py
- a11y
- kqueueBackend
- Service
- .Query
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
- bplist.go
- watch_test.go
- extractWith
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
- favorites.go
- api
- ai/settings.go
- privacy.go
- Changelog
- Runner
- OllamaProcess
- OllamaInstall
- fmtSize
- icon
- treecam.js
- archIndex
- Cocoa
- RegisterExtension
- ollamaManager
- dirPoller
- self_contained
- Path
- PullRegistry
- ProcessGroup
- rename_mask.go
- run
- rulesEngine
- nonTestAPI
- Privacy
- MovePath
- Building and releasing Strom
- mcpProc
- cmpItem
- Prefs
- FakeOllama
- previewEntry
- createPage
- build
- fakeFS
- Pilot
- log.Logger
- NewTest
- archive.go
- setDropTarget
- animTo
- mcp_api_test.go
- UID
- kaDecoder
- Settings
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- workQueue
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- sseWriter
- Strom privacy statement
- El
- 20. v1.1 — Chat with your files (grounded answers with sources)
- PowerState
- mcp/schema.go
- fatmerge/main.go
- .do
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- 10. Automation
- inotifyBackend
- finder/xattr_linux.go
- theme.js
- live.js
- treeview.js
- .decode
- .Ask
- TransLog
- pathGate
- CopyControl
- 8. Strom Mind
- bxFix
- 4. API contract (JSON)
- fixture
- run
- Dirs
- 10. v0.4 — "Polish & robustness"
- fakeOps
- usageResult
- connectEvents
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- Security policy
- fseventsWatcher
- parseMtree
- LoadPolicy
- openConnect
- 11. v0.5 — "Feels like part of macOS": system language + Finder setup
- 5. UI design
- Locality
- xmlValue
- Readable
- makeBigDir
- Agents (MCP)
- StromDev
- stromFSEvents
- 8. v0.2 — Evolution (contract addendum)
- t_quarantine
- redirectTransport
- .undo
- entrySorter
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
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `1. Architecture decisions (AD)` --references--> `Privacy`  [INFERRED]
  docs/PLAN.md → internal/ai/privacy.go

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (265 total, 78 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.06
Nodes (16): brResult, bxBR, ckResult, cmpReq, diagReq, dupFile, pathResp, envLocale() (+8 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (79): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+71 more)

### Community 2 - "API"
Cohesion: 0.04
Nodes (28): agentPackEntry, API, finderState, Options, Pin, pinsDoc, pinsResp, SysRunner (+20 more)

### Community 3 - "net/http.Request"
Cohesion: 0.09
Nodes (24): allow(), init(), decode(), decodeLimit(), fail(), method(), writeErr(), writeJSON() (+16 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (122): bxActions, bxRun, bxSSE, TestStopExternalNeverKillsByNameB11(), TestActionsSelectFromStdout(), bxFind(), TestActionsBackgroundProcess(), TestActionsBuiltinCopyTree() (+114 more)

### Community 5 - "mind.js"
Cohesion: 0.07
Nodes (100): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask(), askSpec() (+92 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (100): arcEnt, errResp, searchResp, TestAISettingsRoute(), setBsdtarPath(), TestBsdtarBackedArchive(), tarSeed(), zipSeed() (+92 more)

### Community 7 - "go_pkg_errors"
Cohesion: 0.16
Nodes (28): createReq, httpError, License, opResp, opResult, pickRoots, place, section (+20 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.17
Nodes (18): jsonMember, linkReq, insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), objectMembers(), splitLines() (+10 more)

### Community 9 - "newFix"
Cohesion: 0.04
Nodes (100): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks() (+92 more)

### Community 10 - "AppDelegate"
Cohesion: 0.06
Nodes (4): AppDelegate, .appVersion, .logPath, Info

### Community 11 - ".GetSettings"
Cohesion: 0.04
Nodes (28): mindState, rootsResp, decayWeight(), nameHash(), newAgg(), newLearnState(), underAny(), equalStrings() (+20 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.04
Nodes (36): 21.5 Proposal safety (internal/mind proposals, m_*.go), plural(), cloneProposal(), PrivacyLabel(), mergeableNames(), mergeKey(), mergeTokens(), splitLegal() (+28 more)

### Community 14 - "job"
Cohesion: 0.06
Nodes (39): job, JobConflict, JobCounts, jobDecision, jobManager, JobResult, jobStart, jobUndo (+31 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (29): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, ChatMsg, ChatRequest, ChatResponse (+21 more)

### Community 16 - "badRequest"
Cohesion: 0.09
Nodes (19): jobReq, badRequest(), New(), queryBool(), requireDir(), errArchive(), isVirtualPath(), validateServerURL() (+11 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.05
Nodes (71): actionsSub(), api(), ApiError, applyThumb(), canPaste(), cfCard(), checkPasteboard(), checkRestart() (+63 more)

### Community 19 - "Entry"
Cohesion: 0.09
Nodes (32): branchEntry, Entry, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher, smartResp (+24 more)

### Community 20 - "smoke.py"
Cohesion: 0.08
Nodes (16): serve(), main(), notes_html(), main(), report(), self_contained(), check(), check() (+8 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (51): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+43 more)

### Community 22 - "passageStore"
Cohesion: 0.05
Nodes (36): bxFix, writeFileAtomicMode(), bm25Tokens(), NewBM25(), sortHits(), TestBM25(), newGraph(), newWorkQueue() (+28 more)

### Community 23 - "mind/chat.go"
Cohesion: 0.04
Nodes (50): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), 21.7 Window (web/static), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages` (+42 more)

### Community 24 - "Node"
Cohesion: 0.04
Nodes (33): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), containsFold(), cloneEvidence(), cloneNode(), ctxRank(), nameOf(), round3(), typeRank() (+25 more)

### Community 25 - "tools.go"
Cohesion: 0.08
Nodes (43): isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), resourceErr(), resourceURI(), decodeParams(), errf() (+35 more)

### Community 26 - "Graph"
Cohesion: 0.13
Nodes (10): aliasKey(), edgeKey(), entityID(), srcRank(), symmetric(), copyEdge(), Edge, Graph (+2 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "refresh"
Cohesion: 0.14
Nodes (34): 19.16 Frontend as built (v1.0, web UI), afterMutation(), afterUndo(), cancelRename(), closeResultView(), commitRename(), compressSelection(), createNew() (+26 more)

### Community 30 - "finder/xattr_darwin.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 31 - "Service"
Cohesion: 0.04
Nodes (43): Hardware, HardwareProbe, healthCache, Meta, Options, PowerProbe, ProviderHealth, RecommendedModel (+35 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.12
Nodes (16): 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window, 2. Browsing (+8 more)

### Community 34 - "newRulesFix"
Cohesion: 0.10
Nodes (34): rulesFix, TestRuleProposePlace(), TestQA2QuarantineBsdtarAndOpen(), cond(), newRulesFix(), newRulesFixIn(), rulesZip(), TestRulesConflictPolicies() (+26 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "os.FileInfo"
Cohesion: 0.12
Nodes (17): folderID, brPlan, levelRank(), actPermProblem(), actScriptBlocked(), statFlags(), isDataless(), statFlags() (+9 more)

### Community 37 - "errMessage"
Cohesion: 0.08
Nodes (29): brItem, mindOps, movePair, replacedItem, ruleUndoStep, treeSig, conflict(), decodeBulk() (+21 more)

### Community 38 - "StromWebView"
Cohesion: 0.12
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.08
Nodes (38): syncPair, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep, stampNow(), stampOfEntry() (+30 more)

### Community 40 - "NewService"
Cohesion: 0.14
Nodes (17): darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked(), NewService() (+9 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.11
Nodes (19): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpRoute, mcpScope, withMCPHeader(), LevelFromMap(), looksAbsPath(), mcpFilterValue() (+11 more)

### Community 42 - "Fold"
Cohesion: 0.06
Nodes (36): HighlightTerms(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1() (+28 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "session"
Cohesion: 0.08
Nodes (20): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix() (+12 more)

### Community 45 - "TrashResult"
Cohesion: 0.09
Nodes (13): fakePlatform, finderLikePlatform, nonRestorable, pathPresent(), finderTrash(), Platform, Test, isDir() (+5 more)

### Community 46 - "extract_office.go"
Cohesion: 0.10
Nodes (41): readTagger, toolsCtxReader, charsetReader(), collapseSpace(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252() (+33 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), fmtDate(), has(), hook(), openHistory(), doUndo(), load() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.08
Nodes (54): fakeServer, recorded, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+46 more)

### Community 49 - "NativeExtractBridge"
Cohesion: 0.06
Nodes (21): 19.17 Native as built (v1.0, Swift shell), Foundation, FoundationModels, StromServerInfo, .current, AppleJob, AppleModelBridge, AppleOnDeviceModel (+13 more)

### Community 51 - "v08_test.go"
Cohesion: 0.06
Nodes (39): MetaItem, metaResp, savedSearch, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp (+31 more)

### Community 52 - "thumbs_test.go"
Cohesion: 0.11
Nodes (25): textResp, downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), tiffOrientation() (+17 more)

### Community 53 - "docs_screenshots.py"
Cohesion: 0.18
Nodes (6): make_home(), office(), pdf(), png(), sized(), text()

### Community 54 - "a11y"
Cohesion: 0.12
Nodes (32): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+24 more)

### Community 55 - "kqueueBackend"
Cohesion: 0.13
Nodes (9): kqueueBackend, pollBackend, watchBackend, newWatchBackend(), equalStrings(), startFSEvents(), newWatchBackend(), newWatchBackend() (+1 more)

### Community 56 - "Service"
Cohesion: 0.06
Nodes (17): FavCandidate, FavDiag, Options, Runner, Snapshot, candidateNames(), classifyErr(), diagStatus() (+9 more)

### Community 57 - ".Query"
Cohesion: 0.09
Nodes (16): PackRequest, firstVis(), Result, StructuredQuery, VirtualList, monthGroups(), parseDate(), AskResult (+8 more)

### Community 58 - "StromNotifier"
Cohesion: 0.21
Nodes (3): StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.11
Nodes (21): Action, actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath() (+13 more)

### Community 61 - "buildNav"
Cohesion: 0.10
Nodes (29): ancestors(), buildNav(), collapseNode(), decorateHead(), deferNav(), directChild(), expandNode(), loadPlaces() (+21 more)

### Community 62 - "context.Context"
Cohesion: 0.04
Nodes (34): MindModels, ModelInfo, recModels, ExecRunner(), pathsOf(), TestFCloudOnlyNeverRead(), ckNewHash(), toolsHashFile() (+26 more)

### Community 63 - "onPane"
Cohesion: 0.13
Nodes (31): activatePane(), applyDualLayout(), assignPaneIds(), cancelAddress(), closeTab(), commandList(), currentArea(), cycleArea() (+23 more)

### Community 64 - "tools.js"
Cohesion: 0.09
Nodes (45): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+37 more)

### Community 65 - "ollama_launch_test.go"
Cohesion: 0.26
Nodes (20): OllamaStatus, freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart(), TestOllamaLazyStartOnConnectionRefused(), TestOllamaMindTrigger(), TestOllamaNoStartWhenNotAllowed() (+12 more)

### Community 66 - "GardenDigest"
Cohesion: 0.07
Nodes (20): 21.1 Tooling (scripts), 21.2 Privacy evaluator and provider locality (internal/ai), 21.3 Content gates (internal/platform, internal/mind), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), 0. Status, max64(), PassageExtractable() (+12 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.08
Nodes (6): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.16
Nodes (20): cancelConflictJob(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs(), jobControl() (+12 more)

### Community 70 - "Gardener"
Cohesion: 0.06
Nodes (23): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, httpBase (+15 more)

### Community 71 - ".nowMs"
Cohesion: 0.05
Nodes (16): 19.18 Learned working folders (1.1.2, internal/mind/learn.go), walkSkipped(), jaccard(), validEntityType(), fileKey(), fileKey(), embedInput(), extractUser() (+8 more)

### Community 72 - "net/url.Values"
Cohesion: 0.15
Nodes (11): idempotencyKey(), isConnErr(), Main(), startSession(), NewServer(), Backend, Config, fakeCall (+3 more)

### Community 73 - "renderList"
Cohesion: 0.10
Nodes (32): addRecent(), announce(), applyColumnWidths(), applyNav(), collapseBreadcrumb(), fetchVisibleTags(), filterFn(), gridMetrics() (+24 more)

### Community 74 - "h"
Cohesion: 0.28
Nodes (26): copyText(), h(), openSettings(), checkbox(), copyable(), diagLines(), finderDefaultLabel(), finderWhy() (+18 more)

### Community 75 - "workspaces.go"
Cohesion: 0.21
Nodes (17): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable() (+9 more)

### Community 76 - "run"
Cohesion: 0.12
Nodes (35): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), displayName(), ejectableVolume(), ejectTarget() (+27 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "tags.go"
Cohesion: 0.20
Nodes (22): finderResp, tagsReq, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), xattrDir(), ChangeTags() (+14 more)

### Community 79 - "look.test.js"
Cohesion: 0.09
Nodes (14): assert, fs, path, STATIC, test, assert, fs, INFO (+6 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "bplist.go"
Cohesion: 0.12
Nodes (23): Dict, Set, URLString, capBuffer, encCount(), encInt(), encString(), encUint() (+15 more)

### Community 83 - "watch_test.go"
Cohesion: 0.18
Nodes (16): watchTest, TestWatchInternalSubscription(), changedFor(), countType(), newWatchTest(), TestWatchActivity(), TestWatchCap(), TestWatchClose() (+8 more)

### Community 84 - "extractWith"
Cohesion: 0.07
Nodes (34): Streamer, 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), Implementation notes, deviations and tests, extractWith(), normalizeSegments(), normalizeText(), readLimited(), runGoExtractor() (+26 more)

### Community 85 - "time.Time"
Cohesion: 0.04
Nodes (36): LoadPolicy, testClock, fakeRun, actShortcutsCache, evHub, mcpGuards, mcpIdemEntry, mcpRecorder (+28 more)

### Community 86 - "main"
Cohesion: 0.10
Nodes (20): FinderNewWindowFunc, ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow(), SettingsDefaults(), StartFolder(), TestStartFolder() (+12 more)

### Community 87 - "privacy_test.go"
Cohesion: 0.24
Nodes (20): NewPrivacy(), BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104(), TestPrivacyConfiguredThroughSymlinkedPrefix() (+12 more)

### Community 88 - "MovePathCtl"
Cohesion: 0.16
Nodes (17): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), TestCrossDeviceMoveChecks(), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), binaryFallback(), RenameNoReplace(), TempSibling(), CheckRemovable(), copyFile() (+9 more)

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
Cohesion: 0.33
Nodes (3): nativeBridge, NativeJob, NativeResult

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.26
Nodes (22): openRules(), actRow(), changed(), condRow(), confirmDiscard(), load(), newFrom(), opsFor() (+14 more)

### Community 97 - "FileKeys"
Cohesion: 0.15
Nodes (7): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), TestKeychainCommands(), writeFileAtomic()

### Community 98 - "Read"
Cohesion: 0.19
Nodes (18): Client, Instance, Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+10 more)

### Community 99 - "onPane"
Cohesion: 0.18
Nodes (21): applyIconSize(), applySettings(), bindFilter(), bindPane(), emitSelection(), entryOf(), moveFocusTo(), onDragStart() (+13 more)

### Community 100 - "main"
Cohesion: 0.16
Nodes (18): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+10 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.15
Nodes (13): 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture (+5 more)

### Community 103 - "favorites.go"
Cohesion: 0.21
Nodes (19): FixtureItem, rawFavorite, fileURLPath(), BuildFavoritesSFL(), classify(), classifyAll(), field(), folderHint() (+11 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (27): api(), entryIcon(), field(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash() (+19 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.18
Nodes (15): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+7 more)

### Community 106 - "privacy.go"
Cohesion: 0.29
Nodes (8): FolderLevel, fsOps, parentEntry, newPrivacy(), osFS(), splitComps(), under(), underFold()

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (20): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+12 more)

### Community 109 - "OllamaProcess"
Cohesion: 0.15
Nodes (5): fakeProc, OllamaProcess, sysProcess, sysLocaleCache, serveDetached()

### Community 110 - "OllamaInstall"
Cohesion: 0.20
Nodes (6): fakeLauncher, noLauncher, ollamaAt, OllamaInstall, OllamaLauncher, NoOllamaLauncher()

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
Cohesion: 0.15
Nodes (8): archIndex, archNode, archVPath(), extractPerm(), skipOnExtract(), skippable(), archParent(), nonRegular()

### Community 115 - "Cocoa"
Cohesion: 0.17
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 116 - "RegisterExtension"
Cohesion: 0.07
Nodes (26): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), ChangeHook, CloseHook, Extension, OpObserver, RegisterCloseHook(), RegisterExtension(), init() (+18 more)

### Community 117 - "ollamaManager"
Cohesion: 0.25
Nodes (3): ollamaManager, newOllamaManager(), isLoopbackURL()

### Community 118 - "dirPoller"
Cohesion: 0.18
Nodes (9): dirPoller, editWatcher, pollSig, newEditWatcher(), newEditWatcher(), dirSignature(), newDirPoller(), TestDirPollerSkipsBigDirs() (+1 more)

### Community 120 - "Path"
Cohesion: 0.17
Nodes (7): base_config(), make_chat_fixture(), make_docx(), make_fixture(), make_text_pdf(), make_xlsx(), _zip()

### Community 121 - "PullRegistry"
Cohesion: 0.21
Nodes (7): pull, PullProgress, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "ProcessGroup"
Cohesion: 0.20
Nodes (12): ExecRunner(), bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), findBsdtar(), globEscape() (+4 more)

### Community 123 - "rename_mask.go"
Cohesion: 0.05
Nodes (57): exifInfo, jsNum, maskCtx, maskEntry, MaskOptions, maskResult, MaskRow, metaData (+49 more)

### Community 124 - "run"
Cohesion: 0.21
Nodes (8): SystemLauncher, isDefaultOllamaHost(), ollamaHost(), TestOllamaDetectMatrix(), TestOllamaHostAndAppLaunch(), TestCompare(), TestSmartSaveListAndWalkRun(), run()

### Community 125 - "rulesEngine"
Cohesion: 0.06
Nodes (37): compiledRule, Rule, RuleAction, ruleBaseline, ruleCond, RuleCondition, ruleExec, RuleLogEntry (+29 more)

### Community 126 - "nonTestAPI"
Cohesion: 0.26
Nodes (9): fakeCall, fakeRunner, nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable(), withVolumes() (+1 more)

### Community 127 - "Privacy"
Cohesion: 0.21
Nodes (5): match, Privacy, PrivacyInfo, privSnap, moreRestrictive()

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
Cohesion: 0.21
Nodes (11): bxCmp, cmpItem, cmpState, SyncItem, syncPlanResp, SyncSummary, buildSyncPlan(), syncDecide() (+3 more)

### Community 132 - "Prefs"
Cohesion: 0.19
Nodes (13): Prefs, FuzzXMLPlist(), TestKeyedArchiveXMLAndUnknownClass(), TestXMLPlist(), applyPrefsOverlay(), boolPref(), DefaultPrefs(), NormalizePrefs() (+5 more)

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 135 - "previewEntry"
Cohesion: 0.16
Nodes (20): appendMarked(), applyPreviewVisibility(), folderIcon(), markPassageIn(), openPassage(), passageTermsRe(), previewCurrent(), previewEntry() (+12 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "fakeFS"
Cohesion: 0.14
Nodes (3): fakeFS, fakeInfo, fnode

### Community 140 - "log.Logger"
Cohesion: 0.21
Nodes (9): SetAppLogger(), SetLogger(), appExists(), launchDarwin(), LaunchBrowser(), New(), start(), TestTestTrashEnv() (+1 more)

### Community 141 - "NewTest"
Cohesion: 0.19
Nodes (11): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+3 more)

### Community 142 - "archive.go"
Cohesion: 0.20
Nodes (11): archCache, archRef, readCloser, archiveFormatOf(), decodeCP437(), errTooManyEntries(), newArchIndex(), normalizeMemberName() (+3 more)

### Community 143 - "setDropTarget"
Cohesion: 0.25
Nodes (15): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+7 more)

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "mcp_api_test.go"
Cohesion: 0.05
Nodes (39): claudeResp, mcpFixture, mindFix, sseFrame, streamingOllama, newChatFix(), newStreamingOllama(), readSSE() (+31 more)

### Community 146 - "UID"
Cohesion: 0.50
Nodes (4): KeyedArchiver, UID, sortedKeys(), toAny()

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "Settings"
Cohesion: 0.06
Nodes (27): defaultsError, defaultsStore, fileStore, settingKind, Settings, settingSpec, SettingsStore, thumbEntry (+19 more)

### Community 149 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 150 - "workQueue"
Cohesion: 0.13
Nodes (3): QueueStatus, Status, workQueue

### Community 151 - "iapi"
Cohesion: 0.23
Nodes (14): free_port(), host_has_ollama(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart() (+6 more)

### Community 152 - "LogWriter"
Cohesion: 0.20
Nodes (7): RedactWriter, TestLogWriterRotation(), TestRedact(), LogWriter, OpenLog(), Redact(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.18
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 158 - "PowerState"
Cohesion: 0.36
Nodes (5): PowerState, staticPower, SystemPower, ParsePower(), runOut()

### Community 159 - "mcp/schema.go"
Cohesion: 0.23
Nodes (12): TestSchemaValidate(), arr(), boolp(), enum(), integer(), intp(), nonEmpty(), num() (+4 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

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
Cohesion: 0.21
Nodes (11): bmWriter, BookmarkSpec, BuildBookmark(), ParseBookmark(), TestBookmarkCorrupt(), TestBookmarkRelativeURL(), TestBookmarkRoundtrip(), FuzzBookmark() (+3 more)

### Community 166 - "10. Automation"
Cohesion: 0.33
Nodes (6): 10. Automation, Actions, Apple Shortcuts, Folder rules, Links, Local API for scripts

### Community 167 - "inotifyBackend"
Cohesion: 0.28
Nodes (3): inotifyBackend, actReadCapped(), parentDir()

### Community 168 - "finder/xattr_linux.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 173 - ".Ask"
Cohesion: 0.33
Nodes (4): AskQuery, AskVocabulary, AskSchema(), jsonList()

### Community 174 - "TransLog"
Cohesion: 0.40
Nodes (4): LogEntry, LogFilter, TransLog, NewTransLog()

### Community 176 - "CopyControl"
Cohesion: 0.22
Nodes (5): ctlReader, ctlItem(), writeZip(), writeZipCtl(), CopyControl

### Community 177 - "8. Strom Mind"
Cohesion: 0.33
Nodes (6): 8. Strom Mind, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 179 - "4. API contract (JSON)"
Cohesion: 0.40
Nodes (5): 4. API contract (JSON), Endpoints, Entry object, Platform layer, Process flags

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "Dirs"
Cohesion: 0.33
Nodes (4): Default(), Dirs, Resolve(), TestResolve()

### Community 183 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 185 - "fakeOps"
Cohesion: 0.28
Nodes (3): fakeOps, FileOps, Options

### Community 186 - "usageResult"
Cohesion: 0.39
Nodes (5): UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 187 - "connectEvents"
Cohesion: 0.12
Nodes (18): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, 17.12 Frontend as built (v0.8, web UI) (+10 more)

### Community 188 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.25
Nodes (8): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 191 - "parseMtree"
Cohesion: 0.47
Nodes (5): mtreeEntry, mtreeUnvis(), parseMtree(), TestParseMtree(), FuzzMtree()

### Community 192 - "LoadPolicy"
Cohesion: 0.22
Nodes (3): alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "11. v0.5 — "Feels like part of macOS": system language + Finder setup"
Cohesion: 0.50
Nodes (4): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, Bookmark

### Community 195 - "5. UI design"
Cohesion: 0.50
Nodes (4): 5. UI design, Behaviour, Element IDs (contract for smoke tests — must exist), Keyboard map (Ctrl and ⌘ both accepted)

### Community 196 - "Locality"
Cohesion: 0.50
Nodes (4): TestLocality(), IsCloud(), Locality(), TestIsCloud()

### Community 197 - "xmlValue"
Cohesion: 0.22
Nodes (11): xmlText(), xmlValue(), marshalPlistXML(), parsePlistXML(), plistEscape(), plistFragment(), plistNext(), plistText() (+3 more)

### Community 198 - "Readable"
Cohesion: 0.50
Nodes (3): Readable(), TestReadable(), TestReadableFIFOReturnsImmediately()

### Community 199 - "makeBigDir"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 203 - "8. v0.2 — Evolution (contract addendum)"
Cohesion: 0.67
Nodes (3): 8. v0.2 — Evolution (contract addendum), New / changed endpoints, UI additions — element contract

### Community 215 - "go_pkg_time"
Cohesion: 0.08
Nodes (18): exitErr, HTTPError, RejectedError, ArchivedObject, MutableData, UUIDBytes, pickTree, setResp (+10 more)

## Knowledge Gaps
- **35 isolated node(s):** `bxFix`, `bxFix`, `fixture`, `.appVersion`, `.logPath` (+30 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 895 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **78 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `Strom — Explorer-style file manager for macOS`, `.nowMs`, `mcp_filter.go`, `NativeExtractBridge`, `RegisterExtension`, `refresh`, `Service`?**
  _High betweenness centrality (0.203) - this node is a cross-community bridge._
- **Are the 139 inferred relationships involving `main()` (e.g. with `_reset()` and `t_a11y_dialogs()`) actually correct?**
  _`main()` has 139 INFERRED edges - model-reasoned connections that need verification._
- **What connects `bxFix`, `bxFix`, `fixture` to the rest of the system?**
  _35 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06422466422466422 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `refresh` to `api`, `renderList`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `FakeOllama`?**
  _High betweenness centrality (0.163) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.03099612548431446 - nodes in this community are weakly interconnected._
- **Why does `API` connect `API` to `net/http.Request`, `newFixture`, `job`, `badRequest`, `mcp_api_test.go`, `Entry`, `Settings`, `errMessage`, `mcp_filter.go`, `mustSettings`, `bxFix`, `fixture`, `thumbs_test.go`, `Dirs`, `.actionsRun`, `tags.go`, `time.Time`, `go_pkg_time`, `RegisterExtension`, `rulesEngine`?**
  _High betweenness centrality (0.123) - this node is a cross-community bridge._