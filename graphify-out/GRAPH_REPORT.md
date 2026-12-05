# Graph Report - wt-next  (2026-12-05)

## Corpus Check
- 358 files · ~651,742 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6443 nodes · 22409 edges · 246 communities (180 shown, 66 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 4451 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `be43ef2e`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- watch_fsevents_darwin.go
- main
- API
- net/http.Request
- testing.T
- mind.js
- newFixture
- main.go
- go_pkg_path_filepath
- newFix
- AppDelegate
- .GetSettings
- chat.js
- Mind
- job
- Graph
- Usage
- String
- app.js
- New
- smoke.py
- mac-check.sh
- passageStore
- mind/chat.go
- RegisterExtension
- tools.go
- Node
- NativeExtractBridge
- main
- refresh
- go_pkg_errors
- Service
- frame
- Strom user guide
- privacy_test.go
- NativeChrome
- os.FileInfo
- badRequest
- StromWebView
- ExtractPDFBytes
- BuildFavoritesSFL
- mcp_filter.go
- mind/rules.go
- invalidate
- session
- Platform
- Segment
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbs_test.go
- docs_screenshots.py
- open_chat
- watchHub
- Service
- spotlight_test.go
- StromNotifier
- attach
- actExec
- buildNav
- context.Context
- updateChrome
- tools.js
- Path
- GardenDigest
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Cocoa
- onJobEvent
- Gardener
- newRulesFix
- log.Logger
- renderList
- h
- workspaces.go
- run
- treedata.js
- tags.go
- mask.test.js
- Strom
- native.js
- MarshalBplist
- watch_test.go
- extractWith
- time.Time
- main
- Privacy
- CopyControl
- pilot.test.js
- pilot.js
- draw
- 19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native
- ContinuityImporter
- fakeFS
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
- ParsePlist
- Changelog
- Runner
- favorites.go
- TrashResult
- fmtSize
- icon
- treecam.js
- rename_mask_test.go
- .MakePack
- TestExtractOffice
- ollama_launch_test.go
- thumbState
- Client
- .__init__
- PullRegistry
- Dirs
- rename_mask.go
- bytePtr
- rulesEngine
- SettingsStore
- privacy.go
- MovePath
- Building and releasing Strom
- mcpProc
- cmpItem
- .decode
- FakeOllama
- parseTIFFExif
- previewEntry
- createPage
- build
- t_mind_undo
- Pilot
- Linux
- NewTest
- archive.go
- setDropTarget
- animTo
- mcp_api_test.go
- UID
- kaDecoder
- Settings
- makeBigDir
- workQueue
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- time.Duration
- Strom privacy statement
- look.test.js
- pathGate
- 5. UI design
- treeLearned
- fatmerge/main.go
- 8. v0.2 — Evolution (contract addendum)
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- 10. Automation
- Licenses
- defaultsStore
- theme.js
- live.js
- treeview.js
- .replaceInto
- 20. v1.1 — Chat with your files (grounded answers with sources)
- 8. Strom Mind
- 4. API contract (JSON)
- .candidates
- metaData
- run
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- fakeOps
- connectEvents
- Security policy
- LoadPolicy
- openConnect
- m_undo.go
- xmlValue
- 10. v0.4 — "Polish & robustness"
- sseWriter
- Agents (MCP)
- StromDev
- stromFSEvents
- t_quarantine
- redirectTransport
- .undo
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- go_pkg_strings
- WriteError
- readError
- UnreadableError
- abortError
- TargetExistsError
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 298 edges
2. `main()` - 182 edges
3. `Mind` - 145 edges
4. `writeJSON()` - 126 edges
5. `newFixture()` - 119 edges
6. `fail()` - 105 edges
7. `AppDelegate` - 88 edges
8. `newFix()` - 87 edges
9. `badRequest()` - 79 edges
10. `h()` - 76 edges

## Surprising Connections (you probably didn't know these)
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (246 total, 66 thin omitted)

### Community 0 - "watch_fsevents_darwin.go"
Cohesion: 0.36
Nodes (3): isEjectableMount(), isHiddenMount(), mountFlags()

### Community 1 - "main"
Cohesion: 0.03
Nodes (92): main(), a11y(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), learn_days() (+84 more)

### Community 2 - "API"
Cohesion: 0.04
Nodes (31): agentPackEntry, API, ChangeHook, finderState, mindState, Options, Pin, pinsDoc (+23 more)

### Community 3 - "net/http.Request"
Cohesion: 0.08
Nodes (26): allow(), init(), decode(), decodeBulk(), decodeLimit(), fail(), withErrCode(), writeErr() (+18 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (119): bxActions, bxExit, bxFix, bxRun, bxSSE, codeResp, TestStopExternalNeverKillsByNameB11(), darwinSvc() (+111 more)

### Community 5 - "mind.js"
Cohesion: 0.07
Nodes (103): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask(), askSpec() (+95 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (99): arcEnt, errResp, aiChatSpec(), fakeOllama(), TestAIAppleBridgeRoutes(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes(), TestAIPrivacyAndLogRoutes() (+91 more)

### Community 7 - "main.go"
Cohesion: 0.12
Nodes (19): createReq, diagReq, httpError, opResp, opResult, pathResp, pickRoots, place (+11 more)

### Community 8 - "go_pkg_path_filepath"
Cohesion: 0.14
Nodes (29): jsonMember, linkReq, OpObserver, rootsResp, detectIndent(), insertMember(), lineDiff(), marshalIndented() (+21 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (115): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks() (+107 more)

### Community 10 - "AppDelegate"
Cohesion: 0.05
Nodes (3): AppDelegate, .appVersion, .logPath

### Community 11 - ".GetSettings"
Cohesion: 0.05
Nodes (18): containsStr(), walkSkipped(), decayWeight(), nameHash(), newAgg(), underAny(), equalStrings(), ignored() (+10 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Mind"
Cohesion: 0.06
Nodes (22): cloneProposal(), PrivacyLabel(), copyEdge(), IsAgentSource(), outProposal(), SourceLabel(), userTouchedSince(), errBad() (+14 more)

### Community 14 - "job"
Cohesion: 0.07
Nodes (29): job, JobConflict, JobCounts, jobDecision, jobManager, jobReq, JobResult, jobStart (+21 more)

### Community 15 - "Graph"
Cohesion: 0.08
Nodes (14): jaccard(), aliasKey(), edgeKey(), srcRank(), symmetric(), simThreshold(), migrateSnapshot(), Edge (+6 more)

### Community 16 - "Usage"
Cohesion: 0.05
Nodes (27): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest (+19 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.05
Nodes (71): actionsSub(), api(), ApiError, applyThumb(), canPaste(), cfCard(), checkPasteboard(), checkRestart() (+63 more)

### Community 19 - "New"
Cohesion: 0.04
Nodes (48): branchEntry, Entry, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher, smartResp (+40 more)

### Community 20 - "smoke.py"
Cohesion: 0.07
Nodes (16): serve(), main(), notes_html(), main(), report(), self_contained(), check(), host_has_ollama() (+8 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (54): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+46 more)

### Community 22 - "passageStore"
Cohesion: 0.04
Nodes (48): writeFileAtomicMode(), NewBM25(), sortHits(), TestBM25(), TestChunkSegments(), newGraph(), newWorkQueue(), newLearnState() (+40 more)

### Community 23 - "mind/chat.go"
Cohesion: 0.06
Nodes (49): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages`, Settings added to `ai-settings.json` (`GET/POST /api/mind/settings`) (+41 more)

### Community 24 - "RegisterExtension"
Cohesion: 0.09
Nodes (21): CloseHook, Extension, init(), RegisterCloseHook(), RegisterExtension(), init(), init(), init() (+13 more)

### Community 25 - "tools.go"
Cohesion: 0.06
Nodes (58): isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), TestReadLineLimits(), TestSchemaValidate(), resourceErr(), resourceURI() (+50 more)

### Community 26 - "Node"
Cohesion: 0.04
Nodes (34): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), containsFold(), cloneEvidence(), cloneNode(), ctxRank(), nameOf(), round3() (+26 more)

### Community 27 - "NativeExtractBridge"
Cohesion: 0.12
Nodes (9): Info, StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome (+1 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "refresh"
Cohesion: 0.14
Nodes (34): 19.16 Frontend as built (v1.0, web UI), afterMutation(), afterUndo(), cancelRename(), closeResultView(), commitRename(), compressSelection(), createNew() (+26 more)

### Community 30 - "go_pkg_errors"
Cohesion: 0.13
Nodes (13): ArchivedObject, Dict, MutableData, Set, UUIDBytes, getxattr(), mapXattrErr(), removexattr() (+5 more)

### Community 31 - "Service"
Cohesion: 0.05
Nodes (26): AskQuery, AskVocabulary, Hardware, healthCache, Meta, ProviderHealth, RecommendedModel, StaticProbe (+18 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.12
Nodes (16): 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window, 2. Browsing (+8 more)

### Community 34 - "privacy_test.go"
Cohesion: 0.26
Nodes (18): BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104(), TestPrivacyConfiguredThroughSymlinkedPrefix(), TestPrivacyIdentityTieMostRestrictive() (+10 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (13): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+5 more)

### Community 36 - "os.FileInfo"
Cohesion: 0.09
Nodes (23): brPlan, actPermProblem(), actScriptBlocked(), statFlags(), isDataless(), statFlags(), cloudOnlyPath(), contentReadable() (+15 more)

### Community 37 - "badRequest"
Cohesion: 0.05
Nodes (55): brItem, mindOps, movePair, replacedItem, RuleAction, ruleExec, RuleResult, ruleRunResp (+47 more)

### Community 38 - "StromWebView"
Cohesion: 0.11
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.08
Nodes (30): applyDifferences(), ascii85Decode(), asciiHex(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune() (+22 more)

### Community 40 - "BuildFavoritesSFL"
Cohesion: 0.32
Nodes (7): FixtureItem, BuildFavoritesSFL(), fixtureFavorites(), seedSFL(), darwinHome(), writeJSONFile(), WriteTestFixtures()

### Community 41 - "mcp_filter.go"
Cohesion: 0.14
Nodes (19): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpRoute, mcpScope, LevelFromMap(), looksAbsPath(), MCPDeny(), MCPFilter() (+11 more)

### Community 42 - "mind/rules.go"
Cohesion: 0.07
Nodes (40): bm25Tokens(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1() (+32 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "session"
Cohesion: 0.10
Nodes (17): canaryFix, p1Agent, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix(), newP1Session() (+9 more)

### Community 45 - "Platform"
Cohesion: 0.13
Nodes (5): fakePlatform, nonTestPlatform, Platform, TrashWithResult(), Darwin

### Community 46 - "Segment"
Cohesion: 0.07
Nodes (35): ctlReader, nativeBridge, NativeJob, NativeResult, readCloser, readTagger, toolsCtxReader, mtreeUnvis() (+27 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), fmtDate(), has(), hook(), openHistory(), doUndo(), load() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.09
Nodes (49): fakeServer, recorded, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+41 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.09
Nodes (13): 19.17 Native as built (v1.0, Swift shell), Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription (+5 more)

### Community 51 - "v08_test.go"
Cohesion: 0.08
Nodes (36): savedSearch, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp, TestFSavedSearchOptionInjection(), parseDurationValue() (+28 more)

### Community 52 - "thumbs_test.go"
Cohesion: 0.11
Nodes (25): textResp, downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), tiffOrientation() (+17 more)

### Community 53 - "docs_screenshots.py"
Cohesion: 0.19
Nodes (6): make_home(), office(), pdf(), png(), sized(), text()

### Community 54 - "open_chat"
Cohesion: 0.20
Nodes (19): ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), new_chat(), open_chat() (+11 more)

### Community 55 - "watchHub"
Cohesion: 0.05
Nodes (26): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+18 more)

### Community 56 - "Service"
Cohesion: 0.07
Nodes (15): FavCandidate, FavDiag, Options, Runner, Snapshot, candidateNames(), classifyErr(), diagStatus() (+7 more)

### Community 57 - "spotlight_test.go"
Cohesion: 0.20
Nodes (16): TestCloudField(), fakeMdfind(), readArgs(), relNames(), TestSpotlightArchiveAlwaysWalks(), TestSpotlightContent(), TestSpotlightFallbacks(), TestSpotlightNames() (+8 more)

### Community 58 - "StromNotifier"
Cohesion: 0.25
Nodes (3): StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - "actExec"
Cohesion: 0.11
Nodes (24): Action, actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath() (+16 more)

### Community 61 - "buildNav"
Cohesion: 0.10
Nodes (29): ancestors(), buildNav(), collapseNode(), decorateHead(), deferNav(), directChild(), expandNode(), loadPlaces() (+21 more)

### Community 62 - "context.Context"
Cohesion: 0.04
Nodes (39): httpBase, MindModels, Streamer, 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), Implementation notes, deviations and tests, bxDup, dupGroup, recModels (+31 more)

### Community 63 - "updateChrome"
Cohesion: 0.13
Nodes (31): activatePane(), applyDualLayout(), assignPaneIds(), cancelAddress(), closeTab(), commandList(), currentArea(), cycleArea() (+23 more)

### Community 64 - "tools.js"
Cohesion: 0.09
Nodes (45): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+37 more)

### Community 65 - "Path"
Cohesion: 0.17
Nodes (7): base_config(), make_chat_fixture(), make_docx(), make_fixture(), make_text_pdf(), make_xlsx(), _zip()

### Community 66 - "GardenDigest"
Cohesion: 0.11
Nodes (15): 21.2 Privacy evaluator and provider locality (internal/ai), TestLocality(), IsCloud(), Locality(), TestIsCloud(), max64(), dateOf(), newProvenance() (+7 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Cocoa"
Cohesion: 0.06
Nodes (13): AVFoundation, Carbon.HIToolbox, Cocoa, experimental(), MainMenu, MenuCommand, FileDragSource, Updates (+5 more)

### Community 69 - "onJobEvent"
Cohesion: 0.16
Nodes (20): cancelConflictJob(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs(), jobControl() (+12 more)

### Community 70 - "Gardener"
Cohesion: 0.08
Nodes (20): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, mindGarden (+12 more)

### Community 71 - "newRulesFix"
Cohesion: 0.06
Nodes (45): mindFix, rulesFix, sseFrame, streamingOllama, newChatFix(), newStreamingOllama(), readSSE(), TestChatCloudNeverGetsLocalPassages() (+37 more)

### Community 72 - "log.Logger"
Cohesion: 0.08
Nodes (23): p1Backend, qlState, searchResp, fixture, SetAppLogger(), syscallKillGroup(), TestQuicklookDarwin(), headlessStarter() (+15 more)

### Community 73 - "renderList"
Cohesion: 0.10
Nodes (32): addRecent(), announce(), applyColumnWidths(), applyNav(), collapseBreadcrumb(), fetchVisibleTags(), filterFn(), gridMetrics() (+24 more)

### Community 74 - "h"
Cohesion: 0.28
Nodes (26): copyText(), h(), openSettings(), checkbox(), copyable(), diagLines(), finderDefaultLabel(), finderWhy() (+18 more)

### Community 75 - "workspaces.go"
Cohesion: 0.15
Nodes (18): entrySorter, Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting() (+10 more)

### Community 76 - "run"
Cohesion: 0.12
Nodes (35): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), displayName(), ejectableVolume(), ejectTarget() (+27 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "tags.go"
Cohesion: 0.21
Nodes (21): tagsReq, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir(), ChangeTags() (+13 more)

### Community 79 - "mask.test.js"
Cohesion: 0.09
Nodes (14): assert, fs, path, STATIC, test, assert, fs, page (+6 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "MarshalBplist"
Cohesion: 0.17
Nodes (19): URLString, encCount(), encInt(), encString(), encUint(), IsBplist(), MarshalBplist(), minBytes() (+11 more)

### Community 83 - "watch_test.go"
Cohesion: 0.16
Nodes (18): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchActivity() (+10 more)

### Community 84 - "extractWith"
Cohesion: 0.09
Nodes (27): extractKind(), extractWith(), extractOffice(), readLimited(), runGoExtractor(), stripXML(), cleanText(), DefaultMetadata() (+19 more)

### Community 85 - "time.Time"
Cohesion: 0.05
Nodes (34): LoadPolicy, LogEntry, LogFilter, PowerProbe, PowerState, staticPower, SystemPower, testClock (+26 more)

### Community 86 - "main"
Cohesion: 0.10
Nodes (20): FinderNewWindowFunc, ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow(), SettingsDefaults(), StartFolder(), TestStartFolder() (+12 more)

### Community 87 - "Privacy"
Cohesion: 0.19
Nodes (7): folderID, match, parentEntry, Privacy, privSnap, levelRank(), moreRestrictive()

### Community 88 - "CopyControl"
Cohesion: 0.16
Nodes (14): ctlItem(), writeZip(), writeZipCtl(), copyFile(), CopyTree(), copyTree(), CopyTreeCtl(), CopyTreeReport() (+6 more)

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
Cohesion: 0.14
Nodes (14): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.18 Learned working folders (1.1.2, internal/mind/learn.go), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation (+6 more)

### Community 94 - "fakeFS"
Cohesion: 0.14
Nodes (3): fakeFS, fakeInfo, fnode

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.26
Nodes (22): openRules(), actRow(), changed(), condRow(), confirmDiscard(), load(), newFrom(), opsFor() (+14 more)

### Community 97 - "FileKeys"
Cohesion: 0.11
Nodes (12): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), TestKeychainCommands(), writeFileAtomic(), emlBody() (+4 more)

### Community 98 - "Read"
Cohesion: 0.19
Nodes (18): Client, Instance, Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+10 more)

### Community 99 - "onPane"
Cohesion: 0.18
Nodes (21): applyIconSize(), applySettings(), bindFilter(), bindPane(), emitSelection(), entryOf(), moveFocusTo(), onDragStart() (+13 more)

### Community 100 - "main"
Cohesion: 0.17
Nodes (17): check(), main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned() (+9 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.15
Nodes (13): 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture (+5 more)

### Community 103 - "extract.go"
Cohesion: 0.18
Nodes (9): charsetReader(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16(), init() (+1 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (27): api(), entryIcon(), field(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash() (+19 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.12
Nodes (20): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Schema (+12 more)

### Community 106 - "ParsePlist"
Cohesion: 0.19
Nodes (13): Prefs, FuzzXMLPlist(), TestKeyedArchiveXMLAndUnknownClass(), TestXMLPlist(), applyPrefsOverlay(), boolPref(), DefaultPrefs(), NormalizePrefs() (+5 more)

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "favorites.go"
Cohesion: 0.24
Nodes (16): rawFavorite, finderResp, fileURLPath(), classify(), classifyAll(), field(), folderHint(), Favorite (+8 more)

### Community 110 - "TrashResult"
Cohesion: 0.14
Nodes (10): finderLikePlatform, nonRestorable, replaceResult, pathPresent(), finderTrash(), Test, isDir(), trashByRename() (+2 more)

### Community 111 - "fmtSize"
Cohesion: 0.27
Nodes (11): ariaLabel(), fmtSize(), isCut(), locLabel(), markCutAll(), rowHtml(), shownName(), sizeCell() (+3 more)

### Community 112 - "icon"
Cohesion: 0.18
Nodes (21): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+13 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "rename_mask_test.go"
Cohesion: 0.17
Nodes (11): jsNum, jsNumberString(), substrSpec(), jn(), sp(), TestComputeMaskConflicts(), TestComputeMaskTable(), TestMaskRename() (+3 more)

### Community 115 - ".MakePack"
Cohesion: 0.05
Nodes (26): bg(), PackRequest, humanSize(), renderContextMD(), sanitizePackName(), uniqueDir(), uniqueName(), sprintfErr() (+18 more)

### Community 116 - "TestExtractOffice"
Cohesion: 0.22
Nodes (15): TestPassagesNativeTruncated(), docxFixture(), extractT(), mustContain(), odfFixture(), pdfFixture(), pptxFixture(), segText() (+7 more)

### Community 117 - "ollama_launch_test.go"
Cohesion: 0.05
Nodes (41): fakeLauncher, fakeProc, noLauncher, ollamaAt, OllamaInstall, OllamaLauncher, ollamaManager, OllamaProcess (+33 more)

### Community 118 - "thumbState"
Cohesion: 0.26
Nodes (6): thumbEntry, thumbFlight, thumbState, SecureAppSupport(), TestSecureAppSupport(), WriteFileAtomic()

### Community 120 - ".__init__"
Cohesion: 0.36
Nodes (5): _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 121 - "PullRegistry"
Cohesion: 0.12
Nodes (11): pull, PullProgress, PullRegistry, PullView, bsdtarReader, capBuffer, capReader, newPullRegistry() (+3 more)

### Community 122 - "Dirs"
Cohesion: 0.29
Nodes (5): Default(), Dirs, Resolve(), TestResolve(), TestSystemEndpoint()

### Community 123 - "rename_mask.go"
Cohesion: 0.14
Nodes (29): maskCtx, maskEntry, MaskOptions, maskResult, MaskRow, formatDuration(), applyMask(), compileFind() (+21 more)

### Community 124 - "bytePtr"
Cohesion: 0.25
Nodes (7): bytePtr(), getXattrRaw(), listXattrRaw(), setXattrRaw(), listXattrRaw(), splitNames(), TestSplitNames()

### Community 125 - "rulesEngine"
Cohesion: 0.13
Nodes (10): Rule, ruleBaseline, RuleLogEntry, ruleRunOut, rulesDoc, rulesEngine, ruleSig, runMode (+2 more)

### Community 126 - "SettingsStore"
Cohesion: 0.16
Nodes (8): fileStore, SettingsStore, NewSettings(), decodeJSONObject(), NewSettingsStore(), fakeDefaults(), TestSettingsDefaultsMissingDomain(), TestSettingsDefaultsStore()

### Community 127 - "privacy.go"
Cohesion: 0.23
Nodes (10): FolderLevel, fsOps, PrivacyInfo, NewPrivacy(), newPrivacy(), osFS(), splitComps(), TestPrivacyNameFallbackOnlyForMissingFolders() (+2 more)

### Community 128 - "MovePath"
Cohesion: 0.19
Nodes (17): forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFFinderTrashFailureFallsBackToHomeTrash(), TestFFinderTrashIsRestorable() (+9 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "mcpProc"
Cohesion: 0.18
Nodes (10): e2eEnv(), startMCP(), stromBinary(), TestE2EAgainstRunningServer(), TestE2EStartsHeadlessServer(), newSessionWith(), testHome(), TestToolsNothingShared() (+2 more)

### Community 131 - "cmpItem"
Cohesion: 0.11
Nodes (20): bxCmp, cmpItem, cmpState, SyncItem, syncPair, syncPlanResp, syncPlans, syncSnapshot (+12 more)

### Community 134 - "parseTIFFExif"
Cohesion: 0.27
Nodes (7): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated()

### Community 135 - "previewEntry"
Cohesion: 0.16
Nodes (20): appendMarked(), applyPreviewVisibility(), folderIcon(), markPassageIn(), openPassage(), passageTermsRe(), previewCurrent(), previewEntry() (+12 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "t_mind_undo"
Cohesion: 0.48
Nodes (5): t_mind_undo(), accept(), click(), wait(), why()

### Community 141 - "NewTest"
Cohesion: 0.16
Nodes (13): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+5 more)

### Community 142 - "archive.go"
Cohesion: 0.07
Nodes (37): archCache, archIndex, archNode, archRef, mtreeEntry, archiveFormatOf(), archVPath(), bsdtarExtract() (+29 more)

### Community 143 - "setDropTarget"
Cohesion: 0.25
Nodes (15): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+7 more)

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "mcp_api_test.go"
Cohesion: 0.14
Nodes (15): claudeResp, mcpFixture, claudeFixture(), TestClaudeDesktopCreate(), TestClaudeDesktopInvalid(), TestClaudeDesktopMergePreserves(), TestMCPScopeForUI(), newMCPFixture() (+7 more)

### Community 146 - "UID"
Cohesion: 0.50
Nodes (4): KeyedArchiver, UID, sortedKeys(), toAny()

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "Settings"
Cohesion: 0.17
Nodes (9): settingKind, Settings, settingSpec, checkUnknownValue(), effectiveSettings(), normalizeSetting(), sameSettingValue(), settingsSortedKeys() (+1 more)

### Community 149 - "makeBigDir"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 150 - "workQueue"
Cohesion: 0.18
Nodes (3): QueueStatus, Status, workQueue

### Community 151 - "iapi"
Cohesion: 0.32
Nodes (13): free_port(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart(), t_ollama_button() (+5 more)

### Community 152 - "LogWriter"
Cohesion: 0.20
Nodes (7): RedactWriter, TestLogWriterRotation(), TestRedact(), LogWriter, OpenLog(), Redact(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.18
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "time.Duration"
Cohesion: 0.07
Nodes (29): HardwareProbe, Options, fakeCall, fakeRunner, NewAnthropic(), TestChatStreamProviders(), NewOllama(), NewOpenAI() (+21 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 156 - "look.test.js"
Cohesion: 0.09
Nodes (10): assert, El, fs, INFO, page(), path, STATIC, test (+2 more)

### Community 158 - "5. UI design"
Cohesion: 0.50
Nodes (4): 5. UI design, Behaviour, Element IDs (contract for smoke tests — must exist), Keyboard map (Ctrl and ⌘ both accepted)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "8. v0.2 — Evolution (contract addendum)"
Cohesion: 0.67
Nodes (3): 8. v0.2 — Evolution (contract addendum), New / changed endpoints, UI additions — element contract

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
Cohesion: 0.15
Nodes (15): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, bmWriter, Bookmark, BookmarkSpec, BuildBookmark(), ParseBookmark() (+7 more)

### Community 166 - "10. Automation"
Cohesion: 0.33
Nodes (6): 10. Automation, Actions, Apple Shortcuts, Folder rules, Links, Local API for scripts

### Community 168 - "defaultsStore"
Cohesion: 0.17
Nodes (10): defaultsError, defaultsStore, marshalPlistXML(), parsePlistXML(), plistEscape(), plistFragment(), writePlistValue(), defaultsWriteArgs() (+2 more)

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 172 - ".replaceInto"
Cohesion: 0.33
Nodes (8): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), binaryFallback(), RenameNoReplace(), TempSibling(), IsCrossDevice(), MovePathCtl(), verifyCopy()

### Community 176 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 177 - "8. Strom Mind"
Cohesion: 0.33
Nodes (6): 8. Strom Mind, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 178 - "4. API contract (JSON)"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 179 - ".candidates"
Cohesion: 0.13
Nodes (16): compiledRule, ruleCond, RuleCondition, RuleMatch, RulePlanEntry, ruleTestResp, ruleWalkItem, ruleWalk() (+8 more)

### Community 180 - "metaData"
Cohesion: 0.14
Nodes (13): metaData, MetaItem, metaResp, ruleItem, mdlsBatch(), parseMdlsPlist(), plistNum(), plistStr() (+5 more)

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 183 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.25
Nodes (8): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 187 - "connectEvents"
Cohesion: 0.12
Nodes (18): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, 17.12 Frontend as built (v0.8, web UI) (+10 more)

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 192 - "LoadPolicy"
Cohesion: 0.25
Nodes (3): alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "m_undo.go"
Cohesion: 0.04
Nodes (29): 21.1 Tooling (scripts), 21.3 Content gates (internal/platform, internal/mind), 21.5 Proposal safety (internal/mind proposals, m_*.go), 21.7 Window (web/static), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), 0. Status, PassageExtractable() (+21 more)

### Community 197 - "xmlValue"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 198 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 215 - "go_pkg_strings"
Cohesion: 0.07
Nodes (24): exitErr, HTTPError, RejectedError, brResult, bxBR, ckResult, cmpReq, codedError (+16 more)

## Knowledge Gaps
- **33 isolated node(s):** `fixture`, `.appVersion`, `.logPath`, `AVFoundation`, `Sparkle` (+28 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 876 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **66 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `Gardener`, `Strom — Explorer-style file manager for macOS`, `mcp_filter.go`, `AppleModelBridge`, `Node`, `refresh`?**
  _High betweenness centrality (0.169) - this node is a cross-community bridge._
- **Are the 139 inferred relationships involving `main()` (e.g. with `_reset()` and `t_a11y_dialogs()`) actually correct?**
  _`main()` has 139 INFERRED edges - model-reasoned connections that need verification._
- **What connects `fixture`, `.appVersion`, `.logPath` to the rest of the system?**
  _33 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.030421377183967112 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `refresh` to `renderList`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `FakeOllama`?**
  _High betweenness centrality (0.120) - this node is a cross-community bridge._
- **Should `API` be split into smaller, more focused modules?**
  _Cohesion score 0.03805640502888209 - nodes in this community are weakly interconnected._
- **Why does `FakeOllama` connect `FakeOllama` to `main`, `smoke.py`, `iapi`, `.__init__`, `refresh`?**
  _High betweenness centrality (0.092) - this node is a cross-community bridge._