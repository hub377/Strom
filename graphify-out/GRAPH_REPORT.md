# Graph Report - wt-next2  (2026-12-05)

## Corpus Check
- 369 files · ~666,937 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6550 nodes · 23204 edges · 260 communities (198 shown, 62 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 4618 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `e9f66b8d`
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
- .GetSettings
- chat.js
- Mind
- job
- Usage
- .text
- String
- app.js
- Entry
- smoke.py
- mac-check.sh
- passageStore
- .Chat
- Node
- tools.go
- Graph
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
- badRequest
- StromWebView
- ExtractPDFBytes
- NewService
- mcp_filter.go
- Fold
- invalidate
- net/url.Values
- Platform
- Segment
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbGet
- docs_screenshots.py
- open_chat
- dirPoller
- Service
- sprintf
- StromNotifier
- attach
- .actionsRun
- buildNav
- context.Context
- updateChrome
- tools.js
- ollama_launch_test.go
- GardenDigest
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- time.Duration
- 21. v1.1.3 — Safety release (review of 1.1.2)
- .nowMs
- renderList
- h
- normalizeSmart
- run
- treedata.js
- Tag
- look.test.js
- Strom
- native.js
- MarshalBplist
- watch_test.go
- extractKind
- time.Time
- main
- privacy_test.go
- mcp_filter_test.go
- ref_node_assert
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
- CopyControl
- api
- ai/settings.go
- New
- Changelog
- Runner
- Cocoa
- auth.test.js
- fmtSize
- icon
- treecam.js
- archIndex
- ollamaManager
- Privacy
- OllamaInstall
- extractWith
- Client
- log.Logger
- PullRegistry
- fakeProc
- rename_mask.go
- newChatFix
- rulesEngine
- Settings
- nonTestAPI
- TrashResult
- Building and releasing Strom
- ProcessGroup
- cmpItem
- Credentials
- FakeOllama
- parseTIFFExif
- previewEntry
- createPage
- build
- metaData
- Pilot
- session
- NewTest
- .add
- setDropTarget
- animTo
- rawFavorite
- ParsePlist
- kaDecoder
- AppleBridge
- SetXattr
- workQueue
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- Options
- Strom privacy statement
- El
- fakeFS
- PowerState
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- fatmerge/main.go
- watchHub
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- 10. Automation
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- privSnap
- theme.js
- live.js
- treeview.js
- .decode
- .ChatJSON
- usageResult
- 10. v0.4 — "Polish & robustness"
- sseWriter
- mcpProc
- t_mind_undo
- Prefs
- staticHandler
- run
- privacy.go
- fakeOps
- mask.test.js
- connectEvents
- bsdtarReader
- Security policy
- mcpGuards
- 4. API contract (JSON)
- LoadPolicy
- openConnect
- Dirs
- 20. v1.1 — Chat with your files (grounded answers with sources)
- Overview
- xmlValue
- .batchRename
- TransLog
- Agents (MCP)
- StromDev
- stromFSEvents
- 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp)
- 8. Strom Mind
- fixture
- redirectTransport
- makeBigDir
- .undo
- 11. v0.5 — "Feels like part of macOS": system language + Finder setup
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- go_pkg_time
- WriteError
- 5. UI design
- readError
- entrySorter
- UnreadableError
- abortError
- TargetExistsError
- 12. Revised plan (supersedes parts of §10–§11)
- privacyModels
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 303 edges
2. `main()` - 182 edges
3. `Mind` - 170 edges
4. `writeJSON()` - 128 edges
5. `newFixture()` - 119 edges
6. `fail()` - 107 edges
7. `newFix()` - 90 edges
8. `AppDelegate` - 88 edges
9. `badRequest()` - 79 edges
10. `h()` - 76 edges

