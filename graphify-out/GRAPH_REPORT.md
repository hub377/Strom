# Graph Report - Strom  (2026-12-04)

## Corpus Check
- 340 files · ~607,759 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 15 file(s) not represented in the graph (top: .css 7, (none) 5, .pbxproj 1)

## Summary
- 6272 nodes · 21967 edges · 273 communities (193 shown, 80 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 4320 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `c8c178c4`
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
- platform.go
- go_pkg_strings
- newFix
- AppDelegate
- within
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
- .Chat
- Visible
- tools.go
- Node
- errMessage
- context.Context
- run
- go_pkg_errors
- Service
- tree.js
- rulesEngine
- newRulesFix
- NativeChrome
- 21.3 Content gates (internal/platform, internal/mind)
- FileMeta
- StromWebView
- ExtractPDFBytes
- mcpGuards
- mcp_filter.go
- Fold
- invalidate
- session
- Platform
- Segment
- api
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbs_test.go
- NativeExtractBridge
- a11y
- dirPoller
- Service
- sortedKeys
- mcp_api_test.go
- attach
- .actionsRun
- syncTree
- sync.Mutex
- onPane
- tools.js
- OllamaInstall
- 21. v1.1.3 — Safety release (review of 1.1.2)
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- connectEvents
- Gardener
- .nowMs
- net/url.Values
- bindPane
- h
- workspaces.go
- displayName
- treedata.js
- Tag
- look.test.js
- ollamaManager
- native.js
- MarshalBplist
- watch_test.go
- TestExtractOffice
- 19.14 AI layer as built (internal/ai, internal/fsapi/ai_api.go)
- main
- privacy_test.go
- MovePathCtl
- pilot.test.js
- pilot.js
- draw
- ollama_launch_test.go
- ContinuityImporter
- Segment
- openUsage
- openRules
- FileKeys
- Read
- Strom 1.1.3
- main
- hold
- Strom — Explorer-style file manager for macOS
- favorites.go
- openCompare
- ai/settings.go
- privacy.go
- Changelog
- Runner
- os.FileInfo
- CopyControl
- fmtSize
- openDuplicates
- treecam.js
- archNode
- Cocoa
- RegisterExtension
- metaData
- TrashResult
- fakeProc
- extractKind
- PullRegistry
- ProcessGroup
- rename_mask.go
- spotlight_test.go
- Rule
- .Ask
- Privacy
- MovePath
- .run
- mcpProc
- cmpItem
- smoke.py
- FakeOllama
- openRowMenu
- previewEntry
- createPage
- build
- fakeFS
- Pilot
- log.Logger
- NewTest
- versionStem
- setDropTarget
- animTo
- newChatFix
- ParsePlist
- kaDecoder
- Settings
- .Query
- Mind
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- time.Duration
- Strom privacy statement
- El
- setView
- Overview
- mcp/schema.go
- parseTIFFExif
- dictValue
- session
- openRename
- fatmerge/main.go
- ParseBookmark
- PowerState
- .pins
- Hardware
- theme.js
- live.js
- treeview.js
- requireXattrs
- navigate
- .add
- writePlistValue
- CopyControl
- extract.go
- staticHandler
- .__init__
- run
- Dirs
- 10. v0.4 — "Polish & robustness"
- BuildFavoritesSFL
- fakeOps
- usageResult
- 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- .decode
- bsdtarReader
- parseMtree
- LoadPolicy
- openConnect
- bxFix
- rename_mask_test.go
- sseWriter
- xmlValue
- Claude and other agents (MCP)
- makeBigDir
- Use Strom from Claude and other agents (MCP)
- StromDev
- stromFSEvents
- chunkText
- ollamaAt
- testing.M
- redirectTransport
- 5. UI design
- .undo
- entrySorter
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- go_pkg_strings
- WriteError
- TestOllamaHostAndAppLaunch
- readError
- UnreadableError
- abortError
- TargetExistsError
- t_quarantine
- .mkdirB
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- CLAUDE.md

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
- `1. Architecture decisions (AD)` --references--> `Privacy`  [INFERRED]
  docs/PLAN.md → internal/ai/privacy.go
- `17.6 Folder sync (extends Compare Folders)` --references--> `conflict()`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/api.go
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `20.2 Passages and index` --references--> `loc()`  [INFERRED]
  docs/DESIGN.md → web/static/tree/strom-gestures.js
- `Index` --references--> `loc()`  [INFERRED]
  docs/DESIGN.md → web/static/tree/strom-gestures.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (273 total, 80 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.07
Nodes (17): RejectedError, brResult, bxBR, ckResult, cmpReq, diagReq, dupFile, pathResp (+9 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (78): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+70 more)

### Community 2 - "API"
Cohesion: 0.05
Nodes (21): agentPackEntry, API, finderState, Options, SysRunner, sysRunnerBox, EnsurePrivateDir(), init() (+13 more)

### Community 3 - "net/http.Request"
Cohesion: 0.09
Nodes (21): allow(), decode(), decodeLimit(), fail(), method(), writeErr(), writeJSON(), init() (+13 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (122): bxRun, bxSSE, TestStopExternalNeverKillsByNameB11(), darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed() (+114 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (108): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20.9 Frontend as built (1.1, web UI), 20. v1.1 — Chat with your files (grounded answers with sources) (+100 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (93): arcEnt, errResp, aiChatSpec(), fakeOllama(), TestAIAppleBridgeRoutes(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes(), TestAIPrivacyAndLogRoutes() (+85 more)

### Community 7 - "platform.go"
Cohesion: 0.15
Nodes (31): createReq, httpError, License, opResp, opResult, pickRoots, place, section (+23 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.19
Nodes (11): jsonMember, linkReq, insertMember(), marshalIndented(), mergeClaudeConfig(), objectMembers(), logit(), sigmoid() (+3 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (99): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks(), TestChatModelCloudGatingAndHistory() (+91 more)

### Community 10 - "AppDelegate"
Cohesion: 0.04
Nodes (7): 16.7 As built (v0.7.0), AppDelegate, .appVersion, .logPath, StromNotifier, .supported, UserNotifications

### Community 11 - "within"
Cohesion: 0.05
Nodes (13): decayWeight(), nameHash(), newAgg(), underAny(), equalStrings(), ignored(), within(), resolveExistingPath() (+5 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.04
Nodes (34): mindFix, plural(), jaccard(), cloneProposal(), PrivacyLabel(), mergeableNames(), mergeKey(), mergeTokens() (+26 more)

### Community 14 - "job"
Cohesion: 0.07
Nodes (26): job, JobConflict, JobCounts, jobDecision, jobManager, jobReq, JobResult, jobStart (+18 more)

### Community 15 - "Usage"
Cohesion: 0.07
Nodes (15): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, ChatRequest, ChatResponse, Lexical (+7 more)

### Community 16 - "badRequest"
Cohesion: 0.06
Nodes (41): 19.18 Learned working folders (1.1.2, internal/mind/learn.go), 9.2 Archive virtual paths, mindOps, RuleAction, ruleExec, RuleResult, ruleRunResp, badRequest() (+33 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.05
Nodes (75): applyIconSize(), applySettings(), applyThumb(), buildNav(), closeInfo(), closeMenu(), closeMenus(), closeSub() (+67 more)

### Community 19 - "Entry"
Cohesion: 0.06
Nodes (42): branchEntry, Entry, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher, smartResp (+34 more)

### Community 20 - "smoke.py"
Cohesion: 0.07
Nodes (14): main(), notes_html(), Client, main(), report(), run(), self_contained(), check() (+6 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (51): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+43 more)

### Community 22 - "passageStore"
Cohesion: 0.05
Nodes (36): bxFix, writeFileAtomicMode(), bm25Tokens(), NewBM25(), sortHits(), TestBM25(), TestChunkSegments(), ChunkSegments() (+28 more)

### Community 23 - ".Chat"
Cohesion: 0.07
Nodes (41): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), 21.7 Window (web/static), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages` (+33 more)

### Community 24 - "Visible"
Cohesion: 0.05
Nodes (23): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), cloneEvidence(), ctxRank(), round3(), typeRank(), humanSize(), renderContextMD(), firstVis() (+15 more)

### Community 25 - "tools.go"
Cohesion: 0.07
Nodes (48): Schema, TestSchemaValidate(), extractJSONText(), ParseSchema(), ValidateJSON(), ChatRequestSpec, isMissingRoute(), isNotFound() (+40 more)

### Community 26 - "Node"
Cohesion: 0.07
Nodes (17): 21.5 Proposal safety (internal/mind proposals, m_*.go), containsFold(), cloneNode(), nameOf(), aliasKey(), edgeKey(), srcRank(), symmetric() (+9 more)

### Community 27 - "errMessage"
Cohesion: 0.07
Nodes (36): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), brItem, maskEntry, movePair, OpObserver, replacedItem, ruleUndoStep, treeSig (+28 more)

### Community 28 - "context.Context"
Cohesion: 0.05
Nodes (32): autoOllama, ChatMsg, httpBase, Meta, Ollama, PullProgress, StreamRequest, thinkFilter (+24 more)

### Community 29 - "run"
Cohesion: 0.11
Nodes (54): 19.16 Frontend as built (v1.0, web UI), afterMutation(), afterUndo(), cancelRename(), cloudAction(), commitRename(), compressSelection(), computeFolderSizes() (+46 more)

### Community 30 - "go_pkg_errors"
Cohesion: 0.12
Nodes (15): ArchivedObject, Dict, MutableData, Set, UUIDBytes, getxattr(), mapXattrErr(), removexattr() (+7 more)

### Community 31 - "Service"
Cohesion: 0.12
Nodes (5): step, validKey(), Service, localityCfg(), roleOf()

### Community 32 - "tree.js"
Cohesion: 0.09
Nodes (34): anchor(), applyShape(), branchAt(), branchPoint(), depth(), fk(), grow(), hash01() (+26 more)

### Community 33 - "rulesEngine"
Cohesion: 0.14
Nodes (10): compiledRule, ruleBaseline, RuleLogEntry, ruleRunOut, rulesEngine, ruleSig, ruleWalkItem, runMode (+2 more)

### Community 34 - "newRulesFix"
Cohesion: 0.08
Nodes (34): rulesFix, TestNativePDFBridge(), TestLearnedFoldersAPI(), mindFix, has(), newMindFix(), TestMindAPIAgentsLimited(), TestMindAPIBasics() (+26 more)

### Community 35 - "NativeChrome"
Cohesion: 0.09
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "21.3 Content gates (internal/platform, internal/mind)"
Cohesion: 0.22
Nodes (4): 21.3 Content gates (internal/platform, internal/mind), 0. Status, PassageExtractable(), AttachmentInfo

### Community 37 - "FileMeta"
Cohesion: 0.23
Nodes (7): parseMdls(), TestParseMdls(), fakeMeta, FileMeta, mdlsMeta, plainMeta, runner

### Community 38 - "StromWebView"
Cohesion: 0.11
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.11
Nodes (25): applyDifferences(), ascii85Decode(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune(), inflate() (+17 more)

### Community 40 - "mcpGuards"
Cohesion: 0.29
Nodes (3): mcpGuards, mcpIdemEntry, mcpRecorder

### Community 41 - "mcp_filter.go"
Cohesion: 0.12
Nodes (23): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpRoute, mcpScope, TestChatMCPScope(), init(), withMCPHeader(), LevelFromMap() (+15 more)

### Community 42 - "Fold"
Cohesion: 0.07
Nodes (35): allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1(), namedFiles() (+27 more)

### Community 43 - "invalidate"
Cohesion: 0.12
Nodes (39): applyQuery(), branchBy(), carryClaim(), fileById(), fileOnto(), fire(), fit(), forget() (+31 more)

### Community 44 - "session"
Cohesion: 0.09
Nodes (19): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix() (+11 more)

### Community 45 - "Platform"
Cohesion: 0.15
Nodes (4): fakePlatform, Platform, TrashWithResult(), Darwin

### Community 46 - "Segment"
Cohesion: 0.17
Nodes (20): readCloser, readTagger, toolsCtxReader, attr(), docxXML(), drawingText(), extractDocx(), extractODF() (+12 more)

### Community 47 - "api"
Cohesion: 0.17
Nodes (29): api(), fallbackToast(), fmtDate(), has(), hook(), maybe(), openHistory(), doUndo() (+21 more)

### Community 48 - "mustSettings"
Cohesion: 0.07
Nodes (55): fakeServer, recorded, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+47 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.09
Nodes (13): 19.17 Native as built (v1.0, Swift shell), Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription (+5 more)

### Community 51 - "v08_test.go"
Cohesion: 0.07
Nodes (35): savedSearch, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp, TestFSavedSearchOptionInjection(), startOfDay() (+27 more)

### Community 52 - "thumbs_test.go"
Cohesion: 0.15
Nodes (20): downscale(), encodeThumb(), newRowConverter(), orient(), thumbDims(), decodeResp(), gradient(), TestJPEGOrientation() (+12 more)

### Community 53 - "NativeExtractBridge"
Cohesion: 0.11
Nodes (10): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), Info, StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge (+2 more)

### Community 54 - "a11y"
Cohesion: 0.12
Nodes (33): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+25 more)

### Community 55 - "dirPoller"
Cohesion: 0.05
Nodes (28): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+20 more)

### Community 56 - "Service"
Cohesion: 0.06
Nodes (21): FavCandidate, FavDiag, Options, Prefs, Runner, Snapshot, candidateNames(), classifyErr() (+13 more)

### Community 57 - "sortedKeys"
Cohesion: 0.07
Nodes (23): validEntityType(), hash32(), LexicalVector(), tokenWeight(), sortedKeys(), TestVectorsFileFormat(), namePatternOf(), readVectors() (+15 more)

### Community 58 - "mcp_api_test.go"
Cohesion: 0.11
Nodes (19): claudeResp, mcpFixture, detectIndent(), lineDiff(), splitLines(), claudeFixture(), TestClaudeDesktopCreate(), TestClaudeDesktopInvalid() (+11 more)

### Community 59 - "attach"
Cohesion: 0.12
Nodes (28): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+20 more)

### Community 60 - ".actionsRun"
Cohesion: 0.11
Nodes (21): Action, actRun, bxActions, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath() (+13 more)

### Community 61 - "syncTree"
Cohesion: 0.15
Nodes (18): ancestors(), cancelAddress(), collapseNode(), currentArea(), cycleArea(), directChild(), editAddress(), expandNode() (+10 more)

### Community 62 - "sync.Mutex"
Cohesion: 0.06
Nodes (22): MindModels, Streamer, Implementation notes, deviations and tests, fakeRun, actShortcutsCache, openTemps, recModels, windowLauncher (+14 more)

### Community 63 - "onPane"
Cohesion: 0.15
Nodes (28): activatePane(), api(), ApiError, applyDualLayout(), assignPaneIds(), checkRestart(), closeTab(), loadTab() (+20 more)

### Community 64 - "tools.js"
Cohesion: 0.09
Nodes (51): 9.7 Frontend module split and hook interface (v0.3), actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), btn(), closeModal() (+43 more)

### Community 65 - "OllamaInstall"
Cohesion: 0.16
Nodes (10): fakeLauncher, noLauncher, OllamaInstall, OllamaLauncher, OllamaProcess, SystemLauncher, isDefaultOllamaHost(), NoOllamaLauncher() (+2 more)

### Community 66 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.10
Nodes (17): 21.1 Tooling (scripts), 21.2 Privacy evaluator and provider locality (internal/ai), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), max64(), dateOf(), newProvenance(), trimEntity() (+9 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.18
Nodes (11): 17.10 Tests, 17.11 Backend as built (v0.8), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches), 17.6 Folder sync (extends Compare Folders), 17.7 Disk usage map (+3 more)

### Community 68 - "Updates"
Cohesion: 0.08
Nodes (7): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Security, Sparkle

### Community 69 - "connectEvents"
Cohesion: 0.15
Nodes (22): cancelConflictJob(), cfCard(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs() (+14 more)

### Community 70 - "Gardener"
Cohesion: 0.25
Nodes (4): Gardener, GardenRun, GardenSummary, newGardener()

### Community 71 - ".nowMs"
Cohesion: 0.10
Nodes (3): fileKindFor(), RejectOptions, scanCtx

### Community 72 - "net/url.Values"
Cohesion: 0.11
Nodes (14): textResp, fixture, headlessStarter(), idempotencyKey(), isConnErr(), Main(), startSession(), NewServer() (+6 more)

### Community 73 - "bindPane"
Cohesion: 0.13
Nodes (27): addRecent(), applyColumnWidths(), applyNav(), bindFilter(), bindPane(), emitSelection(), entryOf(), filterFn() (+19 more)

### Community 74 - "h"
Cohesion: 0.26
Nodes (27): copyText(), h(), openAbout(), fill(), openSettings(), checkbox(), copyable(), diagLines() (+19 more)

### Community 75 - "workspaces.go"
Cohesion: 0.21
Nodes (17): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable() (+9 more)

### Community 76 - "displayName"
Cohesion: 0.18
Nodes (20): addPins(), currentPins(), displayName(), finderFavorites(), folderIcon(), loadChildren(), mapFavorite(), openCrumbMenu() (+12 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "Tag"
Cohesion: 0.16
Nodes (23): finderResp, tagsReq, tagsResp, FuzzBplist(), TestReadWriteTags(), TestTagCodec(), xattrDir(), ChangeTags() (+15 more)

### Community 79 - "look.test.js"
Cohesion: 0.09
Nodes (14): assert, fs, path, STATIC, test, assert, fs, INFO (+6 more)

### Community 80 - "ollamaManager"
Cohesion: 0.25
Nodes (3): ollamaManager, newOllamaManager(), isLoopbackURL()

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (14): 17.13 Native as built (v0.8, Swift shell), call(), editable(), importFromiPhone(), key(), openWorkspace(), qlMove(), run() (+6 more)

### Community 82 - "MarshalBplist"
Cohesion: 0.17
Nodes (16): URLString, capBuffer, encCount(), encInt(), encString(), encUint(), MarshalBplist(), minBytes() (+8 more)

### Community 83 - "watch_test.go"
Cohesion: 0.18
Nodes (16): watchTest, TestWatchInternalSubscription(), changedFor(), countType(), newWatchTest(), TestWatchActivity(), TestWatchCap(), TestWatchClose() (+8 more)

### Community 84 - "TestExtractOffice"
Cohesion: 0.23
Nodes (15): extractWith(), runGoExtractor(), docxFixture(), extractT(), mustContain(), odfFixture(), pptxFixture(), segText() (+7 more)

### Community 85 - "19.14 AI layer as built (internal/ai, internal/fsapi/ai_api.go)"
Cohesion: 0.20
Nodes (8): LogEntry, LogFilter, TransLog, 19.14 AI layer as built (internal/ai, internal/fsapi/ai_api.go), 1.0.1: Ollama auto-start, Stop Ollama, "Use AI models", Routes (token-protected; JSON; errors `{"error": msg}` with 400/404/409/502), NewTransLog(), TestAIOllamaStartStopRoutes()

### Community 86 - "main"
Cohesion: 0.13
Nodes (19): FinderNewWindowFunc, ExpandPath(), DefaultConfigDir(), RegisterFinderNewWindow(), SettingsDefaults(), StartFolder(), TestStartFolder(), Experimental() (+11 more)

### Community 87 - "privacy_test.go"
Cohesion: 0.28
Nodes (17): fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104(), TestPrivacyConfiguredThroughSymlinkedPrefix(), TestPrivacyIdentityTieMostRestrictive(), TestPrivacyLevelCostBounded() (+9 more)

### Community 88 - "MovePathCtl"
Cohesion: 0.24
Nodes (11): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), renameKeepingOthers(), TestCrossDeviceMoveChecks(), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), binaryFallback(), RenameNoReplace(), TempSibling(), CheckRemovable() (+3 more)

### Community 89 - "pilot.test.js"
Cohesion: 0.10
Nodes (9): assert, test, assert, test, assert, test, assert, test (+1 more)

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.21
Nodes (23): capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph(), drawMorphRow() (+15 more)

### Community 92 - "ollama_launch_test.go"
Cohesion: 0.22
Nodes (21): OllamaStatus, testClock, freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart(), TestOllamaLazyStartOnConnectionRefused(), TestOllamaMindTrigger() (+13 more)

### Community 94 - "Segment"
Cohesion: 0.14
Nodes (8): nativeBridge, NativeJob, NativeResult, Segment, segsLen(), fakeNative, NativePDF, OSText

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.17
Nodes (28): 9.1 Feature set and rationale, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.8 As-built notes (v0.3 integration), 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation, openRules() (+20 more)

### Community 97 - "FileKeys"
Cohesion: 0.14
Nodes (7): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), TestKeychainCommands(), writeFileAtomic()

### Community 98 - "Read"
Cohesion: 0.19
Nodes (17): Client, Instance, Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+9 more)

### Community 99 - "Strom 1.1.3"
Cohesion: 0.08
Nodes (25): About, Actions, Apple Shortcuts, Automation, Build, Chat with your files, Command line (`strom`), First launch and Gatekeeper (+17 more)

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "hold"
Cohesion: 0.11
Nodes (25): ago(), bigIcon(), fillCard(), fillWhy(), fmtWhen(), hold(), lassoClaim(), markPicks() (+17 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.10
Nodes (21): 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture (+13 more)

### Community 103 - "favorites.go"
Cohesion: 0.22
Nodes (16): rawFavorite, fileURLPath(), classify(), classifyAll(), FavoritesFile(), field(), folderHint(), Favorite (+8 more)

### Community 104 - "openCompare"
Cohesion: 0.19
Nodes (22): entryIcon(), lsGet(), lsSet(), openCompare(), applyFilter(), eligible(), hasJobs(), picked() (+14 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.22
Nodes (14): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+6 more)

### Community 106 - "privacy.go"
Cohesion: 0.17
Nodes (16): folderID, FolderLevel, fsOps, match, parentEntry, PrivacyInfo, privSnap, levelRank() (+8 more)

### Community 107 - "Changelog"
Cohesion: 0.11
Nodes (19): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+11 more)

### Community 109 - "os.FileInfo"
Cohesion: 0.05
Nodes (34): brPlan, actPermProblem(), actScriptBlocked(), statFlags(), isDataless(), statFlags(), cloudOnlyPath(), contentReadable() (+26 more)

### Community 110 - "CopyControl"
Cohesion: 0.20
Nodes (13): replaceResult, copyFile(), CopyTree(), copyTree(), CopyTreeCtl(), CopyTreeReport(), CopyFailure, CopyReport (+5 more)

### Community 111 - "fmtSize"
Cohesion: 0.15
Nodes (19): ariaLabel(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), normTag(), paintTags(), rowHtml() (+11 more)

### Community 112 - "openDuplicates"
Cohesion: 0.42
Nodes (9): openDuplicates(), chosen(), loadMeta(), worker(), newestOf(), relLoc(), render(), scan() (+1 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "archNode"
Cohesion: 0.16
Nodes (9): archCache, archIndex, archNode, archRef, archVPath(), skipOnExtract(), archParent(), newArchIndex() (+1 more)

### Community 115 - "Cocoa"
Cohesion: 0.17
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 116 - "RegisterExtension"
Cohesion: 0.10
Nodes (20): ChangeHook, CloseHook, Extension, RegisterCloseHook(), RegisterExtension(), init(), init(), RegisterChangeHook() (+12 more)

### Community 117 - "metaData"
Cohesion: 0.11
Nodes (18): metaData, MetaItem, metaResp, ruleCond, ruleItem, mdlsBatch(), parseMdlsPlist(), plistNum() (+10 more)

### Community 118 - "TrashResult"
Cohesion: 0.15
Nodes (10): finderLikePlatform, nonRestorable, pathPresent(), finderTrash(), Test, isDir(), trashByRename(), TrashResult (+2 more)

### Community 119 - "fakeProc"
Cohesion: 0.15
Nodes (3): fakeProc, sysProcess, sysLocaleCache

### Community 120 - "extractKind"
Cohesion: 0.28
Nodes (13): extractKind(), extractOffice(), readLimited(), cleanText(), extOf(), readPlain(), TestReadPlainText(), checkReadable() (+5 more)

### Community 121 - "PullRegistry"
Cohesion: 0.27
Nodes (6): pull, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "ProcessGroup"
Cohesion: 0.23
Nodes (10): ExecRunner(), bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), findBsdtar(), globEscape() (+2 more)

### Community 123 - "rename_mask.go"
Cohesion: 0.17
Nodes (23): maskCtx, MaskOptions, maskResult, MaskRow, formatDuration(), applyMask(), compileFind(), computeMask() (+15 more)

### Community 124 - "spotlight_test.go"
Cohesion: 0.22
Nodes (14): searchResp, TestCloudField(), fakeMdfind(), fixture, readArgs(), relNames(), TestSpotlightArchiveAlwaysWalks(), TestSpotlightContent() (+6 more)

### Community 125 - "Rule"
Cohesion: 0.11
Nodes (18): Rule, RuleCondition, RuleMatch, RulePlanEntry, rulesDoc, ruleTestResp, parseDurationValue(), compileCondition() (+10 more)

### Community 126 - ".Ask"
Cohesion: 0.33
Nodes (4): AskQuery, AskVocabulary, AskSchema(), jsonList()

### Community 127 - "Privacy"
Cohesion: 0.20
Nodes (3): pathGate, Privacy, newPathGate()

### Community 128 - "MovePath"
Cohesion: 0.21
Nodes (16): TestRestoreFromTrashRemovesTrashinfo(), forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFFinderTrashFailureFallsBackToHomeTrash() (+8 more)

### Community 129 - ".run"
Cohesion: 0.22
Nodes (7): countingSource, GardenEntity, GardenProposal, GardenSource, mindGarden, gardenProblem(), ValidateGardenProposals()

### Community 130 - "mcpProc"
Cohesion: 0.22
Nodes (4): qlState, syscallKillGroup(), TestQuicklookDarwin(), mcpProc

### Community 131 - "cmpItem"
Cohesion: 0.11
Nodes (20): bxCmp, cmpItem, cmpState, SyncItem, syncPair, syncPlanResp, syncPlans, syncSnapshot (+12 more)

### Community 132 - "smoke.py"
Cohesion: 0.10
Nodes (13): serve(), base_config(), kill_fakes(), kill_pid(), make_chat_fixture(), make_docx(), make_fake_ollama_bin(), make_fixture() (+5 more)

### Community 133 - "FakeOllama"
Cohesion: 0.08
Nodes (17): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation, 19.5 Views (+9 more)

### Community 134 - "openRowMenu"
Cohesion: 0.17
Nodes (16): actionsSub(), canPaste(), checkPasteboard(), copyPathSub(), ejectableVolume(), ejectTarget(), externalPasteboardFiles(), openBackgroundMenu() (+8 more)

### Community 135 - "previewEntry"
Cohesion: 0.20
Nodes (17): appendMarked(), applyPreviewVisibility(), markPassageIn(), openPassage(), passageTermsRe(), previewCurrent(), previewEntry(), previewKind() (+9 more)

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
Cohesion: 0.19
Nodes (9): SetAppLogger(), SetLogger(), appExists(), launchDarwin(), LaunchBrowser(), New(), start(), TestTestTrashEnv() (+1 more)

### Community 141 - "NewTest"
Cohesion: 0.19
Nodes (11): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+3 more)

### Community 142 - "versionStem"
Cohesion: 0.16
Nodes (9): extFamily(), sizeClose(), versionParts(), versionStem(), chooseKeep(), itoa64(), TestM_VersionStems(), TestTokens() (+1 more)

### Community 143 - "setDropTarget"
Cohesion: 0.26
Nodes (14): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+6 more)

### Community 144 - "animTo"
Cohesion: 0.22
Nodes (17): animTo(), content(), copyState(), findContent(), flyBy(), frame(), frameRelated(), front() (+9 more)

### Community 145 - "newChatFix"
Cohesion: 0.15
Nodes (12): sseFrame, streamingOllama, mindFix, newChatFix(), newStreamingOllama(), readSSE(), TestChatCloudNeverGetsLocalPassages(), TestChatHistoryAndIndexRoutes() (+4 more)

### Community 146 - "ParsePlist"
Cohesion: 0.20
Nodes (13): KeyedArchiver, UID, IsBplist(), ParseBplist(), sortedKeys(), toAny(), TestBplistCorruptNoPanic(), TestBplistPythonVector() (+5 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "Settings"
Cohesion: 0.05
Nodes (31): defaultsError, defaultsStore, fileStore, settingKind, Settings, settingSpec, SettingsStore, thumbEntry (+23 more)

### Community 149 - ".Query"
Cohesion: 0.18
Nodes (6): bg(), PackRequest, Result, StructuredQuery, parseDate(), AskResult

### Community 150 - "Mind"
Cohesion: 0.04
Nodes (30): evHub, mindState, rootsResp, stallMap, treeLearned, treeSlot, UndoEntry, undoJournal (+22 more)

### Community 151 - "iapi"
Cohesion: 0.26
Nodes (14): free_port(), host_has_ollama(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart() (+6 more)

### Community 152 - "LogWriter"
Cohesion: 0.20
Nodes (7): RedactWriter, TestLogWriterRotation(), TestRedact(), LogWriter, OpenLog(), Redact(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.17
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "time.Duration"
Cohesion: 0.08
Nodes (27): fakeCall, fakeRunner, NewAnthropic(), TestChatStreamProviders(), NewOllama(), NewOpenAI(), newHTTPBase(), TestOllamaProvider() (+19 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.14
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "setView"
Cohesion: 0.16
Nodes (17): classicList(), endMorph(), focusTopic(), frameLeaf(), frameLeaves(), frameTopic(), listRects(), markDone() (+9 more)

### Community 158 - "Overview"
Cohesion: 0.15
Nodes (10): healthCache, ProviderHealth, RecommendedModel, TestLocality(), IsCloud(), Locality(), TestIsCloud(), contains() (+2 more)

### Community 159 - "mcp/schema.go"
Cohesion: 0.21
Nodes (12): TestSchemaValidate(), arr(), boolp(), enum(), integer(), intp(), nonEmpty(), num() (+4 more)

### Community 160 - "parseTIFFExif"
Cohesion: 0.29
Nodes (8): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated(), TestExifReader()

### Community 161 - "dictValue"
Cohesion: 0.32
Nodes (4): asciiHex(), isHex(), pdfLexer, pdfTok

### Community 162 - "session"
Cohesion: 0.33
Nodes (3): resp, session, toolResult

### Community 163 - "openRename"
Cohesion: 0.29
Nodes (11): check(), openRename(), loadMeta(), paint(), render(), rowEl(), schedule(), showRenameErrors() (+3 more)

### Community 164 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 165 - "ParseBookmark"
Cohesion: 0.14
Nodes (16): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, bmWriter, Bookmark, BookmarkSpec, BuildBookmark(), ParseBookmark() (+8 more)

### Community 166 - "PowerState"
Cohesion: 0.33
Nodes (6): PowerState, staticPower, SystemPower, ParsePower(), runOut(), TestLoadPolicy()

### Community 167 - ".pins"
Cohesion: 0.36
Nodes (3): Pin, pinsDoc, pinsResp

### Community 168 - "Hardware"
Cohesion: 0.16
Nodes (11): Hardware, HardwareProbe, Options, PowerProbe, StaticProbe, SystemProbe, TierInfo, TierModels (+3 more)

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 172 - "requireXattrs"
Cohesion: 0.38
Nodes (11): TestQA2QuarantineBsdtarAndOpen(), quarantineOf(), requireXattrs(), TestCopyMovePreserveXattrs(), TestExtractPropagatesQuarantine(), ApplyQuarantine(), GetXattr(), Quarantine() (+3 more)

### Community 173 - "navigate"
Cohesion: 0.15
Nodes (20): 17.12 Frontend as built (v0.8, web UI), announce(), closeResultView(), collapseBreadcrumb(), commandList(), goBack(), goForward(), goUp() (+12 more)

### Community 174 - ".add"
Cohesion: 0.31
Nodes (4): decodeCP437(), errTooManyEntries(), normalizeMemberName(), TestNormalizeMemberName()

### Community 176 - "CopyControl"
Cohesion: 0.24
Nodes (5): ctlReader, ctlItem(), writeZip(), writeZipCtl(), CopyControl

### Community 177 - "extract.go"
Cohesion: 0.12
Nodes (22): charsetReader(), collapseSpace(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16() (+14 more)

### Community 178 - "staticHandler"
Cohesion: 0.22
Nodes (8): contentType(), injectMeta(), noCache(), staticHandler(), TestInjectMeta(), TestStaticHandler(), TestStaticSecurityHeaders(), TestTreePageIsCompleteLocalAndClean()

### Community 180 - ".__init__"
Cohesion: 0.36
Nodes (5): _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "Dirs"
Cohesion: 0.33
Nodes (4): Default(), Dirs, Resolve(), TestResolve()

### Community 183 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.29
Nodes (8): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness", 17.2 Native Quick Look (native app), quicklook()

### Community 184 - "BuildFavoritesSFL"
Cohesion: 0.32
Nodes (7): FixtureItem, BuildFavoritesSFL(), fixtureFavorites(), TestParseFavorites(), seedSFL(), writeJSONFile(), WriteTestFixtures()

### Community 186 - "usageResult"
Cohesion: 0.29
Nodes (7): usageCache, usageCacheEntry, UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 187 - "15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight"
Cohesion: 0.29
Nodes (7): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight

### Community 188 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.29
Nodes (7): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 191 - "parseMtree"
Cohesion: 0.38
Nodes (6): mtreeEntry, mtreeUnvis(), parseMtree(), TestParseMtree(), extractPerm(), FuzzMtree()

### Community 192 - "LoadPolicy"
Cohesion: 0.18
Nodes (4): LoadPolicy, alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.27
Nodes (13): field(), normalizeServerURL(), openChecksum(), compute(), loadSumFiles(), parseHash(), runVerify(), openConnect() (+5 more)

### Community 195 - "rename_mask_test.go"
Cohesion: 0.25
Nodes (5): jsNum, jn(), sp(), TestComputeMaskConflicts(), TestComputeMaskTable()

### Community 197 - "xmlValue"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 198 - "Claude and other agents (MCP)"
Cohesion: 0.33
Nodes (6): Choose what agents can see, Claude and other agents (MCP), Models (Settings › Intelligence), Set it up, Strom Mind, What agents can do

### Community 199 - "makeBigDir"
Cohesion: 0.40
Nodes (5): BenchmarkPrivacyLevel5000(), BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 200 - "Use Strom from Claude and other agents (MCP)"
Cohesion: 0.40
Nodes (4): Choose what agents can see, Set it up, Use Strom from Claude and other agents (MCP), What agents can do

### Community 203 - "chunkText"
Cohesion: 0.50
Nodes (5): breakPoint(), chunkText(), isSpaceByte(), overlapStart(), skipSpace()

### Community 206 - "testing.M"
Cohesion: 0.50
Nodes (3): TestMain(), TestMain(), TestMain()

### Community 208 - "5. UI design"
Cohesion: 0.50
Nodes (4): 5. UI design, Behaviour, Element IDs (contract for smoke tests — must exist), Keyboard map (Ctrl and ⌘ both accepted)

### Community 215 - "go_pkg_strings"
Cohesion: 0.14
Nodes (11): exitErr, HTTPError, pickTree, treeFile, treePlace, GardenSchema(), detachedAttr(), signalGroup() (+3 more)

## Knowledge Gaps
- **37 isolated node(s):** `mindFix`, `bxFix`, `bxFix`, `fixture`, `.appVersion` (+32 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 835 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **80 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `17.13 Native as built (v0.8, Swift shell)` connect `native.js` to `17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility`, `StromWebView`, `AppDelegate`, `QuickLookController`, `errMessage`, `run`?**
  _High betweenness centrality (0.105) - this node is a cross-community bridge._
- **Are the 139 inferred relationships involving `main()` (e.g. with `_reset()` and `t_a11y_dialogs()`) actually correct?**
  _`main()` has 139 INFERRED edges - model-reasoned connections that need verification._
- **What connects `mindFix`, `bxFix`, `bxFix` to the rest of the system?**
  _37 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06946778711484594 - nodes in this community are weakly interconnected._
- **Why does `conflict()` connect `errMessage` to `17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility`, `os.FileInfo`, `job`, `badRequest`, `native.js`, `go_pkg_strings`, `MovePathCtl`?**
  _High betweenness centrality (0.104) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.03111111111111111 - nodes in this community are weakly interconnected._
- **Why does `API` connect `API` to `net/http.Request`, `newFixture`, `job`, `badRequest`, `Entry`, `Settings`, `time.Duration`, `errMessage`, `rulesEngine`, `.pins`, `mcp_filter.go`, `thumbs_test.go`, `Dirs`, `dirPoller`, `mcp_api_test.go`, `.actionsRun`, `sync.Mutex`, `bxFix`, `17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility`, `Tag`, `go_pkg_strings`, `MovePathCtl`, `Rule`?**
  _High betweenness centrality (0.086) - this node is a cross-community bridge._