## Surprising Connections (you probably didn't know these)
- `3. Unfinished parts: finish or remove` --references--> `TestRoutesWithNoCaller()`  [INFERRED]
  docs/PLAN.md → internal/fsapi/contracts_test.go
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (260 total, 62 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.07
Nodes (17): RejectedError, brResult, bxBR, ckResult, cmpReq, diagReq, errResp, pathResp (+9 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (92): main(), a11y(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), learn_days() (+84 more)

### Community 2 - "API"
Cohesion: 0.03
Nodes (54): agentPackEntry, API, brItem, ChangeHook, Extension, finderState, Options, Pin (+46 more)

### Community 3 - "net/http.Request"
Cohesion: 0.07
Nodes (30): allow(), init(), decode(), fail(), method(), New(), queryBool(), withErrCode() (+22 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (122): bxActions, bxExit, bxFix, bxRun, bxSSE, codeResp, TestStopExternalNeverKillsByNameB11(), parseExtList() (+114 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (108): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), afterDataChange(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask() (+100 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (103): arcEnt, aiChatSpec(), fakeOllama(), TestAIAppleBridgeRoutes(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes(), TestAIPrivacyAndLogRoutes(), TestAISettingsRoute() (+95 more)

### Community 7 - "platform.go"
Cohesion: 0.17
Nodes (25): createReq, httpError, License, opResp, opResult, pickRoots, place, section (+17 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.15
Nodes (27): jsonMember, linkReq, rootsResp, insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), objectMembers() (+19 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (121): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks() (+113 more)

### Community 10 - "AppDelegate"
Cohesion: 0.05
Nodes (4): AppDelegate, .appVersion, .logPath, Info

### Community 11 - ".GetSettings"
Cohesion: 0.08
Nodes (13): containsStr(), equalStrings(), mReadable(), hashRegular(), stampFor(), ignored(), keepIn(), levelRank() (+5 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Mind"
Cohesion: 0.05
Nodes (26): mindState, walkSkipped(), PassageExtractable(), decayWeight(), nameHash(), underAny(), IsAgentSource(), outProposal() (+18 more)

### Community 14 - "job"
Cohesion: 0.05
Nodes (57): job, JobCounts, jobDecision, jobManager, JobResult, jobUndo, movePair, placeCtx (+49 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (26): Anthropic, autoOllama, ChatMsg, ChatRequest, ChatResponse, httpBase, Lexical, Ollama (+18 more)

### Community 16 - ".text"
Cohesion: 0.18
Nodes (7): OpObserver, routeMux, RegisterOpObserver(), looksBinary(), openRegular(), RawContentType(), trimPartialRune()

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.05
Nodes (71): actionsSub(), api(), ApiError, applyThumb(), canPaste(), cfCard(), checkPasteboard(), checkRestart() (+63 more)

### Community 19 - "Entry"
Cohesion: 0.09
Nodes (23): branchEntry, Entry, infoResp, JobConflict, jobStart, JobView, listResp, isArchiveEntry() (+15 more)

### Community 20 - "smoke.py"
Cohesion: 0.05
Nodes (23): serve(), main(), notes_html(), main(), report(), self_contained(), base_config(), check() (+15 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (54): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+46 more)

### Community 22 - "passageStore"
Cohesion: 0.08
Nodes (25): bm25Tokens(), NewBM25(), sortHits(), TestBM25(), newWorkQueue(), newPassageStore(), passageKey(), passageTexts() (+17 more)

### Community 23 - ".Chat"
Cohesion: 0.05
Nodes (41): Chat history, Shared shapes, chatBody, chatPrompt(), chatPromptFor(), cloneSources(), containsInt(), extractiveAnswer() (+33 more)

### Community 24 - "Node"
Cohesion: 0.04
Nodes (36): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), containsFold(), cloneEvidence(), cloneNode(), ctxRank(), nameOf(), round3() (+28 more)

### Community 25 - "tools.go"
Cohesion: 0.06
Nodes (57): maskVector, maskVectorMeta, isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), TestSchemaValidate(), resourceErr() (+49 more)

### Community 26 - "Graph"
Cohesion: 0.07
Nodes (20): jaccard(), edgeKey(), entityID(), srcRank(), symmetric(), copyEdge(), mergeableNames(), mergeKey() (+12 more)

### Community 27 - "NativeExtractBridge"
Cohesion: 0.13
Nodes (9): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome (+1 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "refresh"
Cohesion: 0.14
Nodes (34): 19.16 Frontend as built (v1.0, web UI), afterMutation(), afterUndo(), cancelRename(), closeResultView(), commitRename(), compressSelection(), createNew() (+26 more)

### Community 30 - "go_pkg_errors"
Cohesion: 0.10
Nodes (18): ArchivedObject, Dict, MutableData, Set, UUIDBytes, getxattr(), mapXattrErr(), removexattr() (+10 more)

### Community 31 - "Service"
Cohesion: 0.08
Nodes (12): step, 19.14 AI layer as built (internal/ai, internal/fsapi/ai_api.go), 1.0.1: Ollama auto-start, Stop Ollama, "Use AI models", Routes (token-protected; JSON; errors `{"error": msg}` with 400/404/409/502), validKey(), init(), ForDir(), Service (+4 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.12
Nodes (16): 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window, 2. Browsing (+8 more)

### Community 34 - "newRulesFix"
Cohesion: 0.08
Nodes (32): mindFix, rulesFix, TestNativePDFBridge(), TestLearnedFoldersAPI(), has(), newMindFix(), TestMindAPIAgentsLimited(), TestMindAPIBasics() (+24 more)

### Community 35 - "NativeChrome"
Cohesion: 0.09
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "os.FileInfo"
Cohesion: 0.07
Nodes (29): archCache, archRef, brPlan, actPermProblem(), actScriptBlocked(), newArchIndex(), parseArchive(), statFlags() (+21 more)

### Community 37 - "badRequest"
Cohesion: 0.08
Nodes (29): jobReq, mindOps, badRequest(), decodeBulk(), decodeLimit(), requireDir(), validName(), archiveFormatOf() (+21 more)

### Community 38 - "StromWebView"
Cohesion: 0.11
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.08
Nodes (30): applyDifferences(), ascii85Decode(), asciiHex(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune() (+22 more)

### Community 40 - "NewService"
Cohesion: 0.14
Nodes (17): darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked(), NewService() (+9 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.11
Nodes (27): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), 3. Security, MCPPolicy, mcpRoute, mcpScope, authorize(), CredentialOf(), credentialsOf() (+19 more)

### Community 42 - "Fold"
Cohesion: 0.06
Nodes (42): HighlightTerms(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1() (+34 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "net/url.Values"
Cohesion: 0.06
Nodes (30): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, searchResp, jsonStrings(), mustJSON() (+22 more)

### Community 45 - "Platform"
Cohesion: 0.12
Nodes (5): fakePlatform, nonTestPlatform, Platform, TrashWithResult(), Darwin

### Community 46 - "Segment"
Cohesion: 0.11
Nodes (31): ctlReader, readCloser, readTagger, toolsCtxReader, collapseSpace(), emlBody(), extractEML(), Segment (+23 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), fmtDate(), has(), hook(), openHistory(), doUndo(), load() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.08
Nodes (57): NewAnthropic(), collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines(), TestChatServiceRoutingPrivacyLog() (+49 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.11
Nodes (12): Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription, timeout (+4 more)

### Community 51 - "v08_test.go"
Cohesion: 0.07
Nodes (34): savedSearch, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp, TestFSavedSearchOptionInjection(), parseDurationValue() (+26 more)

### Community 52 - "thumbGet"
Cohesion: 0.13
Nodes (21): textResp, downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), thumbFromReader() (+13 more)

### Community 53 - "docs_screenshots.py"
Cohesion: 0.18
Nodes (6): make_home(), office(), pdf(), png(), sized(), text()

### Community 54 - "open_chat"
Cohesion: 0.20
Nodes (19): ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), new_chat(), open_chat() (+11 more)

### Community 55 - "dirPoller"
Cohesion: 0.08
Nodes (20): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+12 more)

### Community 56 - "Service"
Cohesion: 0.07
Nodes (19): FavCandidate, FavDiag, Options, Runner, Snapshot, candidateNames(), classifyErr(), diagStatus() (+11 more)

### Community 57 - "sprintf"
Cohesion: 0.06
Nodes (28): transferLabel(), plural(), newAgg(), PrivacyLabel(), bg(), errBad(), PackRequest, humanSize() (+20 more)

### Community 58 - "StromNotifier"
Cohesion: 0.16
Nodes (4): 19.17 Native as built (v1.0, Swift shell), StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.12
Nodes (20): Action, actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath() (+12 more)

### Community 61 - "buildNav"
Cohesion: 0.10
Nodes (29): ancestors(), buildNav(), collapseNode(), decorateHead(), deferNav(), directChild(), expandNode(), loadPlaces() (+21 more)

### Community 62 - "context.Context"
Cohesion: 0.05
Nodes (32): MindModels, ModelInfo, bxDup, dupFile, dupGroup, recModels, ExecRunner(), pathsOf() (+24 more)

### Community 63 - "updateChrome"
Cohesion: 0.13
Nodes (31): activatePane(), applyDualLayout(), assignPaneIds(), cancelAddress(), closeTab(), commandList(), currentArea(), cycleArea() (+23 more)

### Community 64 - "tools.js"
Cohesion: 0.09
Nodes (45): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+37 more)

### Community 65 - "ollama_launch_test.go"
Cohesion: 0.25
Nodes (20): ollamaAt, freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart(), TestOllamaLazyStartOnConnectionRefused(), TestOllamaMindTrigger(), TestOllamaNoStartWhenNotAllowed() (+12 more)

### Community 66 - "GardenDigest"
Cohesion: 0.14
Nodes (11): 21.2 Privacy evaluator and provider locality (internal/ai), max64(), dateOf(), newProvenance(), trimEntity(), DigestCluster, DigestDecision, DigestFolder (+3 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.09
Nodes (6): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.16
Nodes (20): cancelConflictJob(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs(), jobControl() (+12 more)

### Community 70 - "time.Duration"
Cohesion: 0.08
Nodes (16): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, mindGarden (+8 more)

### Community 71 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.12
Nodes (12): 21.1 Tooling (scripts), 21.3 Content gates (internal/platform, internal/mind), 21.5 Proposal safety (internal/mind proposals, m_*.go), 21.6 File operations (internal/fsapi, internal/platform, internal/finder), 21.7 Window (web/static), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), 0. Status (+4 more)

### Community 72 - ".nowMs"
Cohesion: 0.08
Nodes (8): validEntityType(), embedInput(), extractUser(), simThreshold(), Extractable(), fileKindFor(), extraction, scanCtx

### Community 73 - "renderList"
Cohesion: 0.10
Nodes (32): addRecent(), announce(), applyColumnWidths(), applyNav(), collapseBreadcrumb(), fetchVisibleTags(), filterFn(), gridMetrics() (+24 more)

### Community 74 - "h"
Cohesion: 0.28
Nodes (26): copyText(), h(), openSettings(), checkbox(), copyable(), diagLines(), finderDefaultLabel(), finderWhy() (+18 more)

### Community 75 - "normalizeSmart"
Cohesion: 0.15
Nodes (17): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable() (+9 more)

### Community 76 - "run"
Cohesion: 0.12
Nodes (35): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), displayName(), ejectableVolume(), ejectTarget() (+27 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "Tag"
Cohesion: 0.16
Nodes (23): finderResp, tagsReq, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir() (+15 more)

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
Cohesion: 0.15
Nodes (22): FixtureItem, URLString, encCount(), encInt(), encString(), encUint(), MarshalBplist(), minBytes() (+14 more)

### Community 83 - "watch_test.go"
Cohesion: 0.16
Nodes (18): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchActivity() (+10 more)

### Community 84 - "extractKind"
Cohesion: 0.07
Nodes (34): charsetReader(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16(), extractKind() (+26 more)

### Community 85 - "time.Time"
Cohesion: 0.07
Nodes (22): LoadPolicy, testClock, fakeRun, actShortcutsCache, evHub, openTemps, stallMap, thumbEntry (+14 more)

### Community 86 - "main"
Cohesion: 0.12
Nodes (18): FinderNewWindowFunc, SecureAppSupport(), TestSecureAppSupport(), ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow(), SettingsDefaults() (+10 more)

### Community 87 - "privacy_test.go"
Cohesion: 0.26
Nodes (18): BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104(), TestPrivacyConfiguredThroughSymlinkedPrefix(), TestPrivacyIdentityTieMostRestrictive() (+10 more)

### Community 88 - "mcp_filter_test.go"
Cohesion: 0.12
Nodes (20): claudeResp, mcpFixture, detectIndent(), claudeFixture(), TestClaudeDesktopCreate(), TestClaudeDesktopInvalid(), TestClaudeDesktopMergePreserves(), TestLineDiff() (+12 more)

### Community 89 - "ref_node_assert"
Cohesion: 0.10
Nodes (8): assert, test, assert, test, assert, test, assert, test

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.12
Nodes (34): branchPoint(), capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph() (+26 more)

### Community 92 - "19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native"
Cohesion: 0.14
Nodes (14): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.18 Learned working folders (1.1.2, internal/mind/learn.go), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation (+6 more)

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
Cohesion: 0.16
Nodes (7): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), TestKeychainCommands(), writeFileAtomic()

### Community 98 - "Read"
Cohesion: 0.12
Nodes (30): Client, Instance, Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+22 more)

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
Cohesion: 0.17
Nodes (12): 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture, 6. Build, run, test, 7. Delivery plan, 8. v0.2 — Evolution (contract addendum) (+4 more)

### Community 103 - "CopyControl"
Cohesion: 0.11
Nodes (20): ctlItem(), writeZipCtl(), TestCrossDeviceMoveChecks(), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), binaryFallback(), TempSibling(), CheckRemovable(), copyFile() (+12 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (27): api(), entryIcon(), field(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash() (+19 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.20
Nodes (14): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+6 more)

### Community 106 - "New"
Cohesion: 0.06
Nodes (26): 21.9 Strom Mind data controls (internal/mind/o_datacontrols.go, o_backup.go, internal/fsapi/mind_data.go), cloneProposal(), newGraph(), newLearnState(), mustJSON(), New(), TestEventLogRotation(), runInitHooks() (+18 more)

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "Cocoa"
Cohesion: 0.17
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 110 - "auth.test.js"
Cohesion: 0.14
Nodes (5): assert, fs, path, STATIC, test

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
Cohesion: 0.16
Nodes (8): archIndex, archNode, archVPath(), extractPerm(), skipOnExtract(), skippable(), archParent(), nonRegular()

### Community 115 - "ollamaManager"
Cohesion: 0.20
Nodes (6): OllamaLauncher, ollamaManager, newOllamaManager(), NoOllamaLauncher(), ollamaHost(), TestOllamaHostAndAppLaunch()

### Community 116 - "Privacy"
Cohesion: 0.20
Nodes (3): pathGate, Privacy, newPathGate()

### Community 117 - "OllamaInstall"
Cohesion: 0.16
Nodes (10): fakeLauncher, noLauncher, OllamaInstall, OllamaProcess, SystemLauncher, isDefaultOllamaHost(), serveDetached(), TestOllamaDetectMatrix() (+2 more)

### Community 118 - "extractWith"
Cohesion: 0.08
Nodes (23): Streamer, Implementation notes, deviations and tests, extractWith(), runGoExtractor(), docxFixture(), extractT(), mustContain(), odfFixture() (+15 more)

### Community 120 - "log.Logger"
Cohesion: 0.14
Nodes (11): SetAppLogger(), SetLogger(), appExists(), launchDarwin(), LaunchBrowser(), New(), start(), TestTestTrashEnv() (+3 more)

### Community 121 - "PullRegistry"
Cohesion: 0.21
Nodes (7): pull, PullProgress, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "fakeProc"
Cohesion: 0.15
Nodes (3): fakeProc, sysProcess, sysLocaleCache

### Community 123 - "rename_mask.go"
Cohesion: 0.08
Nodes (44): jsNum, maskCtx, maskEntry, MaskOptions, maskResult, MaskRow, formatDuration(), applyMask() (+36 more)

### Community 124 - "newChatFix"
Cohesion: 0.15
Nodes (13): fakeServer, recorded, sseFrame, streamingOllama, newChatFix(), newStreamingOllama(), readSSE(), TestChatCloudNeverGetsLocalPassages() (+5 more)

### Community 125 - "rulesEngine"
Cohesion: 0.10
Nodes (14): CloseHook, Rule, ruleBaseline, RuleLogEntry, ruleRunOut, rulesDoc, rulesEngine, runMode (+6 more)

### Community 126 - "Settings"
Cohesion: 0.06
Nodes (27): defaultsError, defaultsStore, fileStore, settingKind, Settings, settingSpec, SettingsStore, checkUnknownValue() (+19 more)

### Community 127 - "nonTestAPI"
Cohesion: 0.26
Nodes (9): fakeCall, fakeRunner, nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable(), withVolumes() (+1 more)

### Community 128 - "TrashResult"
Cohesion: 0.18
Nodes (9): finderLikePlatform, nonRestorable, pathPresent(), finderTrash(), Test, isDir(), trashByRename(), TrashResult (+1 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "ProcessGroup"
Cohesion: 0.15
Nodes (17): ExecRunner(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), findBsdtar(), globEscape(), mtreeUnvis() (+9 more)

### Community 131 - "cmpItem"
Cohesion: 0.11
Nodes (20): bxCmp, cmpItem, cmpState, SyncItem, syncPair, syncPlanResp, syncPlans, syncSnapshot (+12 more)

### Community 132 - "Credentials"
Cohesion: 0.13
Nodes (20): authSetup, Credential, Credentials, credInfo, GuardWith(), NewCredentials(), NewSecret(), authAllowed() (+12 more)

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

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
Cohesion: 0.06
Nodes (36): compiledRule, FinderSavedSearch, metaData, MetaItem, metaResp, ruleCond, RuleCondition, ruleItem (+28 more)

### Community 140 - "session"
Cohesion: 0.33
Nodes (3): resp, session, toolResult

### Community 141 - "NewTest"
Cohesion: 0.19
Nodes (11): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+3 more)

### Community 142 - ".add"
Cohesion: 0.31
Nodes (4): mtreeEntry, errTooManyEntries(), normalizeMemberName(), TestNormalizeMemberName()

### Community 143 - "setDropTarget"
Cohesion: 0.25
Nodes (15): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+7 more)

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "rawFavorite"
Cohesion: 0.33
Nodes (8): rawFavorite, fileURLPath(), field(), parseRawFavorites(), rawFromItem(), truthy(), favKey(), sameFavorites()

### Community 146 - "ParsePlist"
Cohesion: 0.16
Nodes (16): KeyedArchiver, UID, IsBplist(), ParseBplist(), sortedKeys(), toAny(), TestBplistCorruptNoPanic(), TestBplistPythonVector() (+8 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "AppleBridge"
Cohesion: 0.23
Nodes (7): Apple, AppleBridge, AppleRequest, AppleResult, Apple on-device bridge (for the native shell, optional), NewAppleBridge(), TestAppleBridge()

### Community 149 - "SetXattr"
Cohesion: 0.35
Nodes (12): TestQA2QuarantineBsdtarAndOpen(), quarantineOf(), requireXattrs(), TestCopyMovePreserveXattrs(), TestExtractPropagatesQuarantine(), TestIndexExcludedFromTimeMachine(), ApplyQuarantine(), GetXattr() (+4 more)

### Community 150 - "workQueue"
Cohesion: 0.15
Nodes (3): QueueStatus, Status, workQueue

### Community 151 - "iapi"
Cohesion: 0.19
Nodes (15): free_port(), host_has_ollama(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart() (+7 more)

### Community 152 - "LogWriter"
Cohesion: 0.16
Nodes (8): LogWriter, RedactWriter, TestLogWriterRotation(), TestRedact(), OpenLog(), Redact(), actReadCapped(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.18
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "Options"
Cohesion: 0.16
Nodes (11): Hardware, HardwareProbe, Options, PowerProbe, StaticProbe, SystemProbe, TierInfo, TierModels (+3 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "fakeFS"
Cohesion: 0.14
Nodes (3): fakeFS, fakeInfo, fnode

### Community 158 - "PowerState"
Cohesion: 0.36
Nodes (5): PowerState, staticPower, SystemPower, ParsePower(), runOut()

### Community 159 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "watchHub"
Cohesion: 0.19
Nodes (5): watchHub, watchInternal, watchPage, newEditWatcher(), watchTunables()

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
Cohesion: 0.19
Nodes (12): bmWriter, BookmarkSpec, BuildBookmark(), ParseBookmark(), TestBookmarkCorrupt(), TestBookmarkRelativeURL(), TestBookmarkRoundtrip(), FuzzBookmark() (+4 more)

### Community 166 - "10. Automation"
Cohesion: 0.33
Nodes (6): 10. Automation, Actions, Apple Shortcuts, Folder rules, Links, Local API for scripts

### Community 167 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.25
Nodes (8): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 168 - "privSnap"
Cohesion: 0.33
Nodes (6): folderID, match, PrivacyInfo, privSnap, levelRank(), moreRestrictive()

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

### Community 174 - "usageResult"
Cohesion: 0.39
Nodes (5): UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 175 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 177 - "mcpProc"
Cohesion: 0.20
Nodes (5): qlState, syscallKillGroup(), TestQuicklookDarwin(), headlessStarter(), mcpProc

### Community 178 - "t_mind_undo"
Cohesion: 0.19
Nodes (6): t_mind_data(), t_mind_undo(), accept(), click(), wait(), why()

### Community 179 - "Prefs"
Cohesion: 0.26
Nodes (9): Prefs, iCloudDrivePath(), applyPrefsOverlay(), boolPref(), DefaultPrefs(), NormalizePrefs(), TestNormalizePrefs(), targetPath() (+1 more)

### Community 180 - "staticHandler"
Cohesion: 0.17
Nodes (8): contentType(), injectMeta(), noCache(), staticHandler(), TestFrameProtection(), TestInjectMeta(), TestStaticSecurityHeaders(), TestTreePageIsCompleteLocalAndClean()

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "privacy.go"
Cohesion: 0.27
Nodes (9): FolderLevel, fsOps, parentEntry, NewPrivacy(), newPrivacy(), osFS(), splitComps(), TestPrivacyNameFallbackOnlyForMissingFolders() (+1 more)

### Community 186 - "mask.test.js"
Cohesion: 0.18
Nodes (8): assert, fs, page, path, sink(), test, { vectors }, vm

### Community 187 - "connectEvents"
Cohesion: 0.12
Nodes (18): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, 17.12 Frontend as built (v0.8, web UI) (+10 more)

### Community 188 - "bsdtarReader"
Cohesion: 0.22
Nodes (4): bsdtarReader, capBuffer, capReader, bsdtarError()

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "mcpGuards"
Cohesion: 0.29
Nodes (3): mcpGuards, mcpIdemEntry, mcpRecorder

### Community 191 - "4. API contract (JSON)"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 192 - "LoadPolicy"
Cohesion: 0.22
Nodes (3): alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "Dirs"
Cohesion: 0.29
Nodes (5): Default(), Dirs, Resolve(), TestResolve(), TestSystemEndpoint()

### Community 195 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 196 - "Overview"
Cohesion: 0.13
Nodes (13): healthCache, OllamaStatus, ProviderHealth, RecommendedModel, TestLocality(), IsCloud(), isLoopbackURL(), Locality() (+5 more)

### Community 197 - "xmlValue"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 198 - ".batchRename"
Cohesion: 0.32
Nodes (7): codeForStatus(), errBody(), errCode(), statusOf(), TestErrCodeOfErrors(), init(), TestNameAndErrorMapping()

### Community 199 - "TransLog"
Cohesion: 0.38
Nodes (4): LogEntry, LogFilter, TransLog, under()

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 203 - "20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp)"
Cohesion: 0.29
Nodes (7): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages`, Settings added to `ai-settings.json` (`GET/POST /api/mind/settings`)

### Community 204 - "8. Strom Mind"
Cohesion: 0.29
Nodes (7): 8. Strom Mind, Forget a folder, delete Strom Mind data, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 208 - "makeBigDir"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 210 - "11. v0.5 — "Feels like part of macOS": system language + Finder setup"
Cohesion: 0.50
Nodes (4): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, Bookmark

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 215 - "go_pkg_time"
Cohesion: 0.12
Nodes (14): exitErr, HTTPError, codedError, credKey, Handshake, pickTree, treeFile, treePlace (+6 more)

### Community 217 - "5. UI design"
Cohesion: 0.50
Nodes (4): 5. UI design, Behaviour, Element IDs (contract for smoke tests — must exist), Keyboard map (Ctrl and ⌘ both accepted)

### Community 223 - "12. Revised plan (supersedes parts of §10–§11)"
Cohesion: 0.67
Nodes (3): 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11)

## Knowledge Gaps
- **33 isolated node(s):** `fixture`, `.appVersion`, `.logPath`, `AVFoundation`, `Vision` (+28 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 888 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **62 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `Strom — Explorer-style file manager for macOS`, `mcp_filter.go`, `Node`, `StromNotifier`, `refresh`, `Service`?**
  _High betweenness centrality (0.126) - this node is a cross-community bridge._
- **What connects `fixture`, `.appVersion`, `.logPath` to the rest of the system?**
  _33 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06751175046289702 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `refresh` to `renderList`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `FakeOllama`?**
  _High betweenness centrality (0.088) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.03052415210688592 - nodes in this community are weakly interconnected._
- **Why does `API` connect `API` to `main.go`, `net/http.Request`, `testing.T`, `job`, `.text`, `Entry`, `watchHub`, `badRequest`, `mcp_filter.go`, `thumbGet`, `.actionsRun`, `Dirs`, `.batchRename`, `fixture`, `time.Time`, `go_pkg_time`, `mcp_filter_test.go`, `log.Logger`, `rulesEngine`, `Settings`?**
  _High betweenness centrality (0.085) - this node is a cross-community bridge._
- **Should `API` be split into smaller, more focused modules?**
  _Cohesion score 0.02856857456797523 - nodes in this community are weakly interconnected._